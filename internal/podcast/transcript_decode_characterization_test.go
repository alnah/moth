package podcast

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// TestDecodeEpisodeDocumentCharacterizationDecodesEpisode pins that a valid
// /episodes/byguid document decodes every episode field, including transcripts,
// and ignores unknown provider fields.
func TestDecodeEpisodeDocumentCharacterizationDecodesEpisode(t *testing.T) {
	const guid = "episode-17"

	body := []byte(`{
		"status":"true",
		"count":1,
		"episode":{
			"id":9001,
			"feedId":101,
			"title":"Episode 17",
			"description":"Episode description",
			"link":"https://example.com/episodes/17",
			"guid":"episode-17",
			"datePublished":1700000000,
			"duration":3600,
			"enclosureUrl":"https://cdn.example/episode-17.mp3",
			"enclosureType":"audio/mpeg",
			"enclosureLength":123456,
			"transcripts":[
				{"url":"https://cdn.example/episode-17.vtt","type":"text/vtt","language":"fr"},
				{"url":"https://cdn.example/episode-17.srt","type":"application/srt"}
			],
			"unknownField":"ignored"
		}
	}`)

	want := podcastEpisode{
		ID:              9001,
		FeedID:          101,
		Title:           "Episode 17",
		Description:     "Episode description",
		Link:            "https://example.com/episodes/17",
		GUID:            guid,
		DatePublished:   1700000000,
		Duration:        3600,
		EnclosureURL:    "https://cdn.example/episode-17.mp3",
		EnclosureType:   "audio/mpeg",
		EnclosureLength: 123456,
		Transcripts: []Transcript{
			{URL: "https://cdn.example/episode-17.vtt", Type: "text/vtt", Language: "fr"},
			{URL: "https://cdn.example/episode-17.srt", Type: "application/srt"},
		},
	}

	got, err := decodeEpisodeDocument(body, guid)
	if err != nil {
		t.Fatalf("decodeEpisodeDocument error = %v, want nil", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("decoded episode mismatch (-want +got):\n%s", diff)
	}
}

// TestDecodeEpisodeDocumentCharacterizationReportsNotFound pins that an empty
// body and every unknown-GUID placeholder decode to a not-found error naming
// the requested GUID, never a decode error.
func TestDecodeEpisodeDocumentCharacterizationReportsNotFound(t *testing.T) {
	const requestedGUID = "episode-17"

	tests := []struct {
		name string
		body string
	}{
		{name: "empty body", body: ""},
		{name: "whitespace body", body: " \n\t "},
		{name: "top level null", body: "null"},
		{name: "empty object", body: `{}`},
		{name: "episode null", body: `{"episode":null}`},
		{name: "episode null with whitespace", body: `{"episode": null }`},
		{name: "empty episode array", body: `{"status":"true","episode":[],"count":0}`},
		{name: "empty episode object", body: `{"status":"true","episode":{}}`},
		{name: "episode missing identifiers", body: `{"episode":{"title":"no identifiers"}}`},
		{name: "episode zero id", body: `{"episode":{"id":0,"guid":"episode-17"}}`},
		{name: "episode empty guid", body: `{"episode":{"id":9001,"guid":""}}`},
		{name: "episode null fields", body: `{"episode":{"id":null,"guid":null}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEpisodeDocument([]byte(tt.body), requestedGUID)

			assertDecodeCharacterizationZeroEpisode(t, got)
			if err == nil {
				t.Fatal("decodeEpisodeDocument error = nil, want not found")
			}
			want := `podcast episode "episode-17": episode not found`
			if err.Error() != want {
				t.Fatalf("decodeEpisodeDocument error = %q, want %q", err.Error(), want)
			}
			if errors.Is(err, errDocumentDecode) {
				t.Fatalf("decodeEpisodeDocument error = %v, want no decode sentinel", err)
			}
		})
	}
}

// TestDecodeEpisodeDocumentCharacterizationUsesRequestedGUIDForNotFound pins
// that the not-found message names the requested GUID, not the GUID carried by
// the provider payload.
func TestDecodeEpisodeDocumentCharacterizationUsesRequestedGUIDForNotFound(t *testing.T) {
	body := []byte(`{"episode":{"id":0,"guid":"body-guid"}}`)

	_, err := decodeEpisodeDocument(body, "requested-guid")

	want := `podcast episode "requested-guid": episode not found`
	if err == nil || err.Error() != want {
		t.Fatalf("decodeEpisodeDocument error = %v, want %q", err, want)
	}
}

// TestDecodeEpisodeDocumentCharacterizationRejectsInvalidJSON pins that
// malformed JSON, non-object documents, and mistyped episode fields keep the
// decode error, wrap the decode sentinel, name the endpoint, and leak no body.
func TestDecodeEpisodeDocumentCharacterizationRejectsInvalidJSON(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{name: "truncated document", body: `{"status":"true","episode":`},
		{name: "non JSON body", body: `RAW-BODY-MARKER`},
		{name: "top level array", body: `[]`},
		{name: "top level string", body: `"episode"`},
		{name: "trailing garbage", body: `{"episode":{"id":9001,"guid":"episode-17"}} trailing`},
		{name: "episode string", body: `{"episode":"episode-17"}`},
		{name: "episode number", body: `{"episode":9001}`},
		{name: "episode non empty array", body: `{"episode":[{"id":9001,"guid":"episode-17"}]}`},
		{name: "episode array with inner whitespace", body: `{"episode":[ ]}`},
		{name: "episode id string", body: `{"episode":{"id":"9001","guid":"episode-17"}}`},
		{name: "episode guid number", body: `{"episode":{"id":9001,"guid":17}}`},
		{name: "episode feed id string", body: `{"episode":{"id":9001,"feedId":"101","guid":"episode-17"}}`},
		{name: "episode transcripts string", body: `{"episode":{"id":9001,"guid":"episode-17","transcripts":"none"}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEpisodeDocument([]byte(tt.body), "episode-17")

			assertDecodeCharacterizationZeroEpisode(t, got)
			assertDecodeCharacterizationDecodeError(t, err)
		})
	}
}

// TestDecodeEpisodeDocumentCharacterizationDoesNotMatchGUID pins that the
// decoder only requires a non-empty GUID and ID; lookup owns the GUID mismatch
// and feed checks.
func TestDecodeEpisodeDocumentCharacterizationDoesNotMatchGUID(t *testing.T) {
	body := []byte(`{"episode":{"id":9001,"guid":"other-guid"}}`)

	got, err := decodeEpisodeDocument(body, "requested-guid")
	if err != nil {
		t.Fatalf("decodeEpisodeDocument error = %v, want nil", err)
	}
	if got.GUID != "other-guid" {
		t.Fatalf("decoded GUID = %q, want other-guid", got.GUID)
	}
}

// TestDecodeEpisodeDocumentCharacterizationAcceptsEdgeIdentifiers pins that
// only a zero ID or empty GUID is rejected: negative IDs and whitespace GUIDs
// still decode.
func TestDecodeEpisodeDocumentCharacterizationAcceptsEdgeIdentifiers(t *testing.T) {
	tests := []struct {
		name     string
		body     string
		wantID   int
		wantGUID string
	}{
		{
			name:     "negative id",
			body:     `{"episode":{"id":-1,"guid":"episode-17"}}`,
			wantID:   -1,
			wantGUID: "episode-17",
		},
		{
			name:     "whitespace guid",
			body:     `{"episode":{"id":9001,"guid":" "}}`,
			wantID:   9001,
			wantGUID: " ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEpisodeDocument([]byte(tt.body), "episode-17")
			if err != nil {
				t.Fatalf("decodeEpisodeDocument error = %v, want nil", err)
			}
			if got.ID != tt.wantID || got.GUID != tt.wantGUID {
				t.Fatalf("decoded episode ID/GUID = %d/%q, want %d/%q", got.ID, got.GUID, tt.wantID, tt.wantGUID)
			}
		})
	}
}

// TestDecodeEpisodePayloadCharacterizationZeroPlaceholders pins that empty,
// whitespace, null, empty array, and empty object payloads decode to the zero
// episode with no error; required fields are enforced one level up.
func TestDecodeEpisodePayloadCharacterizationZeroPlaceholders(t *testing.T) {
	tests := []struct {
		name string
		raw  []byte
	}{
		{name: "nil payload", raw: nil},
		{name: "empty payload", raw: []byte{}},
		{name: "whitespace payload", raw: []byte(" \n\t ")},
		{name: "null payload", raw: []byte("null")},
		{name: "null payload with whitespace", raw: []byte(" null ")},
		{name: "empty array payload", raw: []byte("[]")},
		{name: "empty array payload with whitespace", raw: []byte(" [] ")},
		{name: "empty object payload", raw: []byte("{}")},
		{name: "zero identifier payload", raw: []byte(`{"id":0,"guid":""}`)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEpisodePayload(tt.raw)
			if err != nil {
				t.Fatalf("decodeEpisodePayload error = %v, want nil", err)
			}
			assertDecodeCharacterizationZeroEpisode(t, got)
		})
	}
}

