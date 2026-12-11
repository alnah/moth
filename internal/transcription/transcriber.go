package transcription

import (
	"context"
	"time"
)

// Transcriber converts audio into a normalized Result for one provider.
//
// Transcribe must leave the input file untouched and stop when the context is done.
// Capabilities reports the optional features the implementation can honor.
type Transcriber interface {
	Transcribe(context.Context, Request) (Result, error)
	Capabilities() Capabilities
}

// Features lists the optional transcription add-ons requested by the caller.
// Router.Transcribe rejects a request asking for a feature the provider does not report.
type Features struct {
	// Diarization labels segments with distinct speaker identifiers.
	Diarization bool

	// SpeakerNames holds known speaker names used for identification.
	SpeakerNames []string
}

// Capabilities reports the optional features supported by a provider.
// The zero value means no optional feature is supported.
type Capabilities struct {
	Diarization           bool
	SpeakerIdentification bool
}

// Request describes one provider-independent transcription request.
type Request struct {
	// FilePath is the local audio file to transcribe.
	FilePath string

	// Language is an optional language hint passed through to the provider.
	Language string

	// Provider selects the backend. An empty provider selects AssemblyAI.
	Provider Provider

	// Model overrides the provider default model when non-empty.
	Model string

	// Features requests optional add-ons.
	Features Features

	// ResponseFormat and TimestampGranularities are OpenAI-only request options.
	ResponseFormat         string
	TimestampGranularities []string

	// MaxUploadBytes, ChunkDuration, ChunkOverlap and OutputDir bound OpenAI
	// chunked uploads and are ignored by other providers.
	MaxUploadBytes int64
	ChunkDuration  time.Duration
	ChunkOverlap   time.Duration

	// MaxParallelTranscriptions bounds concurrent chunk uploads.
	MaxParallelTranscriptions int

	// OutputDir stores generated chunks. If empty, Transcribe creates and removes a temporary directory.
	OutputDir string
}

// Result contains normalized transcription text and optional timed segments.
// Metadata carries the provider keys; language and duration_seconds stay absent
// when the provider reports no value.
type Result struct {
	Text     string         `json:"text"`
	Segments []Segment      `json:"segments,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

// Segment is one timed transcript fragment.
//
// Start and End keep full precision in memory. JSON encodes them as integer
// start_ms and end_ms bounds truncated to whole milliseconds.
type Segment struct {
	Start   time.Duration
	End     time.Duration
	Text    string
	Speaker string
}
