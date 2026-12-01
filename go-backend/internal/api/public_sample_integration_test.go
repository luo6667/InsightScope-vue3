package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestPublicSingleProductSampleImport(t *testing.T) {
	dsn := os.Getenv("GO_INTEGRATION_DSN")
	if dsn == "" {
		t.Skip("requires isolated MySQL")
	}
	if !strings.Contains(dsn, "127.0.0.1:33307)/plfx_go_it?") {
		t.Fatal("requires isolated MySQL 33307/plfx_go_it")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	server := Server{DB: db}
	readBatch := func(name string) []map[string]string {
		f, err := os.Open("../../.local/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		records, err := csv.NewReader(f).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		if len(records) != 14 {
			t.Fatalf("unexpected rows: %d", len(records))
		}
		rows := make([]map[string]string, 0, 13)
		for _, r := range records[1:] {
			ts, err := time.ParseInLocation("2006-01-02 15:04:05", r[6], time.UTC)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, map[string]string{"content": r[0], "author": r[1], "sourceId": r[4], "sourceUrl": r[5], "timestamp": ts.Format(time.RFC3339)})
		}
		return rows
	}
	first, second := readBatch("public-case-single-sample-1.csv"), readBatch("public-case-single-sample-2.csv")
	encode := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	w := requestJSON(server, http.MethodPost, "/api/datasets/import-batches", encode(map[string]any{"name": fmt.Sprintf("public-case-test-%d", time.Now().UnixNano()), "platform": "公开样本", "comments": first}))
	if w.Code != 201 {
		t.Fatalf("first import: %d %s", w.Code, w.Body.String())
	}
	var created struct {
		DatasetID string `json:"datasetId"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.DatasetID == "" {
		t.Fatalf("invalid response: %s", w.Body.String())
	}
	base := "/api/datasets/" + created.DatasetID
	defer func() {
		r := requestJSON(server, http.MethodDelete, base, "")
		if r.Code != 200 {
			t.Errorf("cleanup %d %s", r.Code, r.Body.String())
		}
	}()
	w = requestJSON(server, http.MethodPost, base+"/import-batches", encode(map[string]any{"comments": second}))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"addedCount":13`) {
		t.Fatalf("second import: %d %s", w.Code, w.Body.String())
	}
	w = requestJSON(server, http.MethodPost, base+"/import-batches", encode(map[string]any{"comments": second}))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"skippedCount":13`) {
		t.Fatalf("repeat import: %d %s", w.Code, w.Body.String())
	}
	var count int64
	if err := db.Table("comment_origins").Where("datasetId = ? AND sourceUrl <> ''", created.DatasetID).Count(&count).Error; err != nil || count != 26 {
		t.Fatalf("source links %d: %v", count, err)
	}
}
