package cli

import "testing"

// TestParsePDFPageRange covers single pages, ranges, and rejected bounds.
func TestParsePDFPageRange(t *testing.T) {
	tests := []struct {
		raw     string
		want    pdfPageRange
		wantErr bool
	}{
		{raw: "", want: pdfPageRange{}},
		{raw: "5", want: pdfPageRange{First: 5, Last: 5}},
		{raw: "1-40", want: pdfPageRange{First: 1, Last: 40}},
		{raw: "0-2", wantErr: true},
		{raw: "4-2", wantErr: true},
		{raw: "1-", wantErr: true},
		{raw: "x", wantErr: true},
	}
	for _, test := range tests {
		got, err := parsePDFPageRange(test.raw)
		if test.wantErr {
			if err == nil {
				t.Errorf("parsePDFPageRange(%q) error = nil, want error", test.raw)
			}
			continue
		}
		if err != nil {
			t.Errorf("parsePDFPageRange(%q) error = %v", test.raw, err)
			continue
		}
		if got != test.want {
			t.Errorf("parsePDFPageRange(%q) = %+v, want %+v", test.raw, got, test.want)
		}
	}
}
