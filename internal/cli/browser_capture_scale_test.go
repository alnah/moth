package cli

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// TestBrowserCaptureScreenshotScaleFlag requires --scale to default to 1 and to
// reach the browser request for values inside 0.1 through 1.
func TestBrowserCaptureScreenshotScaleFlag(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want float64
	}{
		{name: "default", raw: "", want: 1},
		{name: "minimum", raw: "0.1", want: 0.1},
		{name: "half", raw: "0.5", want: 0.5},
		{name: "maximum", raw: "1", want: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			outputPath := filepath.Join(t.TempDir(), "shot.png")
			args := []string{
				"browser", "capture", "screenshot", "https://example.test",
				"--output-file", outputPath,
			}
			if tt.raw != "" {
				args = append(args, "--scale", tt.raw)
			}

			_, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q error = %v, want success\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if got := screenshotRequestScale(t, harness.browser.screenshot); got != tt.want {
				t.Fatalf("screenshot scale = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestBrowserCaptureScreenshotRejectsScaleOutsideBounds requires values outside
// 0.1 through 1 to fail as invalid arguments before any browser call.
func TestBrowserCaptureScreenshotRejectsScaleOutsideBounds(t *testing.T) {
	for _, raw := range []string{"0", "0.09", "1.01", "2"} {
		t.Run(raw, func(t *testing.T) {
			harness := newCommandHarness()
			outputPath := filepath.Join(t.TempDir(), "shot.png")

			stdout, stderr, err := harness.execute(
				"browser", "capture", "screenshot", "https://example.test",
				"--output-file", outputPath,
				"--scale", raw,
			)
			if err == nil {
				t.Fatalf("execute --scale %s error = nil, want invalid arguments", raw)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			message := strings.ToLower(document.Error.Message)
			if !strings.Contains(message, "scale") {
				t.Fatalf("error.message = %q, want it to name --scale", document.Error.Message)
			}
			if !strings.Contains(message, "0.1") || !strings.Contains(message, "1") {
				t.Fatalf(
					"error.message = %q, want the accepted 0.1 through 1 bounds",
					document.Error.Message,
				)
			}
			if harness.browser.screenshot.URL != "" {
				t.Fatalf("screenshot request = %#v, want no browser call", harness.browser.screenshot)
			}
		})
	}
}

// screenshotRequestScale reads the capture scale field so the RED test can
// compile before the production request carries it.
func screenshotRequestScale(t *testing.T, request browser.ScreenshotRequest) float64 {
	t.Helper()

	field := reflect.ValueOf(request).FieldByName("Scale")
	if !field.IsValid() {
		t.Fatalf("%T has no Scale field for capture scale", request)
	}
	if field.Kind() != reflect.Float64 {
		t.Fatalf("%T Scale kind = %s, want float64", request, field.Kind())
	}
	return field.Float()
}
