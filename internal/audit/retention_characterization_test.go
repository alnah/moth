package audit

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func writeRetentionFixture(t *testing.T, dir, name string, size int) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(strings.Repeat("x", size)), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func requireRetentionFileExists(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("stat %s: %v", filepath.Base(path), err)
	}
}

func requireRetentionFileMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat %s = %v, want not exist", filepath.Base(path), err)
	}
}

func chmodRetentionDir(dir string, mode os.FileMode) error {
	return os.Chmod(dir, mode)
}

func TestRetentionExpiresBeforeCutoffAndIgnoresOtherEntries(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	recorder, err := NewFileRecorder(FileRecorderOptions{
		Dir: dir, MaxBytes: 1 << 20, Retention: 24 * time.Hour,
		Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	expired := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 16)
	boundary := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 16)
	ignored := []string{
		"notes.txt",
		"actions-2026-12-07.log",
		"actions-invalid.jsonl",
		"other-2026-12-07.jsonl",
	}
	for _, name := range ignored {
		writeRetentionFixture(t, dir, name, 8)
	}
	ignoredDir := filepath.Join(dir, "actions-2026-12-06.jsonl")
	if err := os.Mkdir(ignoredDir, 0o700); err != nil {
		t.Fatalf("mkdir ignored audit directory: %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "retain"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	requireRetentionFileMissing(t, expired)
	requireRetentionFileExists(t, boundary)
	for _, name := range ignored {
		requireRetentionFileExists(t, filepath.Join(dir, name))
	}
	info, statErr := os.Stat(ignoredDir)
	if statErr != nil || !info.IsDir() {
		t.Fatalf("ignored directory stat = %v, %v; want directory", info, statErr)
	}
	requireRetentionFileExists(t, filepath.Join(dir, "actions-2026-12-09.jsonl"))
}

func TestRetentionPrunesOldestByDateForTotalLimit(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	t.Run("equal limit keeps all files", func(t *testing.T) {
		dir := t.TempDir()
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 100, Retention: 30 * 24 * time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		oldest := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 40)
		middle := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 30)
		newest := writeRetentionFixture(t, dir, "actions-2026-12-09.jsonl", 30)
		if err := recorder.pruneLocked(now); err != nil {
			t.Fatalf("pruneLocked() error = %v", err)
		}
		for _, path := range []string{oldest, middle, newest} {
			requireRetentionFileExists(t, path)
		}
	})
	t.Run("over limit removes oldest only", func(t *testing.T) {
		dir := t.TempDir()
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 99, Retention: 30 * 24 * time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		oldest := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 40)
		middle := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 30)
		newest := writeRetentionFixture(t, dir, "actions-2026-12-09.jsonl", 30)
		if err := recorder.pruneLocked(now); err != nil {
			t.Fatalf("pruneLocked() error = %v", err)
		}
		requireRetentionFileMissing(t, oldest)
		requireRetentionFileExists(t, middle)
		requireRetentionFileExists(t, newest)
	})
	t.Run("over limit removes oldest until newest remains", func(t *testing.T) {
		dir := t.TempDir()
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 100, Retention: 30 * 24 * time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		oldest := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 60)
		middle := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 60)
		newest := writeRetentionFixture(t, dir, "actions-2026-12-09.jsonl", 60)
		if err := recorder.pruneLocked(now); err != nil {
			t.Fatalf("pruneLocked() error = %v", err)
		}
		requireRetentionFileMissing(t, oldest)
		requireRetentionFileMissing(t, middle)
		requireRetentionFileExists(t, newest)
	})
}

