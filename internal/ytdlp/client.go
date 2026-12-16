// Package ytdlp wraps yt-dlp commands and maps metadata to content items.
package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

const defaultOutputLimitBytes = 10 << 20

// Operation labels prefix yt-dlp failures and artifact cleanup messages.
const (
	metadataOperation  = "yt-dlp metadata"
	subtitlesOperation = "yt-dlp subtitles"
	audioOperation     = "yt-dlp audio"
)

// ErrSubtitlesMissing reports that yt-dlp found no subtitles for the request.
var ErrSubtitlesMissing = errors.New("subtitles_missing")

// ErrFormatUnavailable reports that yt-dlp reported the requested format as
// unavailable.
var ErrFormatUnavailable = errors.New("format_unavailable")

// ErrVideoUnavailable reports that yt-dlp could not access the requested video,
// for example because it is deleted or private.
var ErrVideoUnavailable = errors.New("video_unavailable")

// ErrRateLimited reports that yt-dlp was throttled upstream, for example by an
// HTTP 429 response, so the request may succeed later.
var ErrRateLimited = errors.New("rate_limited")

// Config contains yt-dlp dependencies.
type Config struct {
	ToolPath string
	Runner   tools.Runner
}

// MetadataRequest asks yt-dlp for video metadata only.
type MetadataRequest struct {
	URL string
}

// SubtitleRequest asks yt-dlp to write subtitle files.
type SubtitleRequest struct {
	URL       string
	OutputDir string
	Languages []string
	Format    string
	// IncludeAutomatic also requests automatic captions in the first run.
	// DownloadSubtitles retries with automatic captions only when it is false.
	IncludeAutomatic bool
	// MaxBytes bounds the produced subtitle file and the remote download via
	// --max-filesize; zero or negative disables both.
	MaxBytes int64
}

// AudioRequest asks yt-dlp to extract an audio file.
type AudioRequest struct {
	URL       string
	OutputDir string
	Format    string
	Section   TimeRange
	// MaxBytes bounds the produced audio file and the remote download via
	// --max-filesize; zero or negative disables both.
	MaxBytes int64
}

// TimeRange selects one media section.
type TimeRange struct {
	Start time.Duration
	End   time.Duration
}

// SubtitleFiles lists the absolute subtitle file paths confirmed on disk after
// the yt-dlp run. AutomaticFallback reports that the published run wrote no
// file and a second run with --write-auto-subs produced the listed paths.
type SubtitleFiles struct {
	Paths             []string
	AutomaticFallback bool
}

// AudioFile is the absolute final audio file path printed by yt-dlp.
type AudioFile struct {
	Path string
}

// Client executes yt-dlp through the tools runner.
type Client struct {
	toolPath string
	runner   tools.Runner
}

// New creates a yt-dlp wrapper with defaults for unset dependencies.
func New(cfg Config) *Client {
	runner := cfg.Runner
	if runner == nil {
		runner = tools.LocalRunner{}
	}

	return &Client{
		toolPath: cfg.ToolPath,
		runner:   runner,
	}
}

// Metadata returns normalized video metadata from yt-dlp JSON output. Known
// yt-dlp stderr failures return ErrRateLimited, ErrFormatUnavailable, or
// ErrVideoUnavailable.
func (client *Client) Metadata(ctx context.Context, request MetadataRequest) (content.Item, error) {
	if err := validateRequestURL(request.URL); err != nil {
		return content.Item{}, err
	}
	result, err := client.runOperation(ctx, metadataOperation, metadataArgs(request))
	if err != nil {
		if failure := operationFailure(metadataOperation, result.Stderr, "", nil); failure != nil {
			return content.Item{}, failure
		}
		return content.Item{}, err
	}

	return parseMetadataItem(result.Stdout)
}

