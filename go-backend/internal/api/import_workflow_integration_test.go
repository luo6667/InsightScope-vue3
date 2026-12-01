package api

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/migrations"
	"insightscope/go-backend/internal/tasks"
)

func TestAsyncImportWorkflowMySQL(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("set GO_INTEGRATION_DSN for isolated MySQL workflow test")
	}
	if !strings.Contains(dsn, "/plfx_go_it?") {
		t.Fatal("integration DSN must target plfx_go_it")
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
	dataset := data.Dataset{Name: fmt.Sprintf("async-import-it-%d", time.Now().UnixNano()), Platform: "测试来源", Type: "imported"}
	if err := db.Create(&dataset).Error; err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(dataset.ID)
	defer func() {
		response := requestJSON(Server{DB: db}, "DELETE", "/api/datasets/"+id, "")
		if response.Code != 200 {
			t.Errorf("cleanup: %d %s", response.Code, response.Body.String())
		}
	}()
	path := filepath.Join(t.TempDir(), "feedback.csv")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"content", "sourceId"}); err != nil {
		t.Fatal(err)
	}
	uniqueRows := 500
	if os.Getenv("GO_LOAD_TEST") == "1" {
		uniqueRows = importMaxRows - 2
	}
	for i := 0; i < uniqueRows; i++ {
		if err := writer.Write([]string{fmt.Sprintf("物流太慢，第 %d 次反馈", i), fmt.Sprintf("source-%d", i)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Write([]string{"重复来源", "source-0"}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Write([]string{"", "empty"}); err != nil {
		t.Fatal(err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	preview := data.ImportPreview{ID: fmt.Sprintf("integration-%d", time.Now().UnixNano()), FileName: "feedback.csv", FilePath: path,
		MappingJSON: `{"content":"content","sourceId":"sourceId"}`, TotalCount: uniqueRows + 2, ValidCount: uniqueRows + 1, InvalidCount: 1,
		ErrorsJSON: `[]`, ExpiresAt: time.Now().UTC().Add(time.Hour)}
	if err := db.Create(&preview).Error; err != nil {
		t.Fatal(err)
	}
	batch := data.ImportBatch{DatasetID: id, FileName: preview.FileName, TotalCount: preview.TotalCount, ErrorsJSON: `[]`}
	if err := db.Create(&batch).Error; err != nil {
		t.Fatal(err)
	}
	job := data.ImportJob{PreviewID: preview.ID, DatasetID: id, BatchID: batch.ID, Status: "pending", TotalCount: preview.TotalCount}
	if err := db.Create(&job).Error; err != nil {
		t.Fatal(err)
	}
	task, err := tasks.Import(job.ID)
	if err != nil {
		t.Fatal(err)
	}
	server := Server{DB: db}
	if err := server.HandleImport(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&job, job.ID).Error; err != nil {
		t.Fatal(err)
	}
	if job.Status != "succeeded" || job.ProcessedCount != uniqueRows+2 || job.AddedCount != uniqueRows || job.SkippedCount != 1 || job.FailedCount != 1 {
		t.Fatalf("job state = %+v", job)
	}
	var comments, cards int64
	if err := db.Model(&data.Comment{}).Where("datasetId = ?", id).Count(&comments).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&data.ProblemCard{}).Where("datasetId = ?", id).Count(&cards).Error; err != nil {
		t.Fatal(err)
	}
	if comments != int64(uniqueRows) || cards != 0 {
		t.Fatalf("comments=%d cards=%d", comments, cards)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("completed import should remove staged file, stat err=%v", err)
	}
	if err := server.HandleImport(context.Background(), task); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&data.Comment{}).Where("datasetId = ?", id).Count(&comments).Error; err != nil || comments != int64(uniqueRows) {
		t.Fatalf("retry added duplicates: comments=%d err=%v", comments, err)
	}
}
