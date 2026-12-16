package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/egress"
)

func TestServerMoveCallErrorMappingCharacterization(t *testing.T) {
	corruptWrappedInUnavailable := fmt.Errorf(
		"%w: %w",
		browser.ErrBrowserStateUnavailable,
		browser.ErrBrowserStateCorrupt,
	)
	isolationWrappedInUnavailable := fmt.Errorf(
		"%w: %w",
		browser.ErrBrowserStateUnavailable,
		ErrBrowserIsolationUnavailable,
	)
	isolationAndCorrupt := fmt.Errorf(
		"%w: %w",
		browser.ErrBrowserStateCorrupt,
		ErrBrowserIsolationUnavailable,
	)

	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "method not found wins",
			err:  fmt.Errorf("dispatch: %w: unknown.method", errMethodNotFound),
			want: CodeMethodNotFound,
		},
		{
			name: "invalid params maps to protocol error",
			err:  fmt.Errorf("decode: %w: missing field", errInvalidParams),
			want: CodeProtocolError,
		},
		{
			name: "egress blocked keeps dedicated code",
			err:  fmt.Errorf("fetch: %w: host blocked", egress.ErrBlockedDestination),
			want: CodeEgressBlocked,
		},
		{
			name: "corrupt state wins over unavailable state",
			err:  fmt.Errorf("connect: %w", corruptWrappedInUnavailable),
			want: CodeBrowserStateCorrupt,
		},
		{
			name: "isolation wins over unavailable state",
			err:  fmt.Errorf("connect: %w", isolationWrappedInUnavailable),
			want: CodeBrowserIsolationUnavailable,
		},
		{
			name: "isolation wins over corrupt state",
			err:  fmt.Errorf("connect: %w", isolationAndCorrupt),
			want: CodeBrowserIsolationUnavailable,
		},
		{
			name: "state unavailable alone",
			err:  fmt.Errorf("connect: %w", browser.ErrBrowserStateUnavailable),
			want: CodeBrowserStateUnavailable,
		},
		{
			name: "generic failure",
			err:  errors.New("worker exploded"),
			want: CodeMethodFailed,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := callErrorCode(tt.err); got != tt.want {
				t.Fatalf("callErrorCode(%v) = %q, want %q", tt.err, got, tt.want)
			}
		})
	}

	if code, ok := sentinelCallErrorCode(errors.New("worker exploded")); ok || code != "" {
		t.Fatalf("sentinelCallErrorCode(generic) = (%q, %t), want empty false", code, ok)
	}
}

func TestServerMoveChromiumSanitationCharacterization(t *testing.T) {
	t.Run("network code extraction", func(t *testing.T) {
		tests := []struct {
			name    string
			message string
			want    string
		}{
			{name: "absent", message: "navigation failed without code", want: ""},
			{
				name:    "stops at delimiter",
				message: "navigate: net::ERR_TUNNEL_CONNECTION_FAILED: proxy refused",
				want:    "net::ERR_TUNNEL_CONNECTION_FAILED",
			},
			{
				name:    "keeps digits and underscores",
				message: "prefix net::ERR_HTTP2_PROTOCOL_ERROR trailing",
				want:    "net::ERR_HTTP2_PROTOCOL_ERROR",
			},
			{
				name:    "stops before lowercase",
				message: "net::ERR_ABORTED lower",
				want:    "net::ERR_ABORTED",
			},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := chromiumNetworkCode(tt.message); got != tt.want {
					t.Fatalf("chromiumNetworkCode(%q) = %q, want %q", tt.message, got, tt.want)
				}
			})
		}
	})

	t.Run("network code bytes", func(t *testing.T) {
		tests := []struct {
			name      string
			character byte
			want      bool
		}{
			{name: "uppercase", character: 'A', want: true},
			{name: "digit", character: '7', want: true},
			{name: "underscore", character: '_', want: true},
			{name: "lowercase", character: 'a', want: false},
			{name: "hyphen", character: '-', want: false},
			{name: "space", character: ' ', want: false},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := isNetworkCodeByte(tt.character); got != tt.want {
					t.Fatalf("isNetworkCodeByte(%q) = %t, want %t", tt.character, got, tt.want)
				}
			})
		}
	})

	t.Run("new call error strips chromium dump", func(t *testing.T) {
		err := errors.New(
			"navigate persistent page: net::ERR_TUNNEL_CONNECTION_FAILED " +
				"at /tmp/profile/secret-token raw CDP dump",
		)
		callErr := newCallError(err)
		if callErr.Code != CodeNavigationFailed {
			t.Fatalf("Code = %q, want %q", callErr.Code, CodeNavigationFailed)
		}
		if callErr.Message != "navigation failed: net::ERR_TUNNEL_CONNECTION_FAILED" {
			t.Fatalf("Message = %q, want sanitized network code only", callErr.Message)
		}
		for _, leaked := range []string{"/tmp/profile", "secret-token", "raw CDP dump"} {
			if strings.Contains(callErr.Message, leaked) {
				t.Fatalf("Message = %q, must not leak %q", callErr.Message, leaked)
			}
		}
	})

	t.Run("generic error keeps message", func(t *testing.T) {
		callErr := newCallError(errors.New("worker exploded"))
		if callErr.Code != CodeMethodFailed || callErr.Message != "worker exploded" {
			t.Fatalf("CallError = %#v, want generic failure with original message", callErr)
		}
	})
}

