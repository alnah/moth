package transcription

import (
	"context"
	"errors"
)

// Provider identifies a transcription backend.
type Provider string

// Supported transcription providers.
const (
	ProviderAssemblyAI Provider = "assemblyai"
	ProviderOpenAI     Provider = "openai"
)

// Features lists the optional transcription add-ons requested by the caller.
type Features struct {
	// Diarization labels segments with distinct speaker identifiers.
	Diarization bool

	// SpeakerNames holds known speaker names used for identification.
	SpeakerNames []string
}

// Capabilities reports the optional features supported by a provider.
type Capabilities struct {
	Diarization           bool
	SpeakerIdentification bool
}

// Transcriber converts one audio file into a transcription result.
type Transcriber interface {
	Transcribe(context.Context, Request) (Result, error)
	Capabilities() Capabilities
}

// ProviderConfig binds a provider identifier to its transcriber implementation.
type ProviderConfig struct {
	Provider    Provider
	Transcriber Transcriber
}

// ErrUnknownProvider reports a request for a provider the router cannot serve.
var ErrUnknownProvider = errors.New("transcription: unknown provider")
