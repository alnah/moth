package cli

import (
	"fmt"
	"slices"
	"strings"

	"github.com/alnah/skixx/internal/transcription"
)

// enumFlag is one flag with a closed value set. name is the flag name without
// leading dashes and appears in rejection messages. label prefixes the help
// text. accepted lists the canonical lowercase values in display order.
type enumFlag struct {
	name     string
	label    string
	accepted []string
}

// description renders the help text as "label: value, value, ..." so help,
// schema, and rejection messages read from the same value set.
func (flag enumFlag) description() string {
	return flag.label + ": " + flag.values()
}

// values joins the accepted values for help and rejection messages.
func (flag enumFlag) values() string {
	return strings.Join(flag.accepted, ", ")
}

// canonical returns the lowercase form of raw when accepted contains it
// case-insensitively. Empty raw stays empty so an unset optional flag remains
// unset instead of failing.
func (flag enumFlag) canonical(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}

	return flag.match(raw)
}

// accept reports whether raw is an accepted value, ignoring case and treating
// empty input as unset. It keeps the caller's spelling, so callers that need
// the canonical value use canonical instead.
func (flag enumFlag) accept(raw string) error {
	if raw == "" {
		return nil
	}

	_, err := flag.match(raw)

	return err
}

// canonicalAll canonicalizes every raw value in order. Empty elements are
// rejected because list flags must spell every value.
func (flag enumFlag) canonicalAll(raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	values := make([]string, 0, len(raw))
	for _, value := range raw {
		canonical, err := flag.match(value)
		if err != nil {
			return nil, err
		}
		values = append(values, canonical)
	}

	return values, nil
}

// match canonicalizes one value and names both the rejected input and every
// accepted value when no match exists.
func (flag enumFlag) match(raw string) (string, error) {
	canonical := strings.ToLower(raw)
	if slices.Contains(flag.accepted, canonical) {
		return canonical, nil
	}

	return "", fmt.Errorf(
		"invalid --%s value %q: accepted values are %s",
		flag.name,
		raw,
		flag.values(),
	)
}

// Closed flag value sets, validated locally before any provider call. Values
// are case-insensitive on input and canonical lowercase on output.
var (
	searchSafeSearchFlag = enumFlag{
		name:     "safe",
		label:    "safe-search mode",
		accepted: []string{"off", "moderate", "strict"},
	}
	// searchLanguageFlag holds the ISO 639-1 codes Brave accepts for --lang.
	searchLanguageFlag = enumFlag{
		name:     "lang",
		label:    "search language code (ISO 639-1)",
		accepted: iso6391LanguageCodes,
	}
	// searchCountryFlag holds the ISO 3166-1 alpha-2 codes Brave accepts for
	// --country.
	searchCountryFlag = enumFlag{
		name:     "country",
		label:    "search country code (ISO 3166-1 alpha-2)",
		accepted: iso3166CountryCodes,
	}
	// searchFreshnessFlag holds the Brave freshness tokens for past day,
	// week, month, and year.
	searchFreshnessFlag = enumFlag{
		name:     "freshness",
		label:    "freshness window (past day, week, month, year)",
		accepted: []string{"pd", "pw", "pm", "py"},
	}
	youtubeSafeSearchFlag = enumFlag{
		name:     "safe",
		label:    "YouTube safe search",
		accepted: []string{"none", "moderate", "strict"},
	}
	// youtubeLanguageFlag holds the ISO 639-1 codes the YouTube Data API
	// accepts for --lang. Input is case-insensitive and canonicalized to
	// lowercase before any provider call.
	youtubeLanguageFlag = enumFlag{
		name:     "lang",
		label:    "YouTube relevance language code (ISO 639-1)",
		accepted: iso6391LanguageCodes,
	}
	openAIResponseFormatFlag = enumFlag{
		name:  "response-format",
		label: "OpenAI response format",
		accepted: []string{
			transcription.ResponseFormatJSON,
			transcription.ResponseFormatText,
			transcription.ResponseFormatSRT,
			transcription.ResponseFormatVerboseJSON,
			transcription.ResponseFormatVTT,
		},
	}
	timestampGranularityFlag = enumFlag{
		name:     "timestamp-granularity",
		label:    "OpenAI timestamp granularity",
		accepted: []string{"word", "segment"},
	}
)
