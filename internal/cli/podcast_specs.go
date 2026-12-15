package cli

import "encoding/json"

// newPodcastSearchCommandSpec describes podcast search in the catalog.
func newPodcastSearchCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "podcast.search",
		Path:        []string{"podcast", "search"},
		Summary:     "Search podcasts",
		Description: "Search the Podcast Index for shows matching one query.",
		Usage:       "skixx podcast search <query> [flags]",
		Examples: []string{
			`skixx podcast search "skixx"`,
			`skixx podcast search "skixx" --fulltext --clean`,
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
		Usage:       "skixx podcast episodes --feed-id <feed-id> [flags]",
		Examples: []string{
			"skixx podcast episodes --feed-id 101",
			"skixx podcast episodes --feed-id 101 --fulltext --limit 10",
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
		Usage:       "skixx podcast audio <feed-url> <episode-guid> --output-file <path> [flags]",
		Examples: []string{
			"skixx podcast audio https://feed.test/rss episode-guid --output-file episode.mp3",
			"skixx podcast audio https://feed.test/rss episode-guid --output-file episode.mp3 --content-type audio/mpeg",
		},
		Effects:      []Effect{EffectRemoteRead, EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactFile},
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{` +
				`"feed_url":{"type":"string"},` +
				`"episode_guid":{"type":"string"}},` +
				`"required":["feed_url","episode_guid"]}`,
		),
		Flags: []FlagSpec{
			{Name: "content-type", Type: "stringArray", Description: "allowed audio content type"},
			{Name: "max-bytes", Type: "int64", Description: maxBytesFlagUsage},
			artifactFlagSpec(ArtifactFile, true),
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
		Usage:       "skixx podcast transcribe <feed-url> <episode-guid> [flags]",
		Examples: []string{
			"skixx podcast transcribe https://feed.test/rss episode-guid --provider assemblyai --diarization",
			"skixx podcast transcribe https://feed.test/rss episode-guid --provider openai",
			"skixx podcast transcribe --capabilities --provider openai",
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
		Flags:     transcribeFlagSpecs(),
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
		Usage:       "skixx podcast transcript <feed-id> <episode-guid> [flags]",
		Examples: []string{
			"skixx podcast transcript 101 episode-guid",
			"skixx podcast transcript 101 episode-guid --language fr --format srt",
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
