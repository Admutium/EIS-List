package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestMergeSnapshot(t *testing.T) {
	folder = t.TempDir()
	if err := os.Mkdir(file("Backups"), 0755); err != nil {
		t.Fatal(err)
	}
	old := `{"users":[{"id":1},{"id":2}],"rows":[]}`
	merge := `merge:{"users":[{"id":1},{"id":2,"archived":true,"mergedInto":1}],"rows":[]}`
	if _, err := transact(0, old); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(file("journal.json"))
	if _, err := transact(0, merge); err == nil {
		t.Fatal("stale revision accepted")
	}
	if _, err := transact(1, merge); err != nil {
		t.Fatal(err)
	}
	copies, _ := filepath.Glob(file("Backups/before-merge-*.json"))
	if len(copies) != 1 {
		t.Fatal(copies)
	}
	b, err := os.ReadFile(copies[0])
	if err != nil || !bytes.Equal(before, b) {
		t.Fatal("snapshot must match previous database")
	}
	if err := pruneDaily(time.Now().AddDate(2, 0, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copies[0]); err != nil {
		t.Fatal(err)
	}
}
