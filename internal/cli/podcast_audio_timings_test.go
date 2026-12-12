package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alnah/moth/internal/egress"
	"github.com/alnah/moth/internal/podcast"
)

const (
	// podcastAudioAuditBaseline is the pre-regression duration of the 5.7 MB
	// podcast audio download recorded by the audit.
	podcastAudioAuditBaseline = 6300 * time.Millisecond
	// podcastAudioRegressionRatio is the largest tolerated regression against
	// the audit baseline before the guard fails.
	podcastAudioRegressionRatio = 0.20
	// podcastAudioLocalCeiling is the audit ceiling for a local 5.7 MB fixture.
	podcastAudioLocalCeiling = 7 * time.Second
)

// TestPodcastAudioLocal5700KBBudget requires a 5.7 MB local download to finish
// inside the audit ceiling, to transfer the body once, and to report the
// transfer phase so a slow copy cannot hide behind the total duration.
func TestPodcastAudioLocal5700KBBudget(t *testing.T) {
	const size = 5700 * 1024
	fixture := newPodcastAudioTimingFixture(t, size)
	counter := &podcastAudioBodyCounter{}

	elapsed, document := runPodcastAudioWithRealDownloader(
		t,
		fixture,
		fixture.countingClient(counter),
		size,
	)
	if elapsed > podcastAudioLocalCeiling {
		t.Fatalf("local 5.7 MB podcast audio took %v, want at most %v", elapsed, podcastAudioLocalCeiling)
	}
	assertPodcastAudioSingleTransfer(t, fixture, counter, size)

	timings := podcastAudioTimings(t, document)
	if transfer := podcastAudioPhase(t, timings, "transfer"); transfer <= 0 {
		t.Fatalf("metadata.timings.transfer = %v, want measured enclosure transfer", transfer)
	}
}

// TestPodcastAudioReportsDownloadPhaseTimings requires the podcast audio result
// to expose resolve, connect, transfer, and commit durations, so a regression
// can be attributed to one phase instead of the whole command.
func TestPodcastAudioReportsDownloadPhaseTimings(t *testing.T) {
	const size = 5700 * 1024
	fixture := newPodcastAudioTimingFixture(t, size)

	_, document := runPodcastAudioWithRealDownloader(t, fixture, fixture.server.Client(), size)
	timings := podcastAudioTimings(t, document)
	for _, phase := range []string{"resolve", "connect", "transfer", "commit"} {
		if duration := podcastAudioPhase(t, timings, phase); duration < 0 {
			t.Fatalf("metadata.timings.%s = %v, want a non-negative duration", phase, duration)
		}
	}
	if duration := podcastAudioPhase(t, timings, "resolve"); duration <= 0 {
		t.Fatalf("metadata.timings.resolve = %v, want measured feed resolution", duration)
	}
	if duration := podcastAudioPhase(t, timings, "transfer"); duration <= 0 {
		t.Fatalf("metadata.timings.transfer = %v, want measured enclosure transfer", duration)
	}
}

// TestPodcastAudioReadsEnclosureOnce requires one enclosure request and at most
// one end-of-body read. A retry, a copied buffer, or a second read after EOF
// fails the contract even when the downloaded bytes are correct.
func TestPodcastAudioReadsEnclosureOnce(t *testing.T) {
	const size = 256 * 1024
	fixture := newPodcastAudioTimingFixture(t, size)
	counter := &podcastAudioBodyCounter{}

	_, document := runPodcastAudioWithRealDownloader(
		t,
		fixture,
		fixture.countingClient(counter),
		size,
	)
	assertPodcastAudioSingleTransfer(t, fixture, counter, size)

	timings := podcastAudioTimings(t, document)
	if transfer := podcastAudioPhase(t, timings, "transfer"); transfer <= 0 {
		t.Fatalf("metadata.timings.transfer = %v, want measured enclosure transfer", transfer)
	}
}