func TestServerMoveDecodeParamsCharacterization(t *testing.T) {
	tests := []struct {
		name         string
		params       json.RawMessage
		wantURL      string
		wantContains string
		wantSyntax   bool
	}{
		{
			name:    "valid",
			params:  json.RawMessage(`{"url":"https://example.test/page","max_bytes":12}`),
			wantURL: "https://example.test/page",
		},
		{
			name:         "absent",
			wantContains: "invalid params: missing params",
		},
		{
			name:         "unknown field",
			params:       json.RawMessage(`{"url":"https://example.test","extra":1}`),
			wantContains: `unknown field "extra"`,
		},
		{
			name:         "trailing document",
			params:       json.RawMessage(`{"url":"https://example.test"} {}`),
			wantContains: "invalid params: trailing JSON document",
		},
		{
			name:         "malformed json",
			params:       json.RawMessage(`{"url":}`),
			wantContains: "invalid params:",
			wantSyntax:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var params FetchRenderedParams
			err := decodeParams(tt.params, &params)
			if tt.wantURL != "" {
				if err != nil {
					t.Fatalf("decodeParams() error = %v, want nil", err)
				}
				if params.URL != tt.wantURL || params.MaxBytes != 12 {
					t.Fatalf("params = %#v, want URL %q and MaxBytes 12", params, tt.wantURL)
				}
				return
			}
			if !errors.Is(err, errInvalidParams) {
				t.Fatalf("decodeParams() error = %v, want errInvalidParams", err)
			}
			if !strings.Contains(err.Error(), tt.wantContains) {
				t.Fatalf("decodeParams() error = %q, want %q", err, tt.wantContains)
			}
			if tt.wantSyntax {
				if _, ok := errors.AsType[*json.SyntaxError](err); !ok {
					t.Fatalf("decodeParams() error = %v, want wrapped json.SyntaxError", err)
				}
			}
		})
	}
}

func TestServerMoveWriteReplyCharacterization(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		reply      Reply
		wantStatus int
		wantBody   string
	}{
		{
			name:       "result reply",
			status:     http.StatusOK,
			reply:      Reply{Result: json.RawMessage(`{"ok":true}`)},
			wantStatus: http.StatusOK,
			wantBody:   `{"result":{"ok":true}}` + "\n",
		},
		{
			name:   "error reply with custom status",
			status: http.StatusCreated,
			reply: Reply{Error: &CallError{
				Code:    CodeProtocolError,
				Message: "bad params",
			}},
			wantStatus: http.StatusCreated,
			wantBody:   `{"error":{"code":"daemon_protocol_error","message":"bad params"}}` + "\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writeReply(recorder, tt.status, tt.reply)
			if recorder.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", recorder.Code, tt.wantStatus)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			if got := recorder.Body.String(); got != tt.wantBody {
				t.Fatalf("body = %q, want %q", got, tt.wantBody)
			}
			if !json.Valid(recorder.Body.Bytes()) {
				t.Fatalf("body = %q, want valid JSON", recorder.Body.String())
			}
		})
	}
}

func TestServerMoveMarshalResultCharacterization(t *testing.T) {
	data, err := marshalResult(struct {
		OK bool `json:"ok"`
	}{OK: true})
	if err != nil {
		t.Fatalf("marshalResult() error = %v, want nil", err)
	}
	if string(data) != `{"ok":true}` {
		t.Fatalf("marshalResult() = %q, want {\"ok\":true}", data)
	}

	_, err = marshalResult(make(chan int))
	if err == nil {
		t.Fatal("marshalResult(chan) error = nil, want encode error")
	}
	if !strings.HasPrefix(err.Error(), "encode daemon result:") {
		t.Fatalf("marshalResult(chan) error = %q, want encode context", err)
	}
	if _, ok := errors.AsType[*json.UnsupportedTypeError](err); !ok {
		t.Fatalf("marshalResult(chan) error = %v, want wrapped json.UnsupportedTypeError", err)
	}
}

