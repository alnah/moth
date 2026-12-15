package browser

import (
	"testing"

	"github.com/alnah/skixx/internal/egress"
)

func TestIsBlockedDestinationBodyRecognizesRefusalDocuments(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{
			name: "exact refusal body",
			body: egress.BlockedDestinationText,
			want: true,
		},
		{
			name: "refusal body with proxy trailing newline",
			body: egress.BlockedDestinationText + "\n",
			want: true,
		},
		{
			name: "html envelope",
			body: `<!doctype html><html><body><pre>` + egress.BlockedDestinationText + `</pre></body></html>`,
			want: true,
		},
		{
			name: "legitimate page mentioning the phrase in longer prose",
			body: `<!doctype html><html><head><title>Egress errors</title></head>` +
				`<body><p>This page explains how a ` + egress.BlockedDestinationText +
				` appears in proxy logs.</p></body></html>`,
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isBlockedDestinationBody([]byte(test.body)); got != test.want {
				t.Fatalf("isBlockedDestinationBody(%q) = %t, want %t", test.body, got, test.want)
			}
		})
	}
}
