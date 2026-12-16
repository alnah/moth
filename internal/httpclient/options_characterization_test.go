package httpclient_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/httpclient"
)

func TestOptionsCharacterizeDefaultOptions(t *testing.T) {
	options := httpclient.DefaultOptions()

	if options.HTTPClient != http.DefaultClient {
		t.Fatalf("default HTTP client = %p, want http.DefaultClient %p", options.HTTPClient, http.DefaultClient)
	}
	if options.Attempts != 3 {
		t.Fatalf("default attempts = %d, want 3", options.Attempts)
	}
	if options.RetryBase != 500*time.Millisecond {
		t.Fatalf("default retry base = %s, want 500ms", options.RetryBase)
	}
	if options.RetryFactor != 2 {
		t.Fatalf("default retry factor = %g, want 2", options.RetryFactor)
	}
	if options.RetryMax != 8*time.Second {
		t.Fatalf("default retry max = %s, want 8s", options.RetryMax)
	}
	if options.Jitter == nil {
		t.Fatal("default jitter = nil, want default jitter")
	}
	if options.Sleeper == nil {
		t.Fatal("default sleeper = nil, want timer sleeper")
	}
	if options.MaxRetryBodyBytes != 1<<20 {
		t.Fatalf("default max retry body bytes = %d, want 1 MiB", options.MaxRetryBodyBytes)
	}
}

func TestOptionsCharacterizeNewUsesDefaultsForZeroOptions(t *testing.T) {
	transport := newSequenceTransport(
		retryAfterZeroResponse(http.StatusInternalServerError, "first"),
		retryAfterZeroResponse(http.StatusBadGateway, "second"),
		retryAfterZeroResponse(http.StatusServiceUnavailable, "third"),
	)
	originalClient := http.DefaultClient
	http.DefaultClient = &http.Client{Transport: transport}
	t.Cleanup(func() {
		http.DefaultClient = originalClient
	})

	client := httpclient.New(httpclient.Options{})
	if client == nil {
		t.Fatal("new client = nil, want client")
	}

	resp, err := client.Do(newGETRequest(t, "https://api.example.test/defaults"))
	if err != nil {
		t.Fatalf("do with zero options: %v", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatalf("close response body: %v", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want final retryable response 503", resp.StatusCode)
	}
	if got := readBody(t, resp.Body); got != "third" {
		t.Fatalf("body = %q, want final response body", got)
	}
	if transport.calls() != 3 {
		t.Fatalf("round trips = %d, want default attempt limit 3", transport.calls())
	}
}

func TestOptionsCharacterizeNonPositiveAndNilOverridesKeepDefaults(t *testing.T) {
	cases := []struct {
		name    string
		options httpclient.Options
	}{
		{
			name:    "zero values",
			options: httpclient.Options{},
		},
		{
			name: "negative values",
			options: httpclient.Options{
				Attempts:          -1,
				RetryBase:         -time.Second,
				RetryFactor:       -1,
				RetryMax:          -time.Second,
				MaxRetryBodyBytes: -1,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sleeper := newFakeSleeper()
			transport := newSequenceTransport(
				response(http.StatusInternalServerError, "first"),
				response(http.StatusBadGateway, "second"),
				response(http.StatusServiceUnavailable, "third"),
			)
			options := tc.options
			options.HTTPClient = &http.Client{Transport: transport}
			options.Jitter = httpclient.NoJitter
			options.Sleeper = sleeper

			client := httpclient.New(options)
			resp, err := client.Do(newGETRequest(t, "https://api.example.test/default-fields"))
			if err != nil {
				t.Fatalf("do request: %v", err)
			}
			defer func() {
				if closeErr := resp.Body.Close(); closeErr != nil {
					t.Fatalf("close response body: %v", closeErr)
				}
			}()

			if resp.StatusCode != http.StatusServiceUnavailable {
				t.Fatalf("status = %d, want final retryable response 503", resp.StatusCode)
			}
			if transport.calls() != 3 {
				t.Fatalf("round trips = %d, want default attempt limit 3", transport.calls())
			}
			assertRetryDelays(t, sleeper, []time.Duration{
				500 * time.Millisecond,
				time.Second,
			})
		})
	}
}

func TestOptionsCharacterizePositiveRetryOverrides(t *testing.T) {
	sleeper := newFakeSleeper()
	transport := newSequenceTransport(
		response(http.StatusInternalServerError, "first"),
		response(http.StatusInternalServerError, "second"),
		response(http.StatusInternalServerError, "third"),
		response(http.StatusInternalServerError, "fourth"),
	)
	client := httpclient.New(httpclient.Options{
		HTTPClient:        &http.Client{Transport: transport},
		Attempts:          4,
		RetryBase:         10 * time.Millisecond,
		RetryFactor:       3,
		RetryMax:          50 * time.Millisecond,
		Jitter:            httpclient.NoJitter,
		Sleeper:           sleeper,
		MaxRetryBodyBytes: 8,
	})

	resp, err := client.Do(newGETRequest(t, "https://api.example.test/overrides"))
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer func() {
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatalf("close response body: %v", closeErr)
		}
	}()

	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d, want final retryable response 500", resp.StatusCode)
	}
	if got := readBody(t, resp.Body); got != "fourth" {
		t.Fatalf("body = %q, want final response body", got)
	}
	if transport.calls() != 4 {
		t.Fatalf("round trips = %d, want 4", transport.calls())
	}
	assertRetryDelays(t, sleeper, []time.Duration{
		10 * time.Millisecond,
		30 * time.Millisecond,
		50 * time.Millisecond,
	})
}

