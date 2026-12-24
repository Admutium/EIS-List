package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestDocuments(t *testing.T) {
	s := DocSettings{Root: t.TempDir(), Year: true, IncludeLPU: true, Types: []bool{true, true, true}}
	r := DocRow{Firm: "СМК", Num: "1332", Day: "2026-03-24", Lpu: "ГКБ № 7"}
	b, err := planDocuments(s, r)
	if err != nil {
		t.Fatal(err)
	}
	if b.Path != filepath.Join(s.Root, "2026", "СМК 1332") || b.Files[1] != "УПД 1332 - ГКБ № 7.xlsx" {
		t.Fatal(b)
	}
	if n, e := createDocuments(b); n != 3 || e != nil {
		t.Fatal(n, e)
	}
	for _, name := range b.Files {
		z, e := zip.OpenReader(filepath.Join(b.Path, name))
		if e != nil {
			t.Fatal(e)
		}
		z.Close()
	}
	path := filepath.Join(b.Path, b.Files[1])
	export := []byte("1C export")
	if err = os.WriteFile(path, export, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(filepath.Join(b.Path, b.Files[2])); err != nil {
		t.Fatal(err)
	}
	if m, e := missingDocuments(b); e != nil || len(m) != 1 || m[0] != b.Files[2] {
		t.Fatal(m, e)
	}
	if n, e := createDocuments(b); e != nil || n != 1 {
		t.Fatal(n, e)
	}
	if n, e := createDocuments(b); e != nil || n != 0 {
		t.Fatal(n, e)
	}
	if data, e := os.ReadFile(path); e != nil || !bytes.Equal(data, export) {
		t.Fatal("1C file modified", e)
	}
	r.Lpu = ""
	r.Num = "1332/1"
	b, err = planDocuments(s, r)
	if err != nil || b.Files[0] != "Акт приема-передачи 1332-1.xlsx" {
		t.Fatal(err, b)
	}
	b.Files[0] = "../test.xlsx"
	if _, e := createDocuments(b); e == nil {
		t.Fatal("invalid filename allowed")
	}
}
