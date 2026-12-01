package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
)

func TestConfirmSuggestionsMySQL(t *testing.T) {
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
	if err := migrations.Apply(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	dataset := data.Dataset{Name: "AI regression", Platform: "test", Type: "test"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	datasetID := fmt.Sprint(dataset.ID)
	defer func() {
		ids := db.Model(&data.ProblemCard{}).Select("id").Where("datasetId = ?", datasetID)
		db.Where("problemId IN (?)", ids).Delete(&data.ProblemEvent{})
		db.Where("problemId IN (?)", ids).Delete(&data.ProblemCommentLink{})
		db.Where("datasetId = ?", datasetID).Delete(&data.ProblemCard{})
		db.Where("datasetId = ?", datasetID).Delete(&data.Comment{})
		db.Delete(&dataset)
	}()
	comments := []data.Comment{{DatasetID: datasetID, Content: "物流太慢", Timestamp: time.Now()}, {DatasetID: datasetID, Content: "发货太慢", Timestamp: time.Now()}, {DatasetID: datasetID, Content: "快递迟到了", Timestamp: time.Now()}}
	if err := db.Create(&comments).Error; err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"items": []map[string]string{{"commentId": fmt.Sprint(comments[0].ID), "newTitle": "物流", "reason": "发货慢"}, {"commentId": fmt.Sprint(comments[1].ID), "newTitle": "物流", "reason": "发货慢"}, {"commentId": "invalid", "newTitle": "物流"}}})
	w := requestJSON(Server{DB: db}, http.MethodPost, "/api/datasets/"+datasetID+"/problems/suggestions/confirm", string(body))
	if w.Code != 200 || strings.Count(w.Body.String(), `"ok":true`) != 2 || strings.Count(w.Body.String(), `"ok":false`) != 1 {
		t.Fatalf("confirm: %d %s", w.Code, w.Body.String())
	}
	retry, _ := json.Marshal(map[string]any{"items": []map[string]string{{"commentId": fmt.Sprint(comments[2].ID), "newTitle": "物流", "reason": "发货慢"}}})
	w = requestJSON(Server{DB: db}, http.MethodPost, "/api/datasets/"+datasetID+"/problems/suggestions/confirm", string(retry))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
	var count int64
	if err := db.Model(&data.ProblemCard{}).Where("datasetId = ?", datasetID).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("cards=%d err=%v", count, err)
	}
}