// ExtractAudio writes audio and returns the last printed absolute path inside
// OutputDir. OutputDir is resolved against the working directory before yt-dlp
// runs. When OutputDir is empty, yt-dlp writes to the working directory and the
// last printed path is resolved from there.
// Failures are reported in this order: known yt-dlp stderr failures return
// ErrRateLimited, ErrFormatUnavailable, or ErrVideoUnavailable; a positive
// MaxBytes returns ErrFileTooLarge when yt-dlp refused the remote file over
// --max-filesize, whatever the exit code, when a produced file exceeds the
// limit, removing it, or when yt-dlp printed no path at all, so a silent
// limited run never surfaces as a missing output path; an unresolvable printed
// path and any other tool failure come last. The returned path is only checked
// on disk when MaxBytes is positive.
func (client *Client) ExtractAudio(ctx context.Context, request AudioRequest) (AudioFile, error) {
	if err := validateRequestURL(request.URL); err != nil {
		return AudioFile{}, err
	}
	if err := validateTimeRange(request.Section); err != nil {
		return AudioFile{}, err
	}
	outputDir, err := resolveOutputDir(request.OutputDir)
	if err != nil {
		return AudioFile{}, fmt.Errorf("%s: %w", audioOperation, err)
	}
	request.OutputDir = outputDir
	result, runErr := client.runOperation(ctx, audioOperation, audioArgs(request))

	if failure := operationFailure(audioOperation, result.Stderr, request.Format, nil); failure != nil {
		return AudioFile{}, failure
	}
	if failure := maxFilesizeFailure(audioOperation, result.Stdout, result.Stderr, request.MaxBytes); failure != nil {
		return AudioFile{}, failure
	}
	paths, pathsErr := printedPaths(result.Stdout, request.OutputDir)
	if request.MaxBytes > 0 {
		if pathsErr != nil {
			return AudioFile{}, pathsErr
		}
		if failure := enforceMaxBytes(audioOperation, paths, request.MaxBytes); failure != nil {
			return AudioFile{}, failure
		}
		if len(paths) == 0 {
			return AudioFile{}, silentMaxFilesizeFailure(audioOperation, request.MaxBytes)
		}
	}
	if runErr != nil {
		return AudioFile{}, runErr
	}
	file, err := parseAudioFile(result.Stdout, request.OutputDir)
	if err != nil {
		return AudioFile{}, err
	}

	return file, nil
}

func (client *Client) run(ctx context.Context, args []string) (tools.Result, error) {
	result, err := client.runner.Run(ctx, tools.Command{
		Tool:             tools.ToolYTDLP,
		Path:             client.toolPath,
		Args:             args,
		StdoutLimitBytes: defaultOutputLimitBytes,
		StderrLimitBytes: defaultOutputLimitBytes,
	})
	if err != nil {
		return result, err
	}
	if result.ExitCode != 0 {
		return result, tools.ErrToolFailed
	}

	return result, nil
}

// runOperation checks the configured tool, runs one yt-dlp operation, and
// prefixes failures with the operation label.
func (client *Client) runOperation(ctx context.Context, operation string, args []string) (tools.Result, error) {
	if strings.TrimSpace(client.toolPath) == "" {
		return tools.Result{}, fmt.Errorf("%s: %w", operation, tools.ErrToolMissing)
	}
	result, err := client.run(ctx, args)
	if err != nil {
		return result, fmt.Errorf("%s: %w", operation, err)
	}

	return result, nil
}

// operationFailure returns the named failure for a known yt-dlp stderr message,
// or nil when stderr matches no known failure. format and languages carry the
// caller's request when known, so a throttled or unavailable-format failure
// names what was asked for instead of exposing raw stderr.
func operationFailure(operation string, stderr []byte, format string, languages []string) error {
	sentinel := knownStderrCause(stderr)
	switch {
	case errors.Is(sentinel, ErrRateLimited):
		detail := "upstream rate limited"
		if len(languages) > 0 {
			detail = fmt.Sprintf("upstream rate limited for language %q", strings.Join(languages, ","))
		}
		return namedFailure(operation, detail, sentinel)
	case errors.Is(sentinel, ErrFormatUnavailable):
		detail := "requested format is not available"
		if format != "" {
			detail = fmt.Sprintf("requested format %q is not available", format)
		}
		return namedFailure(operation, detail, sentinel)
	case errors.Is(sentinel, ErrVideoUnavailable):
		return namedFailure(operation, "video unavailable", sentinel)
	}

	return nil
}

// namedFailure formats one user-facing failure as operation, detail, and the
// sentinel callers match with errors.Is.
func namedFailure(operation string, detail string, sentinel error) error {
	return fmt.Errorf("%s: %s: %w", operation, detail, sentinel)
}

func validateRequestURL(rawURL string) error {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return fmt.Errorf("yt-dlp invalid url %q", rawURL)
	}

	return nil
}
