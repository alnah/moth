package websearch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/alnah/skixx/internal/config"
	"github.com/alnah/skixx/internal/httpclient"
)

const transportTestAPIKey = "fictional-transport-test-token"

type transportDecodedResponse struct {
	Type  string `json:"type"`
	Value int    `json:"value"`
}

type transportCharacterizationRoundTripper func(*http.Request) (*http.Response, error)

func (roundTripper transportCharacterizationRoundTripper) RoundTrip(request *http.Request) (*http.Response, error) {
	return roundTripper(request)
}

var _ http.RoundTripper = transportCharacterizationRoundTripper(nil)

type transportTrackingBody struct {
	reader io.Reader
	closed bool
}

func (body *transportTrackingBody) Read(buffer []byte) (int, error) {
	return body.reader.Read(buffer)
}

func (body *transportTrackingBody) Close() error {
	body.closed = true
	return nil
}

type transportReadErrorBody struct {
	emitted bool
}

func (body *transportReadErrorBody) Read(buffer []byte) (int, error) {
	if body.emitted {
		return 0, errors.New("read failed")
	}
	body.emitted = true
	return copy(buffer, "partial body"), errors.New("read failed")
}

func (*transportReadErrorBody) Close() error {
	return nil
}

type transportContextKey struct{}

func newTransportTestClient(server *httptest.Server, apiKey string) *Client {
	return NewClient(Config{
		Credentials: config.Credentials{BraveAPIKey: apiKey},
		BaseURL:     server.URL,
		HTTPClient: httpclient.New(httpclient.Options{
			HTTPClient: server.Client(),
			Attempts:   1,
			Sleeper:    noWaitSleeper{},
		}),
	})
}

func newTransportRoundTripperClient(roundTripper http.RoundTripper) *Client {
	return NewClient(Config{
		Credentials: config.Credentials{BraveAPIKey: transportTestAPIKey},
		BaseURL:     "https://brave.invalid",
		HTTPClient: httpclient.New(httpclient.Options{
			HTTPClient: &http.Client{Transport: roundTripper},
			Attempts:   1,
			Sleeper:    noWaitSleeper{},
		}),
	})
}

func requireTransportErrorContains(t *testing.T, err error, substring string) {
	t.Helper()

	if err == nil {
		t.Fatalf("error = nil, want substring %q", substring)
	}
	if !strings.Contains(err.Error(), substring) {
		t.Fatalf("error = %v, want substring %q", err, substring)
	}
}

func requireTransportErrorOmitsKey(t *testing.T, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("error = nil, want non-nil error")
	}
	if strings.Contains(err.Error(), transportTestAPIKey) {
		t.Fatalf("error = %v, want no API key", err)
	}
}

