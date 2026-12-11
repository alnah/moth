//go:build browser

package browser

import (
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

// TestScreenshotScaleReducesCaptureDimensions requires a scaled capture to
// shrink both PNG dimensions while the unscaled capture keeps the page size.
func TestScreenshotScaleReducesCaptureDimensions(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<!doctype html>
<html>
<body style="margin:0">
  <div style="width:800px;height:600px;background:#000"></div>
</body>
</html>`))
	})

	pool := newBrowserPool(t)
	ctx := newBrowserTestContext(t, 30*time.Second)

	scaledPath := filepath.Join(t.TempDir(), "scaled.png")
	scaledRequest := ScreenshotRequest{
		URL:      server.URL + "/",
		Path:     scaledPath,
		FullPage: true,
	}
	setScreenshotRequestScale(t, &scaledRequest, 0.5)

	fullPath := filepath.Join(t.TempDir(), "full.png")
	if err := pool.Screenshot(ctx, ScreenshotRequest{
		URL:      server.URL + "/",
		Path:     fullPath,
		FullPage: true,
	}); err != nil {
		handleBrowserUnavailable(t, err)
		t.Fatalf("Screenshot(scale 1) error = %v, want nil", err)
	}

	if err := pool.Screenshot(ctx, scaledRequest); err != nil {
		handleBrowserUnavailable(t, err)
		t.Fatalf("Screenshot(scale 0.5) error = %v, want nil", err)
	}

	fullWidth, fullHeight := pngDimensions(t, fullPath)
	scaledWidth, scaledHeight := pngDimensions(t, scaledPath)
	if scaledWidth >= fullWidth || scaledHeight >= fullHeight {
		t.Fatalf(
			"scaled capture = %dx%d, want smaller than %dx%d",
			scaledWidth,
			scaledHeight,
			fullWidth,
			fullHeight,
		)
	}
	if absInt(scaledWidth*2-fullWidth) > 2 || absInt(scaledHeight*2-fullHeight) > 2 {
		t.Fatalf(
			"scaled capture = %dx%d, want half of %dx%d",
			scaledWidth,
			scaledHeight,
			fullWidth,
			fullHeight,
		)
	}
}

// setScreenshotRequestScale sets the capture scale field so the RED test can
// compile before the production request carries it.
func setScreenshotRequestScale(t *testing.T, request *ScreenshotRequest, scale float64) {
	t.Helper()

	field := reflect.ValueOf(request).Elem().FieldByName("Scale")
	if !field.IsValid() {
		t.Fatalf("%T has no Scale field for capture scale", request)
	}
	if field.Kind() != reflect.Float64 {
		t.Fatalf("%T Scale kind = %s, want float64", request, field.Kind())
	}
	field.SetFloat(scale)
}

// pngDimensions decodes the pixel dimensions of one PNG file.
func pngDimensions(t *testing.T, path string) (int, int) {
	t.Helper()

	file, err := os.Open(path) //nolint:gosec // Test path is controlled under t.TempDir.
	if err != nil {
		t.Fatalf("open PNG %q: %v", path, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			t.Fatalf("close PNG %q: %v", path, closeErr)
		}
	}()

	config, err := png.DecodeConfig(file)
	if err != nil {
		t.Fatalf("decode PNG %q: %v", path, err)
	}
	return config.Width, config.Height
}

// absInt returns the absolute value of value.
func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
