package transcription

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

func (client *Client) transcribeSingleFile(
	ctx context.Context,
	apiKey string,
	request normalizedRequest,
) (Result, error) {
	result, err := client.transcribeFile(ctx, apiKey, request, request.FilePath)
	if err != nil {
		return Result{}, err
	}
	result.Metadata = newMetadata(ProviderOpenAI, request.Model, request.Language, 0, 1)

	return result, nil
}

func (client *Client) transcribeFile(
	ctx context.Context,
	apiKey string,
	request normalizedRequest,
	filePath string,
) (Result, error) {
	if err := ensureUploadFileWithinLimit(filePath, request.MaxUploadBytes); err != nil {
		return Result{}, err
	}
	body, contentType, err := multipartTranscriptionBody(request, filePath)
	if err != nil {
		return Result{}, err
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		client.baseURL+"/audio/transcriptions",
		bytes.NewReader(body),
	)
	if err != nil {
		return Result{}, fmt.Errorf("openai transcription: build request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Accept", openAIAcceptHeader(request.ResponseFormat))

	resp, err := client.httpClient.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("openai transcription request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return Result{}, openAIStatusError(resp, apiKey)
	}

	result, err := decodeOpenAIResponse(resp.Body, request.ResponseFormat)
	if err != nil {
		return Result{}, err
	}

	return result, nil
}

// openAIAcceptHeader asks for the media type the response format returns: raw
// text for text, srt, and vtt, JSON otherwise.
func openAIAcceptHeader(responseFormat string) string {
	if isPlainTextResponseFormat(responseFormat) {
		return "text/plain"
	}

	return "application/json"
}

func ensureUploadFileWithinLimit(filePath string, maxUploadBytes int64) error {
	info, err := os.Stat(filePath)
	if err != nil {
		return fmt.Errorf("openai transcription: stat upload file: %w", err)
	}
	if info.Size() >= maxUploadBytes {
		return fmt.Errorf("openai transcription: upload file %q must be under %d bytes", filePath, maxUploadBytes)
	}

	return nil
}

func openAIStatusError(resp *http.Response, apiKey string) error {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, openAIResponseBodyMax))
	responseText := redactAPIKey(strings.TrimSpace(string(body)), apiKey)

	return fmt.Errorf("openai transcription failed: status %d: %s", resp.StatusCode, responseText)
}
