package httpdownload

import "time"

// Timings records the measured phases of one successful download.
// Connect spans the whole request call, including any retry attempt and backoff
// configured on the client, and Transfer spans the bounded body stream. Both
// stay zero on failure, because a failed download returns no response.
type Timings struct {
	Connect  time.Duration // Connect is the time from request send to response headers.
	Transfer time.Duration // Transfer is the time spent streaming the body to the writer.
}
