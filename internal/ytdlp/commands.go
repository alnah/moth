package ytdlp

import (
	"strconv"
	"strings"
)

func metadataArgs(request MetadataRequest) []string {
	return []string{"-J", "--skip-download", request.URL}
}

func subtitleArgs(request SubtitleRequest) []string {
	args := []string{"--skip-download", "--write-subs"}
	args = appendMaxFilesize(args, request.MaxBytes)
	if request.IncludeAutomatic {
		args = append(args, "--write-auto-subs")
	}
	if len(request.Languages) > 0 {
		args = append(args, "--sub-langs", strings.Join(request.Languages, ","))
	}
	if request.Format != "" {
		args = append(args, "--sub-format", request.Format)
	}

	return append(args, finalPathArgs(
		request.OutputDir,
		"subtitle:%(id)s.%(language)s.%(ext)s",
		request.URL,
	)...)
}

func audioArgs(request AudioRequest) []string {
	args := []string{"--extract-audio"}
	args = appendMaxFilesize(args, request.MaxBytes)
	if request.Format != "" {
		args = append(args, "--audio-format", request.Format)
	}
	if request.Section.Start > 0 || request.Section.End > 0 {
		args = append(args, "--download-sections", formatDownloadSection(request.Section))
	}

	return append(args, finalPathArgs(
		request.OutputDir,
		"%(id)s.%(ext)s",
		request.URL,
	)...)
}

// appendMaxFilesize adds the exact byte ceiling when the request sets one.
// A non-positive maxBytes adds no flag.
func appendMaxFilesize(args []string, maxBytes int64) []string {
	if maxBytes <= 0 {
		return args
	}

	return append(args, "--max-filesize", strconv.FormatInt(maxBytes, 10))
}

// finalPathArgs returns the shared arguments that write files into outputDir,
// name them with template, and print each moved file path on stdout.
func finalPathArgs(outputDir string, template string, url string) []string {
	return []string{
		"--paths", outputDir,
		"--output", template,
		"--print", "after_move:filepath",
		url,
	}
}
