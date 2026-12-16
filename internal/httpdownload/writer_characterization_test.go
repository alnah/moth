package httpdownload_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/httpdownload"
	"github.com/alnah/skixx/internal/limits"
)

func TestDownloadToWriterCharacterizationStreamsBodyToWriter(t *testing.T) {
	const body = "%PDF-1.7\nstreamed body\n"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/paper.pdf" {
			t.Errorf("request path = %q, want /paper.pdf", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/pdf; charset=binary")
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write HTTP body: %v", err)
		}
	}))
	defer server.Close()

	writer := &recordingWriter{}
	got, err := newWriterDownloader(server.Client().Transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL:                 server.URL + "/paper.pdf",
		AllowedContentTypes: []string{"application/pdf"},
		MaxBytes:            64,
		Timeout:             time.Second,
	}, writer)
	if err != nil {
		t.Fatalf("DownloadToWriter(valid pdf) error = %v, want nil", err)
	}

	if got.URL != server.URL+"/paper.pdf" {
		t.Fatalf("DownloadToWriter(valid pdf) URL = %q, want request URL", got.URL)
	}
	if got.ContentType != "application/pdf" {
		t.Fatalf("DownloadToWriter(valid pdf) content type = %q, want application/pdf", got.ContentType)
	}
	if got.Bytes != nil {
		t.Fatalf("DownloadToWriter(valid pdf) Bytes = %v, want nil", got.Bytes)
	}
	if got.Timings.Connect < 0 || got.Timings.Transfer < 0 {
		t.Fatalf("DownloadToWriter(valid pdf) timings = %+v, want non-negative", got.Timings)
	}
	if writer.writes == 0 {
		t.Fatal("DownloadToWriter(valid pdf) wrote nothing, want streamed body")
	}
	if writer.buf.String() != body {
		t.Fatalf("DownloadToWriter(valid pdf) body = %q, want %q", writer.buf.String(), body)
	}
}

func TestDownloadToWriterCharacterizationLeavesDownloadBytesInMemory(t *testing.T) {
	const body = "memory and stream body"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write HTTP body: %v", err)
		}
	}))
	defer server.Close()

	downloader := newWriterDownloader(server.Client().Transport)
	request := httpdownload.Request{
		URL:                 server.URL,
		AllowedContentTypes: []string{"text/plain"},
		MaxBytes:            64,
		Timeout:             time.Second,
	}

	inMemory, err := downloader.Download(t.Context(), request)
	if err != nil {
		t.Fatalf("Download(memory) error = %v, want nil", err)
	}
	if inMemory.Bytes == nil {
		t.Fatal("Download(memory) Bytes = nil, want body bytes")
	}
	if string(inMemory.Bytes) != body {
		t.Fatalf("Download(memory) body = %q, want %q", inMemory.Bytes, body)
	}

	writer := &recordingWriter{}
	streamed, err := downloader.DownloadToWriter(t.Context(), request, writer)
	if err != nil {
		t.Fatalf("DownloadToWriter(stream) error = %v, want nil", err)
	}
	if streamed.Bytes != nil {
		t.Fatalf("DownloadToWriter(stream) Bytes = %v, want nil", streamed.Bytes)
	}
	if writer.buf.String() != body {
		t.Fatalf("DownloadToWriter(stream) body = %q, want %q", writer.buf.String(), body)
	}
}

func TestDownloadToWriterCharacterizationCopiesChunkedAndEmptyBodies(t *testing.T) {
	tests := []struct {
		name         string
		body         string
		contentLen   int64
		maxBytes     int64
		wantBody     string
		wantResponse bool
	}{
		{
			name:         "unknown content length",
			body:         "chunked body",
			contentLen:   -1,
			maxBytes:     64,
			wantBody:     "chunked body",
			wantResponse: true,
		},
		{
			name:         "empty body",
			body:         "",
			contentLen:   0,
			maxBytes:     0,
			wantBody:     "",
			wantResponse: true,
		},
		{
			name:         "exact byte limit",
			body:         "1234",
			contentLen:   4,
			maxBytes:     4,
			wantBody:     "1234",
			wantResponse: true,
		},
		{
			name:         "negative max uses default limit",
			body:         "small body",
			contentLen:   -1,
			maxBytes:     -1,
			wantBody:     "small body",
			wantResponse: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &trackingBody{reader: strings.NewReader(tt.body)}
			transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"text/plain"}},
					ContentLength: tt.contentLen,
					Body:          body,
				}, nil
			})
			writer := &recordingWriter{}

			got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
				URL:      "http://example.test/file",
				MaxBytes: tt.maxBytes,
			}, writer)
			if (err == nil) != tt.wantResponse {
				t.Fatalf("DownloadToWriter(%s) error = %v, wantResponse = %v", tt.name, err, tt.wantResponse)
			}
			if err != nil {
				return
			}
			if got.Bytes != nil {
				t.Fatalf("DownloadToWriter(%s) Bytes = %v, want nil", tt.name, got.Bytes)
			}
			if writer.buf.String() != tt.wantBody {
				t.Fatalf("DownloadToWriter(%s) body = %q, want %q", tt.name, writer.buf.String(), tt.wantBody)
			}
			if closes := body.closes.Load(); closes != 1 {
				t.Fatalf("DownloadToWriter(%s) body closes = %d, want 1", tt.name, closes)
			}
		})
	}
}

