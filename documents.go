package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf16"
)

//go:embed blank.xlsx
var blankWorkbook []byte

type DocSettings struct {
	Root                                                     string
	Year, Month, ByFirm, IncludeLPU, Contract, Open, Confirm bool
	Types                                                    []bool
}
type DocRow struct{ Firm, Num, Day, Lpu, Contract string }
type Bundle struct {
	Path  string
	Files []string
}

var docTypes = []string{"Акт приема-передачи", "УПД", "Счёт на оплату"}
var invalidName = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9¹²³]|lpt[1-9¹²³])(\.|$)`)

func cleanName(s string) string {
	s = strings.Trim(invalidName.ReplaceAllString(s, "-"), " .")
	if s == "" || reserved.MatchString(s) {
		s = "_" + s
	}
	return s
}
func absolute(path string) error {
	if !filepath.IsAbs(path) || strings.HasPrefix(path, `\\?\`) || strings.HasPrefix(path, `\\.\`) || strings.ContainsAny(path, "\x00\"") {
		return errors.New("Укажите полный путь к папке")
	}
	return nil
}
func planDocuments(s DocSettings, r DocRow) (Bundle, error) {
	var b Bundle
	if err := absolute(s.Root); err != nil {
		return b, err
	}
	date, err := time.Parse("2006-01-02", r.Day)
	if err != nil {
		return b, err
	}
	firm, num := cleanName(r.Firm), cleanName(r.Num)
	parts := []string{s.Root}
	if s.Year {
		parts = append(parts, date.Format("2006"))
	}
	if s.Month {
		parts = append(parts, date.Format("01"))
	}
	if s.ByFirm {
		parts = append(parts, firm)
	}
	b.Path = filepath.Join(append(parts, firm+" "+num)...)
	suffix := num
	if s.IncludeLPU && r.Lpu != "" {
		suffix += " - " + cleanName(r.Lpu)
	}
	if s.Contract && r.Contract != "" {
		suffix += " - " + cleanName(r.Contract)
	}
	for i, label := range docTypes {
		if i < len(s.Types) && s.Types[i] {
			b.Files = append(b.Files, label+" "+suffix+".xlsx")
		}
	}
	return b, b.validate()
}
func (b Bundle) validate() error {
	if err := absolute(b.Path); err != nil {
		return err
	}
	if len(b.Files) < 1 || len(b.Files) > 3 {
		return errors.New("Выберите документы")
	}
	for _, name := range b.Files {
		if !filepath.IsLocal(name) || filepath.Base(name) != name || cleanName(name) != name || !strings.HasSuffix(name, ".xlsx") {
			return errors.New("Недопустимое имя файла")
		}
		if len(utf16.Encode([]rune(filepath.Join(b.Path, name)))) > 218 {
			return errors.New("Слишком длинный путь для Excel. Сократите путь или название ЛПУ")
		}
	}
	return nil
}
func checkRoot(path string) error {
	if e := absolute(path); e != nil {
		return e
	}
	f, e := os.CreateTemp(path, ".eis-write-test-*")
	if e != nil {
		return e
	}
	f.Close()
	return os.Remove(f.Name())
}
func missingDocuments(b Bundle) ([]string, error) {
	if e := b.validate(); e != nil {
		return nil, e
	}
	var missing []string
	for _, name := range b.Files {
		st, e := os.Lstat(filepath.Join(b.Path, name))
		if os.IsNotExist(e) {
			missing = append(missing, name)
		} else if e != nil {
			return nil, e
		} else if !st.Mode().IsRegular() {
			return nil, fmt.Errorf("%s не является обычным файлом", name)
		}
	}
	return missing, nil
}

// Exclusive creation is essential: 1C may have already replaced any workbook.
func createDocuments(b Bundle) (int, error) {
	if e := b.validate(); e != nil {
		return 0, e
	}
	if e := os.MkdirAll(b.Path, 0755); e != nil {
		return 0, e
	}
	count := 0
	for _, name := range b.Files {
		path := filepath.Join(b.Path, name)
		f, e := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
		if os.IsExist(e) {
			st, err := os.Lstat(path)
			if err != nil {
				return count, err
			}
			if !st.Mode().IsRegular() {
				return count, fmt.Errorf("Проверьте %s", path)
			}
			continue
		}
		if e != nil {
			return count, e
		}
		_, e = f.Write(blankWorkbook)
		if e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e != nil || ce != nil {
			return count, fmt.Errorf("Проверьте неполный файл %s: %w", path, errors.Join(e, ce))
		}
		count++
	}
	return count, nil
}
