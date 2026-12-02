package api

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func TestProblemRecurrenceMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("requires isolated plfx_go_it database")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&data.Dataset{}, &data.Comment{}, &data.AnalysisJob{}, &data.Alert{}, &data.AlertRule{}); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	s := Server{DB: db}
	dataset := data.Dataset{Name: "recurrence regression", Type: "test"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	datasetID := fmt.Sprint(dataset.ID)
	base := "/api/datasets/" + datasetID
	t.Cleanup(func() {
		ids := db.Model(&data.ProblemCard{}).Select("id").Where("datasetId = ?", datasetID)
		for _, model := range []any{&data.ProblemEvent{}, &data.ProblemCommentLink{}} {
			if err := db.Where("problemId IN (?)", ids).Delete(model).Error; err != nil {
				t.Error(err)
			}
		}
		for _, model := range []any{&data.ProblemReport{}, &data.Comment{}, &data.ProblemCard{}} {
			if err := db.Where("datasetId = ?", datasetID).Delete(model).Error; err != nil {
				t.Error(err)
			}
		}
		if err := db.Delete(&dataset).Error; err != nil {
			t.Error(err)
		}
	})
	call := func(t *testing.T, method, path, body string) {
		t.Helper()
		w := requestJSON(s, method, base+path, body)
		if w.Code < 200 || w.Code >= 300 || strings.Contains(w.Body.String(), `"ok":false`) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
	}
	effective := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Millisecond)
	resolved := effective.Add(time.Hour)
	newCard := func(t *testing.T, status, kind string) data.ProblemCard {
		card := data.ProblemCard{DatasetID: datasetID, Title: "物流问题", Kind: kind, Status: status, Priority: "medium"}
		if status == "resolved" {
			card.EffectiveAt, card.ResolvedAt = &effective, &resolved
		}
		if err := db.Create(&card).Error; err != nil {
			t.Fatal(err)
		}
		return card
	}
	newComment := func(t *testing.T, timestamp, created time.Time, sentiment string) data.Comment {
		comment := data.Comment{DatasetID: datasetID, Content: "新反馈", Timestamp: timestamp, CreatedAt: created, Sentiment: sentiment, Analyzed: sentiment != "", Topics: []string{}, Keywords: []string{}}
		if err := db.Create(&comment).Error; err != nil {
			t.Fatal(err)
		}
		return comment
	}
	assertReminder := func(t *testing.T, card data.ProblemCard, commentID uint64) {
		t.Helper()
		w := requestJSON(s, "GET", fmt.Sprintf("%s/problems/%d", base, card.ID), "")
		if w.Code != 200 {
			t.Fatalf("detail: %s", w.Body.String())
		}
		if err := db.First(&card, card.ID).Error; err != nil {
			t.Fatal(err)
		}
		if card.Status != "resolved" {
			t.Fatalf("reminder changed manual status: %s", card.Status)
		}
		if commentID == 0 {
			if card.RecurrenceAt != nil || card.RecurrenceCommentID != nil {
				t.Fatalf("unexpected reminder: %+v", card)
			}
		} else if card.RecurrenceAt == nil || card.RecurrenceCommentID == nil || *card.RecurrenceCommentID != commentID {
			t.Fatalf("missing evidence #%d: %+v", commentID, card)
		}
	}
	t.Run("all classification entrypoints", func(t *testing.T) {
		for _, entry := range []string{"manual", "batch", "ai", "automation"} {
			t.Run(entry, func(t *testing.T) {
				card := newCard(t, "resolved", "problem")
				comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
				switch entry {
				case "manual":
					call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
				case "batch":
					call(t, "POST", fmt.Sprintf("/problems/%d/comments/batch", card.ID), fmt.Sprintf(`{"action":"assign","commentIds":["%d"]}`, comment.ID))
				case "ai":
					call(t, "POST", "/problems/suggestions/confirm", fmt.Sprintf(`{"items":[{"commentId":"%d","problemId":"%d","kind":"problem"}]}`, comment.ID, card.ID))
				case "automation":
					var committed uint64
					err := db.Transaction(func(tx *gorm.DB) error {
						return linkSuggestion(tx, datasetID, comment.ID, card.ID, "", suggestionConfirmation{ProblemID: fmt.Sprint(card.ID)}, map[string]uint64{}, nil, "automation", &committed)
					})
					if err != nil {
						t.Fatal(err)
					}
				}
				assertReminder(t, card, comment.ID)
			})
		}
	})
	t.Run("exclude old imports pre-fix praise and unknown", func(t *testing.T) {
		card := newCard(t, "resolved", "problem")
		for _, comment := range []data.Comment{
			newComment(t, effective.Add(time.Minute), resolved.Add(-time.Minute), "neg"),
			newComment(t, effective.Add(time.Minute), resolved, "neg"),
			newComment(t, effective.Add(-time.Second), resolved.Add(time.Minute), "neg"),
			newComment(t, effective, resolved.Add(time.Minute), "pos"),
			newComment(t, effective, resolved.Add(time.Minute), "neu"),
			newComment(t, effective, resolved.Add(time.Minute), ""),
		} {
			call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
		}
		assertReminder(t, card, 0)
		praise := newCard(t, "resolved", "praise")
		comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", praise.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
		assertReminder(t, praise, 0)
	})
	t.Run("dismiss repeat new evidence moving and deletion", func(t *testing.T) {
		card := newCard(t, "resolved", "problem")
		comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
		assign := func(id uint64) {
			call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, id))
		}
		assign(comment.ID)
		assertReminder(t, card, comment.ID)
		call(t, "POST", fmt.Sprintf("/problems/%d/recurrence/dismiss", card.ID), `{"reason":"核查为旧版本反馈"}`)
		assign(comment.ID)
		assertReminder(t, card, 0)
		call(t, "DELETE", fmt.Sprintf("/problems/%d/comments/%d", card.ID, comment.ID), "")
		assign(comment.ID)
		assertReminder(t, card, 0)
		next := newComment(t, effective, resolved.Add(2*time.Minute), "neg")
		assign(next.ID)
		assertReminder(t, card, next.ID)
		other := newCard(t, "pending", "problem")
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", other.ID), fmt.Sprintf(`{"commentId":"%d"}`, next.ID))
		assertReminder(t, card, 0)
		last := newComment(t, effective, resolved.Add(3*time.Minute), "neg")
		assign(last.ID)
		if err := db.Delete(&last).Error; err != nil {
			t.Fatal(err)
		}
		assertReminder(t, card, 0)
	})
	t.Run("new resolution round and merge do not backfill", func(t *testing.T) {
		card := newCard(t, "resolved", "problem")
		comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
		call(t, "PATCH", fmt.Sprintf("/problems/%d", card.ID), `{"title":"物流问题","status":"in_progress","priority":"medium","note":"再次核查"}`)
		call(t, "PATCH", fmt.Sprintf("/problems/%d", card.ID), fmt.Sprintf(`{"title":"物流问题","status":"resolved","priority":"medium","note":"再次修复","effectiveAt":%q}`, effective.Format(time.RFC3339)))
		assertReminder(t, card, 0)
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
		assertReminder(t, card, 0)
		source := newCard(t, "resolved", "problem")
		fresh := newComment(t, effective, time.Now().UTC().Add(time.Minute), "neg")
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", source.ID), fmt.Sprintf(`{"commentId":"%d"}`, fresh.ID))
		call(t, "POST", "/problems/merge", fmt.Sprintf(`{"sourceId":"%d","targetId":"%d"}`, source.ID, card.ID))
		assertReminder(t, card, 0)
		report := requestJSON(s, "POST", base+"/problem-reports", "{}")
		if report.Code != 201 || strings.Contains(report.Body.String(), "解决前后") || strings.Contains(report.Body.String(), "解决后趋势") || !strings.Contains(report.Body.String(), "待核查提醒") {
			t.Fatalf("report retained historical trend: %s", report.Body.String())
		}
	})
	t.Run("concurrent duplicate assignments produce one reminder", func(t *testing.T) {
		card := newCard(t, "resolved", "problem")
		comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
		var group sync.WaitGroup
		failures := make(chan string, 6)
		for range 6 {
			group.Go(func() {
				w := requestJSON(s, "POST", fmt.Sprintf("%s/problems/%d/comments", base, card.ID), fmt.Sprintf(`{"commentId":"%d"}`, comment.ID))
				if w.Code != 200 {
					failures <- w.Body.String()
				}
			})
		}
		group.Wait()
		close(failures)
		for failure := range failures {
			t.Error(failure)
		}
		assertReminder(t, card, comment.ID)
		var count int64
		if err := db.Model(&data.ProblemEvent{}).Where("problemId = ? AND kind = ?", card.ID, "recurrence").Count(&count).Error; err != nil || count != 1 {
			t.Fatalf("duplicate reminders: %d %v", count, err)
		}
	})
	t.Run("rollback and evidence fallback", func(t *testing.T) {
		card := newCard(t, "resolved", "problem")
		comment := newComment(t, effective, resolved.Add(time.Minute), "neg")
		rollback := errors.New("rollback after classification")
		err := db.Transaction(func(tx *gorm.DB) error {
			var committed uint64
			if err := linkSuggestion(tx, datasetID, comment.ID, card.ID, "", suggestionConfirmation{ProblemID: fmt.Sprint(card.ID)}, map[string]uint64{}, nil, "automation", &committed); err != nil {
				return err
			}
			return rollback
		})
		if !errors.Is(err, rollback) {
			t.Fatal(err)
		}
		assertReminder(t, card, 0)
		var count int64
		if err := db.Model(&data.ProblemEvent{}).Where("problemId = ?", card.ID).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("event survived rollback: %d %v", count, err)
		}
		call(t, "POST", fmt.Sprintf("/problems/%d/comments/batch", card.ID), fmt.Sprintf(`{"action":"assign","commentIds":["%d"]}`, comment.ID))
		latest := newComment(t, effective, resolved.Add(2*time.Minute), "neg")
		call(t, "POST", fmt.Sprintf("/problems/%d/comments", card.ID), fmt.Sprintf(`{"commentId":"%d"}`, latest.ID))
		assertReminder(t, card, latest.ID)
		staleDismiss := requestJSON(s, "POST", fmt.Sprintf("%s/problems/%d/recurrence/dismiss", base, card.ID), fmt.Sprintf(`{"reason":"核查旧证据","commentId":"%d"}`, comment.ID))
		if staleDismiss.Code != 409 {
			t.Fatalf("stale dismissal: %d %s", staleDismiss.Code, staleDismiss.Body.String())
		}
		assertReminder(t, card, latest.ID)
		call(t, "POST", fmt.Sprintf("/problems/%d/comments/batch", card.ID), fmt.Sprintf(`{"action":"unassign","commentIds":["%d"]}`, latest.ID))
		assertReminder(t, card, comment.ID)
		call(t, "DELETE", fmt.Sprintf("/problems/%d/comments/%d", card.ID, comment.ID), "")
		assertReminder(t, card, 0)
	})
}
