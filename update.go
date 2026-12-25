package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var version = "v0.1.10"
var cache string

const repo = "Admutium/EIS-List"

var sem = regexp.MustCompile(`^v[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

func rank(v string) int64 {
	if !sem.MatchString(v) {
		return -1
	}
	var n int64
	for _, s := range strings.Split(v[1:], ".") {
		i, _ := strconv.Atoi(s)
		n = n*1000000 + int64(i)
	}
	return n
}
func fetch(url string, limit int64) ([]byte, error) {
	c := http.Client{Timeout: 60 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || !strings.HasSuffix(r.URL.Hostname(), ".githubusercontent.com") {
			return fmt.Errorf("Недопустимый адрес")
		}
		return nil
	}}
	r, e := c.Get(url)
	if e != nil {
		return nil, e
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub %s", r.Status)
	}
	return io.ReadAll(io.LimitReader(r.Body, limit))
}

type Release struct {
	Body   string
	Tag    string `json:"tag_name"`
	Assets []struct{ Name, Digest string }
}

func valid(b []byte, digest string) bool {
	return len(b) > 2 && string(b[:2]) == "MZ" && fmt.Sprintf("sha256:%x", sha256.Sum256(b)) == digest
}
func cached() string {
	data, _ := os.ReadFile(filepath.Join(cache, "latest"))
	tag, digest, _ := strings.Cut(string(data), " ")
	if rank(tag) > rank(version) {
		p := filepath.Join(cache, tag+".exe")
		if b, e := os.ReadFile(p); e == nil && valid(b, digest) {
			return p
		}
	}
	return ""
}

type UpdateInfo struct{ Status, Tag, Notes string }

func update(info *UpdateInfo) string {
	b, e := fetch("https://api.github.com/repos/"+repo+"/releases/latest", 2<<20)
	if e != nil {
		return e.Error()
	}
	var r Release
	if json.Unmarshal(b, &r) != nil || rank(r.Tag) < 0 {
		return "Неизвестный формат релиза"
	}
	if rank(r.Tag) <= rank(version) {
		return "Установлена актуальная версия"
	}
	info.Notes = r.Body
	if len(info.Notes) > 4000 {
		info.Notes = info.Notes[:4000] + "…"
	}
	for _, a := range r.Assets {
		if a.Name != "EIS-List.exe" {
			continue
		}
		b, e = fetch("https://github.com/"+repo+"/releases/download/"+r.Tag+"/"+a.Name, 64<<20)
		if e != nil {
			return e.Error()
		}
		if !valid(b, a.Digest) {
			return "Ошибка проверки SHA-256"
		}
		if e = replace(filepath.Join(cache, r.Tag+".exe"), b); e == nil {
			e = replace(filepath.Join(cache, "latest"), []byte(r.Tag+" "+a.Digest))
		}
		if e != nil {
			return e.Error()
		}
		info.Tag = r.Tag
		return r.Tag + " готова. Перезапустите программу"
	}
	return "В релизе отсутствует EIS-List.exe"
}
