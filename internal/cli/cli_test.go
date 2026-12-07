package cli

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/fe80/go-repoflow/internal/factory"
	"github.com/fe80/go-repoflow/pkg/config"
)

type apiCall struct {
	Method string
	Path   string
	Body   map[string]any
}

// fakeAPI starts a server answering every request with status/body and
// records the calls it receives.
func fakeAPI(t *testing.T, status int, body string) (*factory.Utils, *[]apiCall) {
	t.Helper()
	calls := &[]apiCall{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := apiCall{Method: r.Method, Path: r.URL.Path}
		if b, _ := io.ReadAll(r.Body); len(b) > 0 {
			if err := json.Unmarshal(b, &c.Body); err != nil {
				t.Errorf("invalid json body %q: %v", b, err)
			}
		}
		*calls = append(*calls, c)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)

	u := &factory.Utils{
		Cfg:    &config.Config{URL: srv.URL, Token: "tok"},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Output: "text",
	}
	return u, calls
}

// run executes cmd with args and returns what was printed on stdout.
func run(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	cmd.SetArgs(args)
	cmd.SetOut(io.Discard)
	cmd.SetErr(io.Discard)
	runErr := cmd.Execute()

	w.Close()
	out, _ := io.ReadAll(r)
	return string(out), runErr
}

func singleCall(t *testing.T, calls *[]apiCall) apiCall {
	t.Helper()
	if len(*calls) != 1 {
		t.Fatalf("expected 1 API call, got %d: %+v", len(*calls), *calls)
	}
	return (*calls)[0]
}

// --- workspace ---

func TestWorkspaceList(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `[{"id":"1","name":"alpha"}]`)

	out, err := run(t, WorkspaceCmd(u), "list")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	c := singleCall(t, calls)
	if c.Method != http.MethodGet || c.Path != "/1/workspaces" {
		t.Errorf("call = %+v", c)
	}
	if !strings.Contains(out, "alpha") {
		t.Errorf("output = %q", out)
	}
}

func TestWorkspaceGetJSON(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `{"id":"1","name":"alpha"}`)
	u.Output = "json"

	out, err := run(t, WorkspaceCmd(u), "get", "alpha")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c := singleCall(t, calls); c.Path != "/1/workspaces/alpha" {
		t.Errorf("path = %s", c.Path)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["name"] != "alpha" {
		t.Errorf("output = %q (%v)", out, err)
	}
}

