// Package transcription transcribes audio through interchangeable providers.
package transcription

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/httpclient"
	"github.com/alnah/skixx/internal/tools"
)

// Config contains OpenAI transcription client dependencies and credentials.
type Config struct {
	Credentials config.Credentials
	BaseURL     string
	HTTPClient  *httpclient.Client
	FFprobePath string
	FFmpegPath  string
	Runner      tools.Runner
}

// Client sends raw HTTP requests to the OpenAI transcription endpoint.
type Client struct {
	credentials config.Credentials
	baseURL     string
	httpClient  *httpclient.Client
	ffprobePath string
	ffmpegPath  string
	runner      tools.Runner
}

// NewClient creates a transcription client with defaults for unset dependencies.
func NewClient(cfg Config) *Client {
	baseURL := strings.TrimRight(cfg.BaseURL, "/")
	if baseURL == "" {
		baseURL = defaultOpenAIBaseURL
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = httpclient.New(httpclient.Options{})
	}
	runner := cfg.Runner
	if runner == nil {
		runner = tools.LocalRunner{}
	}
	ffprobePath := cfg.FFprobePath
	if ffprobePath == "" {
		ffprobePath = string(tools.ToolFFprobe)
	}
	ffmpegPath := cfg.FFmpegPath
	if ffmpegPath == "" {
		ffmpegPath = string(tools.ToolFFmpeg)
	}

	return &Client{
		credentials: cfg.Credentials,
		baseURL:     baseURL,
		httpClient:  httpClient,
		ffprobePath: ffprobePath,
		ffmpegPath:  ffmpegPath,
		runner:      runner,
	}
}

// Transcribe uploads one file or bounded chunks and returns merged transcript output.
func (client *Client) Transcribe(ctx context.Context, request Request) (Result, error) {
	apiKey := strings.TrimSpace(client.credentials.OpenAIAPIKey)
	if apiKey == "" {
		return Result{}, missingAPIKeyError(ProviderOpenAI, config.OpenAIAPIKeyEnv)
	}

	options, err := normalizeRequest(request)
	if err != nil {
		return Result{}, err
	}

	fileInfo, err := os.Stat(options.FilePath)
	if err != nil {
		return Result{}, fmt.Errorf("openai transcription: stat audio file: %w", err)
	}
	if fileInfo.Size() < options.MaxUploadBytes {
		return client.transcribeSingleFile(ctx, apiKey, options)
	}

	chunks, cleanupChunks, err := client.planChunksForRequest(ctx, options)
	if err != nil {
		return Result{}, err
	}
	if cleanupChunks != nil {
		defer cleanupChunks()
	}
	results, err := client.transcribeChunks(ctx, apiKey, options, chunks)
	if err != nil {
		return Result{}, err
	}

	return mergeChunkResults(options, chunks, results), nil
}
