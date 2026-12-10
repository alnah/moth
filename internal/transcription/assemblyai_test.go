package transcription_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/alnah/moth/internal/httpclient"
	"github.com/alnah/moth/internal/transcription"
)

const (
	assemblyAITestAPIKey       = "assemblyai-test-key"
	assemblyAITestAudio        = "fake assemblyai audio"
	assemblyAITestModel        = "assemblyai-stt-3-7"
	assemblyAITestUploadURL    = "https://cdn.assemblyai.test/upload/abc123"
	assemblyAITestTranscriptID = "transcript-abc123"
	assemblyAISubmitPath       = "/v2/transcript"
	assemblyAIPollPath         = assemblyAISubmitPath + "/" + assemblyAITestTranscriptID
)

const (
	assemblyAIUploadResponse   = `{"upload_url":"` + assemblyAITestUploadURL + `"}`
	assemblyAISubmitResponse   = `{"id":"` + assemblyAITestTranscriptID + `","status":"queued"}`
	assemblyAIProcessingResult = `{"id":"` + assemblyAITestTranscriptID + `","status":"processing"}`
	assemblyAIQueuedResult     = `{"id":"` + assemblyAITestTranscriptID + `","status":"queued"}`
	assemblyAICompletedBasic   = `{"id":"` + assemblyAITestTranscriptID + `","status":"completed","text":"bonjour"}`
)

// Compile-time contract: AssemblyAI must be swappable with the other providers.
var _ transcription.Transcriber = (*transcription.AssemblyAIClient)(nil)

