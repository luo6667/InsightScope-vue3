package api

import (
	"context"
	"fmt"
	"net/http"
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

func TestConcurrentClassificationSampleMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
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
	dataset := data.Dataset{Name: "concurrency test", Type: "test"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	defer func() {
		db.Where("datasetId = ?", id).Delete(&data.ClassificationLabel{})
		db.Where("datasetId = ?", id).Delete(&data.Comment{})
		db.Delete(&dataset)
	}()
	comments := make([]data.Comment, 200)
	for i := range comments {
		comments[i] = data.Comment{DatasetID: id, Content: fmt.Sprintf("feedback %d", i), Timestamp: time.Now()}
	}
	if err := db.Create(&comments).Error; err != nil {
		t.Fatal(err)
	}
	problemID := uint64(42)
	labels := make([]data.ClassificationLabel, 100)
	for i := range labels {
		labels[i] = data.ClassificationLabel{DatasetID: id, CommentID: comments[i].ID, PredictedProblemID: &problemID}
	}
	if err := db.Create(&labels).Error; err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	codes := make(chan int, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- requestJSON(Server{DB: db}, http.MethodPost, "/api/datasets/"+id+"/classification-labels/sample", `{}`).Code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != 200 {
			t.Fatalf("sample status %d", code)
		}
	}
	var count int64
	if err := db.Model(&data.ClassificationLabel{}).Where("datasetId = ?", id).Count(&count).Error; err != nil || count != 150 {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

func TestConcurrentProblemAndPraiseCreationMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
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
	dataset := data.Dataset{Name: "creation concurrency", Type: "test"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	defer func() {
		ids := db.Model(&data.ProblemCard{}).Select("id").Where("datasetId = ?", id)
		db.Where("problemId IN (?)", ids).Delete(&data.ProblemEvent{})
		db.Where("datasetId = ?", id).Delete(&data.ProblemCard{})
		db.Delete(&dataset)
	}()
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			response := requestJSON(Server{DB: db}, http.MethodPost, "/api/datasets/"+id+"/problems", fmt.Sprintf(`{"title":"problem-%d"}`, n))
			if response.Code != 201 && response.Code != 409 {
				t.Errorf("create %d: %d %s", n, response.Code, response.Body.String())
			}
		}(i)
	}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			response := requestJSON(Server{DB: db}, http.MethodPost, "/api/datasets/"+id+"/problems/praise", `{}`)
			if response.Code != 200 {
				t.Errorf("praise: %d %s", response.Code, response.Body.String())
			}
		}()
	}
	wg.Wait()
	var problemCount, praiseCount int64
	if err := db.Model(&data.ProblemCard{}).Where("datasetId = ? AND kind = ?", id, "problem").Count(&problemCount).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&data.ProblemCard{}).Where("datasetId = ? AND kind = ?", id, "praise").Count(&praiseCount).Error; err != nil {
		t.Fatal(err)
	}
	if problemCount != 10 || praiseCount != 1 {
		t.Fatalf("problem=%d praise=%d", problemCount, praiseCount)
	}
}
