//go:build browser

package browser

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
)

func TestRodPersistentConnectionRunsStatelessAndPersistentWrappers(t *testing.T) {
	server := newBrowserTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plain":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>Stateless wrapper</title><h1>Stateless wrapper</h1>`))
		case "/print":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(`<!doctype html><title>Printable wrapper</title><h1>Printable</h1>`))
		case "/metadata":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("X-Skixx-Test", "wrapper")
			w.WriteHeader(http.StatusAccepted)
			_, _ = w.Write([]byte("metadata body"))
		default:
			http.NotFound(w, r)
		}
	})
	ctx := newBrowserTestContext(t, 60*time.Second)
	connection := newRealBrowserConnection(t, ctx)

	if err := connection.Ping(ctx); err != nil {
		t.Fatalf("Ping(real connection) error = %v, want nil", err)
	}
	statelessPage, err := connection.OpenStatelessPage(ctx, PageRequest{URL: server.URL + "/plain"})
	if err != nil {
		t.Fatalf("OpenStatelessPage(real connection) error = %v, want nil", err)
	}
	if statelessPage.URL != server.URL+"/plain" || !strings.Contains(statelessPage.HTML, "Stateless wrapper") {
		t.Fatalf("OpenStatelessPage(real connection) = %#v, want rendered wrapper page", statelessPage)
	}
	screenshot, err := connection.CaptureScreenshot(ctx, ScreenshotRequest{URL: server.URL + "/plain"})
	if err != nil {
		t.Fatalf("CaptureScreenshot(real connection) error = %v, want nil", err)
	}
	if len(screenshot) == 0 {
		t.Fatal("CaptureScreenshot(real connection) returned no bytes")
	}
	pdf, err := connection.CapturePDF(ctx, PDFRequest{URL: server.URL + "/print"})
	if err != nil {
		t.Fatalf("CapturePDF(real connection) error = %v, want nil", err)
	}
	if len(pdf) < 4 || string(pdf[:4]) != "%PDF" {
		t.Fatalf("CapturePDF(real connection) prefix = %q, want %%PDF", pdf[:min(len(pdf), 4)])
	}
	metadata, err := connection.ResponseMetadata(ctx, ResponseMetadataRequest{URL: server.URL + "/metadata"})
	if err != nil {
		t.Fatalf("ResponseMetadata(real connection) error = %v, want nil", err)
	}
	if metadata.Status != http.StatusAccepted {
		t.Fatalf("ResponseMetadata(real connection) status = %d, want %d", metadata.Status, http.StatusAccepted)
	}
	if err := connection.Close(ctx); err != nil {
		t.Fatalf("Close(real connection) error = %v, want nil", err)
	}
	if err := connection.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect(after close) error = %v, want nil", err)
	}
}

func TestRodPersistentLauncherReportsInvalidInputs(t *testing.T) {
	launcher := rodPersistentLauncher{}
	ctx := newBrowserTestContext(t, 10*time.Second)
	if _, err := launcher.LaunchBrowser(ctx, LaunchRequest{BrowserBin: t.TempDir()}); !errors.Is(err, ErrBrowserMissing) {
		t.Fatalf("LaunchBrowser(directory binary) error = %v, want ErrBrowserMissing", err)
	}
	dataFile := filepath.Join(newBrowserTempDir(t), "data-file")
	if err := os.WriteFile(dataFile, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("write browser data file: %v", err)
	}
	if _, err := launcher.LaunchBrowser(ctx, LaunchRequest{
		BrowserBin: resolveBrowserBin(t),
		DataDir:    dataFile,
	}); err == nil {
		t.Fatal("LaunchBrowser(file data dir) error = nil, want directory error")
	}
}

func TestRodPersistentLauncherReportsLaunchFailure(t *testing.T) {
	launcher := rodPersistentLauncher{}
	ctx := newBrowserTestContext(t, 10*time.Second)
	failingBrowser := filepath.Join(newBrowserTempDir(t), "failing-browser")
	if err := os.WriteFile(failingBrowser, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil { //nolint:gosec // Test fixture executable.
		t.Fatalf("write failing browser: %v", err)
	}
	_, err := launcher.LaunchBrowser(ctx, LaunchRequest{
		BrowserBin: failingBrowser,
		DataDir:    filepath.Join(newBrowserTempDir(t), "chrome-data"),
	})
	if !errors.Is(err, ErrBrowserMissing) {
		t.Fatalf("LaunchBrowser(failing process) error = %v, want ErrBrowserMissing", err)
	}
}

func TestRodPersistentConnectorReportsConnectErrors(t *testing.T) {
	connector := rodPersistentConnector{RequestPolicy: InteractiveRequestPolicy()}
	ctx := newBrowserTestContext(t, 10*time.Second)
	if _, err := connector.ConnectBrowser(ctx, "ws://127.0.0.1:1/devtools/browser/missing"); err == nil {
		t.Fatal("ConnectBrowser(unreachable) error = nil, want error")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := connector.ConnectBrowser(canceled, "ws://127.0.0.1:1/devtools/browser/missing"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ConnectBrowser(canceled) error = %v, want context.Canceled", err)
	}
}

func TestRodBrowserConnectionReportsMissingWorker(t *testing.T) {
	ctx := newBrowserTestContext(t, time.Second)
	connection := &rodBrowserConnection{}
	if err := connection.Ping(ctx); err == nil {
		t.Fatal("Ping(empty connection) error = nil, want error")
	}
	if err := connection.Close(ctx); err != nil {
		t.Fatalf("Close(empty connection) error = %v, want nil", err)
	}
	if err := connection.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect(empty connection) error = %v, want nil", err)
	}
}

func TestRodWorkerCloseWithoutBrowser(t *testing.T) {
	worker := &rodWorker{}
	if err := worker.Close(); err != nil {
		t.Fatalf("Close(empty worker) error = %v, want nil", err)
	}
}

func newRealBrowserConnection(t *testing.T, ctx context.Context) *rodBrowserConnection {
	t.Helper()
	dataDir := newBrowserTempDir(t)
	launcher := rodPersistentLauncher{}
	result, err := launcher.LaunchBrowser(ctx, LaunchRequest{
		DataDir:    dataDir,
		BrowserBin: resolveBrowserBin(t),
	})
	handleBrowserUnavailable(t, err)
	if err != nil {
		t.Fatalf("LaunchBrowser(real connection) error = %v, want nil", err)
	}
	connector := rodPersistentConnector{RequestPolicy: InteractiveRequestPolicy()}
	connection, err := connector.ConnectBrowser(ctx, result.DebugURL)
	if err != nil {
		t.Fatalf("ConnectBrowser(real connection) error = %v, want nil", err)
	}
	rodConnection, ok := connection.(*rodBrowserConnection)
	if !ok {
		t.Fatalf("ConnectBrowser(real connection) type = %T, want *rodBrowserConnection", connection)
	}
	rodConnection.worker.egressPolicy = egress.TestPolicy()
	t.Cleanup(func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = connection.Close(closeCtx)
	})
	return rodConnection
}