func TestServerMoveHandleCallFlowCharacterization(t *testing.T) {
	const token = "characterization-token"
	server := NewServer(ServerOptions{Version: "test-version", Token: token})
	t.Cleanup(func() { _ = server.Close() })

	handlerErrors := map[string]error{
		"test.invalid-params": fmt.Errorf("%w: missing field", errInvalidParams),
		"test.egress":         fmt.Errorf("%w: host blocked", egress.ErrBlockedDestination),
		"test.generic":        errors.New("worker exploded"),
		"test.corrupt": fmt.Errorf(
			"%w: %w",
			browser.ErrBrowserStateUnavailable,
			browser.ErrBrowserStateCorrupt,
		),
		"test.isolation": fmt.Errorf(
			"%w: %w",
			browser.ErrBrowserStateUnavailable,
			ErrBrowserIsolationUnavailable,
		),
		"test.navigation": errors.New(
			"navigate page: net::ERR_CONNECTION_REFUSED raw dump secret",
		),
	}
	for method, handlerErr := range handlerErrors {
		server.handlers[method] = func(
			context.Context,
			requestMetadata,
			json.RawMessage,
		) (json.RawMessage, error) {
			return nil, handlerErr
		}
	}

	tests := []struct {
		name           string
		method         string
		params         json.RawMessage
		wantCode       string
		wantMessage    string
		forbiddenParts []string
	}{
		{
			name:        "unknown method",
			method:      "unknown.method",
			wantCode:    CodeMethodNotFound,
			wantMessage: "method not found: unknown.method",
		},
		{
			name:        "invalid params via registered handler",
			method:      "test.invalid-params",
			wantCode:    CodeProtocolError,
			wantMessage: "invalid params: missing field",
		},
		{
			name:        "missing params via fetch rendered",
			method:      MethodFetchRendered,
			wantCode:    CodeProtocolError,
			wantMessage: "invalid params: missing params",
		},
		{
			name:        "egress blocked",
			method:      "test.egress",
			wantCode:    CodeEgressBlocked,
			wantMessage: "egress destination blocked: host blocked",
		},
		{
			name:        "generic failure",
			method:      "test.generic",
			wantCode:    CodeMethodFailed,
			wantMessage: "worker exploded",
		},
		{
			name:        "corrupt state priority",
			method:      "test.corrupt",
			wantCode:    CodeBrowserStateCorrupt,
			wantMessage: "browser state unavailable: browser state corrupt",
		},
		{
			name:        "isolation priority",
			method:      "test.isolation",
			wantCode:    CodeBrowserIsolationUnavailable,
			wantMessage: "browser state unavailable: browser isolation unavailable",
		},
		{
			name:           "navigation failure sanitation",
			method:         "test.navigation",
			wantCode:       CodeNavigationFailed,
			wantMessage:    "navigation failed: net::ERR_CONNECTION_REFUSED",
			forbiddenParts: []string{"raw dump", "secret"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := postCharacterizationCall(
				t,
				server,
				token,
				Call{Method: tt.method, Params: tt.params},
			)
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
			}
			if got := recorder.Header().Get("Content-Type"); got != "application/json" {
				t.Fatalf("Content-Type = %q, want application/json", got)
			}
			var reply Reply
			if err := json.Unmarshal(recorder.Body.Bytes(), &reply); err != nil {
				t.Fatalf("decode reply: %v", err)
			}
			if reply.Error == nil {
				t.Fatalf("reply = %#v, want error", reply)
			}
			if reply.Error.Code != tt.wantCode {
				t.Fatalf("error code = %q, want %q", reply.Error.Code, tt.wantCode)
			}
			if reply.Error.Message != tt.wantMessage {
				t.Fatalf("error message = %q, want %q", reply.Error.Message, tt.wantMessage)
			}
			for _, part := range tt.forbiddenParts {
				if strings.Contains(reply.Error.Message, part) {
					t.Fatalf("error message = %q, must not contain %q", reply.Error.Message, part)
				}
			}
		})
	}
}

func postCharacterizationCall(
	t *testing.T,
	server *Server,
	token string,
	call Call,
) *httptest.ResponseRecorder {
	t.Helper()
	data, err := json.Marshal(call)
	if err != nil {
		t.Fatalf("marshal call: %v", err)
	}
	request := httptest.NewRequestWithContext(
		context.Background(),
		http.MethodPost,
		CallPath,
		strings.NewReader(string(data)),
	)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	return recorder
}
