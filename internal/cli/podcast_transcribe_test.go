package cli

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/audio"
	"github.com/alnah/skixx/internal/podcast"
	"github.com/alnah/skixx/internal/transcription"
)

func TestPodcastTranscribeCommandIsRegistered(t *testing.T) {
	cmd := NewRootCommand(newCommandHarness().deps)

	found, _, err := cmd.Find([]string{"podcast", "transcribe"})
	if err != nil {
		t.Fatalf("find podcast transcribe: %v", err)
	}
	if got := found.CommandPath(); got != "skixx podcast transcribe" {
		t.Fatalf("command path = %q, want skixx podcast transcribe", got)
	}
}

func TestPodcastTranscribeDownloadsToPrivateTemporaryFileBeforeTranscribing(t *testing.T) {
	var sequence []string
	harness := newCommandHarness()
	harness.podcastAudio.sequence = &sequence
	harness.audio.sequence = &sequence
	harness.transcription.sequence = &sequence
	harness.audio.prepared = audio.Prepared{
		Path:             "/tmp/skixx-mono.mp3",
		ChannelsOriginal: 2,
		ChannelsSent:     1,
		Downmixed:        true,
		Cleanup: func() error {
			sequence = append(sequence, "cleanup")
			return nil
		},
	}

	_, stderr, err := harness.execute(
		"podcast", "transcribe", "https://feed.test/rss", "episode-17",
		"--max-bytes", "4096",
	)
	if err != nil {
		t.Fatalf("execute podcast transcribe: %v\nstderr: %s", err, stderr)
	}

	if harness.podcastAudio.toFileCalls != 1 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 1", harness.podcastAudio.toFileCalls)
	}
	if harness.podcastAudio.calls != 0 {
		t.Fatalf("DownloadEpisodeAudio calls = %d, want 0 for streaming download", harness.podcastAudio.calls)
	}
	wantOptions := podcast.AudioDownloadOptions{
		FeedURL:     "https://feed.test/rss",
		EpisodeGUID: "episode-17",
		MaxBytes:    4096,
	}
	if !reflect.DeepEqual(harness.podcastAudio.toFileRequest, wantOptions) {
		t.Fatalf(
			"download options = %#v, want %#v",
			harness.podcastAudio.toFileRequest,
			wantOptions,
		)
	}

	assertPrivatePodcastTemporaryPath(t, harness)
	if harness.audio.calls != 1 {
		t.Fatalf("Prepare calls = %d, want 1", harness.audio.calls)
	}
	if len(harness.audio.sourcePaths) != 1 || harness.audio.sourcePaths[0] != harness.podcastAudio.toFilePath {
		t.Fatalf(
			"Prepare source paths = %#v, want [%q]",
			harness.audio.sourcePaths,
			harness.podcastAudio.toFilePath,
		)
	}
	if harness.transcription.calls != 1 {
		t.Fatalf("Transcribe calls = %d, want 1", harness.transcription.calls)
	}
	if got := harness.transcription.request.FilePath; got != "/tmp/skixx-mono.mp3" {
		t.Fatalf("request file path = %q, want prepared mono path", got)
	}

	wantSequence := []string{"download", "prepare", "transcribe", "cleanup"}
	if !reflect.DeepEqual(sequence, wantSequence) {
		t.Fatalf("call sequence = %#v, want %#v", sequence, wantSequence)
	}
	assertPathRemoved(t, harness.podcastAudio.toFilePath)
}

func TestPodcastTranscribeCleansTemporaryAudioAfterTranscriptionError(t *testing.T) {
	var sequence []string
	transcribeErr := errors.New("provider failed")
	harness := newCommandHarness()
	harness.podcastAudio.sequence = &sequence
	harness.audio.sequence = &sequence
	harness.transcription.sequence = &sequence
	harness.transcription.err = transcribeErr
	harness.audio.prepared = audio.Prepared{
		Path: "/tmp/skixx-mono.mp3",
		Cleanup: func() error {
			sequence = append(sequence, "cleanup")
			return nil
		},
	}

	_, stderr, err := harness.execute("podcast", "transcribe", "https://feed.test/rss", "episode-17")
	if err == nil {
		t.Fatal("execute podcast transcribe error = nil, want transcription error")
	}
	if !errors.Is(err, transcribeErr) {
		t.Fatalf("error = %v, want transcription failure context", err)
	}
	if stderr == "" {
		t.Fatal("stderr = empty, want stable JSON error")
	}

	wantSequence := []string{"download", "prepare", "transcribe", "cleanup"}
	if !reflect.DeepEqual(sequence, wantSequence) {
		t.Fatalf("call sequence = %#v, want %#v", sequence, wantSequence)
	}
	assertPathRemoved(t, harness.podcastAudio.toFilePath)
}

