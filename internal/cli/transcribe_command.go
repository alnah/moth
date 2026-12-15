package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/alnah/skixx/internal/transcription"
)

// transcribeOptions holds the provider and feature flags of the transcribe command.
type transcribeOptions struct {
	Provider               string
	Language               string
	Model                  string
	Diarization            bool
	SpeakerNames           []string
	Capabilities           bool
	ResponseFormat         string
	TimestampGranularities []string
}

// transcribeModelFlagDescription documents the open model flag and the one
// rejected case, so help and schema stay in sync.
const transcribeModelFlagDescription = "transcription model (must be non-empty when set)"

func addAudioCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	audioCmd := newCommandGroup("audio", "Transcribe audio")
	options := &transcribeOptions{}
	cmd := &cobra.Command{
		Use:   "transcribe <file>",
		Short: "Transcribe one audio file",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTranscribe(cmd, rootOptions, deps, options, args)
		},
	}

	flags := cmd.Flags()
	addTranscribeFlags(flags, options)
	attachCommandSpec(catalog, cmd, newTranscribeCommandSpec())
	audioCmd.AddCommand(cmd)
	root.AddCommand(audioCmd)
}

// newTranscribeCommandSpec describes audio transcribe in the catalog.
func newTranscribeCommandSpec() CommandSpec {
	return CommandSpec{
		ID:      "audio.transcribe",
		Path:    []string{"audio", "transcribe"},
		Summary: "Transcribe one audio file",
		Description: "Prepare one local audio file and transcribe it through one provider. " +
			"A missing or unreadable local input fails with exit code 3 before any audio or provider work.",
		Usage: "skixx audio transcribe <file> [flags]",
		Examples: []string{
			"skixx audio transcribe talk.mp3 --provider assemblyai --diarization",
			"skixx audio transcribe talk.mp3 --provider openai",
			"skixx audio transcribe --capabilities --provider openai",
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"file":{"type":"string"}},"required":["file"]}`,
		),
		Flags:     transcribeFlagSpecs(),
		ExitCodes: standardExitCodes(),
	}
}

// transcribeFlagSpecs lists the provider and feature flags shared by audio and
// podcast transcribe. Each call returns a fresh slice.
func transcribeFlagSpecs() []FlagSpec {
	return []FlagSpec{
		{
			Name:        "provider",
			Type:        "string",
			Description: `transcription provider (default "assemblyai")`,
		},
		{Name: "language", Type: "string", Description: "transcription language"},
		{Name: "model", Type: "string", Description: transcribeModelFlagDescription},
		{Name: "diarization", Type: "bool", Description: "label speakers in the transcript"},
		{Name: "speaker-name", Type: "stringArray", Description: "known speaker name"},
		{Name: "capabilities", Type: "bool", Description: "print provider capabilities"},
		{
			Name:        "response-format",
			Type:        "string",
			Description: openAIResponseFormatFlag.description(),
		},
		{
			Name:        "timestamp-granularity",
			Type:        "stringArray",
			Description: timestampGranularityFlag.description(),
		},
	}
}

// addTranscribeFlags registers the shared provider and feature flags of every
// transcribe command so local files and podcast episodes stay aligned.
func addTranscribeFlags(flags *pflag.FlagSet, options *transcribeOptions) {
	flags.StringVar(&options.Provider, "provider", string(transcription.ProviderAssemblyAI), "transcription provider")
	flags.StringVar(&options.Language, "language", "", "transcription language")
	flags.StringVar(&options.Model, "model", "", transcribeModelFlagDescription)
	flags.BoolVar(&options.Diarization, "diarization", false, "label speakers in the transcript")
	flags.StringArrayVar(&options.SpeakerNames, "speaker-name", nil, "known speaker name")
	flags.BoolVar(&options.Capabilities, "capabilities", false, "print provider capabilities")
	flags.StringVar(
		&options.ResponseFormat,
		"response-format",
		"",
		openAIResponseFormatFlag.description(),
	)
	flags.StringArrayVar(
		&options.TimestampGranularities,
		"timestamp-granularity",
		nil,
		timestampGranularityFlag.description(),
	)
}

// runTranscribe validates provider options before any audio or network work,
// then prepares the file, transcribes it, and always cleans generated audio. A
// "-" file reads the audio payload from stdin.
func runTranscribe(
	cmd *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	options *transcribeOptions,
	args []string,
) error {
	provider, err := resolveTranscriptionProvider(cmd, options)
	if err != nil {
		return err
	}
	if options.Capabilities {
		if len(args) != 0 {
			return newInvalidArgumentsError(errors.New("transcribe --capabilities accepts no file"))
		}
		return renderTranscriptionCapabilities(cmd, rootOptions, deps, provider)
	}
	if len(args) != 1 {
		return newInvalidArgumentsError(errors.New("transcribe accepts exactly one file"))
	}

	ctx, cancel := commandContext(cmd, rootOptions)
	defer cancel()

	return withLocalInput(cmd, args[0], rootOptions.Runtime.Limits.MaxBytes, func(inputPath string) error {
		result, err := runTranscriptionPipeline(ctx, "transcribe", deps, inputPath, provider, options)
		if err != nil {
			return err
		}

		return renderResult(cmd, rootOptions.Output, transcriptionPack(result))
	})
}

// runTranscriptionPipeline prepares sourcePath, transcribes the prepared file,
// and always cleans generated audio. label prefixes every error so callers keep
// command-specific messages. A transcribe failure stays primary while a cleanup
// failure is joined to it.
func runTranscriptionPipeline(
	ctx context.Context,
	label string,
	deps *Dependencies,
	sourcePath string,
	provider transcription.Provider,
	options *transcribeOptions,
) (transcription.Result, error) {
	prepared, err := deps.Audio.Prepare(ctx, sourcePath)
	if err != nil {
		return transcription.Result{}, fmt.Errorf("%s prepare audio: %w", label, err)
	}
	request := buildTranscriptionRequest(prepared.Path, provider, options)
	result, transcribeErr := deps.Transcription.Transcribe(ctx, request)
	cleanupErr := prepared.Cleanup()
	if transcribeErr != nil {
		return transcription.Result{}, fmt.Errorf("%s: %w", label, errors.Join(transcribeErr, cleanupErr))
	}
	if cleanupErr != nil {
		return transcription.Result{}, fmt.Errorf("%s cleanup: %w", label, cleanupErr)
	}

	return result, nil
}

// resolveTranscriptionProvider parses the provider flag and validates its options.
// It runs before any audio or network work so bad flags fail without side effects.
func resolveTranscriptionProvider(
	cmd *cobra.Command,
	options *transcribeOptions,
) (transcription.Provider, error) {
	provider, err := transcription.ParseProvider(options.Provider)
	if err != nil {
		return "", newInvalidArgumentsError(err)
	}
	if optionErr := validateTranscribeOptions(cmd, provider, options); optionErr != nil {
		return "", newInvalidArgumentsError(optionErr)
	}

	return provider, nil
}

// validateTranscribeOptions canonicalizes enum flags and rejects values the
// selected provider cannot honor. It mutates options so the canonical lowercase
// values reach the provider, and it never performs audio or network work.
func validateTranscribeOptions(
	cmd *cobra.Command,
	provider transcription.Provider,
	options *transcribeOptions,
) error {
	if cmd.Flags().Changed("model") && options.Model == "" {
		return errors.New("--model requires a non-empty value")
	}

	responseFormat, err := openAIResponseFormatFlag.canonical(options.ResponseFormat)
	if err != nil {
		return err
	}
	options.ResponseFormat = responseFormat

	granularities, err := timestampGranularityFlag.canonicalAll(options.TimestampGranularities)
	if err != nil {
		return err
	}
	options.TimestampGranularities = granularities

	return validateTranscribeProviderOptions(cmd, provider, options)
}

// buildTranscriptionRequest maps command flags onto one provider-independent request.
func buildTranscriptionRequest(
	filePath string,
	provider transcription.Provider,
	options *transcribeOptions,
) transcription.Request {
	return transcription.Request{
		FilePath:               filePath,
		Language:               options.Language,
		Provider:               provider,
		Model:                  options.Model,
		Features:               transcription.Features{Diarization: options.Diarization, SpeakerNames: options.SpeakerNames},
		ResponseFormat:         options.ResponseFormat,
		TimestampGranularities: options.TimestampGranularities,
	}
}

// renderTranscriptionCapabilities prints the provider feature matrix without audio work.
func renderTranscriptionCapabilities(
	cmd *cobra.Command,
	rootOptions *rootFlags,
	deps *Dependencies,
	provider transcription.Provider,
) error {
	return renderResult(
		cmd,
		rootOptions.Output,
		transcriptionCapabilitiesResult(provider, deps.Transcription.Capabilities(provider)),
	)
}

// validateTranscribeProviderOptions rejects the options the selected provider
// cannot honor. AssemblyAI accepts no OpenAI-only option; OpenAI rejects
// model, response-format, and timestamp-granularity combinations it cannot
// serve.
func validateTranscribeProviderOptions(
	cmd *cobra.Command,
	provider transcription.Provider,
	options *transcribeOptions,
) error {
	switch provider {
	case transcription.ProviderAssemblyAI:
		return validateAssemblyAITranscribeOptions(options)
	case transcription.ProviderOpenAI:
		return validateOpenAITranscribeOptions(cmd, options)
	default:
		return nil
	}
}

// validateAssemblyAITranscribeOptions rejects the OpenAI-only options because
// AssemblyAI exposes no equivalent flag.
func validateAssemblyAITranscribeOptions(options *transcribeOptions) error {
	if options.ResponseFormat != "" {
		return errors.New("transcribe --response-format requires provider openai")
	}
	if len(options.TimestampGranularities) > 0 {
		return errors.New("transcribe --timestamp-granularity requires provider openai")
	}

	return nil
}

// validateOpenAITranscribeOptions rejects options the selected OpenAI model
// cannot honor. Timestamp granularities need an explicit whisper-1 model with
// verbose_json; srt, vtt, and verbose_json need an explicit whisper-1 model,
// including when --model is absent and the provider would default. The
// format/model rule is transcription.SupportsResponseFormat, so this local
// check and the provider normalization accept the same combinations. It names
// the conflicting values and never touches audio.
func validateOpenAITranscribeOptions(cmd *cobra.Command, options *transcribeOptions) error {
	explicitModel := cmd.Flags().Changed("model")
	granularitiesSupported := explicitModel &&
		transcription.SupportsTimestampGranularities(options.Model, options.ResponseFormat)
	if len(options.TimestampGranularities) > 0 && !granularitiesSupported {
		return fmt.Errorf(
			"transcribe --timestamp-granularity requires --model %s and --response-format %s",
			transcription.ModelWhisper1,
			transcription.ResponseFormatVerboseJSON,
		)
	}
	if transcription.SupportsResponseFormat(options.Model, options.ResponseFormat) {
		return nil
	}
	if !explicitModel {
		return fmt.Errorf(
			"transcribe --response-format %s requires --model %s",
			options.ResponseFormat,
			transcription.ModelWhisper1,
		)
	}

	return fmt.Errorf(
		"transcribe --response-format %s requires --model %s, got %q",
		options.ResponseFormat,
		transcription.ModelWhisper1,
		options.Model,
	)
}
