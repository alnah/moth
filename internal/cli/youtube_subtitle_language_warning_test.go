package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// subtitleLanguageCase describes one requested and produced language combination.
type subtitleLanguageCase struct {
	name         string
	languages    []string
	files        []string
	wantWarnings []string
}

func TestYouTubeSubtitlesWarnsOnlyForUnavailableRequestedLanguages(t *testing.T) {
	cases := []subtitleLanguageCase{
		{
			name:         "one requested language missing",
			languages:    []string{"en", "fr"},
			files:        []string{"video.en.vtt"},
			wantWarnings: []string{"language_unavailable"},
		},
		{
			name:         "every requested language present",
			languages:    []string{"en", "fr"},
			files:        []string{"video.en.vtt", "video.fr.vtt"},
			wantWarnings: []string{},
		},
		{
			name:         "no requested language",
			files:        []string{"video.fr.vtt"},
			wantWarnings: []string{},
		},
		{
			name:         "requested language case differs",
			languages:    []string{"EN"},
			files:        []string{"video.en.vtt"},
			wantWarnings: []string{},
		},
		{
			name:         "requested regional variant matches base language",
			languages:    []string{"fr-FR"},
			files:        []string{"video.fr.vtt"},
			wantWarnings: []string{},
		},
		{
			name:         "produced regional variant matches base language",
			languages:    []string{"fr"},
			files:        []string{"video.fr-FR.vtt"},
			wantWarnings: []string{},
		},
		{
			name:         "every requested language missing",
			languages:    []string{"en"},
			files:        []string{"video.fr.vtt"},
			wantWarnings: []string{"language_unavailable"},
		},
		{
			name:         "multiple missing languages warn once",
			languages:    []string{"en", "fr", "de"},
			files:        []string{"video.en.vtt"},
			wantWarnings: []string{"language_unavailable"},
		},
		{
			name:         "duplicate requested language warns once",
			languages:    []string{"en", "en", "fr"},
			files:        []string{"video.en.vtt"},
			wantWarnings: []string{"language_unavailable"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harness := newCommandHarness()
			dir := t.TempDir()
			paths := make([]string, len(tc.files))
			for index, name := range tc.files {
				paths[index] = filepath.Join(dir, name)
			}
			harness.ytdlp.subtitlePaths = paths

			args := []string{
				"youtube", "subtitles", "https://youtu.be/video123",
				"--output-dir", dir,
			}
			for _, language := range tc.languages {
				args = append(args, "--language", language)
			}

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if code := ExitCode(err); code != exitSuccess {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitSuccess)
			}

			document := decodeSubtitleLanguagePack(t, stdout)
			if !slices.Equal(document.Warnings, tc.wantWarnings) {
				t.Fatalf("pack warnings = %v, want %v", document.Warnings, tc.wantWarnings)
			}
			for index, item := range document.Items {
				if len(item.Warnings) != 0 {
					t.Fatalf("items[%d].warnings = %v, want none at item level", index, item.Warnings)
				}
			}

			wantArtifacts := make([]wantArtifact, len(paths))
			for index, path := range paths {
				wantArtifacts[index] = wantArtifact{
					Path:          path,
					ContentType:   "text/vtt",
					MetadataPaths: index == 0,
				}
			}
			assertArtifactManifest(t, stdout, wantArtifacts...)

			for _, path := range paths {
				if _, statErr := os.Stat(path); statErr != nil {
					t.Fatalf("existing subtitle %q was not kept: %v", path, statErr)
				}
			}
		})
	}
}

// subtitleLanguagePack mirrors the public pack warning contract.
type subtitleLanguagePack struct {
	Type     string   `json:"type"`
	Warnings []string `json:"warnings"`
	Items    []struct {
		Warnings []string `json:"warnings"`
	} `json:"items"`
}

// decodeSubtitleLanguagePack decodes one subtitle content pack.
func decodeSubtitleLanguagePack(t *testing.T, payload string) subtitleLanguagePack {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("content pack payload is empty")
	}

	var document subtitleLanguagePack
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode content pack %q: %v", payload, err)
	}
	if document.Type != "content_pack" {
		t.Fatalf("pack type = %q, want %q", document.Type, "content_pack")
	}

	return document
}
