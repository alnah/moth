package cli

import "encoding/json"

// newVideoInputSchema returns the one-video input schema with description on
// the video property. description is embedded verbatim, so it must be
// JSON-string-safe: no double quotes, backslashes, or control characters.
func newVideoInputSchema(description string) json.RawMessage {
	return json.RawMessage(
		`{"type":"object","properties":{"video":` +
			`{"type":"string","description":"` + description + `"}},` +
			`"required":["video"]}`,
	)
}

// newYouTubeSearchCommandSpec describes youtube search in the catalog.
func newYouTubeSearchCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "youtube.search",
		Path:        []string{"youtube", "search"},
		Summary:     "Search YouTube videos",
		Description: "Search the YouTube Data API for videos matching one query.",
		Usage:       "skixx youtube search <query> [flags]",
		Examples: []string{
			`skixx youtube search "golang concurrency"`,
			`skixx youtube search "golang concurrency" --region FR --lang fr --safe strict`,
			`skixx youtube search "golang concurrency" --cursor next-cursor`,
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`,
		),
		Flags: []FlagSpec{
			{Name: "region", Type: "string", Description: "YouTube region code"},
			{Name: "lang", Type: "string", Description: youtubeLanguageFlag.label},
			{Name: "safe", Type: "string", Description: youtubeSafeSearchFlag.description()},
			{Name: "cursor", Type: "string", Description: "YouTube pagination cursor"},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newYouTubeMetadataCommandSpec describes youtube metadata in the catalog.
func newYouTubeMetadataCommandSpec() CommandSpec {
	return CommandSpec{
		ID:      "youtube.metadata",
		Path:    []string{"youtube", "metadata"},
		Summary: "Fetch YouTube video metadata",
		Description: "Fetch YouTube Data API metadata for one video, given an 11-character video ID " +
			"or one single-video YouTube URL. Playlist and channel URLs are rejected.",
		Usage: "skixx youtube metadata <video-id-or-url>",
		Examples: []string{
			"skixx youtube metadata dQw4w9WgXcQ",
			"skixx youtube metadata https://youtu.be/dQw4w9WgXcQ",
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema:  newVideoInputSchema("YouTube video ID or single-video YouTube URL, http or https"),
		ExitCodes:    standardExitCodes(),
	}
}

// newYouTubeSubtitlesCommandSpec describes youtube subtitles in the catalog.
func newYouTubeSubtitlesCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "youtube.subtitles",
		Path:        []string{"youtube", "subtitles"},
		Summary:     "Download YouTube subtitles",
		Description: "Download published or automatic subtitles for one YouTube video URL.",
		Usage:       "skixx youtube subtitles <url> [flags]",
		Examples: []string{
			"skixx youtube subtitles https://youtu.be/dQw4w9WgXcQ --output-dir subtitles",
			"skixx youtube subtitles https://youtu.be/dQw4w9WgXcQ --output-dir subtitles --language fr --format vtt",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema:  newVideoInputSchema("YouTube video URL, http or https"),
		Flags: []FlagSpec{
			{Name: "language", Type: "stringArray", Description: "subtitle language"},
			{Name: "format", Type: "string", Description: "subtitle format"},
			{Name: "automatic", Type: "bool", Description: "include automatic subtitles"},
			artifactFlagSpec(ArtifactDirectory, false),
		},
		ExitCodes: standardExitCodes(),
	}
}

// newYouTubeAudioCommandSpec describes youtube audio in the catalog.
func newYouTubeAudioCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "youtube.audio",
		Path:        []string{"youtube", "audio"},
		Summary:     "Extract YouTube audio",
		Description: "Extract one YouTube audio track from a video URL into an output directory.",
		Usage:       "skixx youtube audio <url> [flags]",
		Examples: []string{
			"skixx youtube audio https://youtu.be/dQw4w9WgXcQ --output-dir audio",
			"skixx youtube audio https://youtu.be/dQw4w9WgXcQ --output-dir audio --format mp3",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema:  newVideoInputSchema("YouTube video URL, http or https"),
		Flags: []FlagSpec{
			{Name: "format", Type: "string", Description: "audio format"},
			{Name: "max-bytes", Type: "int64", Description: maxBytesFlagUsage},
			artifactFlagSpec(ArtifactDirectory, false),
		},
		ExitCodes: standardExitCodes(),
	}
}
