package cli

import (
	"errors"
	"log/slog"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// maxVerboseChain bounds the causes kept in one verbose trace, outermost first,
// so a deep error chain cannot flood stderr.
const maxVerboseChain = 8

// verboseURLPattern matches an absolute HTTP URL inside an error message.
var verboseURLPattern = regexp.MustCompile(`https?://[^\s"'<>]+`)

// verboseAttemptPattern matches the attempt count reported by retrying clients.
var verboseAttemptPattern = regexp.MustCompile(`(?i)\b(\d+) attempts?\b`)

// sensitiveQuerySegments lists query key segments whose values never reach a
// verbose trace.
var sensitiveQuerySegments = map[string]struct{}{
	"token":         {},
	"secret":        {},
	"password":      {},
	"passwd":        {},
	"key":           {},
	"apikey":        {},
	"sig":           {},
	"signature":     {},
	"auth":          {},
	"authorization": {},
	"credential":    {},
	"credentials":   {},
	"session":       {},
}

// providerCommandGroups lists command groups that call a remote provider.
var providerCommandGroups = map[string]struct{}{
	"web":     {},
	"youtube": {},
	"podcast": {},
}

// verboseErrorAttrs describes err for a verbose finished trace, in this order:
// cause, step, url, and attempt. cause and step are always present; url and
// attempt only when the chain names them. Every value is redacted, so a
// sensitive query value never reaches the log. It returns nil when err yields
// no cause message.
func verboseErrorAttrs(err error) []slog.Attr {
	chain := errorChain(err)
	if len(chain) == 0 {
		return nil
	}

	joined := strings.Join(chain, " <- ")
	attributes := []slog.Attr{
		slog.String("cause", redactVerboseText(joined)),
		slog.String("step", verboseStep(chain)),
	}
	if rawURL := verboseURLPattern.FindString(joined); rawURL != "" {
		attributes = append(attributes, slog.String("url", redactVerboseURL(rawURL)))
	}
	if attempt, found := verboseAttempt(joined); found {
		attributes = append(attributes, slog.Int("attempt", attempt))
	}
	return attributes
}

// errorChain returns the messages of err and its wrapped causes, outermost
// first, bounded to maxVerboseChain entries. A message already contained in an
// earlier entry is dropped, so wrapped context does not repeat. An error whose
// Error hides its cause from its text still contributes every cause reachable
// through Unwrap. An error with Unwrap() []error contributes only its causes,
// because its own text joins them.
func errorChain(err error) []string {
	chain := make([]string, 0, maxVerboseChain)
	collectErrorChain(&chain, err)
	return chain
}

// collectErrorChain appends the messages reachable from err until chain reaches
// maxVerboseChain entries.
func collectErrorChain(chain *[]string, err error) {
	if err == nil || len(*chain) >= maxVerboseChain {
		return
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			collectErrorChain(chain, cause)
		}
		return
	}
	if message := chainMessage(err); message != "" && !redundantChainMessage(*chain, message) {
		*chain = append(*chain, message)
	}
	collectErrorChain(chain, errors.Unwrap(err))
}

// chainMessage returns the message one error contributes to a chain. A command
// error contributes its user-facing message, which keeps context its cause does
// not carry; a rendered command error contributes nothing because it only marks
// the cause as already written.
func chainMessage(err error) string {
	// Direct type switch: errors.As would traverse the chain and re-enter the
	// wrapped errors this walker already visits.
	switch typed := err.(type) { //nolint:errorlint // Shallow chain walk, see comment above.
	case *commandError:
		if typed.message != "" {
			return typed.message
		}
		return typed.Error()
	case renderedCommandError:
		return ""
	default:
		return err.Error()
	}
}

// redundantChainMessage reports whether message is already contained in an
// earlier chain entry.
func redundantChainMessage(chain []string, message string) bool {
	for _, known := range chain {
		if strings.Contains(known, message) {
			return true
		}
	}
	return false
}

// verboseStep names the failing operation: the first context segment of the
// outermost cause, following the "<verb> <object>: cause" convention. chain
// must not be empty. The result is redacted like every other trace value.
func verboseStep(chain []string) string {
	step, _, _ := strings.Cut(chain[0], ": ")
	return redactVerboseText(step)
}

// verboseAttempt returns the first positive attempt count named by text, such
// as "3 attempts", and reports false when text names no usable count.
func verboseAttempt(text string) (int, bool) {
	match := verboseAttemptPattern.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}
	attempt, err := strconv.Atoi(match[1])
	if err != nil || attempt <= 0 {
		return 0, false
	}
	return attempt, true
}

// commandProvider returns the remote provider group named by the second segment
// of a Cobra command path, such as "web" for "moth web fetch". It returns ""
// when the path has no such segment or the segment is not a provider group.
func commandProvider(commandPath string) string {
	segments := strings.Split(commandPath, " ")
	if len(segments) < 2 {
		return ""
	}
	if _, found := providerCommandGroups[segments[1]]; !found {
		return ""
	}
	return segments[1]
}

// redactVerboseText rewrites every HTTP URL in text with its redacted form.
func redactVerboseText(text string) string {
	return verboseURLPattern.ReplaceAllStringFunc(text, redactVerboseURL)
}

// redactVerboseURL removes sensitive query parameters from rawURL. It keeps the
// scheme, host, path, fragment, and non-sensitive query values so the trace
// still names the failing resource, and returns rawURL unchanged when no query
// key is sensitive. Redacted queries are re-encoded, so their parameters appear
// sorted by key.
func redactVerboseURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		if index := strings.IndexByte(rawURL, '?'); index >= 0 {
			return rawURL[:index]
		}
		return rawURL
	}

	query := parsed.Query()
	redacted := false
	for key := range query {
		if isSensitiveQueryKey(key) {
			query.Del(key)
			redacted = true
		}
	}
	if !redacted {
		return rawURL
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

// isSensitiveQueryKey reports whether key names a credential-bearing query
// parameter. Keys split on common separators, so access_token and api-key both
// match while an unrelated key such as design does not.
func isSensitiveQueryKey(key string) bool {
	segments := strings.FieldsFunc(strings.ToLower(key), func(r rune) bool {
		return r == '_' || r == '-' || r == '.'
	})
	for _, segment := range segments {
		if _, found := sensitiveQuerySegments[segment]; found {
			return true
		}
	}
	return false
}
