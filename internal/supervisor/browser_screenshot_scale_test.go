//go:build !windows

package supervisor_test

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/supervisor"
)

// scaleRecordingWorker records screenshot requests that reach the pool.
type scaleRecordingWorker struct {
	mu          sync.Mutex
	screenshots []browser.ScreenshotRequest
}

func (worker *scaleRecordingWorker) OpenPage(
	context.Context,
	browser.PageRequest,
) (browser.LoadedPage, error) {
	return browser.LoadedPage{}, nil
}

func (worker *scaleRecordingWorker) CaptureScreenshot(
	_ context.Context,
	request browser.ScreenshotRequest,
) ([]byte, error) {
	worker.mu.Lock()
	worker.screenshots = append(worker.screenshots, request)
	worker.mu.Unlock()
	return []byte("image"), nil
}

func (worker *scaleRecordingWorker) Close() error {
	return nil
}

func (worker *scaleRecordingWorker) lastScreenshot(t *testing.T) browser.ScreenshotRequest {
	t.Helper()

	worker.mu.Lock()
	defer worker.mu.Unlock()
	if len(worker.screenshots) == 0 {
		t.Fatal("no screenshot request reached the pool worker")
	}
	return worker.screenshots[len(worker.screenshots)-1]
}

// TestBrowserScreenshotParamsCarryScale requires the protocol params to expose
// a float64 scale field serialized as "scale".
func TestBrowserScreenshotParamsCarryScale(t *testing.T) {
	field, ok := reflect.TypeFor[supervisor.BrowserScreenshotParams]().FieldByName("Scale")
	if !ok {
		t.Fatal("BrowserScreenshotParams has no Scale field, so scale is lost on the wire")
	}
	if field.Type.Kind() != reflect.Float64 {
		t.Fatalf("BrowserScreenshotParams.Scale kind = %s, want float64", field.Type.Kind())
	}
	name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
	if name != "scale" {
		t.Fatalf("BrowserScreenshotParams.Scale json name = %q, want %q", name, "scale")
	}
}

// TestBrowserScreenshotClientSendsScale requires the client to serialize the
// request scale into browser.screenshot params.
func TestBrowserScreenshotClientSendsScale(t *testing.T) {
	client, daemon := newBrowserClient(t, func(call browserClientCall) supervisor.Reply {
		if call.method != supervisor.MethodBrowserScreenshot {
			t.Fatalf("unexpected method %q", call.method)
		}
		return browserClientReply(t, struct{}{})
	})

	if err := client.Screenshot(context.Background(), browser.ScreenshotRequest{
		URL:   "https://example.test",
		Path:  "shot.png",
		Scale: 0.5,
	}); err != nil {
		t.Fatalf("Screenshot() error = %v", err)
	}

	daemon.mu.Lock()
	calls := append([]browserClientCall(nil), daemon.calls...)
	daemon.mu.Unlock()

	var params json.RawMessage
	for _, call := range calls {
		if call.method == supervisor.MethodBrowserScreenshot {
			params = call.params
		}
	}
	if params == nil {
		t.Fatal("client did not call browser.screenshot")
	}
	if got := screenshotScaleParam(t, params); got != 0.5 {
		t.Fatalf("browser.screenshot scale = %v, want 0.5", got)
	}
}

// TestServerBrowserScreenshotAppliesScale requires the server to forward the
// decoded scale into the browser request.
func TestServerBrowserScreenshotAppliesScale(t *testing.T) {
	worker := &scaleRecordingWorker{}
	_, httpServer := newBrowserTestServer(t, supervisor.ServerOptions{
		Pool: newFakePool(worker),
	})
	cwd, dirs := browserTestStateDirs(t)

	reply := callBrowserServer(t, httpServer, supervisor.MethodBrowserScreenshot, map[string]any{
		"url":   "https://example.test",
		"path":  "shot.png",
		"scale": 0.5,
	}, browserRequestMetadata(t, cwd, dirs.Local, dirs.Global))
	if reply.Error != nil {
		t.Fatalf("browser.screenshot error = %#v, want nil", reply.Error)
	}

	if got := worker.lastScreenshot(t).Scale; got != 0.5 {
		t.Fatalf("pool screenshot scale = %v, want 0.5", got)
	}
}

// TestBrowserScreenshotScaleRoundTrip requires a scale set by the client to
// survive the daemon and reach the pool worker unchanged.
func TestBrowserScreenshotScaleRoundTrip(t *testing.T) {
	worker := &scaleRecordingWorker{}
	runtimeDir := newRuntimeDir(t)
	startDaemonWithPool(t, runtimeDir, newFakePool(worker))

	client := supervisor.NewClient(supervisor.ClientOptions{
		RuntimeDir: runtimeDir,
		Version:    testVersion,
		WorkingDir: t.TempDir(),
	})
	t.Cleanup(func() { _ = client.Close() })

	if err := client.Screenshot(context.Background(), browser.ScreenshotRequest{
		URL:   "https://example.test",
		Path:  "shot.png",
		Scale: 0.5,
	}); err != nil {
		t.Fatalf("Screenshot() error = %v", err)
	}

	if got := worker.lastScreenshot(t).Scale; got != 0.5 {
		t.Fatalf("round-trip screenshot scale = %v, want 0.5", got)
	}
}

// screenshotScaleParam decodes the "scale" member from browser.screenshot
// params and fails when the client omitted it.
func screenshotScaleParam(t *testing.T, params json.RawMessage) float64 {
	t.Helper()

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(params, &payload); err != nil {
		t.Fatalf("decode browser.screenshot params %s: %v", params, err)
	}
	raw, ok := payload["scale"]
	if !ok {
		t.Fatalf("browser.screenshot params %s missing scale", params)
	}
	var scale float64
	if err := json.Unmarshal(raw, &scale); err != nil {
		t.Fatalf("decode browser.screenshot scale %s: %v", raw, err)
	}
	return scale
}