func TestAssemblyAITranscribeRequiresAPIKeyBeforeAnyRequest(t *testing.T) {
	server, recorder := newAssemblyAIServer(t, func(w http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected HTTP request without api key")
		writeAssemblyAIJSON(t, w, `{}`)
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	client.APIKey = ""

	_, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err == nil {
		t.Fatal("Transcribe error = nil, want missing api key error")
	}
	if !strings.Contains(strings.ToLower(err.Error()), "api key") {
		t.Fatalf("Transcribe error = %q, want explicit api key message", err)
	}
	if requests := recorder.all(); len(requests) != 0 {
		t.Fatalf("http requests = %d, want 0 before api key validation", len(requests))
	}
}

func TestAssemblyAIUploadsRawAudioBytes(t *testing.T) {
	server, recorder := newAssemblyAIServer(t, assemblyAIHappyHandler(t))

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	result, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	uploads := recorder.matching(http.MethodPost, "/v2/upload")
	if len(uploads) != 1 {
		t.Fatalf("upload requests = %d, want 1", len(uploads))
	}
	if got := string(uploads[0].body); got != assemblyAITestAudio {
		t.Fatalf("upload body = %q, want raw audio %q", got, assemblyAITestAudio)
	}
	assertAssemblyAIAuthorization(t, recorder.all())
	if result.Text != "bonjour" {
		t.Fatalf("result text = %q, want %q", result.Text, "bonjour")
	}
}

func TestAssemblyAISubmitsJobWithoutPII(t *testing.T) {
	server, recorder := newAssemblyAIServer(t, assemblyAIHappyHandler(t))

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	result, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	submissions := recorder.matching(http.MethodPost, assemblyAISubmitPath)
	if len(submissions) != 1 {
		t.Fatalf("submit requests = %d, want 1", len(submissions))
	}
	payload := decodeAssemblyAISubmit(t, submissions[0].body)
	if payload.AudioURL != assemblyAITestUploadURL {
		t.Fatalf("submit audio_url = %q, want upload url %q", payload.AudioURL, assemblyAITestUploadURL)
	}
	if !slices.Equal(payload.SpeechModels, []string{assemblyAITestModel}) {
		t.Fatalf("submit speech_models = %#v, want [%q]", payload.SpeechModels, assemblyAITestModel)
	}
	assertAssemblyAIKeysAbsent(t, submissions[0].body,
		"speaker_labels",
		"speech_understanding",
		"redact_pii",
		"redact_pii_policies",
		"redact_pii_sub",
		"redact_pii_audio",
		"redact_pii_return_unredacted",
	)
	if got := result.Metadata["model"]; got != assemblyAITestModel {
		t.Fatalf("metadata model = %#v, want default %q", got, assemblyAITestModel)
	}
}

func TestAssemblyAIPollsTranscriptUntilCompleted(t *testing.T) {
	var polls atomic.Int32
	var clockCalls atomic.Int32
	server, recorder := newAssemblyAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/upload":
			writeAssemblyAIJSON(t, w, assemblyAIUploadResponse)
		case r.Method == http.MethodPost && r.URL.Path == assemblyAISubmitPath:
			writeAssemblyAIJSON(t, w, assemblyAISubmitResponse)
		case r.Method == http.MethodGet && r.URL.Path == assemblyAIPollPath:
			switch polls.Add(1) {
			case 1:
				writeAssemblyAIJSON(t, w, assemblyAIQueuedResult)
			case 2:
				writeAssemblyAIJSON(t, w, assemblyAIProcessingResult)
			default:
				writeAssemblyAIJSON(t, w,
					`{"id":"`+assemblyAITestTranscriptID+`","status":"completed","text":"bonjour tout le monde"}`)
			}
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	client.PollInterval = time.Millisecond
	client.Clock = func() time.Time {
		clockCalls.Add(1)
		return time.Date(2026, time.December, 10, 20, 0, 0, 0, time.UTC)
	}

	result, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	if result.Text != "bonjour tout le monde" {
		t.Fatalf("result text = %q, want %q", result.Text, "bonjour tout le monde")
	}
	if got := polls.Load(); got != 3 {
		t.Fatalf("poll requests = %d, want 3 queued, processing, completed", got)
	}
	if got := len(recorder.matching(http.MethodGet, assemblyAIPollPath)); got != 3 {
		t.Fatalf("GET %s requests = %d, want 3", assemblyAIPollPath, got)
	}
	if clockCalls.Load() == 0 {
		t.Fatal("injected clock calls = 0, want polling to use the injected clock")
	}
}

func TestAssemblyAITranscribeReturnsProviderErrorStatus(t *testing.T) {
	server, _ := newAssemblyAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/upload":
			writeAssemblyAIJSON(t, w, assemblyAIUploadResponse)
		case r.Method == http.MethodPost && r.URL.Path == assemblyAISubmitPath:
			writeAssemblyAIJSON(t, w, assemblyAISubmitResponse)
		case r.Method == http.MethodGet && r.URL.Path == assemblyAIPollPath:
			writeAssemblyAIJSON(t, w,
				`{"id":"`+assemblyAITestTranscriptID+`","status":"error","error":"audio file is too short"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	_, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err == nil {
		t.Fatal("Transcribe error = nil, want provider error status")
	}
	if !strings.Contains(err.Error(), "audio file is too short") {
		t.Fatalf("Transcribe error = %q, want provider error detail", err)
	}
	if !strings.Contains(strings.ToLower(err.Error()), "assemblyai") {
		t.Fatalf("Transcribe error = %q, want assemblyai provider context", err)
	}
	if strings.Contains(err.Error(), assemblyAITestAPIKey) {
		t.Fatalf("Transcribe error = %q, want api key redacted", err)
	}
}

func TestAssemblyAIHandlesTooManyRequests(t *testing.T) {
	t.Run("honors retry after then succeeds", testAssemblyAIRetriesAfterRateLimit)
	t.Run("does not leak api key on error", testAssemblyAIRateLimitErrorHidesAPIKey)
}

func testAssemblyAIRetriesAfterRateLimit(t *testing.T) {
	t.Helper()

	var submissions atomic.Int32
	sleeper := &recordingSleeper{}
	server, recorder := newAssemblyAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/upload":
			writeAssemblyAIJSON(t, w, assemblyAIUploadResponse)
		case r.Method == http.MethodPost && r.URL.Path == assemblyAISubmitPath:
			if submissions.Add(1) == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				writeAssemblyAIJSON(t, w, `{"error":"rate limited"}`)
				return
			}
			writeAssemblyAIJSON(t, w, assemblyAISubmitResponse)
		case r.Method == http.MethodGet && r.URL.Path == assemblyAIPollPath:
			writeAssemblyAIJSON(t, w, assemblyAICompletedBasic)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{
		Attempts: 2,
		Sleeper:  sleeper,
		Jitter:   httpclient.NoJitter,
	})
	result, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil after retry", err)
	}

	if got := submissions.Load(); got != 2 {
		t.Fatalf("submit attempts = %d, want 2", got)
	}
	if got := sleeper.slept(); !slices.Equal(got, []time.Duration{time.Second}) {
		t.Fatalf("retry delays = %v, want [1s] from Retry-After", got)
	}
	if got := len(recorder.matching(http.MethodPost, assemblyAISubmitPath)); got != 2 {
		t.Fatalf("recorded submit attempts = %d, want 2 (rate limited then successful)", got)
	}
	if result.Text != "bonjour" {
		t.Fatalf("result text = %q, want %q", result.Text, "bonjour")
	}
}

func testAssemblyAIRateLimitErrorHidesAPIKey(t *testing.T) {
	t.Helper()

	server, _ := newAssemblyAIServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && r.URL.Path == "/v2/upload" {
			writeAssemblyAIJSON(t, w, assemblyAIUploadResponse)
			return
		}
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
		writeAssemblyAIJSON(t, w, `{"error":"rate limited"}`)
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{
		Attempts: 2,
		Sleeper:  &recordingSleeper{},
		Jitter:   httpclient.NoJitter,
	})
	_, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err == nil {
		t.Fatal("Transcribe error = nil, want rate limited error")
	}
	if strings.Contains(err.Error(), assemblyAITestAPIKey) {
		t.Fatalf("Transcribe error = %q, want api key redacted", err)
	}
}

func TestAssemblyAITranscribeHonorsContextDeadline(t *testing.T) {
	server, _ := newAssemblyAIServer(t, func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	_, err := client.Transcribe(ctx, assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Transcribe error = %v, want context.DeadlineExceeded", err)
	}
}

func TestAssemblyAIMapsTextAndUtterances(t *testing.T) {
	completed := `{"id":"` + assemblyAITestTranscriptID +
		`","status":"completed","text":"bonjour tout le monde","utterances":[` +
		`{"start":1000,"end":2500,"text":"bonjour","speaker":"A","confidence":0.99},` +
		`{"start":2500,"end":4000,"text":"tout le monde","speaker":"B","confidence":0.98}]}`
	server, _ := newAssemblyAIServer(t, assemblyAIHappyHandlerWithResult(t, completed))

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	result, err := client.Transcribe(context.Background(), assemblyAITestRequest(writeAssemblyAIAudioFile(t)))
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	if result.Text != "bonjour tout le monde" {
		t.Fatalf("result text = %q, want %q", result.Text, "bonjour tout le monde")
	}
	wantSegments := []transcription.Segment{
		{Start: time.Second, End: 2500 * time.Millisecond, Text: "bonjour", Speaker: "A"},
		{Start: 2500 * time.Millisecond, End: 4 * time.Second, Text: "tout le monde", Speaker: "B"},
	}
	if diff := cmp.Diff(wantSegments, result.Segments); diff != "" {
		t.Fatalf("segments mismatch (-want +got):\n%s", diff)
	}
}

func TestAssemblyAIRequestsSpeakerAddOns(t *testing.T) {
	t.Run("diarization", func(t *testing.T) {
		server, recorder := newAssemblyAIServer(t, assemblyAIHappyHandler(t))

		client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
		request := assemblyAITestRequest(writeAssemblyAIAudioFile(t))
		request.Features = transcription.Features{Diarization: true}
		if _, err := client.Transcribe(context.Background(), request); err != nil {
			t.Fatalf("Transcribe error = %v, want nil", err)
		}

		payload := assemblyAISubmittedPayload(t, recorder)
		if !payload.SpeakerLabels {
			t.Fatalf("submit speaker_labels = false, want true with diarization")
		}
		assertAssemblyAIKeysAbsent(t, assemblyAISubmittedBody(t, recorder), "speech_understanding")
	})

	t.Run("speaker identification", func(t *testing.T) {
		server, recorder := newAssemblyAIServer(t, assemblyAIHappyHandler(t))

		client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
		request := assemblyAITestRequest(writeAssemblyAIAudioFile(t))
		request.Features = transcription.Features{
			Diarization:  true,
			SpeakerNames: []string{"Alice", "Bob"},
		}
		if _, err := client.Transcribe(context.Background(), request); err != nil {
			t.Fatalf("Transcribe error = %v, want nil", err)
		}

		payload := assemblyAISubmittedPayload(t, recorder)
		if !payload.SpeakerLabels {
			t.Fatalf("submit speaker_labels = false, want true with speaker identification")
		}
		identification := payload.SpeechUnderstanding.Request.SpeakerIdentification
		if identification.SpeakerType != "name" {
			t.Fatalf("speaker_type = %q, want %q", identification.SpeakerType, "name")
		}
		if !slices.Equal(identification.KnownValues, []string{"Alice", "Bob"}) {
			t.Fatalf("known_values = %#v, want [Alice Bob]", identification.KnownValues)
		}
	})
}

func TestAssemblyAIMapsMetadata(t *testing.T) {
	completed := `{"id":"` + assemblyAITestTranscriptID + `","status":"completed","text":"bonjour",` +
		`"language_code":"fr","audio_duration":212.5}`
	server, recorder := newAssemblyAIServer(t, assemblyAIHappyHandlerWithResult(t, completed))

	client := newAssemblyAITestClient(server.URL, httpclient.Options{Attempts: 1})
	request := assemblyAITestRequest(writeAssemblyAIAudioFile(t))
	request.Model = "assemblyai-stt-3-5"
	request.Features = transcription.Features{
		Diarization:  true,
		SpeakerNames: []string{"Alice", "Bob"},
	}
	result, err := client.Transcribe(context.Background(), request)
	if err != nil {
		t.Fatalf("Transcribe error = %v, want nil", err)
	}

	wantMetadata := map[string]any{
		"provider":               "assemblyai",
		"model":                  "assemblyai-stt-3-5",
		"language_code":          "fr",
		"audio_duration":         212.5,
		"speaker_labels":         true,
		"speaker_identification": true,
	}
	if diff := cmp.Diff(wantMetadata, result.Metadata); diff != "" {
		t.Fatalf("metadata mismatch (-want +got):\n%s", diff)
	}
	payload := assemblyAISubmittedPayload(t, recorder)
	if !slices.Equal(payload.SpeechModels, []string{"assemblyai-stt-3-5"}) {
		t.Fatalf("submit speech_models = %#v, want [assemblyai-stt-3-5]", payload.SpeechModels)
	}
}

func TestAssemblyAICapabilities(t *testing.T) {
	client := newAssemblyAITestClient("http://127.0.0.1:1", httpclient.Options{Attempts: 1})

	want := transcription.Capabilities{Diarization: true, SpeakerIdentification: true}
	if diff := cmp.Diff(want, client.Capabilities()); diff != "" {
		t.Fatalf("capabilities mismatch (-want +got):\n%s", diff)
	}
}

func assemblyAITestRequest(filePath string) transcription.Request {
	return transcription.Request{
		FilePath: filePath,
		Provider: transcription.ProviderAssemblyAI,
	}
}

func newAssemblyAITestClient(baseURL string, options httpclient.Options) *transcription.AssemblyAIClient {
	return &transcription.AssemblyAIClient{
		APIKey:           assemblyAITestAPIKey,
		BaseURL:          baseURL,
		HTTP:             httpclient.New(options),
		Clock:            time.Now,
		PollInterval:     time.Millisecond,
		MaxAudioBytes:    1 << 20,
		MaxResponseBytes: 1 << 20,
	}
}

func writeAssemblyAIAudioFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sample.mp3")
	if err := os.WriteFile(path, []byte(assemblyAITestAudio), 0o600); err != nil {
		t.Fatalf("write assemblyai audio: %v", err)
	}

	return path
}

func assemblyAIHappyHandler(t *testing.T) http.HandlerFunc {
	t.Helper()

	return assemblyAIHappyHandlerWithResult(t, assemblyAICompletedBasic)
}

func assemblyAIHappyHandlerWithResult(t *testing.T, completed string) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v2/upload":
			writeAssemblyAIJSON(t, w, assemblyAIUploadResponse)
		case r.Method == http.MethodPost && r.URL.Path == assemblyAISubmitPath:
			writeAssemblyAIJSON(t, w, assemblyAISubmitResponse)
		case r.Method == http.MethodGet && r.URL.Path == assemblyAIPollPath:
			writeAssemblyAIJSON(t, w, completed)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}
}

func assemblyAISubmittedPayload(t *testing.T, recorder *assemblyAIRecorder) assemblyAISubmitPayload {
	t.Helper()

	return decodeAssemblyAISubmit(t, assemblyAISubmittedBody(t, recorder))
}

func assemblyAISubmittedBody(t *testing.T, recorder *assemblyAIRecorder) []byte {
	t.Helper()

	submissions := recorder.matching(http.MethodPost, assemblyAISubmitPath)
	if len(submissions) != 1 {
		t.Fatalf("submit requests = %d, want 1", len(submissions))
	}

	return submissions[0].body
}

type assemblyAISubmitPayload struct {
	AudioURL            string   `json:"audio_url"`
	SpeechModels        []string `json:"speech_models"`
	SpeakerLabels       bool     `json:"speaker_labels"`
	SpeechUnderstanding struct {
		Request struct {
			SpeakerIdentification struct {
				SpeakerType string   `json:"speaker_type"`
				KnownValues []string `json:"known_values"`
			} `json:"speaker_identification"`
		} `json:"request"`
	} `json:"speech_understanding"`
}

func decodeAssemblyAISubmit(t *testing.T, body []byte) assemblyAISubmitPayload {
	t.Helper()

	var payload assemblyAISubmitPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode submit payload %q: %v", body, err)
	}

	return payload
}

