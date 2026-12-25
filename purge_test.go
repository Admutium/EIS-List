package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPurge(t *testing.T) {
	folder = t.TempDir()
	if err := os.Mkdir(file("Backups"), 0755); err != nil {
		t.Fatal(err)
	}
	initial := `{"rows":[{"id":1,"deleted":true,"comment":"secret"},{"id":2}]}`
	removed := `{"rows":[{"id":1,"deleted":true,"purged":{"num":"01"}},{"id":2}]}`
	if _, err := transact(0, initial); err != nil {
		t.Fatal(err)
	}
	old, _ := os.ReadFile(file("journal.json"))
	if _, err := transact(1, removed); err == nil {
		t.Fatal("unmarked purge")
	}
	if _, err := transact(1, "purge:backup:"+removed); err != nil {
		t.Fatal(err)
	}
	paths, _ := filepath.Glob(file("Backups/before-purge-*.json"))
	if len(paths) != 1 {
		t.Fatal(paths)
	}
	b, e := os.ReadFile(paths[0])
	if e != nil || !bytes.Equal(b, old) {
		t.Fatal("incorrect snapshot")
	}
	if _, err := transact(2, initial); err == nil {
		t.Fatal("removed record was restored")
	}
	if _, err := transact(2, removed); err != nil {
		t.Fatal(err)
	}
	if validatePurge([]byte(`{"rows":[{"id":1},{"id":2}]}`), []byte(removed), true) == nil {
		t.Fatal("active record purged")
	}
}
