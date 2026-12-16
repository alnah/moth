package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	auditDirName     = "audit"
	auditFilePrefix  = "actions-"
	auditFileSuffix  = ".jsonl"
	defaultMaxBytes  = int64(100 * 1024 * 1024)
	defaultRetention = 30 * 24 * time.Hour
	auditDirMode     = 0o700
	auditFileMode    = 0o600
)

// Audit errors are stable for callers that implement fail-closed policy.
var (
	ErrUnavailable = errors.New("audit unavailable")
	ErrLimit       = errors.New("audit limit exceeded")
	ErrEventLarge  = errors.New("audit event too large")
)

// Recorder records one audit event.
type Recorder interface {
	Record(context.Context, Event) error
}

// FileRecorderOptions configures append-only JSONL audit storage.
type FileRecorderOptions struct {
	Dir       string
	MaxBytes  int64
	Retention time.Duration
	Clock     func() time.Time
}

// FileRecorder writes one daily JSONL file with bounded retention.
type FileRecorder struct {
	dir       string
	maxBytes  int64
	retention time.Duration
	clock     func() time.Time
	mu        sync.Mutex
}

// NewFileRecorder creates a recorder and prepares its private directory.
func NewFileRecorder(options FileRecorderOptions) (*FileRecorder, error) {
	dir := strings.TrimSpace(options.Dir)
	if dir == "" {
		dir = DefaultDir()
	}
	maxBytes := options.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultMaxBytes
	}
	retention := options.Retention
	if retention <= 0 {
		retention = defaultRetention
	}
	clock := options.Clock
	if clock == nil {
		clock = time.Now
	}
	if err := ensureDir(dir); err != nil {
		return nil, err
	}
	return &FileRecorder{dir: dir, maxBytes: maxBytes, retention: retention, clock: clock}, nil
}

// DefaultDir returns the per-user audit directory.
func DefaultDir() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		home = os.TempDir()
	}
	return filepath.Join(home, ".skixx", auditDirName)
}

// Record appends one sanitized event and enforces rotation and retention.
func (recorder *FileRecorder) Record(ctx context.Context, event Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	now := recorder.clock().UTC()
	if event.Time.IsZero() {
		event.Time = now
	}
	event = event.Sanitized()
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("%w: encode event: %w", ErrUnavailable, err)
	}
	if int64(len(data)+1) > recorder.maxBytes {
		return fmt.Errorf("%w: event needs %d bytes", ErrEventLarge, len(data)+1)
	}
	if dirErr := ensureDir(recorder.dir); dirErr != nil {
		return dirErr
	}
	path := recorder.pathFor(now)
	currentSize, err := fileSize(path)
	if err != nil {
		return err
	}
	if currentSize+int64(len(data)+1) > recorder.maxBytes {
		return fmt.Errorf("%w: daily file would exceed %d bytes", ErrLimit, recorder.maxBytes)
	}
	//nolint:gosec // Path is built under the private configured audit directory.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, auditFileMode)
	if err != nil {
		return fmt.Errorf("%w: open audit file: %w", ErrUnavailable, err)
	}
	if chmodErr := file.Chmod(auditFileMode); chmodErr != nil {
		_ = file.Close()
		return fmt.Errorf("%w: secure audit file: %w", ErrUnavailable, chmodErr)
	}
	if _, writeErr := file.Write(append(data, '\n')); writeErr != nil {
		_ = file.Close()
		return fmt.Errorf("%w: append audit event: %w", ErrUnavailable, writeErr)
	}
	if closeErr := file.Close(); closeErr != nil {
		return fmt.Errorf("%w: close audit file: %w", ErrUnavailable, closeErr)
	}
	return recorder.pruneLocked(now)
}

func (recorder *FileRecorder) pathFor(now time.Time) string {
	return filepath.Join(recorder.dir, auditFilePrefix+now.Format("2006-01-02")+auditFileSuffix)
}

func ensureDir(dir string) error {
	if err := os.MkdirAll(dir, auditDirMode); err != nil {
		return fmt.Errorf("%w: create audit dir: %w", ErrUnavailable, err)
	}
	//nolint:gosec // The audit directory needs the owner execute bit; it is not a file.
	if err := os.Chmod(dir, auditDirMode); err != nil {
		return fmt.Errorf("%w: secure audit dir: %w", ErrUnavailable, err)
	}
	return nil
}

func fileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, nil
		}
		return 0, fmt.Errorf("%w: stat audit file: %w", ErrUnavailable, err)
	}
	return info.Size(), nil
}
