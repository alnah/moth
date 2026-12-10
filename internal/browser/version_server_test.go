package browser

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func newBrowserVersionServer(t *testing.T, debugURL string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.Path != "/json/version" {
			t.Errorf("version path = %q, want /json/version", request.URL.Path)
		}
		writer.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(writer).Encode(map[string]string{"webSocketDebuggerUrl": debugURL})
	}))
	t.Cleanup(server.Close)
	return server
}