func TestRetentionKeepsLastFileAndReturnsLimit(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recorder, err := NewFileRecorder(FileRecorderOptions{
		Dir: dir, MaxBytes: 100, Retention: 30 * 24 * time.Hour,
		Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	oldest := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 10)
	newest := writeRetentionFixture(t, dir, "actions-2026-12-09.jsonl", 200)
	if err := recorder.pruneLocked(now); !errors.Is(err, ErrLimit) {
		t.Fatalf("pruneLocked() error = %v, want ErrLimit", err)
	}
	requireRetentionFileMissing(t, oldest)
	requireRetentionFileExists(t, newest)
}

func TestRetentionReportsUnavailableOnReadError(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	t.Run("missing directory", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "audit")
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 1 << 20, Retention: time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		if removeErr := os.Remove(dir); removeErr != nil {
			t.Fatalf("remove audit dir: %v", removeErr)
		}
		if err := recorder.pruneLocked(now); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("pruneLocked(missing dir) error = %v, want ErrUnavailable", err)
		}
	})
	t.Run("directory path is a file", func(t *testing.T) {
		blocker := writeRetentionFixture(t, t.TempDir(), "blocker", 8)
		recorder := &FileRecorder{dir: blocker, maxBytes: 1 << 20, retention: time.Hour}
		if err := recorder.pruneLocked(now); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("pruneLocked(file dir) error = %v, want ErrUnavailable", err)
		}
	})
}

func TestRetentionReportsUnavailableOnRemoveError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not block removal for this environment")
	}
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	t.Run("expired file", func(t *testing.T) {
		dir := t.TempDir()
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 1 << 20, Retention: 24 * time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		expired := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 16)
		if chmodErr := chmodRetentionDir(dir, 0o500); chmodErr != nil {
			t.Fatalf("chmod audit dir: %v", chmodErr)
		}
		t.Cleanup(func() { _ = chmodRetentionDir(dir, 0o700) })
		pruneErr := recorder.pruneLocked(now)
		if chmodErr := chmodRetentionDir(dir, 0o700); chmodErr != nil {
			t.Fatalf("restore audit dir mode: %v", chmodErr)
		}
		if !errors.Is(pruneErr, ErrUnavailable) {
			t.Fatalf("pruneLocked(expired remove) error = %v, want ErrUnavailable", pruneErr)
		}
		requireRetentionFileExists(t, expired)
	})
	t.Run("old file over total limit", func(t *testing.T) {
		dir := t.TempDir()
		recorder, err := NewFileRecorder(FileRecorderOptions{
			Dir: dir, MaxBytes: 100, Retention: 30 * 24 * time.Hour,
			Clock: func() time.Time { return now },
		})
		if err != nil {
			t.Fatalf("NewFileRecorder() error = %v", err)
		}
		oldest := writeRetentionFixture(t, dir, "actions-2026-12-07.jsonl", 80)
		newest := writeRetentionFixture(t, dir, "actions-2026-12-08.jsonl", 80)
		if chmodErr := chmodRetentionDir(dir, 0o500); chmodErr != nil {
			t.Fatalf("chmod audit dir: %v", chmodErr)
		}
		t.Cleanup(func() { _ = chmodRetentionDir(dir, 0o700) })
		pruneErr := recorder.pruneLocked(now)
		if chmodErr := chmodRetentionDir(dir, 0o700); chmodErr != nil {
			t.Fatalf("restore audit dir mode: %v", chmodErr)
		}
		if !errors.Is(pruneErr, ErrUnavailable) {
			t.Fatalf("pruneLocked(total remove) error = %v, want ErrUnavailable", pruneErr)
		}
		requireRetentionFileExists(t, oldest)
		requireRetentionFileExists(t, newest)
	})
}

func TestRetentionAuditDateParsesOnlyDailyJSONL(t *testing.T) {
	date, ok := auditDate("actions-2026-12-09.jsonl")
	want := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	if !ok || !date.Equal(want) {
		t.Fatalf("auditDate(valid) = %v, %v; want %v, true", date, ok, want)
	}
	for _, name := range []string{
		"actions-2026-12-09.jsonl.bak",
		"other-actions-2026-12-09.jsonl",
		"actions-2026-13-01.jsonl",
		"actions-2026-12-9.jsonl",
		"actions-2026-12-09.json",
		"actions-.jsonl",
	} {
		if parsed, valid := auditDate(name); valid {
			t.Fatalf("auditDate(%q) = %v, true; want false", name, parsed)
		}
	}
}
