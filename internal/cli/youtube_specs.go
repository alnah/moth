package cli

import "encoding/json"

// newYouTubeSearchCommandSpec describes youtube search in the catalog.
func newYouTubeSearchCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "youtube.search",
		Path:        []string{"youtube", "search"},
		Summary:     "Search YouTube videos",
		Description: "Search the YouTube Data API for videos matching one query.",
		Usage:       "moth youtube search <query> [flags]",
		Examples: []string{
			`moth youtube search "golang concurrency"`,
			`moth youtube search "golang concurrency" --region FR --lang fr --safe strict`,
			`moth youtube search "golang concurrency" --cursor next-cursor`,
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
			{Name: "lang", Type: "string", Description: "YouTube relevance language"},
			{Name: "safe", Type: "string", Description: "YouTube safe search"},
			{Name: "page-token", Type: "string", Description: "YouTube page token"},
			{Name: "cursor", Type: "string", Description: "YouTube pagination cursor"},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newYouTubeMetadataCommandSpec describes youtube metadata in the catalog.
func newYouTubeMetadataCommandSpec() CommandSpec {
	return CommandSpec{
		ID:           "youtube.metadata",
		Path:         []string{"youtube", "metadata"},
		Summary:      "Fetch YouTube video metadata",
		Description:  "Fetch YouTube Data API metadata for one URL or video ID.",
		Usage:        "moth youtube metadata <url-or-id>",
		Examples:     []string{"moth youtube metadata dQw4w9WgXcQ"},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"video":{"type":"string"}},"required":["video"]}`,
		),
		ExitCodes: standardExitCodes(),
	}
}

// newYouTubeSubtitlesCommandSpec describes youtube subtitles in the catalog.
func newYouTubeSubtitlesCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "youtube.subtitles",
		Path:        []string{"youtube", "subtitles"},
		Summary:     "Download YouTube subtitles",
		Description: "Download published or automatic subtitles for one YouTube video.",
		Usage:       "moth youtube subtitles <url-or-id> [flags]",
		Examples: []string{
			"moth youtube subtitles dQw4w9WgXcQ --output-dir subtitles",
			"moth youtube subtitles dQw4w9WgXcQ --output-dir subtitles --language fr --format vtt",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"video":{"type":"string"}},"required":["video"]}`,
		),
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
		Description: "Extract one YouTube audio track into an output directory.",
		Usage:       "moth youtube audio <url-or-id> [flags]",
		Examples: []string{
			"moth youtube audio dQw4w9WgXcQ --output-dir audio",
			"moth youtube audio dQw4w9WgXcQ --output-dir audio --format mp3",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactDirectory},
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"video":{"type":"string"}},"required":["video"]}`,
		),
		Flags: []FlagSpec{
			{Name: "format", Type: "string", Description: "audio format"},
			artifactFlagSpec(ArtifactDirectory, false),
		},
		ExitCodes: standardExitCodes(),
	}
}