func TestDownloadToWriterCharacterizationRejectsBeforeWriting(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		contentType string
		contentLen  int64
		maxBytes    int64
		allowed     []string
		wantErr     error
	}{
		{
			name:        "non-2xx status",
			status:      http.StatusGone,
			contentType: "text/plain",
			contentLen:  5,
			maxBytes:    64,
			allowed:     []string{"text/plain"},
			wantErr:     httpdownload.ErrHTTPStatus,
		},
		{
			name:        "payload too large status",
			status:      http.StatusRequestEntityTooLarge,
			contentType: "text/plain",
			contentLen:  5,
			maxBytes:    64,
			allowed:     []string{"text/plain"},
			wantErr:     httpdownload.ErrFileTooLarge,
		},
		{
			name:        "status checked before content type",
			status:      http.StatusInternalServerError,
			contentType: "text/html",
			contentLen:  5,
			maxBytes:    64,
			allowed:     []string{"application/pdf"},
			wantErr:     httpdownload.ErrHTTPStatus,
		},
		{
			name:        "disallowed content type",
			status:      http.StatusOK,
			contentType: "text/html",
			contentLen:  5,
			maxBytes:    64,
			allowed:     []string{"application/pdf"},
			wantErr:     httpdownload.ErrUnsupportedContentType,
		},
		{
			name:        "content type checked before length",
			status:      http.StatusOK,
			contentType: "text/html",
			contentLen:  2048,
			maxBytes:    64,
			allowed:     []string{"application/pdf"},
			wantErr:     httpdownload.ErrUnsupportedContentType,
		},
		{
			name:        "declared content length over limit",
			status:      http.StatusOK,
			contentType: "audio/mpeg",
			contentLen:  2048,
			maxBytes:    1024,
			allowed:     []string{"audio/mpeg"},
			wantErr:     httpdownload.ErrFileTooLarge,
		},
		{
			name:        "default limit rejects declared content length",
			status:      http.StatusOK,
			contentType: "application/octet-stream",
			contentLen:  limits.DefaultMaxBytes + 1,
			maxBytes:    0,
			wantErr:     httpdownload.ErrFileTooLarge,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &trackingBody{reader: strings.NewReader("12345")}
			transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    tt.status,
					Header:        http.Header{"Content-Type": []string{tt.contentType}},
					ContentLength: tt.contentLen,
					Body:          body,
				}, nil
			})
			writer := &recordingWriter{}

			got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
				URL:                 "http://example.test/file",
				AllowedContentTypes: tt.allowed,
				MaxBytes:            tt.maxBytes,
			}, writer)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("DownloadToWriter(%s) error = %v, want %v", tt.name, err, tt.wantErr)
			}
			if !isZeroResponse(got) {
				t.Fatalf("DownloadToWriter(%s) response = %+v, want zero response", tt.name, got)
			}
			if writer.writes != 0 || writer.buf.Len() != 0 {
				t.Fatalf("DownloadToWriter(%s) writes = %d, len = %d, want no write", tt.name, writer.writes, writer.buf.Len())
			}
			if closes := body.closes.Load(); closes != 1 {
				t.Fatalf("DownloadToWriter(%s) body closes = %d, want 1", tt.name, closes)
			}
		})
	}
}

