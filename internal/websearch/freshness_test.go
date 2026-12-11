package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSearchWebSendsFreshnessParameter pins the Brave freshness contract: one
// closed freshness value reaches the provider as the freshness query parameter,
// and an unset value omits the parameter instead of sending an empty one.
func TestSearchWebSendsFreshnessParameter(t *testing.T) {
	tests := []struct {
		name      string
		freshness string
		want      string
		wantParam bool
	}{
		{name: "day", freshness: "pd", want: "pd", wantParam: true},
		{name: "week", freshness: "pw", want: "pw", wantParam: true},
		{name: "month", freshness: "pm", want: "pm", wantParam: true},
		{name: "year", freshness: "py", want: "py", wantParam: true},
		{name: "unset", wantParam: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				query := r.URL.Query()
				if got := query.Get("q"); got != "freshness window" {
					t.Errorf("q = %q, want %q", got, "freshness window")
				}
				if got := query.Has("freshness"); got != tt.wantParam {
					t.Errorf("freshness parameter present = %t, want %t", got, tt.wantParam)
				}
				if got := query.Get("freshness"); got != tt.want {
					t.Errorf("freshness = %q, want %q", got, tt.want)
				}
				writeJSONResponse(t, w, `{"type":"search","web":{"type":"search","results":[]}}`)
			}))
			defer server.Close()

			client := newBraveTestClient(t, server)

			_, err := client.SearchWeb(context.Background(), Options{
				Query:     "freshness window",
				Freshness: tt.freshness,
			})
			if err != nil {
				t.Fatalf("SearchWeb error = %v, want nil", err)
			}
		})
	}
}
