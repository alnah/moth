package httpdownload

import "time"

// Timings records the measured phases of one download.
// Connect covers request send through response headers, Transfer covers the
// bounded body stream, and both stay zero when the download fails earlier.
type Timings struct {
	Connect  time.Duration // Connect is the time from request send to response headers.
	Transfer time.Duration // Transfer is the time spent streaming the body to the writer.
}
