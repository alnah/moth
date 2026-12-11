package websearch

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func TestSearchWebMapsRateLimitHeadersToNumbers(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		want    map[string]any
	}{
		{
			name: "comma separated limit keeps first number",
			headers: map[string]string{
				"X-RateLimit-Limit":     "50, 0",
				"X-RateLimit-Remaining": "47",
				"X-RateLimit-Reset":     "3600",
			},
			want: map[string]any{
				"rate_limit_limit":     50,
				"rate_limit_remaining": 47,
				"rate_limit_reset":     3600,
			},
		},
		{
			name: "non numeric values are omitted",
			headers: map[string]string{
				"X-RateLimit-Limit":     "many",
				"X-RateLimit-Remaining": "unknown",
				"X-RateLimit-Reset":     "soon",
			},
			want: nil,
		},
		{
			name: "non numeric values are omitted next to numeric ones",
			headers: map[string]string{
				"X-RateLimit-Limit":     "50, 0",
				"X-RateLimit-Remaining": "unknown",
				"X-RateLimit-Reset":     "3600",
			},
			want: map[string]any{
				"rate_limit_limit": 50,
				"rate_limit_reset": 3600,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for key, value := range test.headers {
					w.Header().Set(key, value)
				}
				writeJSONResponse(t, w, `{"type":"search","web":{"type":"search","results":[]}}`)
			}))
			defer server.Close()

			client := newBraveTestClient(t, server)

			result, err := client.SearchWeb(context.Background(), Options{Query: "rate limits"})
			if err != nil {
				t.Fatalf("SearchWeb error = %v, want nil", err)
			}

			if !reflect.DeepEqual(result.Metadata, test.want) {
				t.Fatalf("metadata = %#v, want %#v", result.Metadata, test.want)
			}
		})
	}
}
