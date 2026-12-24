package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestConcurrentWrites(t *testing.T) {
	folder = t.TempDir()
	if err := os.Mkdir(file("Backups"), 0755); err != nil {
		t.Fatal(err)
	}
	d, err := transact(-1, "")
	if err != nil {
		t.Fatal(err)
	}
	c := make(chan error, 5)
	for range 5 {
		go func() { _, e := transact(0, string(d.Data)); c <- e }()
	}
	successes := 0
	for range 5 {
		if <-c == nil {
			successes++
		}
	}
	if successes != 1 {
		t.Fatal(successes)
	}
	next, err := transact(-1, "")
	if err != nil || next.Rev != 1 {
		t.Fatal(next, err)
	}
	if _, err = transact(1, "backup"); err != nil {
		t.Fatal(err)
	}
	if _, err = transact(1, string(next.Data)); err != nil {
		t.Fatal(err)
	}
	if _, err = transact(1, string(next.Data)); err == nil {
		t.Fatal("stale revision accepted")
	}
	if err = os.Remove(file("journal.json")); err != nil {
		t.Fatal(err)
	}
	if _, err = transact(-1, ""); err == nil {
		t.Fatal("missing database silently reset")
	}
}
func TestUpdate(t *testing.T) {
	if rank("v1.10.0") <= rank("v1.9.9") || rank("../test") >= 0 {
		t.Fatal("invalid rank")
	}
	cache = t.TempDir()
	b := []byte("MZexample")
	tag := "v999999.0.0"
	p := cache + "/" + tag + ".exe"
	os.WriteFile(p, b, 0600)
	os.WriteFile(cache+"/latest", fmt.Appendf(nil, "%s sha256:%x", tag, sha256.Sum256(b)), 0600)
	if cached() == "" {
		t.Fatal("missing update")
	}
	os.WriteFile(p, []byte("MZmodified"), 0600)
	if cached() != "" {
		t.Fatal("accepted modified binary")
	}
}

func TestRetention(t *testing.T) {
	folder = t.TempDir()
	if err := os.Mkdir(file("Backups"), 0755); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	create := func(name string) {
		t.Helper()
		if err := os.WriteFile(file("Backups/"+name+".json"), []byte(`{"Rev":1,"Data":{"users":[],"rows":[]}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	create("2020-01-01_120000.000")
	for i := 0; i < 10; i++ {
		create(now.AddDate(-2, 0, i).Format("2006-01-02"))
	}
	if err := pruneDaily(now); err != nil {
		t.Fatal(err)
	}
	if a, _ := os.ReadDir(file("Backups")); len(a) != 11 {
		t.Fatal(len(a))
	}
	for i := 0; i < 420; i++ {
		create(now.AddDate(0, 0, -i).Format("2006-01-02"))
	}
	if err := pruneDaily(now); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"2020-01-01_120000.000", "2025-04-30", "2026-02-14", "2026-03-15"} {
		if _, err := os.Stat(file("Backups/" + name + ".json")); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"2025-03-31", "2025-04-29", "2026-02-13"} {
		if _, err := os.Stat(file("Backups/" + name + ".json")); !os.IsNotExist(err) {
			t.Fatal(name)
		}
	}
}
