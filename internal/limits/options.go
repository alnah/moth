package limits

import "time"

// MinLimit and MaxLimit bound the global result count, inclusive.
const (
	MinLimit = 1
	MaxLimit = 20
)

// Default root command limits.
const (
	DefaultTimeout      = 30 * time.Second
	DefaultLimit        = 10
	DefaultMaxBytes     = 25 * 1024 * 1024
	DefaultMaxTextBytes = 64 * 1024
	DefaultRetries      = 0
	DefaultRetryBase    = 500 * time.Millisecond
	DefaultRetryMax     = 5 * time.Second
)

// Options contains conservative global command limits. MaxTextBytes is the
// extracted-text ceiling of one item, filled from limits.max_text_bytes or
// --max-text-bytes; zero means unset, so consumers use DefaultMaxTextBytes.
type Options struct {
	Timeout      time.Duration // Timeout bounds one command.
	Limit        int           // Limit bounds provider-backed result lists.
	MaxBytes     int64         // MaxBytes bounds each downloaded body.
	MaxTextBytes int           // MaxTextBytes bounds extracted text; zero means unset.
	Retries      int           // Retries is the retry count for transient failures.
	RetryBase    time.Duration // RetryBase is the first retry delay.
	RetryMax     time.Duration // RetryMax caps the retry delay.
}

// DefaultOptions returns conservative global limits for CLI commands.
func DefaultOptions() Options {
	return Options{
		Timeout:   DefaultTimeout,
		Limit:     DefaultLimit,
		MaxBytes:  DefaultMaxBytes,
		Retries:   DefaultRetries,
		RetryBase: DefaultRetryBase,
		RetryMax:  DefaultRetryMax,
	}
}
