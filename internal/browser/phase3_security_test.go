package browser

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestRodWorkerResponseMetadataBlocksIPv4LoopbackWithoutRequest(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	worker := &rodWorker{}
	_, err := worker.ResponseMetadata(context.Background(), ResponseMetadataRequest{URL: server.URL})
	if err == nil {
		t.Fatal("ResponseMetadata(IPv4 loopback) error = nil, want blocked destination")
	}
	if hits.Load() != 0 {
		t.Fatalf("ResponseMetadata(IPv4 loopback) server hits = %d, want 0", hits.Load())
	}
}

func TestRodWorkerResponseMetadataBlocksIPv6LoopbackWithoutRequest(t *testing.T) {
	var hits atomic.Int64
	server := newBrowserIPv6LoopbackServer(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	worker := &rodWorker{}
	_, err := worker.ResponseMetadata(context.Background(), ResponseMetadataRequest{URL: server.URL})
	if err == nil {
		t.Fatal("ResponseMetadata(IPv6 loopback) error = nil, want blocked destination")
	}
	if hits.Load() != 0 {
		t.Fatalf("ResponseMetadata(IPv6 loopback) server hits = %d, want 0", hits.Load())
	}
}

func TestRodWorkerResponseMetadataLoopbackHonorsCanceledContext(t *testing.T) {
	var hits atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	worker := &rodWorker{}
	_, err := worker.ResponseMetadata(ctx, ResponseMetadataRequest{URL: server.URL})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ResponseMetadata(canceled loopback) error = %v, want context.Canceled", err)
	}
	if hits.Load() != 0 {
		t.Fatalf("ResponseMetadata(canceled loopback) server hits = %d, want 0", hits.Load())
	}
}

func newBrowserIPv6LoopbackServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()

	listener, err := net.Listen("tcp6", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	server := httptest.NewUnstartedServer(handler)
	server.Listener = listener
	server.Start()
	return server
}