// TestDecodeEpisodePayloadCharacterizationDecodesEpisode pins that a valid
// episode object decodes its identifiers and transcript list.
func TestDecodeEpisodePayloadCharacterizationDecodesEpisode(t *testing.T) {
	raw := []byte(`{
		"id":9001,
		"feedId":101,
		"guid":"episode-17",
		"transcripts":[{"url":"https://cdn.example/episode-17.vtt","type":"text/vtt","language":"fr"}]
	}`)

	want := podcastEpisode{
		ID:     9001,
		FeedID: 101,
		GUID:   "episode-17",
		Transcripts: []Transcript{
			{URL: "https://cdn.example/episode-17.vtt", Type: "text/vtt", Language: "fr"},
		},
	}

	got, err := decodeEpisodePayload(raw)
	if err != nil {
		t.Fatalf("decodeEpisodePayload error = %v, want nil", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Fatalf("decoded payload mismatch (-want +got):\n%s", diff)
	}
}

// TestDecodeEpisodePayloadCharacterizationRejectsInvalidJSON pins that
// malformed payloads, non-object payloads, and mistyped fields keep the decode
// error wrapping the decode sentinel.
func TestDecodeEpisodePayloadCharacterizationRejectsInvalidJSON(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "truncated payload", raw: `{"id":9001`},
		{name: "non JSON payload", raw: `RAW-BODY-MARKER`},
		{name: "array with episode", raw: `[{"id":9001,"guid":"episode-17"}]`},
		{name: "array with inner whitespace", raw: `[ ]`},
		{name: "string payload", raw: `"episode-17"`},
		{name: "number payload", raw: `9001`},
		{name: "mistyped id", raw: `{"id":"9001","guid":"episode-17"}`},
		{name: "mistyped transcripts", raw: `{"id":9001,"guid":"episode-17","transcripts":{"url":"x"}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := decodeEpisodePayload([]byte(tt.raw))

			assertDecodeCharacterizationZeroEpisode(t, got)
			assertDecodeCharacterizationDecodeError(t, err)
		})
	}
}

// TestEpisodeNotFoundErrorCharacterization pins the not-found message format:
// the GUID is quoted with Go %q escaping, and the error carries no decode
// sentinel.
func TestEpisodeNotFoundErrorCharacterization(t *testing.T) {
	tests := []struct {
		name string
		guid string
		want string
	}{
		{
			name: "plain guid",
			guid: "episode-17",
			want: `podcast episode "episode-17": episode not found`,
		},
		{
			name: "empty guid",
			guid: "",
			want: `podcast episode "": episode not found`,
		},
		{
			name: "guid with quotes",
			guid: `guid "17"`,
			want: `podcast episode "guid \"17\"": episode not found`,
		},
		{
			name: "guid with newline",
			guid: "guid\nline",
			want: `podcast episode "guid\nline": episode not found`,
		},
		{
			name: "guid with format verb",
			guid: "100%s",
			want: `podcast episode "100%s": episode not found`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := episodeNotFoundError(tt.guid)

			if err == nil {
				t.Fatal("episodeNotFoundError error = nil, want non-nil")
			}
			if err.Error() != tt.want {
				t.Fatalf("episodeNotFoundError error = %q, want %q", err.Error(), tt.want)
			}
			if errors.Is(err, errDocumentDecode) {
				t.Fatalf("episodeNotFoundError error = %v, want no decode sentinel", err)
			}
		})
	}
}

// assertDecodeCharacterizationZeroEpisode fails when a decoded episode is not
// the zero value.
func assertDecodeCharacterizationZeroEpisode(t *testing.T, got podcastEpisode) {
	t.Helper()

	if diff := cmp.Diff(podcastEpisode{}, got); diff != "" {
		t.Fatalf("decoded episode mismatch (-want zero +got):\n%s", diff)
	}
}

// assertDecodeCharacterizationDecodeError fails unless err wraps the decode
// sentinel, names the transcript endpoint, hides the not-found wording, and
// leaks no raw body marker.
func assertDecodeCharacterizationDecodeError(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("decode error = nil, want non-nil")
	}
	if !errors.Is(err, errDocumentDecode) {
		t.Fatalf("decode error = %v, want errors.Is(err, errDocumentDecode)", err)
	}
	if !strings.Contains(err.Error(), transcriptEpisodePath) {
		t.Fatalf("decode error = %v, want endpoint %s", err, transcriptEpisodePath)
	}
	if strings.Contains(strings.ToLower(err.Error()), "episode not found") {
		t.Fatalf("decode error = %v, want no not-found wording", err)
	}
	if strings.Contains(err.Error(), "RAW-BODY-MARKER") {
		t.Fatalf("decode error = %v, want no raw body marker", err)
	}
}
