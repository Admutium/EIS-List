package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Stable row slots keep historical IDs and open cards on other PCs valid.
type rowState struct {
	ID      int
	Deleted bool
	Purged  json.RawMessage
}

func validatePurge(old, next []byte, purge bool) error {
	var a, b struct{ Rows []rowState }
	if json.Unmarshal(old, &a) != nil || json.Unmarshal(next, &b) != nil || len(b.Rows) < len(a.Rows) {
		return errors.New("Нарушена структура списка УПД")
	}
	changed := false
	for i, t := range b.Rows {
		var prev rowState
		if i < len(a.Rows) {
			prev = a.Rows[i]
		}
		if len(prev.Purged) > 0 {
			if !t.Deleted || len(t.Purged) == 0 || prev.ID != t.ID {
				return errors.New("Окончательно удалённую запись нельзя восстановить")
			}
		} else if len(t.Purged) > 0 {
			if !purge || !prev.Deleted || !t.Deleted || t.ID != prev.ID || t.ID != i+1 {
				return errors.New("Состав корзины изменился")
			}
			changed = true
		}
	}
	if purge && !changed {
		return errors.New("Нет выбранных записей в корзине")
	}
	return nil
}
func beforePurge(rev int, b []byte) error {
	path := file(fmt.Sprintf("Backups/before-purge-%d-%d.json", rev, time.Now().UnixNano()))
	if err := replace(path, b); err != nil {
		return fmt.Errorf("Очистка отменена. Не удалось сохранить копию: %w", err)
	}
	return nil
}