func TestDownloadToWriterCharacterizationRejectsStreamedBodyOverLimit(t *testing.T) {
	body := &trackingBody{reader: strings.NewReader("12345")}
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			ContentLength: -1,
			Body:          body,
		}, nil
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL:      "http://example.test/file",
		MaxBytes: 4,
	}, writer)
	if !errors.Is(err, httpdownload.ErrFileTooLarge) {
		t.Fatalf("DownloadToWriter(stream over max bytes) error = %v, want ErrFileTooLarge", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(stream over max bytes) response = %+v, want zero response", got)
	}
	if writer.buf.String() != "1234" {
		t.Fatalf("DownloadToWriter(stream over max bytes) body = %q, want bounded prefix %q", writer.buf.String(), "1234")
	}
	if closes := body.closes.Load(); closes != 1 {
		t.Fatalf("DownloadToWriter(stream over max bytes) body closes = %d, want 1", closes)
	}
}

func TestDownloadToWriterCharacterizationReturnsReadErrors(t *testing.T) {
	readFailure := errors.New("read failed")
	tests := []struct {
		name        string
		body        io.Reader
		contentLen  int64
		maxBytes    int64
		wantErr     error
		wantMessage string
		wantBody    string
	}{
		{
			name:        "read failure",
			body:        io.MultiReader(strings.NewReader("abc"), errReader{err: readFailure}),
			contentLen:  -1,
			maxBytes:    64,
			wantErr:     readFailure,
			wantMessage: "stream download body",
			wantBody:    "abc",
		},
		{
			name:        "truncated body",
			body:        io.MultiReader(strings.NewReader("part"), errReader{err: io.ErrUnexpectedEOF}),
			contentLen:  10,
			maxBytes:    64,
			wantErr:     io.ErrUnexpectedEOF,
			wantMessage: "stream download body",
			wantBody:    "part",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := &trackingBody{reader: tt.body}
			transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode:    http.StatusOK,
					Header:        http.Header{"Content-Type": []string{"text/plain"}},
					ContentLength: tt.contentLen,
					Body:          body,
				}, nil
			})
			writer := &recordingWriter{}

			got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
				URL:      "http://example.test/file",
				MaxBytes: tt.maxBytes,
			}, writer)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("DownloadToWriter(%s) error = %v, want %v", tt.name, err, tt.wantErr)
			}
			if errors.Is(err, httpdownload.ErrTimeout) {
				t.Fatalf("DownloadToWriter(%s) error = %v, must not wrap ErrTimeout", tt.name, err)
			}
			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Fatalf("DownloadToWriter(%s) error = %v, want message containing %q", tt.name, err, tt.wantMessage)
			}
			if !isZeroResponse(got) {
				t.Fatalf("DownloadToWriter(%s) response = %+v, want zero response", tt.name, got)
			}
			if writer.buf.String() != tt.wantBody {
				t.Fatalf("DownloadToWriter(%s) body = %q, want %q", tt.name, writer.buf.String(), tt.wantBody)
			}
			if closes := body.closes.Load(); closes != 1 {
				t.Fatalf("DownloadToWriter(%s) body closes = %d, want 1", tt.name, closes)
			}
		})
	}
}

func TestDownloadToWriterCharacterizationReturnsWriterErrorWithoutRetry(t *testing.T) {
	writeFailure := errors.New("write failed")
	body := &trackingBody{reader: strings.NewReader("abcdef")}
	var hits atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		hits.Add(1)
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			ContentLength: -1,
			Body:          body,
		}, nil
	})
	writer := &failingWriter{err: writeFailure}
	downloader := httpdownload.New(httpdownload.Options{
		HTTPClient: &http.Client{Transport: transport},
		Policy:     egress.TestPolicy(),
		Attempts:   3,
		RetryBase:  time.Millisecond,
		RetryMax:   2 * time.Millisecond,
	})

	got, err := downloader.DownloadToWriter(t.Context(), httpdownload.Request{
		URL:      "http://example.test/file",
		MaxBytes: 64,
	}, writer)
	if !errors.Is(err, writeFailure) {
		t.Fatalf("DownloadToWriter(writer error) error = %v, want %v", err, writeFailure)
	}
	if errors.Is(err, httpdownload.ErrTimeout) {
		t.Fatalf("DownloadToWriter(writer error) error = %v, must not wrap ErrTimeout", err)
	}
	if !strings.Contains(err.Error(), "stream download body") {
		t.Fatalf("DownloadToWriter(writer error) error = %v, want stream context", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(writer error) response = %+v, want zero response", got)
	}
	if hits.Load() != 1 {
		t.Fatalf("DownloadToWriter(writer error) HTTP attempts = %d, want 1", hits.Load())
	}
	if closes := body.closes.Load(); closes != 1 {
		t.Fatalf("DownloadToWriter(writer error) body closes = %d, want 1", closes)
	}
}

