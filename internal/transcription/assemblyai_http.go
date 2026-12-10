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
)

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

	req, err := newAssemblyAIRequest(
		ctx,
		http.MethodPost,
		client.resolvedBaseURL()+"/v2/upload",
		apiKey,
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
	req.Header.Set("Content-Type", "application/octet-stream")

	var response assemblyAIUploadResponse
	if err := client.doJSON(req, apiKey, "upload", &response); err != nil {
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

	req, err := newAssemblyAIRequest(
		ctx,
		http.MethodPost,
		client.resolvedBaseURL()+"/v2/transcript",
		apiKey,
		bytes.NewReader(body),
	)
	if err != nil {
		return "", fmt.Errorf("assemblyai transcription: build submit request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	var response assemblyAISubmitResponse
	if err := client.doJSON(req, apiKey, "submit", &response); err != nil {
		return "", err
	}
	if response.ID == "" {
		return "", fmt.Errorf("assemblyai transcription: submit response is missing transcript id")
	}

	return response.ID, nil
}

func (client *AssemblyAIClient) fetchTranscript(
	ctx context.Context,
	apiKey string,
	transcriptID string,
) (assemblyAITranscript, error) {
	endpoint := client.resolvedBaseURL() + "/v2/transcript/" + url.PathEscape(transcriptID)
	req, err := newAssemblyAIRequest(ctx, http.MethodGet, endpoint, apiKey, http.NoBody)
	if err != nil {
		return assemblyAITranscript{}, fmt.Errorf("assemblyai transcription: build poll request: %w", err)
	}

	var transcript assemblyAITranscript
	if err := client.doJSON(req, apiKey, "poll", &transcript); err != nil {
		return assemblyAITranscript{}, err
	}

	return transcript, nil
}

// newAssemblyAIRequest builds an authenticated JSON request.
// It sets the raw API key, without a Bearer prefix, and the JSON accept header.
func newAssemblyAIRequest(
	ctx context.Context,
	method string,
	endpoint string,
	apiKey string,
	body io.Reader,
) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", apiKey)
	req.Header.Set("Accept", "application/json")

	return req, nil
}

// doJSON sends req, validates the status and decodes the JSON body into target.
// stage names the request phase in transport errors.
func (client *AssemblyAIClient) doJSON(
	req *http.Request,
	apiKey string,
	stage string,
	target any,
) error {
	resp, err := client.resolvedHTTPClient().Do(req)
	if err != nil {
		return fmt.Errorf("assemblyai transcription %s: %w", stage, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if !assemblyAISuccessStatus(resp.StatusCode) {
		return assemblyAIResponseError(resp, apiKey)
	}

	return client.decodeResponse(resp, target)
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
