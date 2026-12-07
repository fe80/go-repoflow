package repoflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// recordedRequest holds what the test server received.
type recordedRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   []byte
}

// newTestServer starts a server that records the request and replies with
// the given status and body.
func newTestServer(t *testing.T, status int, body string) (*httptest.Server, *recordedRequest) {
	t.Helper()
	rec := &recordedRequest{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.Method = r.Method
		rec.Path = r.URL.Path
		rec.Header = r.Header.Clone()
		rec.Body, _ = io.ReadAll(r.Body)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, rec
}

func TestNewClient(t *testing.T) {
	c := NewClient("https://example.com/api", "secret")

	if c.BaseURL != "https://example.com/api" {
		t.Errorf("BaseURL = %q", c.BaseURL)
	}
	if c.Token != "secret" {
		t.Errorf("Token = %q", c.Token)
	}
	if c.HTTPClient == nil || c.HTTPClient.Timeout != time.Minute {
		t.Errorf("HTTPClient timeout = %v, want %v", c.HTTPClient.Timeout, time.Minute)
	}
}

func TestAPIErrorsError(t *testing.T) {
	tests := []struct {
		name string
		errs []string
		want string
	}{
		{"empty", nil, "unknown api error"},
		{"single", []string{"boom"}, "api error: boom"},
		{"multiple", []string{"a", "b"}, "api error: a; b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := &APIErrors{Errors: tt.errs}
			if got := e.Error(); got != tt.want {
				t.Errorf("Error() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAPIErrorsErrorStatusOnly(t *testing.T) {
	e := &APIErrors{StatusCode: http.StatusNotFound}
	if got, want := e.Error(), "api error: status 404 (Not Found)"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestDoRequestErrorStatusCode(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		body     string
		wantErrs int
	}{
		{"json errors", http.StatusNotFound, `{"errors":["repository not found"]}`, 1},
		{"empty body", http.StatusNotFound, ``, 0},
		{"non json body", http.StatusBadGateway, `<html>bad gateway</html>`, 0},
		{"empty errors list", http.StatusForbidden, `{"errors":[]}`, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newTestServer(t, tt.status, tt.body)
			c := NewClient(srv.URL, "")

			err := c.DoRequest(http.MethodGet, "/x", nil, nil)
			var apiErrs *APIErrors
			if !errors.As(err, &apiErrs) {
				t.Fatalf("expected *APIErrors, got %T (%v)", err, err)
			}
			if apiErrs.StatusCode != tt.status {
				t.Errorf("StatusCode = %d, want %d", apiErrs.StatusCode, tt.status)
			}
			if len(apiErrs.Errors) != tt.wantErrs {
				t.Errorf("Errors = %v, want %d item(s)", apiErrs.Errors, tt.wantErrs)
			}
		})
	}
}

func TestIsNotFound(t *testing.T) {
	notFound := &APIErrors{StatusCode: http.StatusNotFound, Errors: []string{"not found"}}
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"not found", notFound, true},
		{"wrapped not found", fmt.Errorf("get repository: %w", notFound), true},
		{"other status", &APIErrors{StatusCode: http.StatusInternalServerError}, false},
		{"other error", errors.New("request failed"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsNotFound(tt.err); got != tt.want {
				t.Errorf("IsNotFound(%v) = %t, want %t", tt.err, got, tt.want)
			}
		})
	}
}

func TestClientIsNotFound(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusNotFound, `{"errors":["repository not found"]}`)
	c := NewClient(srv.URL, "")

	if _, err := c.GetRepository("ws", "missing"); !IsNotFound(err) {
		t.Errorf("IsNotFound(%v) = false, want true", err)
	}
}

func TestDoRequestSuccessWithBody(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `{"id":"42","name":"ws"}`)
	c := NewClient(srv.URL, "tok")

	var out Workspaces
	err := c.DoRequest(http.MethodPost, "/path", map[string]string{"name": "ws"}, &out)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if rec.Method != http.MethodPost {
		t.Errorf("method = %s", rec.Method)
	}
	if rec.Path != "/path" {
		t.Errorf("path = %s", rec.Path)
	}
	if got := rec.Header.Get("Authorization"); got != "Bearer tok" {
		t.Errorf("Authorization = %q", got)
	}
	if got := rec.Header.Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q", got)
	}
	if got := rec.Header.Get("Accept"); got != "application/json" {
		t.Errorf("Accept = %q", got)
	}
	if string(rec.Body) != `{"name":"ws"}` {
		t.Errorf("body = %s", rec.Body)
	}
	if out.Id != "42" || out.Name != "ws" {
		t.Errorf("decoded = %+v", out)
	}
}