func TestCharacterizeTransportRequestURL(t *testing.T) {
	tests := []struct {
		name      string
		baseURL   string
		endpoint  searchEndpoint
		options   Options
		wantHost  string
		wantPath  string
		wantQuery map[string]string
	}{
		{
			name:     "minimal options keep explicit zero offset",
			endpoint: webSearchEndpoint,
			options:  Options{Query: "gopher"},
			wantHost: "api.search.brave.com",
			wantPath: "/res/v1/web/search",
			wantQuery: map[string]string{
				"q":      "gopher",
				"offset": "0",
			},
		},
		{
			name:     "all options are encoded for images endpoint",
			baseURL:  "https://example.test",
			endpoint: imagesSearchEndpoint,
			options: Options{
				Query:      "gopher & security / go?",
				Count:      7,
				Country:    "FR",
				Language:   "fr",
				SafeSearch: "strict",
				Freshness:  "pw",
				Offset:     14,
			},
			wantHost: "example.test",
			wantPath: "/res/v1/images/search",
			wantQuery: map[string]string{
				"q":           "gopher & security / go?",
				"count":       "7",
				"country":     "FR",
				"search_lang": "fr",
				"safesearch":  "strict",
				"freshness":   "pw",
				"offset":      "14",
			},
		},
		{
			name:     "non-positive count omitted and negative offset defaults to zero",
			baseURL:  "https://example.test/",
			endpoint: videosSearchEndpoint,
			options:  Options{Query: "bounds", Count: -3, Offset: -5},
			wantHost: "example.test",
			wantPath: "/res/v1/videos/search",
			wantQuery: map[string]string{
				"q":      "bounds",
				"offset": "0",
			},
		},
		{
			name:     "zero count and offset",
			endpoint: webSearchEndpoint,
			options:  Options{Query: "zero", Count: 0, Offset: 0},
			wantHost: "api.search.brave.com",
			wantPath: "/res/v1/web/search",
			wantQuery: map[string]string{
				"q":      "zero",
				"offset": "0",
			},
		},
		{
			name:     "empty query still sent",
			endpoint: webSearchEndpoint,
			options:  Options{},
			wantHost: "api.search.brave.com",
			wantPath: "/res/v1/web/search",
			wantQuery: map[string]string{
				"q":      "",
				"offset": "0",
			},
		},
		{
			name:     "base url path prefix preserved",
			baseURL:  "https://example.test/prefix/",
			endpoint: webSearchEndpoint,
			options:  Options{Query: "prefix"},
			wantHost: "example.test",
			wantPath: "/prefix/res/v1/web/search",
			wantQuery: map[string]string{
				"q":      "prefix",
				"offset": "0",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			client := NewClient(Config{BaseURL: test.baseURL})

			parsed, err := url.Parse(client.requestURL(test.endpoint, test.options))
			if err != nil {
				t.Fatalf("parse request URL: %v", err)
			}
			if parsed.Scheme != "https" {
				t.Fatalf("scheme = %q, want https", parsed.Scheme)
			}
			if parsed.Host != test.wantHost {
				t.Fatalf("host = %q, want %q", parsed.Host, test.wantHost)
			}
			if parsed.Path != test.wantPath {
				t.Fatalf("path = %q, want %q", parsed.Path, test.wantPath)
			}

			query, err := url.ParseQuery(parsed.RawQuery)
			if err != nil {
				t.Fatalf("parse query: %v", err)
			}
			if len(query) != len(test.wantQuery) {
				t.Fatalf("query keys = %#v, want %#v", query, test.wantQuery)
			}
			for key, want := range test.wantQuery {
				if !query.Has(key) {
					t.Fatalf("query key %q missing from %q", key, parsed.RawQuery)
				}
				if got := query.Get(key); got != want {
					t.Fatalf("query %s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestCharacterizeTransportGetSendsHeadersAndDecodesTarget(t *testing.T) {
	type requestSnapshot struct {
		method             string
		path               string
		rawQuery           string
		token              string
		accept             string
		authorization      string
		proxyAuthorization string
	}

	received := make(chan requestSnapshot, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- requestSnapshot{
			method:             r.Method,
			path:               r.URL.Path,
			rawQuery:           r.URL.RawQuery,
			token:              r.Header.Get("X-Subscription-Token"),
			accept:             r.Header.Get("Accept"),
			authorization:      r.Header.Get("Authorization"),
			proxyAuthorization: r.Header.Get("Proxy-Authorization"),
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-RateLimit-Limit", "50, 0")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "3600")
		_, _ = io.WriteString(w, `{"type":"search","value":7}`)
	}))
	defer server.Close()

	client := newTransportTestClient(server, "  \t"+transportTestAPIKey+"\n  ")

	var target transportDecodedResponse
	metadata, err := client.get(
		context.Background(),
		webSearchEndpoint,
		Options{Query: "headers", Count: 3},
		&target,
	)
	if err != nil {
		t.Fatalf("get error = %v, want nil", err)
	}
	if target.Type != "search" || target.Value != 7 {
		t.Fatalf("decoded target = %#v, want type search value 7", target)
	}
	wantMetadata := map[string]any{
		"rate_limit_limit":     50,
		"rate_limit_remaining": 0,
		"rate_limit_reset":     3600,
	}
	if !reflect.DeepEqual(metadata, wantMetadata) {
		t.Fatalf("metadata = %#v, want %#v", metadata, wantMetadata)
	}

	snapshot := <-received
	if snapshot.method != http.MethodGet {
		t.Fatalf("method = %q, want GET", snapshot.method)
	}
	if snapshot.path != "/res/v1/web/search" {
		t.Fatalf("path = %q, want /res/v1/web/search", snapshot.path)
	}
	if snapshot.token != transportTestAPIKey {
		t.Fatalf("X-Subscription-Token = %q, want trimmed fictional token", snapshot.token)
	}
	if snapshot.accept != "application/json" {
		t.Fatalf("Accept = %q, want application/json", snapshot.accept)
	}
	if snapshot.authorization != "" {
		t.Fatalf("Authorization = %q, want empty", snapshot.authorization)
	}
	if snapshot.proxyAuthorization != "" {
		t.Fatalf("Proxy-Authorization = %q, want empty", snapshot.proxyAuthorization)
	}

	query, err := url.ParseQuery(snapshot.rawQuery)
	if err != nil {
		t.Fatalf("parse query: %v", err)
	}
	if query.Get("q") != "headers" {
		t.Fatalf("query q = %q, want headers", query.Get("q"))
	}
	if query.Get("count") != "3" {
		t.Fatalf("query count = %q, want 3", query.Get("count"))
	}
	if query.Get("offset") != "0" {
		t.Fatalf("query offset = %q, want 0", query.Get("offset"))
	}
}

func TestCharacterizeTransportGetRejectsMissingAPIKey(t *testing.T) {
	tests := []struct {
		name     string
		apiKey   string
		endpoint searchEndpoint
		wantErr  string
	}{
		{
			name:     "empty key on web",
			apiKey:   "",
			endpoint: webSearchEndpoint,
			wantErr:  "brave web search: api key is required",
		},
		{
			name:     "whitespace key on images",
			apiKey:   "   \t",
			endpoint: imagesSearchEndpoint,
			wantErr:  "brave images search: api key is required",
		},
		{
			name:     "newline key on videos",
			apiKey:   "\n  ",
			endpoint: videosSearchEndpoint,
			wantErr:  "brave videos search: api key is required",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				http.Error(w, "request should not happen", http.StatusInternalServerError)
			}))
			defer server.Close()

			client := newTransportTestClient(server, test.apiKey)
			var target transportDecodedResponse
			metadata, err := client.get(
				context.Background(),
				test.endpoint,
				Options{Query: "blocked"},
				&target,
			)
			if err == nil {
				t.Fatal("get error = nil, want missing API key error")
			}
			if err.Error() != test.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), test.wantErr)
			}
			if metadata != nil {
				t.Fatalf("metadata = %#v, want nil", metadata)
			}
			if requests.Load() != 0 {
				t.Fatalf("server requests = %d, want 0", requests.Load())
			}
		})
	}
}

