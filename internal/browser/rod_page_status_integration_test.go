//go:build browser

package browser

import (
	"net/http"
	"testing"
	"time"
)

// TestRodPoolOpenPageExposesNavigationStatus pins the real Rod contract: an
// opened page reports the HTTP status observed during navigation.
func TestRodPoolOpenPageExposesNavigationStatus(t *testing.T) {
	server := newBrowserTestServer(t, func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch request.URL.Path {
		case "/ok":
			_, _ = writer.Write([]byte(`<!doctype html><title>OK</title>`))
		case "/missing":
			writer.WriteHeader(http.StatusNotFound)
			_, _ = writer.Write([]byte(`<!doctype html><title>Missing</title>`))
		default:
			http.NotFound(writer, request)
		}
	})

	pool := newBrowserPool(t)
	ctx := newBrowserTestContext(t, 20*time.Second)
	tests := []struct {
		name string
		path string
		want int
	}{
		{name: "ok", path: "/ok", want: http.StatusOK},
		{name: "missing", path: "/missing", want: http.StatusNotFound},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			page, err := pool.OpenPage(ctx, OpenPageRequest{
				ProfileName: "status",
				SessionName: testCase.name,
				URL:         server.URL + testCase.path,
			})
			handleBrowserUnavailable(t, err)
			if err != nil {
				t.Fatalf("OpenPage(%s real Rod page) error = %v, want nil", testCase.path, err)
			}
			if page.Status != testCase.want {
				t.Fatalf("OpenPage(%s real Rod page) status = %d, want %d", testCase.path, page.Status, testCase.want)
			}
		})
	}
}