func TestWorkspaceCreate(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantBody map[string]any
	}{
		{
			name:     "name only",
			args:     []string{"create", "ws"},
			wantBody: map[string]any{"name": "ws"},
		},
		{
			name: "with limits and comment",
			args: []string{"create", "ws", "-p", "10", "-b", "0", "-s", "2048", "-c", "note"},
			wantBody: map[string]any{
				"name":           "ws",
				"packageLimit":   float64(10),
				"bandwidthLimit": float64(0),
				"storageLimit":   float64(2048),
				"comment":        "note",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{"id":"1","name":"ws"}`)

			out, err := run(t, WorkspaceCmd(u), tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			c := singleCall(t, calls)
			if c.Method != http.MethodPost || c.Path != "/1/workspaces" {
				t.Errorf("call = %s %s", c.Method, c.Path)
			}
			if !reflect.DeepEqual(c.Body, tt.wantBody) {
				t.Errorf("body = %v, want %v", c.Body, tt.wantBody)
			}
			if out != "Successfully created workspace 'ws'.\n" {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestWorkspaceDelete(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `{"id":"1","name":"ws"}`)

	out, err := run(t, WorkspaceCmd(u), "delete", "ws")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c := singleCall(t, calls); c.Method != http.MethodDelete || c.Path != "/1/workspaces/ws" {
		t.Errorf("call = %+v", c)
	}
	if out != "Successfully deleted workspace 'ws'\n" {
		t.Errorf("output = %q", out)
	}
}

func TestWorkspaceAPIError(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusNotFound, `{"errors":["not found"]}`)

	_, err := run(t, WorkspaceCmd(u), "get", "missing")
	if err == nil || err.Error() != "api error: not found" {
		t.Errorf("error = %v", err)
	}
}

func TestWorkspaceArgsValidation(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `{}`)

	if _, err := run(t, WorkspaceCmd(u), "get"); err == nil {
		t.Error("expected error when name is missing")
	}
	if len(*calls) != 0 {
		t.Errorf("no API call expected, got %+v", *calls)
	}
}

// --- repository ---

func TestRepositoryRequiresWorkspace(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `[]`)

	_, err := run(t, RepositoryCmd(u), "list")
	if err == nil || !strings.Contains(err.Error(), "workspace") {
		t.Errorf("error = %v", err)
	}
	if len(*calls) != 0 {
		t.Errorf("no API call expected, got %+v", *calls)
	}
}

func TestRepositoryReadCommands(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		response string
		wantPath string
		wantOut  string
	}{
		{
			name:     "list",
			args:     []string{"list", "-w", "ws"},
			response: `[{"id":"r1","name":"npm-local","packageType":"npm"}]`,
			wantPath: "/1/workspaces/ws/repositories",
			wantOut:  "npm-local",
		},
		{
			name:     "get",
			args:     []string{"get", "npm-local", "-w", "ws"},
			response: `{"id":"r1","name":"npm-local","packageType":"npm"}`,
			wantPath: "/1/workspaces/ws/repositories/npm-local",
			wantOut:  "npm-local",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, tt.response)

			out, err := run(t, RepositoryCmd(u), tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c := singleCall(t, calls); c.Method != http.MethodGet || c.Path != tt.wantPath {
				t.Errorf("call = %+v", c)
			}
			if !strings.Contains(out, tt.wantOut) {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestRepositoryDeleteCommands(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPath string
		wantOut  string
	}{
		{
			name:     "delete",
			args:     []string{"delete", "repo", "-w", "ws"},
			wantPath: "/1/workspaces/ws/repositories/repo",
			wantOut:  "Successfully deleted repository 'repo' workspace 'ws'\n",
		},
		{
			name:     "prune",
			args:     []string{"prune", "repo", "-w", "ws"},
			wantPath: "/1/workspaces/ws/repositories/repo/content",
			wantOut:  "Successfully delete content on repository 'repo' workspace 'ws'\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{"repositoryId":"r1","status":"deleted"}`)

			out, err := run(t, RepositoryCmd(u), tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if c := singleCall(t, calls); c.Method != http.MethodDelete || c.Path != tt.wantPath {
				t.Errorf("call = %+v", c)
			}
			if out != tt.wantOut {
				t.Errorf("output = %q, want %q", out, tt.wantOut)
			}
		})
	}
}

func TestRepositoryDeleteJSONOutput(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusOK, `{"repositoryId":"r1","status":"deleted"}`)
	u.Output = "json"

	out, err := run(t, RepositoryCmd(u), "delete", "repo", "-w", "ws")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["status"] != "deleted" {
		t.Errorf("output = %q (%v)", out, err)
	}
}