func TestCharacterizeTransportGetStatusHandling(t *testing.T) {
	tests := []struct {
		name      string
		status    int
		body      string
		wantValue int
		wantErr   string
	}{
		{name: "200 accepted", status: http.StatusOK, body: `{"value":1}`, wantValue: 1},
		{name: "201 accepted", status: http.StatusCreated, body: `{"value":2}`, wantValue: 2},
		{name: "299 accepted", status: 299, body: `{"value":3}`, wantValue: 3},
		{
			name:    "300 rejected",
			status:  http.StatusMultipleChoices,
			body:    "  redirect  \n",
			wantErr: "brave web search failed: status 300: redirect",
		},
		{
			name:    "400 rejected",
			status:  http.StatusBadRequest,
			body:    "denied",
			wantErr: "brave web search failed: status 400: denied",
		},
		{
			name:    "401 rejected",
			status:  http.StatusUnauthorized,
			body:    "invalid subscription",
			wantErr: "brave web search failed: status 401: invalid subscription",
		},
		{
			name:    "403 rejected",
			status:  http.StatusForbidden,
			body:    "forbidden",
			wantErr: "brave web search failed: status 403: forbidden",
		},
		{
			name:    "404 rejected",
			status:  http.StatusNotFound,
			body:    "missing",
			wantErr: "brave web search failed: status 404: missing",
		},
		{
			name:    "429 rejected without retry",
			status:  http.StatusTooManyRequests,
			body:    "slow down",
			wantErr: "brave web search failed: status 429: slow down",
		},
		{
			name:    "500 rejected without retry",
			status:  http.StatusInternalServerError,
			body:    "server error",
			wantErr: "brave web search failed: status 500: server error",
		},
		{
			name:    "599 rejected",
			status:  599,
			body:    "custom error",
			wantErr: "brave web search failed: status 599: custom error",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(test.status)
				_, _ = io.WriteString(w, test.body)
			}))
			defer server.Close()

			client := newTransportTestClient(server, transportTestAPIKey)
			var target transportDecodedResponse
			metadata, err := client.get(
				context.Background(),
				webSearchEndpoint,
				Options{Query: "status"},
				&target,
			)

			if test.wantErr == "" {
				if err != nil {
					t.Fatalf("get error = %v, want nil", err)
				}
				if target.Value != test.wantValue {
					t.Fatalf("decoded value = %d, want %d", target.Value, test.wantValue)
				}
				if metadata != nil {
					t.Fatalf("metadata = %#v, want nil", metadata)
				}
				return
			}

			if err == nil {
				t.Fatal("get error = nil, want status error")
			}
			if err.Error() != test.wantErr {
				t.Fatalf("error = %q, want %q", err.Error(), test.wantErr)
			}
			if metadata != nil {
				t.Fatalf("metadata = %#v, want nil", metadata)
			}
			if target.Value != 0 {
				t.Fatalf("decoded value = %d, want zero on error", target.Value)
			}
			requireTransportErrorOmitsKey(t, err)
		})
	}
}

