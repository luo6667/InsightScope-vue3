package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"testing"
)

func TestDemoHasCompleteBeforeAndAfterWindows(t *testing.T) {
	rows, effective := examples()
	if len(rows) != 1500 {
		t.Fatalf("generated %d rows", len(rows))
	}
	dir := t.TempDir()
	if err := writeFiles(dir, rows, effective); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"before.csv": 960, "after.csv": 540} {
		file, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(file).ReadAll()
		file.Close()
		if err != nil {
			t.Fatal(err)
		}
		if len(records)-1 != want {
			t.Fatalf("%s has %d rows, want %d", name, len(records)-1, want)
		}
	}
}