func TestDoRequestWithoutBodyOrToken(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `[]`)
	c := NewClient(srv.URL, "")

	var out []Workspaces
	if err := c.DoRequest(http.MethodGet, "/x", nil, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got := rec.Header.Get("Authorization"); got != "" {
		t.Errorf("Authorization should be unset, got %q", got)
	}
	if got := rec.Header.Get("Content-Type"); got != "" {
		t.Errorf("Content-Type should be unset without body, got %q", got)
	}
	if len(rec.Body) != 0 {
		t.Errorf("body should be empty, got %s", rec.Body)
	}
}

func TestDoRequestNilResult(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusOK, `not json`)
	c := NewClient(srv.URL, "")

	if err := c.DoRequest(http.MethodDelete, "/x", nil, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDoRequestNoContent(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusNoContent, ``)
	c := NewClient(srv.URL, "")

	var out Workspace
	if err := c.DoRequest(http.MethodDelete, "/x", nil, &out); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestDoRequestAPIErrors(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusBadRequest, `{"errors":["name is required","bad type"]}`)
	c := NewClient(srv.URL, "")

	err := c.DoRequest(http.MethodPost, "/x", struct{}{}, nil)
	var apiErrs *APIErrors
	if !errors.As(err, &apiErrs) {
		t.Fatalf("expected *APIErrors, got %T (%v)", err, err)
	}
	if len(apiErrs.Errors) != 2 {
		t.Errorf("errors = %v", apiErrs.Errors)
	}
	if err.Error() != "api error: name is required; bad type" {
		t.Errorf("Error() = %q", err.Error())
	}
}

func TestDoRequestHTTPErrorFallback(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"empty body", http.StatusNotFound, ``, "api error: status 404 (Not Found)"},
		{"non json body", http.StatusInternalServerError, `oops`, "api error: status 500 (Internal Server Error)"},
		{"empty errors list", http.StatusForbidden, `{"errors":[]}`, "api error: status 403 (Forbidden)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, _ := newTestServer(t, tt.status, tt.body)
			c := NewClient(srv.URL, "")

			err := c.DoRequest(http.MethodGet, "/x", nil, nil)
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != tt.want {
				t.Errorf("error = %q, want %q", err.Error(), tt.want)
			}
		})
	}
}

func TestDoRequestDecodeError(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusOK, `{invalid`)
	c := NewClient(srv.URL, "")

	var out Workspace
	err := c.DoRequest(http.MethodGet, "/x", nil, &out)
	if err == nil || !strings.Contains(err.Error(), "failed to decode response") {
		t.Fatalf("expected decode error, got %v", err)
	}
}

func TestDoRequestMarshalError(t *testing.T) {
	c := NewClient("http://127.0.0.1:0", "")

	err := c.DoRequest(http.MethodPost, "/x", make(chan int), nil)
	if err == nil || !strings.Contains(err.Error(), "failed to marshal request body") {
		t.Fatalf("expected marshal error, got %v", err)
	}
}

func TestDoRequestInvalidURL(t *testing.T) {
	c := NewClient("://bad", "")

	err := c.DoRequest(http.MethodGet, "/x", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "failed to create request") {
		t.Fatalf("expected request creation error, got %v", err)
	}
}

func TestDoRequestTransportError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	c := NewClient(url, "")
	err := c.DoRequest(http.MethodGet, "/x", nil, nil)
	if err == nil || !strings.Contains(err.Error(), "request failed") {
		t.Fatalf("expected transport error, got %v", err)
	}
}

// decodeJSON is a helper to compare request payloads.
func decodeJSON(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if len(b) == 0 {
		return nil
	}
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid json body %q: %v", b, err)
	}
	return m
}