// TestPodcastAudioLocal5700KBRegressionGuard requires a local 5.7 MB download
// to stay inside the 7 s ceiling and inside a 20 % regression over the audit
// baseline. The transfer phase must be reported, otherwise the guard cannot
// distinguish a slow transfer from a slow resolve or commit.
func TestPodcastAudioLocal5700KBRegressionGuard(t *testing.T) {
	const size = 5700 * 1024
	budget := time.Duration(float64(podcastAudioAuditBaseline) * (1 + podcastAudioRegressionRatio))

	fixture := newPodcastAudioTimingFixture(t, size)
	elapsed, document := runPodcastAudioWithRealDownloader(t, fixture, fixture.server.Client(), size)
	if elapsed > podcastAudioLocalCeiling {
		t.Fatalf("local 5.7 MB podcast audio took %v, want at most %v", elapsed, podcastAudioLocalCeiling)
	}

	timings := podcastAudioTimings(t, document)
	transfer := podcastAudioPhase(t, timings, "transfer")
	if transfer <= 0 {
		t.Fatalf("metadata.timings.transfer = %v, want measured enclosure transfer", transfer)
	}
	if transfer > budget {
		t.Fatalf(
			"metadata.timings.transfer = %v, over 20%% regression budget %v from %v baseline",
			transfer,
			budget,
			podcastAudioAuditBaseline,
		)
	}
}

// podcastAudioFixture serves one RSS feed and one bounded enclosure while
// counting the audio requests and bytes it actually sends.
type podcastAudioFixture struct {
	server        *httptest.Server
	audioRequests atomic.Int64
	audioBytes    atomic.Int64
}

func newPodcastAudioTimingFixture(t *testing.T, size int) *podcastAudioFixture {
	t.Helper()

	body := bytes.Repeat([]byte("a"), size)
	fixture := &podcastAudioFixture{}
	fixture.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/feed.xml":
			w.Header().Set("Content-Type", "application/rss+xml")
			_, _ = fmt.Fprintf(
				w,
				`<rss version="2.0"><channel><title>Show</title><item>`+
					`<title>Episode</title><guid>episode-17</guid>`+
					`<enclosure url="http://%s/audio.mp3" type="audio/mpeg" length="%d" />`+
					`</item></channel></rss>`,
				r.Host,
				size,
			)
		case "/audio.mp3":
			fixture.audioRequests.Add(1)
			w.Header().Set("Content-Type", "audio/mpeg")
			w.Header().Set("Content-Length", strconv.Itoa(size))
			written, _ := w.Write(body)
			fixture.audioBytes.Add(int64(written))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(fixture.server.Close)

	return fixture
}

// countingClient wraps the enclosure response body so the test can count reads
// without changing the production downloader.
func (fixture *podcastAudioFixture) countingClient(counter *podcastAudioBodyCounter) *http.Client {
	client := *fixture.server.Client()
	base := client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	client.Transport = podcastAudioCountingTransport{base: base, counter: counter}

	return &client
}

// runPodcastAudioWithRealDownloader executes the command against the fixture
// through the production podcast downloader and returns the command duration
// with its decoded content pack.
func runPodcastAudioWithRealDownloader(
	t *testing.T,
	fixture *podcastAudioFixture,
	client *http.Client,
	size int,
) (time.Duration, providerArtifactPack) {
	t.Helper()

	harness := newCommandHarness()
	harness.deps.PodcastAudio = podcast.NewAudioDownloader(podcast.AudioDownloaderConfig{
		HTTPClient: client,
		Policy:     egress.TestPolicy(),
	})

	directory := t.TempDir()
	audioPath := filepath.Join(directory, "episode-17.mp3")
	documentPath := filepath.Join(directory, "episode-17.json")

	started := time.Now()
	stdout, stderr, err := harness.execute(
		"podcast", "audio", fixture.server.URL+"/feed.xml", "episode-17",
		"--output-file", audioPath,
		"--output", documentPath,
		"--max-bytes", strconv.Itoa(size),
	)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("execute podcast audio: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for artifact output", stdout)
	}

	info, statErr := os.Stat(audioPath)
	if statErr != nil {
		t.Fatalf("stat downloaded audio %q: %v", audioPath, statErr)
	}
	if info.Size() != int64(size) {
		t.Fatalf("downloaded audio size = %d, want %d", info.Size(), size)
	}

	payload, readErr := os.ReadFile(documentPath) //nolint:gosec // Test reads a path under t.TempDir().
	if readErr != nil {
		t.Fatalf("read podcast audio document %q: %v", documentPath, readErr)
	}

	return elapsed, decodeProviderArtifactPack(t, string(payload))
}