func TestDownloadToWriterCharacterizationIgnoresBodyCloseErrorOnSuccess(t *testing.T) {
	body := &trackingBody{reader: strings.NewReader("ok"), closeErr: errors.New("close failed")}
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			ContentLength: 2,
			Body:          body,
		}, nil
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL:      "http://example.test/file",
		MaxBytes: 16,
	}, writer)
	if err != nil {
		t.Fatalf("DownloadToWriter(close error) error = %v, want nil", err)
	}
	if writer.buf.String() != "ok" {
		t.Fatalf("DownloadToWriter(close error) body = %q, want %q", writer.buf.String(), "ok")
	}
	if got.Bytes != nil {
		t.Fatalf("DownloadToWriter(close error) Bytes = %v, want nil", got.Bytes)
	}
	if closes := body.closes.Load(); closes != 1 {
		t.Fatalf("DownloadToWriter(close error) body closes = %d, want 1", closes)
	}
}

func TestDownloadToWriterCharacterizationReturnsRequestError(t *testing.T) {
	requestFailure := errors.New("transport failed")
	var hits atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, requestFailure
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL:      "http://example.test/file",
		MaxBytes: 16,
	}, writer)
	if !errors.Is(err, requestFailure) {
		t.Fatalf("DownloadToWriter(transport error) error = %v, want %v", err, requestFailure)
	}
	if !strings.Contains(err.Error(), "download request") {
		t.Fatalf("DownloadToWriter(transport error) error = %v, want download request context", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(transport error) response = %+v, want zero response", got)
	}
	if writer.writes != 0 {
		t.Fatalf("DownloadToWriter(transport error) writes = %d, want 0", writer.writes)
	}
	if hits.Load() != 1 {
		t.Fatalf("DownloadToWriter(transport error) HTTP attempts = %d, want 1", hits.Load())
	}
}

func TestDownloadToWriterCharacterizationRejectsInvalidDestinationBeforeRequest(t *testing.T) {
	var hits atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("must not be called")
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL: "file:///etc/passwd",
	}, writer)
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf("DownloadToWriter(invalid URL) error = %v, want ErrBlockedDestination", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(invalid URL) response = %+v, want zero response", got)
	}
	if writer.writes != 0 {
		t.Fatalf("DownloadToWriter(invalid URL) writes = %d, want 0", writer.writes)
	}
	if hits.Load() != 0 {
		t.Fatalf("DownloadToWriter(invalid URL) HTTP attempts = %d, want 0", hits.Load())
	}
}

func TestDownloadToWriterCharacterizationHonorsCanceledContextBeforeRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var hits atomic.Int64
	transport := roundTripFunc(func(_ *http.Request) (*http.Response, error) {
		hits.Add(1)
		return nil, errors.New("must not be called")
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(ctx, httpdownload.Request{
		URL: "http://example.test/file",
	}, writer)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("DownloadToWriter(canceled context) error = %v, want context.Canceled", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(canceled context) response = %+v, want zero response", got)
	}
	if writer.writes != 0 {
		t.Fatalf("DownloadToWriter(canceled context) writes = %d, want 0", writer.writes)
	}
	if hits.Load() != 0 {
		t.Fatalf("DownloadToWriter(canceled context) HTTP attempts = %d, want 0", hits.Load())
	}
}

func TestDownloadToWriterCharacterizationStopsWhenContextCanceledMidStream(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	body := &contextBlockingBody{started: make(chan struct{})}
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body.ctx = request.Context()
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			ContentLength: -1,
			Body:          body,
		}, nil
	})
	writer := &recordingWriter{}
	downloader := newWriterDownloader(transport)

	type result struct {
		response httpdownload.Response
		err      error
	}
	results := make(chan result, 1)
	go func() {
		response, err := downloader.DownloadToWriter(ctx, httpdownload.Request{
			URL:      "http://example.test/file",
			MaxBytes: 64,
		}, writer)
		results <- result{response: response, err: err}
	}()

	select {
	case <-body.started:
	case <-time.After(5 * time.Second):
		t.Fatal("DownloadToWriter did not start reading body")
	}
	cancel()

	var got result
	select {
	case got = <-results:
	case <-time.After(5 * time.Second):
		t.Fatal("DownloadToWriter did not return after context cancellation")
	}
	if !errors.Is(got.err, context.Canceled) {
		t.Fatalf("DownloadToWriter(canceled mid-stream) error = %v, want context.Canceled", got.err)
	}
	if errors.Is(got.err, httpdownload.ErrTimeout) {
		t.Fatalf("DownloadToWriter(canceled mid-stream) error = %v, must not wrap ErrTimeout", got.err)
	}
	if !isZeroResponse(got.response) {
		t.Fatalf("DownloadToWriter(canceled mid-stream) response = %+v, want zero response", got.response)
	}
	if writer.writes != 0 {
		t.Fatalf("DownloadToWriter(canceled mid-stream) writes = %d, want 0", writer.writes)
	}
	if closes := body.closes.Load(); closes != 1 {
		t.Fatalf("DownloadToWriter(canceled mid-stream) body closes = %d, want 1", closes)
	}
}

