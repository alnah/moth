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
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"video":{"type":"string"}},"required":["video"]}`,
		),
		Flags: []FlagSpec{
			{Name: "output-dir", Type: "string", Description: "subtitle output directory"},
			{Name: "language", Type: "stringArray", Description: "subtitle language"},
			{Name: "format", Type: "string", Description: "subtitle format"},
			{Name: "automatic", Type: "bool", Description: "include automatic subtitles"},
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
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"video":{"type":"string"}},"required":["video"]}`,
		),
		Flags: []FlagSpec{
			{Name: "output-dir", Type: "string", Description: "audio output directory"},
			{Name: "format", Type: "string", Description: "audio format"},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newPodcastSearchCommandSpec describes podcast search in the catalog.
func newPodcastSearchCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.search",
		Path:        []string{"podcast", "search"},
		Summary:     "Search podcasts",
		Description: "Search the Podcast Index for shows matching one query.",
		Usage:       "moth podcast search <query> [flags]",
		Examples: []string{
			`moth podcast search "moth"`,
			`moth podcast search "moth" --fulltext --clean`,
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"query":{"type":"string"}},"required":["query"]}`,
		),
		Flags: []FlagSpec{
			{Name: "clean", Type: "bool", Description: "request clean podcast index results"},
			{
				Name:        "fulltext",
				Type:        "bool",
				Description: "request full text podcast index search",
			},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newPodcastEpisodesCommandSpec describes podcast episodes in the catalog.
func newPodcastEpisodesCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.episodes",
		Path:        []string{"podcast", "episodes"},
		Summary:     "List podcast episodes",
		Description: "List Podcast Index episodes for one feed ID, with published transcripts.",
		Usage:       "moth podcast episodes --feed-id <feed-id> [flags]",
		Examples: []string{
			"moth podcast episodes --feed-id 101",
			"moth podcast episodes --feed-id 101 --fulltext --max-results 10",
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"feed_id":{"type":"integer"}},"required":["feed_id"]}`,
		),
		Flags: []FlagSpec{
			{Name: "feed-id", Type: "int", Required: true, Description: "Podcast Index feed ID"},
			{Name: "fulltext", Type: "bool", Description: "request full episode text"},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newPodcastAudioCommandSpec describes podcast audio in the catalog.
func newPodcastAudioCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.audio",
		Path:        []string{"podcast", "audio"},
		Summary:     "Download podcast episode audio",
		Description: "Stream one podcast episode enclosure into an output file.",
		Usage:       "moth podcast audio <feed-url> <episode-guid> --output-file <path> [flags]",
		Examples: []string{
			"moth podcast audio https://feed.test/rss episode-guid --output-file episode.mp3",
			"moth podcast audio https://feed.test/rss episode-guid --output-file episode.mp3 --content-type audio/mpeg",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{` +
				`"feed_url":{"type":"string"},` +
				`"episode_guid":{"type":"string"},` +
				`"output_file":{"type":"string"}},` +
				`"required":["feed_url","episode_guid","output_file"]}`,
		),
		Flags: []FlagSpec{
			{Name: "content-type", Type: "stringArray", Description: "allowed audio content type"},
			{Name: "output-file", Type: "string", Required: true, Description: "write the audio to a file"},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newPodcastTranscribeCommandSpec describes podcast transcribe in the catalog.
func newPodcastTranscribeCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.transcribe",
		Path:        []string{"podcast", "transcribe"},
		Summary:     "Transcribe one podcast episode",
		Description: "Download one podcast episode and transcribe it through one provider.",
		Usage:       "moth podcast transcribe <feed-url> <episode-guid> [flags]",
		Examples: []string{
			"moth podcast transcribe https://feed.test/rss episode-guid --provider assemblyai --diarization",
			"moth podcast transcribe https://feed.test/rss episode-guid --provider openai",
			"moth podcast transcribe --capabilities --provider openai",
		},
		Effects:      []Effect{EffectRemoteRead, EffectRemoteWrite, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{` +
				`"feed_url":{"type":"string"},` +
				`"episode_guid":{"type":"string"}},` +
				`"required":["feed_url","episode_guid"]}`,
		),
		Flags: []FlagSpec{
			{
				Name:        "provider",
				Type:        "string",
				Description: `transcription provider (default "assemblyai")`,
			},
			{Name: "language", Type: "string", Description: "transcription language"},
			{Name: "model", Type: "string", Description: "transcription model"},
			{Name: "diarization", Type: "bool", Description: "label speakers in the transcript"},
			{Name: "speaker-name", Type: "stringArray", Description: "known speaker name"},
			{Name: "capabilities", Type: "bool", Description: "print provider capabilities"},
			{Name: "response-format", Type: "string", Description: "OpenAI response format"},
			{
				Name:        "timestamp-granularity",
				Type:        "stringArray",
				Description: "OpenAI timestamp granularity",
			},
		},
		ExitCodes: standardExitCodes(),
	}
}

// newPodcastTranscriptCommandSpec describes podcast transcript in the catalog.
func newPodcastTranscriptCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.transcript",
		Path:        []string{"podcast", "transcript"},
		Summary:     "Read one podcast episode transcript",
		Description: "Download one published podcast transcript and render it as plain text.",
		Usage:       "moth podcast transcript <feed-id> <episode-guid> [flags]",
		Examples: []string{
			"moth podcast transcript 101 episode-guid",
			"moth podcast transcript 101 episode-guid --language fr --format srt",
		},
		Effects:      []Effect{EffectRemoteRead},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{` +
				`"feed_id":{"type":"integer"},` +
				`"episode_guid":{"type":"string"}},` +
				`"required":["feed_id","episode_guid"]}`,
		),
		Flags: []FlagSpec{
			{Name: "language", Type: "string", Description: "transcript language filter"},
			{Name: "type", Type: "string", Description: "transcript MIME type filter"},
			{Name: "format", Type: "string", Description: "transcript format: vtt, srt, text, or json"},
		},
		ExitCodes: standardExitCodes(),
	}
}