// assertPodcastAudioSingleTransfer requires one enclosure request, one body
// transfer, and at most one end-of-body read.
func assertPodcastAudioSingleTransfer(
	t *testing.T,
	fixture *podcastAudioFixture,
	counter *podcastAudioBodyCounter,
	size int,
) {
	t.Helper()

	if got := fixture.audioRequests.Load(); got != 1 {
		t.Fatalf("audio requests = %d, want 1", got)
	}
	if got := fixture.audioBytes.Load(); got != int64(size) {
		t.Fatalf("server sent %d audio bytes, want %d", got, size)
	}

	eofReads, readBytes := counter.snapshot()
	if readBytes != int64(size) {
		t.Fatalf("client read %d audio bytes, want %d", readBytes, size)
	}
	if eofReads > 1 {
		t.Fatalf("audio body read after EOF %d times, want at most 1: second read is a double read", eofReads)
	}
}

// podcastAudioBodyCounter records enclosure reads and counts end-of-body reads.
type podcastAudioBodyCounter struct {
	mutex    sync.Mutex
	eofReads int
	bytes    int64
}

func (counter *podcastAudioBodyCounter) record(read int, err error) {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	counter.bytes += int64(read)
	if read == 0 && errors.Is(err, io.EOF) {
		counter.eofReads++
	}
}

func (counter *podcastAudioBodyCounter) snapshot() (int, int64) {
	counter.mutex.Lock()
	defer counter.mutex.Unlock()

	return counter.eofReads, counter.bytes
}

// podcastAudioCountingTransport wraps only the enclosure response body, so feed
// reads stay out of the transfer assertions.
type podcastAudioCountingTransport struct {
	base    http.RoundTripper
	counter *podcastAudioBodyCounter
}

func (transport podcastAudioCountingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := transport.base.RoundTrip(request)
	if err != nil {
		return nil, err
	}
	if request.URL.Path == "/audio.mp3" {
		response.Body = &podcastAudioCountingBody{ReadCloser: response.Body, counter: transport.counter}
	}

	return response, nil
}

type podcastAudioCountingBody struct {
	io.ReadCloser
	counter *podcastAudioBodyCounter
}

func (body *podcastAudioCountingBody) Read(buffer []byte) (int, error) {
	read, err := body.ReadCloser.Read(buffer)
	body.counter.record(read, err)

	return read, err
}

// podcastAudioTimings returns the timing object of the single audio item.
func podcastAudioTimings(t *testing.T, document providerArtifactPack) map[string]any {
	t.Helper()

	if len(document.Items) != 1 {
		t.Fatalf("podcast audio item count = %d, want 1", len(document.Items))
	}
	raw, found := document.Items[0].Metadata["timings"]
	if !found {
		t.Fatal("podcast audio metadata.timings missing, want resolve, connect, transfer, and commit phases")
	}
	timings, ok := raw.(map[string]any)
	if !ok {
		t.Fatalf("podcast audio metadata.timings = %T, want object", raw)
	}

	return timings
}

// podcastAudioPhase decodes one phase duration, accepting either a JSON number
// of nanoseconds or a Go duration string.
func podcastAudioPhase(t *testing.T, timings map[string]any, phase string) time.Duration {
	t.Helper()

	raw, found := timings[phase]
	if !found {
		t.Fatalf("podcast audio metadata.timings.%s missing", phase)
	}
	switch value := raw.(type) {
	case float64:
		return time.Duration(value)
	case string:
		duration, err := time.ParseDuration(value)
		if err != nil {
			t.Fatalf("podcast audio metadata.timings.%s = %q, want duration", phase, value)
		}
		return duration
	default:
		t.Fatalf("podcast audio metadata.timings.%s = %T, want duration", phase, raw)
		return 0
	}
}
