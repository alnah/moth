package transcription

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/alnah/skixx/internal/httpclient"
)

func TestAssemblyAIClientDefaults(t *testing.T) {
	client := &AssemblyAIClient{}

	if got := client.resolvedBaseURL(); got != defaultAssemblyAIBaseURL {
		t.Fatalf("resolvedBaseURL() = %q, want %q", got, defaultAssemblyAIBaseURL)
	}
	if got := client.resolvedHTTPClient(); got == nil {
		t.Fatal("resolvedHTTPClient() = nil, want default client")
	}
	now := time.Now()
	if got := client.now(); got.Before(now) || got.After(time.Now().Add(time.Second)) {
		t.Fatalf("now() = %s, want current time", got)
	}
	if got := client.pollInterval(); got != defaultAssemblyAIPollInterval {
		t.Fatalf("pollInterval() = %s, want %s", got, defaultAssemblyAIPollInterval)
	}
	if got := client.maxAudioBytes(); got != defaultAssemblyAIMaxAudioBytes {
		t.Fatalf("maxAudioBytes() = %d, want %d", got, defaultAssemblyAIMaxAudioBytes)
	}
	if got := client.maxResponseBytes(); got != defaultAssemblyAIMaxResponseBytes {
		t.Fatalf("maxResponseBytes() = %d, want %d", got, defaultAssemblyAIMaxResponseBytes)
	}
}

func TestAssemblyAIClientExplicitSettingsWin(t *testing.T) {
	fixedNow := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	customHTTP := httpclient.New(httpclient.Options{Attempts: 1})
	client := &AssemblyAIClient{
		BaseURL:          " https://assemblyai.test/ ",
		HTTP:             customHTTP,
		Clock:            func() time.Time { return fixedNow },
		PollInterval:     10 * time.Millisecond,
		MaxAudioBytes:    1024,
		MaxResponseBytes: 2048,
	}

	if got := client.resolvedBaseURL(); got != "https://assemblyai.test" {
		t.Fatalf("resolvedBaseURL() = %q, want trimmed explicit URL", got)
	}
	if got := client.resolvedHTTPClient(); got != customHTTP {
		t.Fatalf("resolvedHTTPClient() = %p, want explicit client %p", got, customHTTP)
	}
	if got := client.now(); !got.Equal(fixedNow) {
		t.Fatalf("now() = %s, want %s", got, fixedNow)
	}
	if got := client.pollInterval(); got != 10*time.Millisecond {
		t.Fatalf("pollInterval() = %s, want 10ms", got)
	}
	if got := client.maxAudioBytes(); got != 1024 {
		t.Fatalf("maxAudioBytes() = %d, want 1024", got)
	}
	if got := client.maxResponseBytes(); got != 2048 {
		t.Fatalf("maxResponseBytes() = %d, want 2048", got)
	}
}

func TestAssemblyAIDecodeResponseRejectsInvalidJSON(t *testing.T) {
	client := &AssemblyAIClient{}
	response := &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(`{"status":`)),
	}

	var transcript assemblyAITranscript
	err := client.decodeResponse(response, &transcript)
	if err == nil {
		t.Fatal("decodeResponse error = nil, want decode error")
	}
	if !strings.Contains(err.Error(), "decode response") {
		t.Fatalf("decodeResponse error = %v, want substring %q", err, "decode response")
	}
}

func TestAssemblyAITruncateDetail(t *testing.T) {
	t.Run("short detail unchanged", func(t *testing.T) {
		detail := strings.Repeat("a", assemblyAIErrorBodyMax)

		if got := assemblyAITruncateDetail(detail); got != detail {
			t.Fatalf("truncate = %q, want unchanged %q", got, detail)
		}
	})

	t.Run("long detail bounded", func(t *testing.T) {
		detail := strings.Repeat("b", assemblyAIErrorBodyMax+32)

		got := assemblyAITruncateDetail(detail)
		if len(got) != assemblyAIErrorBodyMax {
			t.Fatalf("truncate length = %d, want %d", len(got), assemblyAIErrorBodyMax)
		}
		if got != detail[:assemblyAIErrorBodyMax] {
			t.Fatalf("truncate = %q, want bounded prefix", got)
		}
	})

	t.Run("split rune dropped", func(t *testing.T) {
		detail := strings.Repeat("a", assemblyAIErrorBodyMax-1) + "é" + strings.Repeat("c", 8)

		got := assemblyAITruncateDetail(detail)
		if !utf8.ValidString(got) {
			t.Fatalf("truncate = %q, want valid UTF-8", got)
		}
		if len(got) != assemblyAIErrorBodyMax-1 {
			t.Fatalf("truncate length = %d, want %d", len(got), assemblyAIErrorBodyMax-1)
		}
	})
}

func TestRedactAPIKey(t *testing.T) {
	t.Run("empty key leaves text", func(t *testing.T) {
		if got := redactAPIKey("provider detail", ""); got != "provider detail" {
			t.Fatalf("redactAPIKey() = %q, want unchanged text", got)
		}
	})

	t.Run("present key replaced", func(t *testing.T) {
		if got := redactAPIKey("failed with secret-key here", "secret-key"); got != "failed with [redacted] here" {
			t.Fatalf("redactAPIKey() = %q, want redacted text", got)
		}
	})
}

func TestAssemblyAIWaitForNextPollHonorsDeadline(t *testing.T) {
	deadline := time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)
	client := &AssemblyAIClient{
		Clock:        func() time.Time { return deadline },
		PollInterval: time.Hour,
	}
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	err := client.waitForNextPoll(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waitForNextPoll error = %v, want wrapped %v", err, context.DeadlineExceeded)
	}
}

func TestAssemblyAIWaitForNextPollStopsOnCancellation(t *testing.T) {
	client := &AssemblyAIClient{PollInterval: time.Hour}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := client.waitForNextPoll(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("waitForNextPoll error = %v, want wrapped %v", err, context.Canceled)
	}
}
