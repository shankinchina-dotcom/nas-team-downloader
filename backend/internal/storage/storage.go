package storage

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type Store struct {
	root string
}

func New(root string) *Store {
	return &Store{root: root}
}

func (s *Store) PathFor(ownerID int64, title, suffix string) string {
	if suffix == "" {
		suffix = ".bin"
	}
	name := safeName(title)
	if name == "" {
		name = "resource"
	}
	if !strings.HasSuffix(strings.ToLower(name), strings.ToLower(suffix)) {
		name += suffix
	}
	day := time.Now().Format("2006-01-02")
	return filepath.Join(s.root, fmt.Sprintf("user-%d", ownerID), day, uniqueName(name))
}

func (s *Store) RemoveExpired(now time.Time) error {
	return filepath.WalkDir(s.root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.ModTime().Before(now) {
			return os.Remove(path)
		}
		return nil
	})
}

func safeName(value string) string {
	if parsed, err := url.Parse(value); err == nil && parsed.Path != "" {
		value = filepath.Base(parsed.Path)
	}
	value = strings.TrimSpace(value)
	value = regexp.MustCompile(`[^\w\-.一-龥]+`).ReplaceAllString(value, "_")
	value = strings.Trim(value, "._-")
	if len([]rune(value)) > 80 {
		value = string([]rune(value)[:80])
	}
	return value
}

func uniqueName(name string) string {
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	return fmt.Sprintf("%s_%s%s", base, time.Now().Format("150405.000"), ext)
}