func TestCharacterizeTransportGetErrors(t *testing.T) {
	t.Run("build request error", func(t *testing.T) {
		client := NewClient(Config{
			Credentials: config.Credentials{BraveAPIKey: transportTestAPIKey},
			BaseURL:     "://bad-base-url",
		})

		var target transportDecodedResponse
		metadata, err := client.get(
			context.Background(),
			webSearchEndpoint,
			Options{Query: "bad base url"},
			&target,
		)
		requireTransportErrorContains(t, err, "brave web search: build request:")
		requireTransportErrorOmitsKey(t, err)
		if metadata != nil {
			t.Fatalf("metadata = %#v, want nil", metadata)
		}
	})

	t.Run("transport error", func(t *testing.T) {
		calls := 0
		roundTripper := transportCharacterizationRoundTripper(func(*http.Request) (*http.Response, error) {
			calls++
			return nil, errors.New("network closed")
		})
		client := newTransportRoundTripperClient(roundTripper)

		var target transportDecodedResponse
		metadata, err := client.get(
			context.Background(),
			webSearchEndpoint,
			Options{Query: "network failure"},
			&target,
		)
		requireTransportErrorContains(t, err, "brave web search request:")
		requireTransportErrorContains(t, err, "network closed")
		requireTransportErrorOmitsKey(t, err)
		if calls != 1 {
			t.Fatalf("transport calls = %d, want 1", calls)
		}
		if metadata != nil {
			t.Fatalf("metadata = %#v, want nil", metadata)
		}
	})

	t.Run("context canceled", func(t *testing.T) {
		roundTripper := transportCharacterizationRoundTripper(func(request *http.Request) (*http.Response, error) {
			return nil, request.Context().Err()
		})
		client := newTransportRoundTripperClient(roundTripper)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		var target transportDecodedResponse
		metadata, err := client.get(ctx, webSearchEndpoint, Options{Query: "canceled"}, &target)
		requireTransportErrorContains(t, err, "brave web search request:")
		requireTransportErrorContains(t, err, "context canceled")
		requireTransportErrorOmitsKey(t, err)
		if metadata != nil {
			t.Fatalf("metadata = %#v, want nil", metadata)
		}
	})

	t.Run("malformed JSON decode error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.WriteString(w, `{"value":`)
		}))
		defer server.Close()

		client := newTransportTestClient(server, transportTestAPIKey)
		var target transportDecodedResponse
		metadata, err := client.get(
			context.Background(),
			webSearchEndpoint,
			Options{Query: "bad json"},
			&target,
		)
		requireTransportErrorContains(t, err, "decode brave web response:")
		requireTransportErrorOmitsKey(t, err)
		if metadata != nil {
			t.Fatalf("metadata = %#v, want nil", metadata)
		}
	})

	t.Run("empty body decode error", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()

		client := newTransportTestClient(server, transportTestAPIKey)
		var target transportDecodedResponse
		metadata, err := client.get(
			context.Background(),
			imagesSearchEndpoint,
			Options{Query: "empty"},
			&target,
		)
		requireTransportErrorContains(t, err, "decode brave images response:")
		requireTransportErrorOmitsKey(t, err)
		if metadata != nil {
			t.Fatalf("metadata = %#v, want nil", metadata)
		}
	})
}

