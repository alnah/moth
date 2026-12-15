package extract_test

import (
	"testing"

	"github.com/alnah/skixx/internal/extract"
)

func TestParseModeAcceptsSupportedModes(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want extract.Mode
	}{
		{name: "auto", raw: "auto", want: extract.ModeAuto},
		{name: "trafilatura", raw: "trafilatura", want: extract.ModeTrafilatura},
		{name: "visible", raw: "visible", want: extract.ModeVisible},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := extract.ParseMode(test.raw)
			if err != nil {
				t.Fatalf("ParseMode(%q) error = %v, want nil", test.raw, err)
			}
			if got != test.want {
				t.Fatalf("ParseMode(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}

func TestParseModeRejectsUnsupportedModes(t *testing.T) {
	tests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "unknown", raw: "readability"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := extract.ParseMode(test.raw)
			if err == nil {
				t.Fatalf("ParseMode(%q) error = nil, want error", test.raw)
			}
		})
	}
}
