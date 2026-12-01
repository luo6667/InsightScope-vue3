package api

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func TestProblemListQueryComparisonMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" || os.Getenv("GO_PERF_TEST") != "1" {
		t.Skip("requires isolated MySQL and GO_PERF_TEST=1")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("requires isolated plfx_go_it")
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
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	dataset := data.Dataset{Name: "performance fixture", Type: "test"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	defer func() {
		db.Where("datasetId = ?", id).Delete(&data.ClassificationLabel{})
		db.Where("problemId IN (?)", db.Model(&data.ProblemCard{}).Select("id").Where("datasetId = ?", id)).Delete(&data.ProblemCommentLink{})
		db.Where("datasetId = ?", id).Delete(&data.Comment{})
		db.Where("datasetId = ?", id).Delete(&data.ProblemCard{})
		db.Delete(&dataset)
	}()
	cards := make([]data.ProblemCard, 10)
	for i := range cards {
		cards[i] = data.ProblemCard{DatasetID: id, Title: fmt.Sprintf("problem %d", i), Status: "pending", Priority: "medium"}
	}
	if err := db.Create(&cards).Error; err != nil {
		t.Fatal(err)
	}
	comments := make([]data.Comment, 1000)
	for i := range comments {
		comments[i] = data.Comment{DatasetID: id, Content: "feedback", Timestamp: time.Now().UTC()}
	}
	if err := db.Create(&comments).Error; err != nil {
		t.Fatal(err)
	}
	links := make([]data.ProblemCommentLink, len(comments))
	for i, row := range comments {
		links[i] = data.ProblemCommentLink{CommentID: row.ID, ProblemID: cards[i%len(cards)].ID, AssignedAt: time.Now().UTC()}
	}
	if err := db.Create(&links).Error; err != nil {
		t.Fatal(err)
	}
	const rounds = 20
	start := time.Now()
	for i := 0; i < rounds; i++ {
		for _, card := range cards {
			var total, recent int64
			if err := db.Model(&data.ProblemCommentLink{}).Where("problemId = ?", card.ID).Count(&total).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Model(&data.Comment{}).Joins("JOIN problem_comment_links pcl ON pcl.commentId = comments.id").Where("pcl.problemId = ? AND comments.timestamp >= ?", card.ID, time.Now().UTC().Add(-7*24*time.Hour)).Count(&recent).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	old := time.Since(start)
	start = time.Now()
	for i := 0; i < rounds; i++ {
		w := requestJSON(Server{DB: db}, "GET", "/api/datasets/"+id+"/problems", "")
		if w.Code != 200 {
			t.Fatalf("status=%d", w.Code)
		}
	}
	t.Logf("10 cards, 1000 comments, %d rounds: previous count queries avg=%s (20 queries per round, excluding card list); current complete endpoint avg=%s (2 queries per round)", rounds, old/rounds, time.Since(start)/rounds)
	labels := make([]data.ClassificationLabel, 20)
	for i := range labels {
		labels[i] = data.ClassificationLabel{DatasetID: id, CommentID: comments[i].ID}
	}
	if err := db.Create(&labels).Error; err != nil {
		t.Fatal(err)
	}
	start = time.Now()
	for i := 0; i < rounds; i++ {
		for _, row := range labels {
			var comment data.Comment
			if err := db.Select("id", "content").First(&comment, row.CommentID).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	old = time.Since(start)
	start = time.Now()
	for i := 0; i < rounds; i++ {
		w := requestJSON(Server{DB: db}, "GET", "/api/datasets/"+id+"/classification-labels", "")
		if w.Code != 200 {
			t.Fatalf("label status=%d", w.Code)
		}
	}
	t.Logf("20 labels, %d rounds: previous comment lookups avg=%s (20 queries, excluding labels and count); current complete endpoint avg=%s (3 queries)", rounds, old/rounds, time.Since(start)/rounds)
}
