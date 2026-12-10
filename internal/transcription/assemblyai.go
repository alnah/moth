package transcription

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/alnah/moth/internal/httpclient"
)

const (
	defaultAssemblyAIBaseURL      = "https://api.assemblyai.com"
	defaultAssemblyAIModel        = "assemblyai-stt-3-7"
	defaultAssemblyAIPollInterval = 3 * time.Second

	defaultAssemblyAIMaxAudioBytes    int64 = 2_200_000_000
	defaultAssemblyAIMaxResponseBytes int64 = 16 << 20
	assemblyAIErrorBodyMax                  = 4096
)

// AssemblyAIClient transcribes audio through the AssemblyAI API.
//
// The zero value is usable: it reads no key, targets the public API, and polls
// every three seconds. Transcribe validates the API key before touching the
// filesystem or the network.
type AssemblyAIClient struct {
	//nolint:gosec // The API key is required public configuration supplied by the caller.
	APIKey           string
	BaseURL          string
	HTTP             *httpclient.Client
	Clock            func() time.Time
	PollInterval     time.Duration
	MaxAudioBytes    int64
	MaxResponseBytes int64
}

// Transcribe uploads the audio file, submits a transcript job, polls until it
// completes, and maps the result. It returns an error before any request when
// the API key is empty, and preserves context cancellation in returned errors.
func (client *AssemblyAIClient) Transcribe(ctx context.Context, request Request) (Result, error) {
	apiKey := strings.TrimSpace(client.APIKey)
	if apiKey == "" {
		return Result{}, fmt.Errorf("assemblyai transcription: api key is required")
	}

	model := request.Model
	if model == "" {
		model = defaultAssemblyAIModel
	}

	uploadURL, err := client.uploadAudio(ctx, apiKey, request.FilePath)
	if err != nil {
		return Result{}, err
	}

	transcriptID, err := client.submitTranscript(ctx, apiKey, assemblyAISubmitRequest{
		AudioURL:            uploadURL,
		SpeechModels:        []string{model},
		LanguageCode:        request.Language,
		SpeakerLabels:       assemblyAIWantsSpeakerLabels(request.Features),
		SpeechUnderstanding: assemblyAIUnderstanding(request.Features),
	})
	if err != nil {
		return Result{}, err
	}

	transcript, err := client.pollTranscript(ctx, apiKey, transcriptID)
	if err != nil {
		return Result{}, err
	}

	return assemblyAIResult(model, request.Features, transcript), nil
}

// Capabilities reports that AssemblyAI supports diarization and speaker
// identification.
func (client *AssemblyAIClient) Capabilities() Capabilities {
	return Capabilities{Diarization: true, SpeakerIdentification: true}
}

func (client *AssemblyAIClient) uploadAudio(
	ctx context.Context,
	apiKey string,
	filePath string,
) (string, error) {
	info, err := os.Stat(filePath)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: stat audio file: %w", err)
	}
	maxAudioBytes := client.maxAudioBytes()
	if info.Size() >= maxAudioBytes {
		return "", fmt.Errorf(
			"assemblyai transcription: audio file %q must be under %d bytes",
			filePath,
			maxAudioBytes,
		)
	}

	//nolint:gosec // The caller intentionally selects the local audio file to upload.
	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: open audio file: %w", err)
	}
	defer func() { _ = file.Close() }()

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		client.resolvedBaseURL()+"/v2/upload",
		file,
	)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: build upload request: %w", err)
	}
	req.ContentLength = info.Size()
	req.GetBody = func() (io.ReadCloser, error) {
		//nolint:gosec // The caller intentionally selects the local audio file to upload.
		return os.Open(filePath)
	}
	assemblyAISetAuth(req, apiKey)
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Accept", "application/json")

	resp, err := client.resolvedHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription upload: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !assemblyAISuccessStatus(resp.StatusCode) {
		return "", assemblyAIResponseError(resp, apiKey)
	}

	var response assemblyAIUploadResponse
	if err := client.decodeResponse(resp, &response); err != nil {
		return "", err
	}
	if response.UploadURL == "" {
		return "", fmt.Errorf("assemblyai transcription: upload response is missing upload_url")
	}

	return response.UploadURL, nil
}

func (client *AssemblyAIClient) submitTranscript(
	ctx context.Context,
	apiKey string,
	payload assemblyAISubmitRequest,
) (string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: encode submit payload: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		client.resolvedBaseURL()+"/v2/transcript",
		bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: build submit request: %w", err)
	}
	assemblyAISetAuth(req, apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := client.resolvedHTTPClient().Do(req)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription submit: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !assemblyAISuccessStatus(resp.StatusCode) {
		return "", assemblyAIResponseError(resp, apiKey)
	}

	var response assemblyAISubmitResponse
	if err := client.decodeResponse(resp, &response); err != nil {
		return "", err
	}
	if response.ID == "" {
		return "", fmt.Errorf("assemblyai transcription: submit response is missing transcript id")
	}

	return response.ID, nil
}

func (client *AssemblyAIClient) pollTranscript(
	ctx context.Context,
	apiKey string,
	transcriptID string,
) (assemblyAITranscript, error) {
	for {
		transcript, err := client.fetchTranscript(ctx, apiKey, transcriptID)
		if err != nil {
			return assemblyAITranscript{}, err
		}

		switch transcript.Status {
		case assemblyAIStatusCompleted:
			return transcript, nil
		case assemblyAIStatusError:
			return assemblyAITranscript{}, assemblyAITranscriptError(transcript, apiKey)
		case assemblyAIStatusQueued, assemblyAIStatusProcessing:
			if err := client.waitForNextPoll(ctx); err != nil {
				return assemblyAITranscript{}, err
			}
		default:
			return assemblyAITranscript{}, fmt.Errorf(
				"assemblyai transcription: unexpected transcript status %q",
				transcript.Status,
			)
		}
	}
}