func TestDownloadToWriterCharacterizationMapsStreamDeadlineToTimeout(t *testing.T) {
	body := &contextBlockingBody{started: make(chan struct{})}
	transport := roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body.ctx = request.Context()
		return &http.Response{
			StatusCode:    http.StatusOK,
			Header:        http.Header{"Content-Type": []string{"text/plain"}},
			ContentLength: -1,
			Body:          body,
		}, nil
	})
	writer := &recordingWriter{}

	got, err := newWriterDownloader(transport).DownloadToWriter(t.Context(), httpdownload.Request{
		URL:      "http://example.test/file",
		MaxBytes: 64,
		Timeout:  10 * time.Millisecond,
	}, writer)
	if !errors.Is(err, httpdownload.ErrTimeout) {
		t.Fatalf("DownloadToWriter(stream timeout) error = %v, want ErrTimeout", err)
	}
	if !strings.Contains(err.Error(), "stream download body") {
		t.Fatalf("DownloadToWriter(stream timeout) error = %v, want stream context", err)
	}
	if !isZeroResponse(got) {
		t.Fatalf("DownloadToWriter(stream timeout) response = %+v, want zero response", got)
	}
	if writer.writes != 0 {
		t.Fatalf("DownloadToWriter(stream timeout) writes = %d, want 0", writer.writes)
	}
	if closes := body.closes.Load(); closes != 1 {
		t.Fatalf("DownloadToWriter(stream timeout) body closes = %d, want 1", closes)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func newWriterDownloader(transport http.RoundTripper) *httpdownload.Downloader {
	return httpdownload.New(httpdownload.Options{
		HTTPClient: &http.Client{Transport: transport},
		Policy:     egress.TestPolicy(),
	})
}

func isZeroResponse(response httpdownload.Response) bool {
	return response.URL == "" &&
		response.ContentType == "" &&
		response.Bytes == nil &&
		response.Timings.Connect == 0 &&
		response.Timings.Transfer == 0
}

type recordingWriter struct {
	buf    bytes.Buffer
	writes int
}

func (writer *recordingWriter) Write(p []byte) (int, error) {
	writer.writes++
	return writer.buf.Write(p)
}

type failingWriter struct {
	err error
}

func (writer *failingWriter) Write(_ []byte) (int, error) {
	return 0, writer.err
}

type trackingBody struct {
	reader   io.Reader
	closeErr error
	closes   atomic.Int64
}

func (body *trackingBody) Read(p []byte) (int, error) {
	return body.reader.Read(p)
}

func (body *trackingBody) Close() error {
	body.closes.Add(1)
	return body.closeErr
}

type errReader struct {
	err error
}

func (reader errReader) Read(_ []byte) (int, error) {
	return 0, reader.err
}

type contextBlockingBody struct {
	ctx     context.Context
	started chan struct{}
	start   sync.Once
	closes  atomic.Int64
}

func (body *contextBlockingBody) Read(_ []byte) (int, error) {
	body.start.Do(func() {
		close(body.started)
	})
	<-body.ctx.Done()
	return 0, body.ctx.Err()
}

func (body *contextBlockingBody) Close() error {
	body.closes.Add(1)
	return nil
}
