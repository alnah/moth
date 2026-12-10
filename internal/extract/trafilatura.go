package extract

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"time"
)

const (
	defaultTrafilaturaMaxOutputBytes = 4 << 20
	defaultTrafilaturaTimeout        = 15 * time.Second
	trafilaturaStderrLimitBytes      = 4 << 10
)

//go:embed trafilatura_sidecar.py
var trafilaturaSidecar string

// TrafilaturaOptions configures the one-shot Trafilatura adapter.
type TrafilaturaOptions struct {
	PythonPath     string
	MaxOutputBytes int64
	Timeout        time.Duration
	Logger         *slog.Logger
}

// Trafilatura extracts readable content with an external Python process.
type Trafilatura struct {
	pythonPath     string
	maxOutputBytes int64
	timeout        time.Duration
	logger         *slog.Logger
}

type trafilaturaInput struct {
	HTML string `json:"html"`
	URL  string `json:"url"`
}

// NewTrafilatura creates a one-shot Trafilatura adapter.
func NewTrafilatura(options TrafilaturaOptions) *Trafilatura {
	maxOutputBytes := options.MaxOutputBytes
	if maxOutputBytes <= 0 {
		maxOutputBytes = defaultTrafilaturaMaxOutputBytes
	}
	timeout := options.Timeout
	if timeout <= 0 {
		timeout = defaultTrafilaturaTimeout
	}
	logger := options.Logger
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}

	return &Trafilatura{
		pythonPath:     strings.TrimSpace(options.PythonPath),
		maxOutputBytes: maxOutputBytes,
		timeout:        timeout,
		logger:         logger,
	}
}

// Extract runs Trafilatura once and decodes its JSON output.
func (trafilatura *Trafilatura) Extract(ctx context.Context, request Request) (Result, error) {
	started := time.Now()
	defer func() {
		if trafilatura.logger != nil {
			trafilatura.logger.Debug("trafilatura extraction finished",
				"duration", time.Since(started),
				"html_bytes", len(request.HTML),
			)
		}
	}()

	if trafilatura.pythonPath == "" {
		return Result{}, fmt.Errorf("run trafilatura: %w", ErrUnavailable)
	}
	if request.MaxBytes > 0 && int64(len(request.HTML)) > request.MaxBytes {
		return Result{}, fmt.Errorf(
			"trafilatura html size %d exceeds max bytes %d",
			len(request.HTML),
			request.MaxBytes,
		)
	}

	payload, err := json.Marshal(trafilaturaInput{
		HTML: string(request.HTML),
		URL:  request.URL,
	})
	if err != nil {
		return Result{}, fmt.Errorf("encode trafilatura input: %w", err)
	}

	runCtx, cancel := context.WithTimeout(ctx, trafilatura.timeout)
	defer cancel()
	if contextErr := runCtx.Err(); contextErr != nil {
		return Result{}, fmt.Errorf("run trafilatura: %w", contextErr)
	}

	command := newPythonCommand(runCtx, trafilatura.pythonPath, trafilaturaSidecar)
	command.Stdin = bytes.NewReader(payload)
	stdout := newBoundedOutput(trafilatura.maxOutputBytes)
	stderr := newBoundedOutput(min(trafilatura.maxOutputBytes, int64(trafilaturaStderrLimitBytes)))
	command.Stdout = stdout
	command.Stderr = stderr

	err = command.Run()
	if contextErr := runCtx.Err(); contextErr != nil {
		return Result{}, fmt.Errorf("run trafilatura: %w", contextErr)
	}
	if isMissingPythonError(err) {
		return Result{}, fmt.Errorf("run trafilatura: %w", ErrUnavailable)
	}
	if stdout.truncated {
		return Result{}, fmt.Errorf("run trafilatura: %w", ErrOutputTooLarge)
	}
	if err != nil {
		return Result{}, trafilaturaExitError(err, stderr.Bytes())
	}

	return decodeTrafilaturaOutput(stdout.Bytes())
}

func isMissingPythonError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)
}

func trafilaturaExitError(runErr error, stderr []byte) error {
	message := strings.TrimSpace(string(stderr))
	if message == "" {
		return fmt.Errorf("run trafilatura: %w", runErr)
	}
	return fmt.Errorf("run trafilatura: %s: %w", message, runErr)
}

func decodeTrafilaturaOutput(raw []byte) (Result, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return Result{}, fmt.Errorf("%w: empty stdout", ErrInvalidOutput)
	}

	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		return Result{}, fmt.Errorf("%w: decode trafilatura output: %w", ErrInvalidOutput, err)
	}
	if output == nil {
		return Result{}, fmt.Errorf("%w: trafilatura returned null", ErrEmpty)
	}

	text, ok := output["text"].(string)
	if !ok {
		if _, exists := output["text"]; exists {
			return Result{}, fmt.Errorf("%w: text is not a string", ErrInvalidOutput)
		}
		return Result{}, fmt.Errorf("%w: missing text", ErrEmpty)
	}
	if strings.TrimSpace(text) == "" {
		return Result{}, fmt.Errorf("%w: empty text", ErrEmpty)
	}

	title, _ := output["title"].(string)
	metadata := make(map[string]any, len(output))
	for key, value := range output {
		if key == "text" || key == "title" {
			continue
		}
		metadata[key] = value
	}

	return Result{
		Text:     text,
		Title:    title,
		Metadata: metadata,
	}, nil
}

type boundedOutput struct {
	buffer    bytes.Buffer
	limit     int64
	truncated bool
}

func newBoundedOutput(limit int64) *boundedOutput {
	return &boundedOutput{limit: limit}
}

func (output *boundedOutput) Write(data []byte) (int, error) {
	remaining := output.limit - int64(output.buffer.Len())
	if remaining > 0 {
		writeLength := len(data)
		if int64(writeLength) > remaining {
			writeLength = int(remaining)
		}
		if _, err := output.buffer.Write(data[:writeLength]); err != nil {
			return 0, err
		}
	}
	if int64(len(data)) > remaining {
		output.truncated = true
	}

	return len(data), nil
}

func (output *boundedOutput) Bytes() []byte {
	return output.buffer.Bytes()
}