func assertAssemblyAIKeysAbsent(t *testing.T, body []byte, keys ...string) {
	t.Helper()

	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		t.Fatalf("decode submit payload %q: %v", body, err)
	}
	for _, key := range keys {
		if _, found := payload[key]; found {
			t.Errorf("submit payload contains %q, want absent: %s", key, body)
		}
	}
	if strings.Contains(string(body), "redact_pii") {
		t.Errorf("submit payload mentions PII redaction: %s", body)
	}
}

func assertAssemblyAIAuthorization(t *testing.T, requests []assemblyAIRequest) {
	t.Helper()

	for _, request := range requests {
		if got := request.header.Get("Authorization"); got != assemblyAITestAPIKey {
			t.Fatalf(
				"%s %s Authorization = %q, want raw api key without Bearer prefix",
				request.method,
				request.path,
				got,
			)
		}
	}
}

type assemblyAIRequest struct {
	method string
	path   string
	header http.Header
	body   []byte
}

type assemblyAIRecorder struct {
	mu       sync.Mutex
	requests []assemblyAIRequest
}

func (recorder *assemblyAIRecorder) record(t *testing.T, r *http.Request) {
	t.Helper()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Errorf("read %s %s body: %v", r.Method, r.URL.Path, err)
	}
	recorder.mu.Lock()
	defer recorder.mu.Unlock()
	recorder.requests = append(recorder.requests, assemblyAIRequest{
		method: r.Method,
		path:   r.URL.Path,
		header: r.Header.Clone(),
		body:   body,
	})
}