func (client *AssemblyAIClient) fetchTranscript(
	ctx context.Context,
	apiKey string,
	transcriptID string,
) (assemblyAITranscript, error) {
	endpoint := client.resolvedBaseURL() + "/v2/transcript/" + url.PathEscape(transcriptID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, http.NoBody)
	if err != nil {
		return assemblyAITranscript{}, fmt.Errorf("assemblyai transcription: build poll request: %w", err)
	}
	assemblyAISetAuth(req, apiKey)
	req.Header.Set("Accept", "application/json")

	resp, err := client.resolvedHTTPClient().Do(req)
	if err != nil {
		return assemblyAITranscript{}, fmt.Errorf("assemblyai transcription poll: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !assemblyAISuccessStatus(resp.StatusCode) {
		return assemblyAITranscript{}, assemblyAIResponseError(resp, apiKey)
	}

	var transcript assemblyAITranscript
	if err := client.decodeResponse(resp, &transcript); err != nil {
		return assemblyAITranscript{}, err
	}

	return transcript, nil
}

// waitForNextPoll sleeps one poll interval and stops early when the context ends.
// It checks the injected clock against the context deadline before sleeping.
func (client *AssemblyAIClient) waitForNextPoll(ctx context.Context) error {
	now := client.now()
	if deadline, found := ctx.Deadline(); found && !now.Before(deadline) {
		return fmt.Errorf("assemblyai transcription: poll wait: %w", context.DeadlineExceeded)
	}

	timer := time.NewTimer(client.pollInterval())
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("assemblyai transcription: poll wait: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}

func (client *AssemblyAIClient) decodeResponse(resp *http.Response, target any) error {
	body, err := io.ReadAll(io.LimitReader(resp.Body, client.maxResponseBytes()))
	if err != nil {
		return fmt.Errorf("assemblyai transcription: read response: %w", err)
	}
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("assemblyai transcription: decode response: %w", err)
	}

	return nil
}

func (client *AssemblyAIClient) resolvedBaseURL() string {
	baseURL := strings.TrimRight(strings.TrimSpace(client.BaseURL), "/")
	if baseURL == "" {
		return defaultAssemblyAIBaseURL
	}

	return baseURL
}

func (client *AssemblyAIClient) resolvedHTTPClient() *httpclient.Client {
	if client.HTTP == nil {
		return httpclient.New(httpclient.Options{})
	}

	return client.HTTP
}

func (client *AssemblyAIClient) now() time.Time {
	if client.Clock == nil {
		return time.Now()
	}

	return client.Clock()
}

func (client *AssemblyAIClient) pollInterval() time.Duration {
	if client.PollInterval <= 0 {
		return defaultAssemblyAIPollInterval
	}

	return client.PollInterval
}

func (client *AssemblyAIClient) maxAudioBytes() int64 {
	if client.MaxAudioBytes <= 0 {
		return defaultAssemblyAIMaxAudioBytes
	}

	return client.MaxAudioBytes
}

func (client *AssemblyAIClient) maxResponseBytes() int64 {
	if client.MaxResponseBytes <= 0 {
		return defaultAssemblyAIMaxResponseBytes
	}

	return client.MaxResponseBytes
}

func assemblyAISetAuth(req *http.Request, apiKey string) {
	req.Header.Set("Authorization", apiKey)
}

func assemblyAISuccessStatus(status int) bool {
	return status >= http.StatusOK && status < http.StatusMultipleChoices
}

func assemblyAIResponseError(resp *http.Response, apiKey string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, assemblyAIErrorBodyMax))
	detail := strings.ReplaceAll(strings.TrimSpace(string(body)), apiKey, "[redacted]")
	if detail == "" {
		detail = http.StatusText(resp.StatusCode)
	}

	return fmt.Errorf("assemblyai transcription failed: status %d: %s", resp.StatusCode, detail)
}

func assemblyAITranscriptError(transcript assemblyAITranscript, apiKey string) error {
	detail := strings.ReplaceAll(strings.TrimSpace(transcript.Error), apiKey, "[redacted]")
	detail = assemblyAITruncateDetail(detail)
	if detail == "" {
		detail = "provider reported an error without detail"
	}

	return fmt.Errorf("assemblyai transcription failed: %s", detail)
}

// assemblyAITruncateDetail bounds provider text embedded in an error message.
func assemblyAITruncateDetail(detail string) string {
	if len(detail) <= assemblyAIErrorBodyMax {
		return detail
	}

	return strings.ToValidUTF8(detail[:assemblyAIErrorBodyMax], "")
}

func assemblyAIUnderstanding(features Features) *assemblyAISpeechUnderstanding {
	if len(features.SpeakerNames) == 0 {
		return nil
	}

	return &assemblyAISpeechUnderstanding{
		Request: assemblyAISpeechUnderstandingRequest{
			SpeakerIdentification: assemblyAISpeakerIdentification{
				SpeakerType: "name",
				KnownValues: append([]string(nil), features.SpeakerNames...),
			},
		},
	}
}