func TestOptionsCharacterizeNilJitterUsesBoundedDefault(t *testing.T) {
	const delay = 100 * time.Millisecond
	for range 100 {
		sleeper := newFakeSleeper()
		transport := newSequenceTransport(
			response(http.StatusInternalServerError, "temporary failure"),
			response(http.StatusOK, "ok"),
		)
		client := httpclient.New(httpclient.Options{
			HTTPClient:  &http.Client{Transport: transport},
			Attempts:    2,
			RetryBase:   delay,
			RetryFactor: 2,
			RetryMax:    time.Second,
			Sleeper:     sleeper,
		})

		resp, err := client.Do(newGETRequest(t, "https://api.example.test/default-jitter"))
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatalf("close response body: %v", closeErr)
		}

		delays := sleeper.delays()
		if len(delays) != 1 {
			t.Fatalf("retry delays = %v, want one delay", delays)
		}
		if delays[0] < delay/2 || delays[0] > delay {
			t.Fatalf("default jitter delay = %s, want within [%s, %s]", delays[0], delay/2, delay)
		}
	}
}

func TestOptionsCharacterizeCustomJitterReplacesDefault(t *testing.T) {
	sleeper := newFakeSleeper()
	transport := newSequenceTransport(
		response(http.StatusInternalServerError, "temporary failure"),
		response(http.StatusOK, "ok"),
	)
	client := httpclient.New(httpclient.Options{
		HTTPClient:  &http.Client{Transport: transport},
		Attempts:    2,
		RetryBase:   100 * time.Millisecond,
		RetryFactor: 2,
		RetryMax:    time.Second,
		Jitter: func(delay time.Duration) time.Duration {
			return delay / 4
		},
		Sleeper: sleeper,
	})

	resp, err := client.Do(newGETRequest(t, "https://api.example.test/custom-jitter"))
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Fatalf("close response body: %v", closeErr)
	}

	assertRetryDelays(t, sleeper, []time.Duration{25 * time.Millisecond})
}

func TestOptionsCharacterizeSleeperOverrideReceivesDelays(t *testing.T) {
	sleeper := newFakeSleeper()
	transport := newSequenceTransport(
		response(http.StatusInternalServerError, "temporary failure"),
		response(http.StatusOK, "ok"),
	)
	client := httpclient.New(httpclient.Options{
		HTTPClient:  &http.Client{Transport: transport},
		Attempts:    2,
		RetryBase:   75 * time.Millisecond,
		RetryFactor: 2,
		RetryMax:    time.Second,
		Jitter:      httpclient.NoJitter,
		Sleeper:     sleeper,
	})

	resp, err := client.Do(newGETRequest(t, "https://api.example.test/custom-sleeper"))
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	if closeErr := resp.Body.Close(); closeErr != nil {
		t.Fatalf("close response body: %v", closeErr)
	}

	assertRetryDelays(t, sleeper, []time.Duration{75 * time.Millisecond})
}

func TestOptionsCharacterizeSleeperErrorStopsRetry(t *testing.T) {
	sleeperErr := errors.New("sleep interrupted")
	sleeper := &failingSleeper{err: sleeperErr}
	transport := newSequenceTransport(
		response(http.StatusInternalServerError, "temporary failure"),
		response(http.StatusOK, "must not retry"),
	)
	client := httpclient.New(httpclient.Options{
		HTTPClient: &http.Client{Transport: transport},
		Attempts:   2,
		RetryBase:  time.Millisecond,
		Jitter:     httpclient.NoJitter,
		Sleeper:    sleeper,
	})

	resp, err := client.Do(newGETRequest(t, "https://api.example.test/sleeper-error"))
	if resp != nil {
		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Fatalf("close unexpected response body: %v", closeErr)
			}
		}()
	}
	if err == nil {
		t.Fatal("do request with failing sleeper error = nil, want wrapped sleeper error")
	}
	if !errors.Is(err, sleeperErr) {
		t.Fatalf("do request error = %v, want wrapped sleeper error", err)
	}
	if transport.calls() != 1 {
		t.Fatalf("round trips = %d, want no retry after sleeper failure", transport.calls())
	}
}