func (recorder *assemblyAIRecorder) all() []assemblyAIRequest {
	recorder.mu.Lock()
	defer recorder.mu.Unlock()

	return slices.Clone(recorder.requests)
}

func (recorder *assemblyAIRecorder) matching(method, path string) []assemblyAIRequest {
	var matched []assemblyAIRequest
	for _, request := range recorder.all() {
		if request.method == method && request.path == path {
			matched = append(matched, request)
		}
	}

	return matched
}

func newAssemblyAIServer(t *testing.T, respond http.HandlerFunc) (*httptest.Server, *assemblyAIRecorder) {
	t.Helper()

	recorder := &assemblyAIRecorder{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		recorder.record(t, r)
		respond(w, r)
	}))
	t.Cleanup(server.Close)

	return server, recorder
}

func writeAssemblyAIJSON(t *testing.T, w http.ResponseWriter, body string) {
	t.Helper()

	w.Header().Set("Content-Type", "application/json")
	if _, err := io.WriteString(w, body); err != nil {
		t.Errorf("write response: %v", err)
	}
}

type recordingSleeper struct {
	mu     sync.Mutex
	delays []time.Duration
}

func (sleeper *recordingSleeper) Sleep(_ context.Context, delay time.Duration) error {
	sleeper.mu.Lock()
	defer sleeper.mu.Unlock()
	sleeper.delays = append(sleeper.delays, delay)

	return nil
}

func (sleeper *recordingSleeper) slept() []time.Duration {
	sleeper.mu.Lock()
	defer sleeper.mu.Unlock()

	return slices.Clone(sleeper.delays)
}
