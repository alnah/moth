package audit

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func (recorder *FileRecorder) pruneLocked(now time.Time) error {
	entries, err := os.ReadDir(recorder.dir)
	if err != nil {
		return fmt.Errorf("%w: read audit dir: %w", ErrUnavailable, err)
	}
	type auditFile struct {
		path string
		date time.Time
		size int64
	}
	files := make([]auditFile, 0, len(entries))
	cutoff := now.Add(-recorder.retention)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		date, ok := auditDate(entry.Name())
		if !ok {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil {
			return fmt.Errorf("%w: stat audit file: %w", ErrUnavailable, statErr)
		}
		path := filepath.Join(recorder.dir, entry.Name())
		if date.Before(cutoff) {
			if removeErr := os.Remove(path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
				return fmt.Errorf("%w: remove expired audit file: %w", ErrUnavailable, removeErr)
			}
			continue
		}
		files = append(files, auditFile{path: path, date: date, size: info.Size()})
	}
	sort.Slice(files, func(i, j int) bool { return files[i].date.Before(files[j].date) })
	total := int64(0)
	for _, file := range files {
		total += file.size
	}
	for total > recorder.maxBytes && len(files) > 1 {
		oldest := files[0]
		if removeErr := os.Remove(oldest.path); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			return fmt.Errorf("%w: remove old audit file: %w", ErrUnavailable, removeErr)
		}
		total -= oldest.size
		files = files[1:]
	}
	if total > recorder.maxBytes {
		return fmt.Errorf("%w: audit directory exceeds %d bytes", ErrLimit, recorder.maxBytes)
	}
	return nil
}

func auditDate(name string) (time.Time, bool) {
	if !strings.HasPrefix(name, auditFilePrefix) || !strings.HasSuffix(name, auditFileSuffix) {
		return time.Time{}, false
	}
	dateText := strings.TrimSuffix(strings.TrimPrefix(name, auditFilePrefix), auditFileSuffix)
	date, err := time.Parse("2006-01-02", dateText)
	if err != nil {
		return time.Time{}, false
	}
	return date, true
}
