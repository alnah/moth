// Package audit provides append-only JSONL audit events and TTY approval.
package audit

import (
	"net/url"
	"strings"
	"time"
)

// Event is one append-only browser audit record.
type Event struct {
	Time       time.Time `json:"time"`
	Action     string    `json:"action"`
	Scope      string    `json:"scope,omitempty"`
	Profile    string    `json:"profile,omitempty"`
	Session    string    `json:"session,omitempty"`
	PageID     string    `json:"page_id,omitempty"`
	Host       string    `json:"host,omitempty"`
	URL        string    `json:"url,omitempty"`
	Method     string    `json:"method,omitempty"`
	Result     string    `json:"result,omitempty"`
	Reason     string    `json:"reason,omitempty"`
	DurationMS int64     `json:"duration_ms,omitempty"`
	Mode       string    `json:"mode,omitempty"`
	Decision   string    `json:"decision,omitempty"`
}

// SanitizeURL removes userinfo, query string, and fragment from raw.
func SanitizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return sanitizeText(stripURISecretSuffix(raw))
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.ForceQuery = false
	parsed.Fragment = ""
	return sanitizeText(parsed.String())
}

// Sanitized returns an event safe for JSONL audit output.
func (event Event) Sanitized() Event {
	event.Action = sanitizeText(event.Action)
	event.Scope = sanitizeText(event.Scope)
	event.Profile = sanitizeText(event.Profile)
	event.Session = sanitizeText(event.Session)
	event.PageID = sanitizeText(event.PageID)
	event.Host = sanitizeText(event.Host)
	event.URL = SanitizeURL(event.URL)
	event.Method = sanitizeText(event.Method)
	event.Result = sanitizeText(event.Result)
	event.Reason = sanitizeText(event.Reason)
	event.Mode = sanitizeText(event.Mode)
	event.Decision = sanitizeText(event.Decision)
	return event
}

func stripURISecretSuffix(raw string) string {
	if index := strings.IndexAny(raw, "?#"); index >= 0 {
		raw = raw[:index]
	}
	if at := strings.LastIndex(raw, "@"); at >= 0 {
		if scheme := strings.Index(raw, "://"); scheme >= 0 && at > scheme+3 {
			raw = raw[:scheme+3] + raw[at+1:]
		} else if scheme < 0 {
			raw = raw[at+1:]
		}
	}
	return raw
}

func sanitizeText(value string) string {
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\x00", " ")
	return replacer.Replace(value)
}
