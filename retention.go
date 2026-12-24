package main

import (
	"bytes"
	"encoding/json"
	"os"
	"time"
)

// Only exact daily snapshot names are eligible. Manual names include a timestamp.
func pruneDaily(now time.Time) error {
	entries, err := os.ReadDir(file("Backups"))
	if err != nil {
		return err
	}
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	oldest := first.AddDate(0, -11, 0)
	recent := first.AddDate(0, 0, now.Day()-30)
	var month string
	count := 0
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		d, e := time.ParseInLocation("2006-01-02.json", entry.Name(), now.Location())
		if e != nil || d.After(now) || !entry.Type().IsRegular() {
			continue
		}
		count++
		newest := month != d.Format("2006-01")
		month = d.Format("2006-01")
		if count <= 10 || !d.Before(recent) || (newest && !d.Before(oldest)) {
			continue
		}
		// Do not remove unrelated date-named files or malformed snapshots.
		path := file("Backups/" + entry.Name())
		data, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		if !bytes.HasPrefix(data, []byte(`{"Rev":`)) || !bytes.Contains(data, []byte(`"Data":{`)) || !json.Valid(data) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return err
		}
	}
	return nil
}
