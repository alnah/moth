package httpclient

import (
	"context"
	"net/http"
	"time"
)

// Sleeper waits for retry delays and can be replaced by tests.
type Sleeper interface {
	Sleep(ctx context.Context, delay time.Duration) error
}

// Jitter adjusts a retry delay before sleeping.
type Jitter func(delay time.Duration) time.Duration

// Options configures a retrying HTTP client.
type Options struct {
	HTTPClient        *http.Client  // HTTPClient sends each attempt; nil uses http.DefaultClient.
	Attempts          int           // Attempts is the total number of tries; non-positive uses the default.
	RetryBase         time.Duration // RetryBase is the first retry delay; non-positive uses the default.
	RetryFactor       float64       // RetryFactor multiplies each retry delay; non-positive uses the default.
	RetryMax          time.Duration // RetryMax caps each retry delay; non-positive uses the default.
	Jitter            Jitter        // Jitter adjusts each retry delay; nil uses the default.
	Sleeper           Sleeper       // Sleeper waits between attempts; nil uses a timer.
	MaxRetryBodyBytes int64         // MaxRetryBodyBytes bounds drained retry bodies; non-positive uses the default.
}

// DefaultOptions returns the standard retry policy for outbound HTTP calls.
func DefaultOptions() Options {
	return Options{
		HTTPClient:        http.DefaultClient,
		Attempts:          defaultAttempts,
		RetryBase:         defaultRetryBase,
		RetryFactor:       defaultRetryFactor,
		RetryMax:          defaultRetryMax,
		Jitter:            defaultJitter,
		Sleeper:           timerSleeper{},
		MaxRetryBodyBytes: defaultMaxRetryBodyBytes,
	}
}

// New creates a client using defaults for unset options.
func New(options Options) *Client {
	defaults := DefaultOptions()
	merged := mergeOptions(defaults, options)

	return &Client{
		httpClient: merged.HTTPClient,
		policy: retryPolicy{
			attempts:          merged.Attempts,
			base:              merged.RetryBase,
			factor:            merged.RetryFactor,
			max:               merged.RetryMax,
			jitter:            merged.Jitter,
			maxRetryBodyBytes: merged.MaxRetryBodyBytes,
		},
		sleeper: merged.Sleeper,
	}
}

func mergeOptions(defaults Options, options Options) Options {
	if options.HTTPClient != nil {
		defaults.HTTPClient = options.HTTPClient
	}
	if options.Attempts > 0 {
		defaults.Attempts = options.Attempts
	}
	if options.RetryBase > 0 {
		defaults.RetryBase = options.RetryBase
	}
	if options.RetryFactor > 0 {
		defaults.RetryFactor = options.RetryFactor
	}
	if options.RetryMax > 0 {
		defaults.RetryMax = options.RetryMax
	}
	if options.Jitter != nil {
		defaults.Jitter = options.Jitter
	}
	if options.Sleeper != nil {
		defaults.Sleeper = options.Sleeper
	}
	if options.MaxRetryBodyBytes > 0 {
		defaults.MaxRetryBodyBytes = options.MaxRetryBodyBytes
	}

	return defaults
}
