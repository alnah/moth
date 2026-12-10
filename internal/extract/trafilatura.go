package extract

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"
)

const (
	defaultTrafilaturaStdoutLimitBytes = 4 << 20
	defaultTrafilaturaTimeout          = 15 * time.Second
	trafilaturaStderrCaptureLimitBytes = 1 << 10
	trafilaturaErrorMessageLimitBytes  = 512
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
		maxOutputBytes = defaultTrafilaturaStdoutLimitBytes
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

	payload, err := encodeTrafilaturaInput(request)
	if err != nil {
		return Result{}, err
	}

	stdout, err := trafilatura.runTrafilatura(ctx, payload)
	if err != nil {
		return Result{}, err
	}

	output, err := decodeTrafilaturaOutput(stdout)
	if err != nil {
		return Result{}, err
	}

	return buildTrafilaturaResult(output)
}

func encodeTrafilaturaInput(request Request) ([]byte, error) {
	payload, err := json.Marshal(trafilaturaInput{
		HTML: string(request.HTML),
		URL:  request.URL,
	})
	if err != nil {
		return nil, fmt.Errorf("encode trafilatura input: %w", err)
	}
	return payload, nil
}

func (trafilatura *Trafilatura) runTrafilatura(ctx context.Context, payload []byte) ([]byte, error) {
	runCtx, cancel := context.WithTimeout(ctx, trafilatura.timeout)
	defer cancel()
	if contextErr := runCtx.Err(); contextErr != nil {
		return nil, fmt.Errorf("run trafilatura: %w", contextErr)
	}

	command := newPythonCommand(runCtx, trafilatura.pythonPath, trafilaturaSidecar)
	command.Stdin = bytes.NewReader(payload)
	stdout := newBoundedOutput(trafilatura.maxOutputBytes)
	stderr := newBoundedOutput(min(
		trafilatura.maxOutputBytes,
		int64(trafilaturaStderrCaptureLimitBytes),
	))
	command.Stdout = stdout
	command.Stderr = stderr

	err := command.Run()
	if contextErr := runCtx.Err(); contextErr != nil {
		return nil, fmt.Errorf("run trafilatura: %w", contextErr)
	}
	if isMissingPythonError(err) {
		return nil, fmt.Errorf("run trafilatura: %w", ErrUnavailable)
	}
	if stdout.Truncated() {
		return nil, fmt.Errorf("run trafilatura: %w", ErrOutputTooLarge)
	}
	if err != nil {
		return nil, trafilaturaExitError(err, stderr.Bytes())
	}

	return stdout.Bytes(), nil
}

func trafilaturaExitError(runErr error, stderr []byte) error {
	message := boundedStderrMessage(stderr)
	if message == "" {
		return fmt.Errorf("run trafilatura: %w", runErr)
	}
	return fmt.Errorf("run trafilatura: %s: %w", message, runErr)
}

func boundedStderrMessage(stderr []byte) string {
	message := strings.TrimSpace(string(stderr))
	if len(message) <= trafilaturaErrorMessageLimitBytes {
		return message
	}
	return strings.ToValidUTF8(message[:trafilaturaErrorMessageLimitBytes], "") + "..."
}

func decodeTrafilaturaOutput(raw []byte) (map[string]any, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("%w: empty stdout", ErrInvalidOutput)
	}

	var output map[string]any
	if err := json.Unmarshal(raw, &output); err != nil {
		return nil, fmt.Errorf("%w: decode trafilatura output: %w", ErrInvalidOutput, err)
	}
	if output == nil {
		return nil, fmt.Errorf("%w: trafilatura returned null", ErrEmpty)
	}

	return output, nil
}

func buildTrafilaturaResult(output map[string]any) (Result, error) {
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