func TestOptionsCharacterizeHTTPClientOverrideAndTimeout(t *testing.T) {
	t.Run("timeout sets request deadline", func(t *testing.T) {
		var hasDeadline bool
		var deadline time.Time
		transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			deadline, hasDeadline = req.Context().Deadline()
			return response(http.StatusOK, "ok").httpResponse(req), nil
		})
		before := time.Now()
		client := httpclient.New(httpclient.Options{
			HTTPClient: &http.Client{
				Transport: transport,
				Timeout:   5 * time.Second,
			},
		})

		resp, err := client.Do(newGETRequest(t, "https://api.example.test/timeout"))
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		after := time.Now()
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatalf("close response body: %v", closeErr)
		}

		if !hasDeadline {
			t.Fatal("request deadline = none, want deadline from HTTP client timeout")
		}
		if !deadline.After(before) {
			t.Fatalf("request deadline = %s, want after %s", deadline, before)
		}
		if deadline.After(after.Add(5 * time.Second)) {
			t.Fatalf("request deadline = %s, want within timeout after %s", deadline, after)
		}
	})

	t.Run("zero timeout leaves deadline unset", func(t *testing.T) {
		var hasDeadline bool
		transport := roundTripFunc(func(req *http.Request) (*http.Response, error) {
			_, hasDeadline = req.Context().Deadline()
			return response(http.StatusOK, "ok").httpResponse(req), nil
		})
		client := httpclient.New(httpclient.Options{
			HTTPClient: &http.Client{Transport: transport},
		})

		resp, err := client.Do(newGETRequest(t, "https://api.example.test/no-timeout"))
		if err != nil {
			t.Fatalf("do request: %v", err)
		}
		if closeErr := resp.Body.Close(); closeErr != nil {
			t.Fatalf("close response body: %v", closeErr)
		}

		if hasDeadline {
			t.Fatal("request deadline = set, want none for zero HTTP client timeout")
		}
	})
}

func TestOptionsCharacterizeMaxRetryBodyBytesDefaultsAndOverrides(t *testing.T) {
	cases := []struct {
		name       string
		configured int64
		wantBytes  int64
		bodyBytes  int64
	}{
		{name: "zero uses default", configured: 0, wantBytes: 1 << 20, bodyBytes: 2 << 20},
		{name: "negative uses default", configured: -1, wantBytes: 1 << 20, bodyBytes: 2 << 20},
		{name: "positive overrides", configured: 16, wantBytes: 16, bodyBytes: 1024},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			retryBody := &countingReadCloser{remaining: tc.bodyBytes}
			sleeper := newFakeSleeper()
			transport := newSequenceTransport(
				responseWithBody(http.StatusInternalServerError, retryBody),
				response(http.StatusOK, "ok"),
			)
			client := httpclient.New(httpclient.Options{
				HTTPClient:        &http.Client{Transport: transport},
				Attempts:          2,
				RetryBase:         time.Millisecond,
				Jitter:            httpclient.NoJitter,
				Sleeper:           sleeper,
				MaxRetryBodyBytes: tc.configured,
			})

			resp, err := client.Do(newGETRequest(t, "https://api.example.test/retry-body"))
			if err != nil {
				t.Fatalf("do request: %v", err)
			}
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Fatalf("close response body: %v", closeErr)
			}

			if retryBody.bytesRead != tc.wantBytes {
				t.Fatalf("retry body bytes read = %d, want %d", retryBody.bytesRead, tc.wantBytes)
			}
			if !retryBody.closed {
				t.Fatal("retry response body was not closed before retry")
			}
			if transport.calls() != 2 {
				t.Fatalf("round trips = %d, want retry after draining body", transport.calls())
			}
		})
	}
}

func retryAfterZeroResponse(status int, body string) responseFixture {
	fixture := response(status, body)
	fixture.header.Set("Retry-After", "0")
	return fixture
}

type failingSleeper struct {
	err error
}

func (sleeper *failingSleeper) Sleep(context.Context, time.Duration) error {
	return sleeper.err
}
