package cli

import (
	"fmt"
	"slices"
	"strings"
)

// iso6391LanguageCodes lists the ISO 639-1 base language codes accepted by
// --language. Entries are canonical lowercase and sorted.
var iso6391LanguageCodes = []string{
	"aa", "ab", "ae", "af", "ak", "am", "an", "ar", "as", "av", "ay", "az",
	"ba", "be", "bg", "bi", "bm", "bn", "bo", "br", "bs",
	"ca", "ce", "ch", "co", "cr", "cs", "cu", "cv", "cy",
	"da", "de", "dv", "dz",
	"ee", "el", "en", "eo", "es", "et", "eu",
	"fa", "ff", "fi", "fj", "fo", "fr", "fy",
	"ga", "gd", "gl", "gn", "gu", "gv",
	"ha", "he", "hi", "ho", "hr", "ht", "hu", "hy", "hz",
	"ia", "id", "ie", "ig", "ii", "ik", "io", "is", "it", "iu",
	"ja", "jv",
	"ka", "kg", "ki", "kj", "kk", "kl", "km", "kn", "ko", "kr", "ks", "ku", "kv", "kw", "ky",
	"la", "lb", "lg", "li", "ln", "lo", "lt", "lu", "lv",
	"mg", "mh", "mi", "mk", "ml", "mn", "mr", "ms", "mt", "my",
	"na", "nb", "nd", "ne", "ng", "nl", "nn", "no", "nr", "nv", "ny",
	"oc", "oj", "om", "or", "os",
	"pa", "pi", "pl", "ps", "pt",
	"qu",
	"rm", "rn", "ro", "ru", "rw",
	"sa", "sc", "sd", "se", "sg", "si", "sk", "sl", "sm", "sn", "so", "sq", "sr", "ss", "st", "su", "sv", "sw",
	"ta", "te", "tg", "th", "ti", "tk", "tl", "tn", "to", "tr", "ts", "tt", "tw", "ty",
	"ug", "uk", "ur", "uz",
	"ve", "vi", "vo",
	"wa", "wo",
	"xh",
	"yi", "yo",
	"za", "zh", "zu",
}

// subtitleLanguageCodes validates the requested subtitle language codes and
// returns them trimmed and lowercased for yt-dlp. An empty request stays empty.
// Every rejection is an invalid_arguments error raised before yt-dlp runs.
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

// subtitleLanguageCode validates and canonicalizes one subtitle language code.
// The code must start with a known ISO 639-1 base and may carry non-empty
// "-" separated subtags, so "pt-BR" and "zh-Hans" are accepted as "pt-br" and
// "zh-hans".
func subtitleLanguageCode(language string) (string, error) {
	code := strings.ToLower(strings.TrimSpace(language))
	parts := strings.Split(code, "-")
	if !slices.Contains(iso6391LanguageCodes, parts[0]) {
		return "", fmt.Errorf(
			"invalid --language value %q: want a known ISO 639-1 code such as en or fr, "+
				"optionally with a region suffix such as en-US",
			language,
		)
	}
	for _, part := range parts[1:] {
		if part == "" {
			return "", fmt.Errorf(
				"invalid --language value %q: region subtags must not be empty",
				language,
			)
		}
	}

	return code, nil
}
