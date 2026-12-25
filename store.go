package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gofrs/flock"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Database struct {
	Rev  int
	Data json.RawMessage
}

var folder string
var cleanupFailed atomic.Bool

func file(name string) string { return filepath.Join(folder, name) }
func replace(path string, b []byte) error {
	f, e := os.CreateTemp(filepath.Dir(path), ".pending-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), path)
}
func backup(name string, b []byte) error {
	p := file("Backups/" + name + ".json")
	if _, e := os.Stat(p); errors.Is(e, os.ErrNotExist) {
		if err := replace(p, b); err != nil {
			return err
		}
		if len(name) == 10 {
			cleanupFailed.Store(pruneDaily(time.Now()) != nil)
		}
		return nil
	} else {
		return e
	}
}

// One SMB byte-range lock covers the revision check and publication.
func transact(rev int, change string) (Database, error) {
	var d Database
	lock := flock.New(file("journal.lock"))
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	ok, e := lock.TryLockContext(ctx, 50*time.Millisecond)
	if !ok || e != nil {
		return d, fmt.Errorf("База занята или недоступна (%v)", e)
	}
	defer lock.Unlock()
	p := file("journal.json")
	// For idle clients read just the revision prefix after the daily backup.
	if rev > 0 && change == "" {
		if _, err := os.Stat(file("Backups/" + time.Now().Format("2006-01-02") + ".json")); err == nil {
			if f, err := os.Open(p); err == nil {
				var header [64]byte
				n, _ := f.Read(header[:])
				f.Close()
				if bytes.HasPrefix(header[:n], []byte(`{"Rev":`+strconv.Itoa(rev)+`,"Data":`)) {
					return Database{Rev: rev}, nil
				}
			}
		}
	}
	b, e := os.ReadFile(p)
	if errors.Is(e, os.ErrNotExist) {
		if _, err := os.Stat(file("created")); !errors.Is(err, os.ErrNotExist) {
			return d, errors.New("База отсутствует. Проверьте резервные копии")
		}
		d.Data = json.RawMessage(`{"users":[],"rows":[],"hidden":[],"aliases":{},"epoch":0}`)
	} else if e != nil {
		return d, e
	} else {
		if json.Unmarshal(b, &d) != nil || d.Rev < 1 || len(d.Data) == 0 {
			return d, errors.New("Повреждена база")
		}
		if change == "backup" {
			return d, backup(time.Now().Format("2006-01-02_150405.000"), b)
		}
		if e = backup(time.Now().Format("2006-01-02"), b); e != nil {
			return d, e
		}
	}
	if change == "" {
		if rev == d.Rev {
			d.Data = nil
		}
		return d, nil
	}
	if rev != d.Rev {
		return d, errors.New("База изменилась. Повторите после обновления")
	}
	merge := strings.HasPrefix(change, "merge:")
	if merge {
		change = strings.TrimPrefix(change, "merge:")
	} else {
		change = strings.TrimPrefix(change, "users:")
	}
	purge := strings.HasPrefix(change, "purge:")
	withCopy := strings.HasPrefix(change, "purge:backup:")
	if purge {
		if withCopy {
			change = strings.TrimPrefix(change, "purge:backup:")
		} else {
			change = strings.TrimPrefix(change, "purge:skip:")
		}
	}
	if !json.Valid([]byte(change)) {
		return d, errors.New("Ошибка данных")
	}
	if purge || bytes.Contains(d.Data, []byte(`"purged":`)) || strings.Contains(change, `"purged":`) {
		if err := validatePurge(d.Data, []byte(change), purge); err != nil {
			return d, err
		}
	}
	if merge {
		if err := backup(fmt.Sprintf("before-merge-%d-%d", rev, time.Now().UnixNano()), b); err != nil {
			return d, fmt.Errorf("Объединение отменено. Ошибка резервного копирования: %w", err)
		}
	}
	if withCopy {
		if err := beforePurge(rev, b); err != nil {
			return d, err
		}
	}
	d.Data = []byte(change)
	d.Rev++
	b, e = json.Marshal(d)
	if e != nil {
		return d, e
	}
	if e = replace(p, b); e != nil {
		return d, e
	}
	if d.Rev == 1 {
		e = replace(file("created"), []byte("1"))
	}
	d.Data = nil
	return d, e
}
