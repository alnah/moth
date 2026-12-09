package config

import "testing"

//nolint:gocyclo // Test keeps load, presence and merge assertions explicit.
func TestLoadFilePhase3ContainerFieldsAndMerge(t *testing.T) {
	got, err := LoadFile(writeConfigFile(t, `{
		"browser": {
			"backend": "podman",
			"isolation": "container",
			"image": "moth/browser:test",
			"seccomp_profile": "/etc/moth/seccomp.json"
		}
	}`))
	if err != nil {
		t.Fatalf("LoadFile() error = %v", err)
	}
	if got.Browser.Backend != "podman" || got.Browser.Isolation != "container" ||
		got.Browser.Image != "moth/browser:test" || got.Browser.SeccompProfile != "/etc/moth/seccomp.json" {
		t.Fatalf("LoadFile() browser = %#v", got.Browser)
	}
	if !got.Presence.BrowserBackend || !got.Presence.BrowserIsolation ||
		!got.Presence.BrowserImage || !got.Presence.BrowserSeccompProfile {
		t.Fatalf("LoadFile() presence = %#v", got.Presence)
	}

	base := RuntimeConfig{
		BrowserBin:            "/base/chrome",
		BrowserBackend:        "auto",
		BrowserIsolation:      "host",
		BrowserImage:          "base/image",
		BrowserSeccompProfile: "/base/seccomp.json",
	}
	merged, applied := MergeFileConfig(base, got, FieldSet{})
	if merged.BrowserBackend != "podman" || merged.BrowserIsolation != "container" ||
		merged.BrowserImage != "moth/browser:test" || merged.BrowserSeccompProfile != "/etc/moth/seccomp.json" {
		t.Fatalf("MergeFileConfig() = %#v", merged)
	}
	if !applied.BrowserBackend || !applied.BrowserIsolation ||
		!applied.BrowserImage || !applied.BrowserSeccompProfile {
		t.Fatalf("MergeFileConfig() applied = %#v", applied)
	}
}
