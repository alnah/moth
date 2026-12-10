//nolint:govet,lll // Test assertions keep explicit recorder behavior and fixtures.
package audit

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

//nolint:gocyclo // Test keeps permissions, JSONL and sanitization checks explicit.
func TestFileRecorderWritesJSONLAndSanitizes(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recorder, err := NewFileRecorder(FileRecorderOptions{
		Dir: dir, Clock: func() time.Time { return now }, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	//nolint:gosec // Controlled fixture URL intentionally contains credentials.
	event := Event{
		Action: "open", Scope: "local", Profile: "research",
		Host: "example.org", URL: "https://user:pass@example.org/path?token=secret",
		Result: "allowed", Reason: "line\nbreak",
	}
	if err := recorder.Record(context.Background(), event); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	path := filepath.Join(dir, auditFilePrefix+now.Format("2006-01-02")+auditFileSuffix)
	data, err := os.ReadFile(path) //nolint:gosec // Test path is controlled.
	if err != nil {
		t.Fatalf("read audit file: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 1 {
		t.Fatalf("audit lines = %d, want 1", len(lines))
	}
	if strings.Contains(lines[0], "token") || strings.Contains(lines[0], "pass") {
		t.Fatalf("audit event leaked secret: %s", lines[0])
	}
	var got Event
	if err := json.Unmarshal([]byte(lines[0]), &got); err != nil {
		t.Fatalf("decode audit event: %v", err)
	}
	if !got.Time.Equal(now) || got.URL != "https://example.org/path" || strings.Contains(got.Reason, "\n") {
		t.Fatalf("audit event = %#v", got)
	}
	if runtime.GOOS != "windows" {
		info, statErr := os.Stat(path)
		if statErr != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf("audit file mode = %v, want 0600", info.Mode().Perm())
		}
		dirInfo, statErr := os.Stat(dir)
		if statErr != nil || dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("audit dir mode = %v, want 0700", dirInfo.Mode().Perm())
		}
	}
}

func TestFileRecorderRotatesAndRetains(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recorder, err := NewFileRecorder(FileRecorderOptions{
		Dir: dir, Clock: func() time.Time { return now }, MaxBytes: 1 << 20,
	})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	old := filepath.Join(dir, auditFilePrefix+now.Add(-31*24*time.Hour).Format("2006-01-02")+auditFileSuffix)
	if err := os.WriteFile(old, []byte("old\n"), 0o600); err != nil {
		t.Fatalf("write old audit file: %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "one"}); err != nil {
		t.Fatalf("Record(one) error = %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("expired audit file stat = %v, want removed", err)
	}
	now = now.Add(24 * time.Hour)
	if err := recorder.Record(context.Background(), Event{Action: "two"}); err != nil {
		t.Fatalf("Record(two) error = %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read audit dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("audit files = %d, want 2", len(entries))
	}
}

func TestFileRecorderEnforcesLimits(t *testing.T) {
	dir := t.TempDir()
	recorder, err := NewFileRecorder(FileRecorderOptions{Dir: dir, MaxBytes: 10})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "this event is too large"}); !errors.Is(err, ErrEventLarge) {
		t.Fatalf("Record(oversized) error = %v, want ErrEventLarge", err)
	}

	dir = t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	recorder, err = NewFileRecorder(FileRecorderOptions{
		Dir: dir, MaxBytes: 100, Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewFileRecorder(limit) error = %v", err)
	}
	current := filepath.Join(dir, auditFilePrefix+now.Format("2006-01-02")+auditFileSuffix)
	if err := os.WriteFile(current, []byte(strings.Repeat("x", 80)), 0o600); err != nil {
		t.Fatalf("write current audit file: %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "x"}); !errors.Is(err, ErrLimit) {
		t.Fatalf("Record(current over limit) error = %v, want ErrLimit", err)
	}
}

func TestFileRecorderPrunesOldestForTotalLimit(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	old := filepath.Join(dir, auditFilePrefix+now.Add(-24*time.Hour).Format("2006-01-02")+auditFileSuffix)
	if err := os.WriteFile(old, []byte(strings.Repeat("x", 80)), 0o600); err != nil {
		t.Fatalf("write old audit file: %v", err)
	}
	recorder, err := NewFileRecorder(FileRecorderOptions{
		Dir: dir, MaxBytes: 100, Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "new"}); err != nil {
		t.Fatalf("Record() error = %v", err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old file after total prune = %v, want removed", err)
	}
}

func TestFileRecorderCanceledAndUnavailable(t *testing.T) {
	dir := t.TempDir()
	recorder, err := NewFileRecorder(FileRecorderOptions{Dir: dir})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := recorder.Record(ctx, Event{Action: "canceled"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Record(canceled) error = %v", err)
	}
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	if _, err := NewFileRecorder(FileRecorderOptions{Dir: filepath.Join(blocker, "audit")}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("NewFileRecorder(file dir) error = %v, want ErrUnavailable", err)
	}
}

func TestFileRecorderConcurrentAppend(t *testing.T) {
	recorder, err := NewFileRecorder(FileRecorderOptions{Dir: t.TempDir(), MaxBytes: 1 << 20})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if recordErr := recorder.Record(context.Background(), Event{Action: "concurrent"}); recordErr != nil {
				t.Errorf("Record(concurrent) error = %v", recordErr)
			}
		})
	}
	group.Wait()
}

func TestAuditDateAndDefaultDir(t *testing.T) {
	if _, ok := auditDate("unrelated.log"); ok {
		t.Fatal("auditDate(unrelated) = true")
	}
	if _, ok := auditDate("actions-not-a-date.jsonl"); ok {
		t.Fatal("auditDate(invalid date) = true")
	}
	if date, ok := auditDate("actions-2026-12-09.jsonl"); !ok || date.Day() != 9 {
		t.Fatalf("auditDate(valid) = %v, %v", date, ok)
	}
	if DefaultDir() == "" {
		t.Fatal("DefaultDir() empty")
	}
}

func TestFileRecorderUnavailableBranches(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker: %v", err)
	}
	recorder := &FileRecorder{dir: blocker, maxBytes: 1 << 20, clock: time.Now}
	if err := recorder.Record(context.Background(), Event{Action: "open"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Record(file dir) error = %v, want ErrUnavailable", err)
	}
	missing := &FileRecorder{dir: filepath.Join(t.TempDir(), "missing"), maxBytes: 1 << 20}
	if err := missing.pruneLocked(time.Now()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("pruneLocked(missing dir) error = %v, want ErrUnavailable", err)
	}
}

func TestFileRecorderOpenAndPruneErrors(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	path := filepath.Join(dir, auditFilePrefix+now.Format("2006-01-02")+auditFileSuffix)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatalf("create file blocker: %v", err)
	}
	recorder, err := NewFileRecorder(FileRecorderOptions{Dir: dir, Clock: func() time.Time { return now }})
	if err != nil {
		t.Fatalf("NewFileRecorder() error = %v", err)
	}
	if err := recorder.Record(context.Background(), Event{Action: "open"}); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("Record(directory path) error = %v, want ErrUnavailable", err)
	}

	largeDir := t.TempDir()
	large := filepath.Join(largeDir, auditFilePrefix+now.Format("2006-01-02")+auditFileSuffix)
	if err := os.WriteFile(large, []byte(strings.Repeat("x", 32)), 0o600); err != nil {
		t.Fatalf("write large audit file: %v", err)
	}
	recorder = &FileRecorder{dir: largeDir, maxBytes: 10, retention: 30 * 24 * time.Hour}
	if err := recorder.pruneLocked(now); !errors.Is(err, ErrLimit) {
		t.Fatalf("pruneLocked(single oversized file) error = %v, want ErrLimit", err)
	}

	if runtime.GOOS != "windows" {
		blocker := filepath.Join(t.TempDir(), "blocker")
		if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
			t.Fatalf("write stat blocker: %v", err)
		}
		if _, err := fileSize(filepath.Join(blocker, "child")); !errors.Is(err, ErrUnavailable) {
			t.Fatalf("fileSize(not-dir child) error = %v, want ErrUnavailable", err)
		}
	}
}
