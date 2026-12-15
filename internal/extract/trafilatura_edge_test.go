package extract_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/extract"
)

func TestTrafilaturaExtractUsesDefaults(t *testing.T) {
	pythonPath := buildFakePython(t)
	requestURL := "https://example.test/articles/defaults"

	result, err := extract.NewTrafilatura(extract.TrafilaturaOptions{
		PythonPath: pythonPath,
	}).Extract(context.Background(), extract.Request{
		HTML: []byte("<html><body>defaults</body></html>"),
		URL:  requestURL,
	})
	if err != nil {
		t.Fatalf("Trafilatura.Extract(defaults) error = %v, want nil", err)
	}
	if result.Title != "Trafilatura title" {
		t.Fatalf("result title = %q, want default run title", result.Title)
	}
	if result.Text != "Trafilatura body text from "+requestURL {
		t.Fatalf("result text = %q, want default run body", result.Text)
	}
}

func TestTrafilaturaExtractReturnsErrUnavailableForEmptyPythonPath(t *testing.T) {
	_, err := extract.NewTrafilatura(extract.TrafilaturaOptions{}).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>no python</body></html>"),
			URL:  "https://example.test/articles/no-python",
		},
	)
	if !errors.Is(err, extract.ErrUnavailable) {
		t.Fatalf("Trafilatura.Extract(empty python) error = %v, want ErrUnavailable", err)
	}
	if !strings.Contains(err.Error(), "skixx tools check") {
		t.Fatalf("Trafilatura.Extract(empty python) error = %v, want tools check hint", err)
	}
}

func TestTrafilaturaExtractRejectsOversizedHTML(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML:     []byte("<html><body>too large</body></html>"),
			URL:      "https://example.test/articles/too-large",
			MaxBytes: 8,
		},
	)
	if err == nil {
		t.Fatal("Trafilatura.Extract(oversized html) error = nil, want size error")
	}
	if !strings.Contains(err.Error(), "exceeds max bytes") {
		t.Fatalf("Trafilatura.Extract(oversized html) error = %v, want max bytes context", err)
	}
}

func TestTrafilaturaExtractHonorsCanceledContext(t *testing.T) {
	pythonPath := buildFakePython(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		ctx,
		extract.Request{
			HTML: []byte("<html><body>canceled</body></html>"),
			URL:  "https://example.test/articles/canceled",
		},
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Trafilatura.Extract(canceled) error = %v, want context.Canceled", err)
	}
}

func TestTrafilaturaExtractRejectsEmptyStdout(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>empty stdout</body></html>"),
			URL:  "https://example.test/articles/empty-stdout",
		},
	)
	if !errors.Is(err, extract.ErrInvalidOutput) {
		t.Fatalf("Trafilatura.Extract(empty stdout) error = %v, want ErrInvalidOutput", err)
	}
}

func TestTrafilaturaExtractRejectsNonStringText(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>non-string text</body></html>"),
			URL:  "https://example.test/articles/text-non-string",
		},
	)
	if !errors.Is(err, extract.ErrInvalidOutput) {
		t.Fatalf("Trafilatura.Extract(non-string text) error = %v, want ErrInvalidOutput", err)
	}
}

func TestTrafilaturaExtractRejectsMissingText(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>missing text</body></html>"),
			URL:  "https://example.test/articles/text-missing",
		},
	)
	if !errors.Is(err, extract.ErrEmpty) {
		t.Fatalf("Trafilatura.Extract(missing text) error = %v, want ErrEmpty", err)
	}
}

func TestTrafilaturaExtractRejectsEmptyText(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>empty text</body></html>"),
			URL:  "https://example.test/articles/text-empty",
		},
	)
	if !errors.Is(err, extract.ErrEmpty) {
		t.Fatalf("Trafilatura.Extract(empty text) error = %v, want ErrEmpty", err)
	}
}

func TestTrafilaturaExtractHandlesEmptyStderr(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>empty stderr</body></html>"),
			URL:  "https://example.test/articles/fail-empty",
		},
	)
	if err == nil {
		t.Fatal("Trafilatura.Extract(empty stderr) error = nil, want exit error")
	}
	if strings.Contains(err.Error(), "stderr-start") {
		t.Fatalf("Trafilatura.Extract(empty stderr) error = %v, want no stderr payload", err)
	}
}

func TestTrafilaturaExtractBoundsLongStderr(t *testing.T) {
	pythonPath := buildFakePython(t)

	_, err := extract.NewTrafilatura(defaultTrafilaturaOptions(pythonPath)).Extract(
		context.Background(),
		extract.Request{
			HTML: []byte("<html><body>long stderr</body></html>"),
			URL:  "https://example.test/articles/fail",
		},
	)
	if err == nil {
		t.Fatal("Trafilatura.Extract(long stderr) error = nil, want exit error")
	}
	if strings.Contains(err.Error(), "stderr-end") {
		t.Fatalf("Trafilatura.Extract(long stderr) error exposes full stderr")
	}
	if len(err.Error()) >= 4096 {
		t.Fatalf("Trafilatura.Extract(long stderr) error length = %d, want bounded", len(err.Error()))
	}
}