func TestCharacterizeTransportGetPropagatesContext(t *testing.T) {
	var gotValue any
	roundTripper := transportCharacterizationRoundTripper(func(request *http.Request) (*http.Response, error) {
		gotValue = request.Context().Value(transportContextKey{})
		return &http.Response{
			StatusCode: http.StatusOK,
			Status:     "200 OK",
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"value":9}`)),
			Request:    request,
		}, nil
	})
	client := newTransportRoundTripperClient(roundTripper)
	ctx := context.WithValue(context.Background(), transportContextKey{}, "sentinel")

	var target transportDecodedResponse
	metadata, err := client.get(ctx, imagesSearchEndpoint, Options{Query: "context"}, &target)
	if err != nil {
		t.Fatalf("get error = %v, want nil", err)
	}
	if gotValue != "sentinel" {
		t.Fatalf("context value = %#v, want sentinel", gotValue)
	}
	if target.Value != 9 {
		t.Fatalf("decoded value = %d, want 9", target.Value)
	}
	if metadata != nil {
		t.Fatalf("metadata = %#v, want nil", metadata)
	}
}

func TestCharacterizeTransportGetClosesResponseBody(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr bool
	}{
		{name: "success closes body", status: http.StatusOK, body: `{"value":1}`},
		{name: "status error closes body", status: http.StatusUnauthorized, body: "denied", wantErr: true},
		{name: "decode error closes body", status: http.StatusOK, body: `{"value":`, wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			trackingBody := &transportTrackingBody{reader: strings.NewReader(test.body)}
			roundTripper := transportCharacterizationRoundTripper(func(request *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: test.status,
					Status:     fmt.Sprintf("%d %s", test.status, http.StatusText(test.status)),
					Header:     make(http.Header),
					Body:       trackingBody,
					Request:    request,
				}, nil
			})
			client := newTransportRoundTripperClient(roundTripper)

			var target transportDecodedResponse
			metadata, err := client.get(
				context.Background(),
				webSearchEndpoint,
				Options{Query: "close"},
				&target,
			)
			if test.wantErr && err == nil {
				t.Fatal("get error = nil, want error")
			}
			if !test.wantErr && err != nil {
				t.Fatalf("get error = %v, want nil", err)
			}
			if !trackingBody.closed {
				t.Fatal("response body closed = false, want true")
			}
			if metadata != nil {
				t.Fatalf("metadata = %#v, want nil", metadata)
			}
		})
	}
}

func TestCharacterizeTransportProviderStatusError(t *testing.T) {
	tests := []struct {
		name      string
		endpoint  searchEndpoint
		status    int
		body      string
		readError bool
		want      string
	}{
		{
			name:     "trims body whitespace",
			endpoint: webSearchEndpoint,
			status:   http.StatusUnauthorized,
			body:     "  invalid subscription \n",
			want:     "brave web search failed: status 401: invalid subscription",
		},
		{
			name:     "empty body keeps trailing separator",
			endpoint: imagesSearchEndpoint,
			status:   http.StatusInternalServerError,
			body:     "",
			want:     "brave images search failed: status 500: ",
		},
		{
			name:     "status 199 formatted",
			endpoint: webSearchEndpoint,
			status:   199,
			body:     "informational",
			want:     "brave web search failed: status 199: informational",
		},
		{
			name:     "status 300 formatted",
			endpoint: videosSearchEndpoint,
			status:   http.StatusMultipleChoices,
			body:     "multiple choices",
			want:     "brave videos search failed: status 300: multiple choices",
		},
		{
			name:     "status 599 formatted",
			endpoint: webSearchEndpoint,
			status:   599,
			body:     "custom failure",
			want:     "brave web search failed: status 599: custom failure",
		},
		{
			name:      "read error keeps partial body",
			endpoint:  webSearchEndpoint,
			status:    http.StatusBadGateway,
			readError: true,
			want:      "brave web search failed: status 502: partial body",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var body io.ReadCloser
			if test.readError {
				body = &transportReadErrorBody{}
			} else {
				body = io.NopCloser(strings.NewReader(test.body))
			}
			response := &http.Response{StatusCode: test.status, Body: body}

			err := providerStatusError(test.endpoint, response)
			if err == nil {
				t.Fatal("providerStatusError = nil, want error")
			}
			if err.Error() != test.want {
				t.Fatalf("error = %q, want %q", err.Error(), test.want)
			}
		})
	}
}

func TestCharacterizeTransportProviderStatusErrorBodyLimit(t *testing.T) {
	const bodyLimit = 4096

	body := strings.Repeat("x", bodyLimit+100)
	response := &http.Response{
		StatusCode: http.StatusBadRequest,
		Body:       io.NopCloser(strings.NewReader(body)),
	}

	err := providerStatusError(webSearchEndpoint, response)
	if err == nil {
		t.Fatal("providerStatusError = nil, want error")
	}
	want := "brave web search failed: status 400: " + strings.Repeat("x", bodyLimit)
	if err.Error() != want {
		t.Fatalf("error length = %d, want %d", len(err.Error()), len(want))
	}
	if strings.Contains(err.Error(), strings.Repeat("x", bodyLimit+1)) {
		t.Fatal("error contains more than 4096 body bytes")
	}
}

func TestCharacterizeTransportAddFirstIntMetadata(t *testing.T) {
	tests := []struct {
		name        string
		value       string
		want        any
		wantPresent bool
	}{
		{name: "comma separated keeps first", value: "50, 0", want: 50, wantPresent: true},
		{name: "trims surrounding whitespace", value: " \t47 \n", want: 47, wantPresent: true},
		{name: "zero retained", value: "0", want: 0, wantPresent: true},
		{name: "negative retained", value: "-3", want: -3, wantPresent: true},
		{name: "plus sign accepted", value: "+7", want: 7, wantPresent: true},
		{name: "multiple commas keep first", value: "12, 34, 56", want: 12, wantPresent: true},
		{name: "empty omitted", value: "", wantPresent: false},
		{name: "whitespace only omitted", value: "   ", wantPresent: false},
		{name: "non numeric omitted", value: "many", wantPresent: false},
		{name: "trailing text omitted", value: "12abc", wantPresent: false},
		{name: "decimal omitted", value: "3.5", wantPresent: false},
		{name: "leading comma omitted", value: ", 5", wantPresent: false},
		{name: "overflow omitted", value: "999999999999999999999999", wantPresent: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			metadata := map[string]any{}
			addFirstIntMetadata(metadata, "rate_limit_limit", test.value)

			got, ok := metadata["rate_limit_limit"]
			if ok != test.wantPresent {
				t.Fatalf("key present = %t, want %t (metadata %#v)", ok, test.wantPresent, metadata)
			}
			if test.wantPresent && !reflect.DeepEqual(got, test.want) {
				t.Fatalf("value = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestCharacterizeTransportAddFirstIntMetadataExistingKey(t *testing.T) {
	metadata := map[string]any{"rate_limit_limit": 99}

	addFirstIntMetadata(metadata, "rate_limit_limit", "7, 1")
	if got := metadata["rate_limit_limit"]; got != 7 {
		t.Fatalf("overwritten value = %#v, want 7", got)
	}

	addFirstIntMetadata(metadata, "rate_limit_limit", "invalid")
	if got := metadata["rate_limit_limit"]; got != 7 {
		t.Fatalf("value after invalid input = %#v, want preserved 7", got)
	}

	other := map[string]any{"other": "keep"}
	addFirstIntMetadata(other, "rate_limit_limit", "invalid")
	if !reflect.DeepEqual(other, map[string]any{"other": "keep"}) {
		t.Fatalf("metadata = %#v, want only existing key", other)
	}
}

func TestCharacterizeTransportRateLimitMetadata(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		want    map[string]any
	}{
		{
			name: "all headers",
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
			name: "spaces and commas",
			headers: map[string]string{
				"X-RateLimit-Limit":     " 50 , 0",
				"X-RateLimit-Remaining": " 0 ",
				"X-RateLimit-Reset":     " 12, 34",
			},
			want: map[string]any{
				"rate_limit_limit":     50,
				"rate_limit_remaining": 0,
				"rate_limit_reset":     12,
			},
		},
		{
			name: "zero values kept",
			headers: map[string]string{
				"X-RateLimit-Limit":     "0",
				"X-RateLimit-Remaining": "0",
				"X-RateLimit-Reset":     "0",
			},
			want: map[string]any{
				"rate_limit_limit":     0,
				"rate_limit_remaining": 0,
				"rate_limit_reset":     0,
			},
		},
		{
			name: "partial headers",
			headers: map[string]string{
				"X-RateLimit-Reset": "1710000000",
			},
			want: map[string]any{
				"rate_limit_reset": 1710000000,
			},
		},
		{
			name: "invalid values omitted",
			headers: map[string]string{
				"X-RateLimit-Limit":     "many",
				"X-RateLimit-Remaining": "unknown",
				"X-RateLimit-Reset":     "soon",
			},
			want: nil,
		},
		{
			name: "invalid next to valid omitted",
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
			header := make(http.Header)
			for key, value := range test.headers {
				header.Set(key, value)
			}

			got := rateLimitMetadata(header)
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("metadata = %#v, want %#v", got, test.want)
			}
		})
	}

	t.Run("nil header", func(t *testing.T) {
		if got := rateLimitMetadata(nil); got != nil {
			t.Fatalf("metadata = %#v, want nil", got)
		}
	})

	t.Run("empty header", func(t *testing.T) {
		if got := rateLimitMetadata(make(http.Header)); got != nil {
			t.Fatalf("metadata = %#v, want nil", got)
		}
	})

	t.Run("duplicate header keeps first value", func(t *testing.T) {
		header := make(http.Header)
		header.Add("X-RateLimit-Limit", "10")
		header.Add("X-RateLimit-Limit", "20")

		got := rateLimitMetadata(header)
		want := map[string]any{"rate_limit_limit": 10}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("metadata = %#v, want %#v", got, want)
		}
	})
}

func TestCharacterizeTransportGetRateLimitMetadata(t *testing.T) {
	tests := []struct {
		name    string
		headers map[string]string
		want    map[string]any
	}{
		{
			name: "no headers returns nil",
			want: nil,
		},
		{
			name: "all headers mapped",
			headers: map[string]string{
				"X-RateLimit-Limit":     "2000",
				"X-RateLimit-Remaining": "1998",
				"X-RateLimit-Reset":     "1710000000",
			},
			want: map[string]any{
				"rate_limit_limit":     2000,
				"rate_limit_remaining": 1998,
				"rate_limit_reset":     1710000000,
			},
		},
		{
			name: "zero headers retained",
			headers: map[string]string{
				"X-RateLimit-Limit":     "0",
				"X-RateLimit-Remaining": "0",
				"X-RateLimit-Reset":     "0",
			},
			want: map[string]any{
				"rate_limit_limit":     0,
				"rate_limit_remaining": 0,
				"rate_limit_reset":     0,
			},
		},
		{
			name: "invalid headers omitted",
			headers: map[string]string{
				"X-RateLimit-Limit":     "many",
				"X-RateLimit-Remaining": "unknown",
				"X-RateLimit-Reset":     "soon",
			},
			want: nil,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for key, value := range test.headers {
					w.Header().Set(key, value)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"value":1}`)
			}))
			defer server.Close()

			client := newTransportTestClient(server, transportTestAPIKey)
			var target transportDecodedResponse
			metadata, err := client.get(
				context.Background(),
				webSearchEndpoint,
				Options{Query: "metadata"},
				&target,
			)
			if err != nil {
				t.Fatalf("get error = %v, want nil", err)
			}
			if target.Value != 1 {
				t.Fatalf("decoded value = %d, want 1", target.Value)
			}
			if !reflect.DeepEqual(metadata, test.want) {
				t.Fatalf("metadata = %#v, want %#v", metadata, test.want)
			}
		})
	}
}