func TestPodcastTranscribeStopsWhenDownloadFails(t *testing.T) {
	downloadErr := errors.New("download failed")
	harness := newCommandHarness()
	harness.podcastAudio.toFileErr = downloadErr

	_, stderr, err := harness.execute("podcast", "transcribe", "https://feed.test/rss", "episode-17")
	if err == nil {
		t.Fatal("execute podcast transcribe error = nil, want download error")
	}
	if !errors.Is(err, downloadErr) {
		t.Fatalf("error = %v, want download failure context", err)
	}
	if stderr == "" {
		t.Fatal("stderr = empty, want stable JSON error")
	}
	if harness.podcastAudio.toFileCalls != 1 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 1", harness.podcastAudio.toFileCalls)
	}
	if harness.audio.calls != 0 {
		t.Fatalf("Prepare calls = %d, want 0 after download failure", harness.audio.calls)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0 after download failure", harness.transcription.calls)
	}
	assertPathRemoved(t, harness.podcastAudio.toFilePath)
}

func TestPodcastTranscribeStopsWhenAudioPreparationFails(t *testing.T) {
	prepareErr := errors.New("prepare failed")
	harness := newCommandHarness()
	harness.audio.err = prepareErr

	_, stderr, err := harness.execute("podcast", "transcribe", "https://feed.test/rss", "episode-17")
	if err == nil {
		t.Fatal("execute podcast transcribe error = nil, want prepare error")
	}
	if !errors.Is(err, prepareErr) {
		t.Fatalf("error = %v, want prepare failure context", err)
	}
	if stderr == "" {
		t.Fatal("stderr = empty, want stable JSON error")
	}
	if harness.podcastAudio.toFileCalls != 1 {
		t.Fatalf("DownloadEpisodeAudioToFile calls = %d, want 1", harness.podcastAudio.toFileCalls)
	}
	if harness.audio.calls != 1 {
		t.Fatalf("Prepare calls = %d, want 1", harness.audio.calls)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0 after prepare failure", harness.transcription.calls)
	}
	assertPathRemoved(t, harness.podcastAudio.toFilePath)
}

func TestPodcastTranscribeForwardsProviderAndFeatureFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want transcription.Request
	}{
		{
			name: "assemblyai features",
			args: []string{
				"--provider", "assemblyai",
				"--language", "fr",
				"--model", "assemblyai-stt-3-7",
				"--diarization",
				"--speaker-name", "Alice",
				"--speaker-name", "Bob",
			},
			want: transcription.Request{
				FilePath: "/tmp/skixx-mono.mp3",
				Language: "fr",
				Provider: transcription.ProviderAssemblyAI,
				Model:    "assemblyai-stt-3-7",
				Features: transcription.Features{
					Diarization:  true,
					SpeakerNames: []string{"Alice", "Bob"},
				},
			},
		},
		{
			name: "openai provider",
			args: []string{
				"--provider", "openai",
				"--language", "en",
				"--model", "whisper-1",
			},
			want: transcription.Request{
				FilePath: "/tmp/skixx-mono.mp3",
				Language: "en",
				Provider: transcription.ProviderOpenAI,
				Model:    "whisper-1",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.audio.prepared = audio.Prepared{Path: "/tmp/skixx-mono.mp3"}

			args := append([]string{"podcast", "transcribe", "https://feed.test/rss", "episode-17"}, tt.args...)
			_, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if !reflect.DeepEqual(harness.transcription.request, tt.want) {
				t.Fatalf(
					"transcription request = %#v, want %#v",
					harness.transcription.request,
					tt.want,
				)
			}
		})
	}
}

// assertPrivatePodcastTemporaryPath checks the temp file shape observed by the
// downloader: it must exist before the call, live in the temp pattern namespace,
// and remain owner-only.
func assertPrivatePodcastTemporaryPath(t *testing.T, harness *commandHarness) {
	t.Helper()

	if harness.podcastAudio.toFilePath == "" {
		t.Fatal("download destination = empty, want temporary file path")
	}
	if harness.podcastAudio.pathStatErr != nil {
		t.Fatalf("stat download destination %q: %v", harness.podcastAudio.toFilePath, harness.podcastAudio.pathStatErr)
	}
	if harness.podcastAudio.pathInfo == nil {
		t.Fatal("download destination info = nil, want existing temporary file")
	}
	base := filepath.Base(harness.podcastAudio.toFilePath)
	if !strings.HasPrefix(base, "skixx-podcast-") {
		t.Fatalf("temporary file name = %q, want skixx-podcast-* prefix", base)
	}
	if runtime.GOOS != "windows" && harness.podcastAudio.pathInfo.Mode().Perm() != 0o600 {
		t.Fatalf(
			"temporary file mode = %o, want 600",
			harness.podcastAudio.pathInfo.Mode().Perm(),
		)
	}
}

// assertPathRemoved checks the command removed one owned temporary file.
func assertPathRemoved(t *testing.T, path string) {
	t.Helper()

	if path == "" {
		t.Fatal("cleanup path = empty, want temporary file path")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stat cleaned path %q: %v, want not exist", path, err)
	}
}
