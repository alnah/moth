package cli

import (
	"fmt"
	"slices"
	"strings"
)

// subtitleLanguageCodes validates and canonicalizes the requested subtitle
// language codes for yt-dlp. The result keeps request order and is lowercased
// and trimmed; an empty request returns nil. The first invalid code fails with
// an invalid_arguments error raised before yt-dlp runs.
func subtitleLanguageCodes(languages []string) ([]string, error) {
	if len(languages) == 0 {
		return nil, nil
	}

	codes := make([]string, 0, len(languages))
	for _, language := range languages {
		code, err := subtitleLanguageCode(language)
		if err != nil {
			return nil, newInvalidArgumentsError(err)
		}
		codes = append(codes, code)
	}

	return codes, nil
}

// subtitleLanguageCode canonicalizes and validates one subtitle language tag.
// The base subtag must be a known ISO 639-1 code and optional "-" separated
// subtags must be non-empty, so "pt-BR" and "zh-Hans" become "pt-br" and
// "zh-hans". Case and surrounding whitespace are ignored.
func subtitleLanguageCode(language string) (string, error) {
	tag := normalizeLanguageTag(language)
	parts := strings.Split(tag, "-")
	if !isISO6391LanguageCode(parts[0]) {
		return "", invalidLanguageCodeError(
			language,
			"want a known ISO 639-1 code such as en or fr, optionally with a region suffix such as en-US",
		)
	}
	for _, subtag := range parts[1:] {
		if subtag == "" {
			return "", invalidLanguageCodeError(language, "region subtags must not be empty")
		}
	}

	return tag, nil
}

// normalizeLanguageTag lowercases a language tag and trims surrounding
// whitespace. It is the single normalization step shared by validation and
// produced-file matching.
func normalizeLanguageTag(language string) string {
	return strings.ToLower(strings.TrimSpace(language))
}

// isISO6391LanguageCode reports whether code is a known ISO 639-1 base code.
// The comparison is exact, so callers pass the lowercased base subtag.
func isISO6391LanguageCode(code string) bool {
	return slices.Contains(iso6391LanguageCodes, code)
}

// invalidLanguageCodeError builds the rejection message for one --language
// request and the reason it failed.
func invalidLanguageCodeError(language, reason string) error {
	return fmt.Errorf("invalid --language value %q: %s", language, reason)
}
