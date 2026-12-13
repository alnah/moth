package config

import "testing"

// TestLoadFileAcceptsMaxTextBytesLimit requires limits.max_text_bytes to be a
// supported config field, so the extracted-text ceiling can be raised or
// lowered without a command flag.
func TestLoadFileAcceptsMaxTextBytesLimit(t *testing.T) {
	path := writeConfigFile(t, `{"limits": {"max_text_bytes": 200000}}`)

	if _, err := LoadFile(path); err != nil {
		t.Fatalf("LoadFile() error = %v, want limits.max_text_bytes accepted", err)
	}
}