func TestRepositoryCreate(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPath string
		wantBody map[string]any
	}{
		{
			name:     "local",
			args:     []string{"create", "local", "repo", "-w", "ws", "-t", "npm"},
			wantPath: "/1/workspaces/ws/repositories/local",
			wantBody: map[string]any{"name": "repo", "packageType": "npm"},
		},
		{
			name:     "remote minimal",
			args:     []string{"create", "remote", "repo", "-w", "ws", "-t", "npm", "-r", "https://registry.npmjs.org"},
			wantPath: "/1/workspaces/ws/repositories/remote",
			wantBody: map[string]any{
				"name":                 "repo",
				"packageType":          "npm",
				"remoteRepositoryUrl":  "https://registry.npmjs.org",
				"isRemoteCacheEnabled": false,
			},
		},
		{
			name: "remote full",
			args: []string{
				"create", "remote", "repo", "-w", "ws", "-t", "npm",
				"-r", "https://registry.npmjs.org", "-u", "user", "-p", "pass", "-c",
				"--file-cache-ttr", "1000", "--metadata-cache-ttr", "2000",
			},
			wantPath: "/1/workspaces/ws/repositories/remote",
			wantBody: map[string]any{
				"name":                              "repo",
				"packageType":                       "npm",
				"remoteRepositoryUrl":               "https://registry.npmjs.org",
				"remoteRepositoryUsername":          "user",
				"remoteRepositoryPassword":          "pass",
				"isRemoteCacheEnabled":              true,
				"fileCacheTimeTillRevalidation":     float64(1000),
				"metadataCacheTimeTillRevalidation": float64(2000),
			},
		},
		{
			name: "remote negative ttr means indefinite (omitted)",
			args: []string{
				"create", "remote", "repo", "-w", "ws", "-t", "npm",
				"-r", "https://registry.npmjs.org", "--file-cache-ttr", "-1",
			},
			wantPath: "/1/workspaces/ws/repositories/remote",
			wantBody: map[string]any{
				"name":                 "repo",
				"packageType":          "npm",
				"remoteRepositoryUrl":  "https://registry.npmjs.org",
				"isRemoteCacheEnabled": false,
			},
		},
		{
			name: "virtual",
			args: []string{
				"create", "virtual", "repo", "-w", "ws", "-t", "npm",
				"-r", "a,b", "--local-repository", "a",
			},
			wantPath: "/1/workspaces/ws/repositories/virtual",
			wantBody: map[string]any{
				"name":                    "repo",
				"packageType":             "npm",
				"childRepositoryIds":      []any{"a", "b"},
				"uploadLocalRepositoryId": "a",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{"id":"r1","name":"repo"}`)

			out, err := run(t, RepositoryCmd(u), tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			c := singleCall(t, calls)
			if c.Method != http.MethodPost || c.Path != tt.wantPath {
				t.Errorf("call = %s %s, want POST %s", c.Method, c.Path, tt.wantPath)
			}
			if !reflect.DeepEqual(c.Body, tt.wantBody) {
				t.Errorf("body = %v, want %v", c.Body, tt.wantBody)
			}
			if out != "Successfully created repository 'repo' on workspace 'ws'.\n" {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestRepositoryCreateRequiredFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		flag string
	}{
		{"type", []string{"create", "local", "repo", "-w", "ws"}, "type"},
		{"remote url", []string{"create", "remote", "repo", "-w", "ws", "-t", "npm"}, "remote-url"},
		{"child repositories", []string{"create", "virtual", "repo", "-w", "ws", "-t", "npm"}, "child-repository"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{}`)

			_, err := run(t, RepositoryCmd(u), tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.flag) {
				t.Errorf("error = %v, want missing %q", err, tt.flag)
			}
			if len(*calls) != 0 {
				t.Errorf("no API call expected, got %+v", *calls)
			}
		})
	}
}

func TestRepositoryCreateUnsupportedStore(t *testing.T) {
	u, calls := fakeAPI(t, http.StatusOK, `{}`)
	m := &RepositoryManager{Utils: u}

	if err := m.repositoryCreate(nil, []string{"repo"}, "unknown"); err == nil {
		t.Error("expected error for an unsupported store")
	}
	if len(*calls) != 0 {
		t.Errorf("no API call expected, got %+v", *calls)
	}
}

func TestRepositoryCreateAPIError(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusConflict, `{"errors":["already exists"]}`)

	_, err := run(t, RepositoryCmd(u), "create", "local", "repo", "-w", "ws", "-t", "npm")
	if err == nil || err.Error() != "api error: already exists" {
		t.Errorf("error = %v", err)
	}
}
