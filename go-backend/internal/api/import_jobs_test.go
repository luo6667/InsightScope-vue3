package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMappedImportValidatesRowsAndQuotedNewlines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input.csv")
	content := "\ufeff正文,作者,日期,情感\n\"物流慢，\n等了三天\",小明,2026-11-20 12:00:00,negative\n,小红,2026-11-21,positive\n"
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	var valid, invalid int
	_, err := parseMappedImport(path, map[string]string{"content": "正文", "author": "作者", "timestamp": "日期", "sentiment": "情感"}, func(row mappedImportRow) error {
		if row.Err != nil {
			invalid++
			return nil
		}
		valid++
		if !strings.Contains(*row.Value.Content, "\n") || *row.Value.Sentiment != "neg" {
			t.Fatalf("mapped row = %+v", row.Value)
		}
		return nil
	})
	if err != nil || valid != 1 || invalid != 1 {
		t.Fatalf("valid=%d invalid=%d err=%v", valid, invalid, err)
	}
}

func TestParseMappedImportRejectsMoreThanFiftyThousandRows(t *testing.T) {
	path := filepath.Join(t.TempDir(), "too-many.csv")
	if err := os.WriteFile(path, []byte("content\n"+strings.Repeat("comment\n", importMaxRows+1)), 0600); err != nil {
		t.Fatal(err)
	}
	count := 0
	_, err := parseMappedImport(path, map[string]string{"content": "content"}, func(row mappedImportRow) error {
		count++
		return nil
	})
	if err == nil || !strings.Contains(err.Error(), "每批最多") || count != importMaxRows {
		t.Fatalf("count=%d err=%v", count, err)
	}
}

func TestParseMappedImportRejectsReusedColumn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "mapping.csv")
	if err := os.WriteFile(path, []byte("content\nhello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	_, err := parseMappedImport(path, map[string]string{"content": "content", "author": "content"}, func(mappedImportRow) error { return nil })
	if err == nil || !strings.Contains(err.Error(), "重复使用") {
		t.Fatalf("err=%v", err)
	}
}
