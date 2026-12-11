package cli

import (
	"fmt"
	"slices"
	"strings"
)

// Enum values accepted by flags validated locally before any provider call.
var (
	searchSafeSearchValues     = []string{"off", "moderate", "strict"}
	youtubeSafeSearchValues    = []string{"none", "moderate", "strict"}
	openAIResponseFormats      = []string{"json", "text", "srt", "verbose_json", "vtt"}
	timestampGranularityValues = []string{"word", "segment"}
)

// canonicalEnumValue returns the lowercase form of raw when accepted contains
// it case-insensitively. Empty raw stays empty so unset optional flags remain
// unset. name and accepted feed the invalid-arguments message.
func canonicalEnumValue(name string, raw string, accepted []string) (string, error) {
	if raw == "" {
		return "", nil
	}
	return matchEnumValue(name, raw, accepted)
}

// canonicalEnumValues canonicalizes every raw value in order. It rejects empty
// elements because list flags must spell every value.
func canonicalEnumValues(name string, raw []string, accepted []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}

	values := make([]string, 0, len(raw))
	for _, value := range raw {
		canonical, err := matchEnumValue(name, value, accepted)
		if err != nil {
			return nil, err
		}
		values = append(values, canonical)
	}

	return values, nil
}

// matchEnumValue canonicalizes one value and names both the rejected input and
// the accepted values when no match exists.
func matchEnumValue(name string, raw string, accepted []string) (string, error) {
	canonical := strings.ToLower(raw)
	if slices.Contains(accepted, canonical) {
		return canonical, nil
	}

	return "", fmt.Errorf(
		"invalid --%s value %q: accepted values are %s",
		name,
		raw,
		strings.Join(accepted, ", "),
	)
}
