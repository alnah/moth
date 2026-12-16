package ytdlp

import (
	"context"
	"errors"
	"fmt"
)

// DownloadSubtitles writes subtitles and returns the absolute subtitle files
// that exist inside OutputDir: files discovered from the video ID, requested
// languages, and format extensions, unioned with the printed paths that name
// existing regular files. OutputDir is resolved against the working directory
// before yt-dlp runs. When OutputDir is empty, yt-dlp writes to the working
// directory, no file is discovered, and every printed path that names an
// existing regular file is kept.
//
// A positive MaxBytes rejects the request with ErrFileTooLarge when any produced
// subtitle exceeds it, removing every produced subtitle, or when yt-dlp refuses
// the remote file over --max-filesize, whatever the exit code.
//
// Known yt-dlp stderr failures return ErrRateLimited, ErrFormatUnavailable, or
// ErrVideoUnavailable and take precedence over ErrSubtitlesMissing. A throttled
// run returns ErrRateLimited and is never retried with automatic captions.
// Unless IncludeAutomatic is set, a run that writes no published subtitle is
// retried once with --write-auto-subs, and AutomaticFallback reports that retry.
// A request that still writes no file returns ErrSubtitlesMissing.
func (client *Client) DownloadSubtitles(ctx context.Context, request SubtitleRequest) (SubtitleFiles, error) {
	if err := validateRequestURL(request.URL); err != nil {
		return SubtitleFiles{}, err
	}
	outputDir, err := resolveOutputDir(request.OutputDir)
	if err != nil {
		return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, err)
	}
	request.OutputDir = outputDir
	files, err := client.downloadSubtitlesOnce(ctx, request)
	if err == nil && len(files.Paths) > 0 {
		return files, nil
	}
	if err != nil && !errors.Is(err, ErrSubtitlesMissing) {
		return SubtitleFiles{}, err
	}
	if request.IncludeAutomatic {
		return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, ErrSubtitlesMissing)
	}

	fallback := request
	fallback.IncludeAutomatic = true
	files, err = client.downloadSubtitlesOnce(ctx, fallback)
	if err != nil {
		return SubtitleFiles{}, err
	}
	if len(files.Paths) == 0 {
		return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, ErrSubtitlesMissing)
	}
	files.AutomaticFallback = true

	return files, nil
}

// downloadSubtitlesOnce runs one yt-dlp subtitle request and returns the paths
// confirmed on disk. It applies the MaxBytes policy. A successful run that
// writes no matching file returns an empty result with a nil error; a reported
// missing subtitle returns ErrSubtitlesMissing.
func (client *Client) downloadSubtitlesOnce(ctx context.Context, request SubtitleRequest) (SubtitleFiles, error) {
	result, err := client.runOperation(ctx, subtitlesOperation, subtitleArgs(request))
	if err != nil {
		if failure := operationFailure(subtitlesOperation, result.Stderr, request.Format, request.Languages); failure != nil {
			return SubtitleFiles{}, failure
		}
		if failure := maxFilesizeFailure(subtitlesOperation, result.Stdout, result.Stderr, request.MaxBytes); failure != nil {
			return SubtitleFiles{}, failure
		}
		if reportsMissingSubtitles(result.Stderr) {
			return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, ErrSubtitlesMissing)
		}
		return SubtitleFiles{}, err
	}

	if failure := maxFilesizeFailure(subtitlesOperation, result.Stdout, result.Stderr, request.MaxBytes); failure != nil {
		return SubtitleFiles{}, failure
	}
	files, err := parseSubtitleFiles(result.Stdout, request.OutputDir)
	if err != nil {
		return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, err)
	}
	discovered, err := discoverSubtitleFiles(request)
	if err != nil {
		return SubtitleFiles{}, fmt.Errorf("%s: %w", subtitlesOperation, err)
	}
	paths := mergeSubtitlePaths(discovered, files.Paths)
	if err := enforceMaxBytes(subtitlesOperation, paths, request.MaxBytes); err != nil {
		return SubtitleFiles{}, err
	}

	return SubtitleFiles{Paths: paths}, nil
}
