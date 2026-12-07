package cli

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestRepositoryUpdate(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantPath string
		wantBody map[string]any
	}{
		{
			name:     "remote url only",
			args:     []string{"update", "remote", "repo", "-w", "ws", "-r", "https://new.example.com"},
			wantPath: "/1/workspaces/ws/repositories/repo/remote",
			wantBody: map[string]any{"remoteRepositoryUrl": "https://new.example.com"},
		},
		{
			name: "remote all flags",
			args: []string{
				"update", "remote", "repo", "-w", "ws",
				"--name", "renamed", "-r", "https://new.example.com", "-u", "user", "-p", "pass",
				"--cache", "--file-cache-ttr", "1000", "--metadata-cache-ttr", "0",
			},
			wantPath: "/1/workspaces/ws/repositories/repo/remote",
			wantBody: map[string]any{
				"name":                              "renamed",
				"remoteRepositoryUrl":               "https://new.example.com",
				"remoteRepositoryUsername":          "user",
				"remoteRepositoryPassword":          "pass",
				"isRemoteCacheEnabled":              true,
				"fileCacheTimeTillRevalidation":     float64(1000),
				"metadataCacheTimeTillRevalidation": float64(0),
			},
		},
		{
			name:     "remote disable cache",
			args:     []string{"update", "remote", "repo", "-w", "ws", "--cache=false"},
			wantPath: "/1/workspaces/ws/repositories/repo/remote",
			wantBody: map[string]any{"isRemoteCacheEnabled": false},
		},
		{
			name:     "remote clear password",
			args:     []string{"update", "remote", "repo", "-w", "ws", "-p", ""},
			wantPath: "/1/workspaces/ws/repositories/repo/remote",
			wantBody: map[string]any{"remoteRepositoryPassword": ""},
		},
		{
			name:     "virtual children",
			args:     []string{"update", "virtual", "repo", "-w", "ws", "-r", "a,b"},
			wantPath: "/1/workspaces/ws/repositories/repo/virtual",
			wantBody: map[string]any{"childRepositoryIds": []any{"a", "b"}},
		},
		{
			name:     "virtual name and upload target",
			args:     []string{"update", "virtual", "repo", "-w", "ws", "--name", "renamed", "--local-repository", "a"},
			wantPath: "/1/workspaces/ws/repositories/repo/virtual",
			wantBody: map[string]any{"name": "renamed", "uploadLocalRepositoryId": "a"},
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
			if c.Method != http.MethodPatch || c.Path != tt.wantPath {
				t.Errorf("call = %s %s, want PATCH %s", c.Method, c.Path, tt.wantPath)
			}
			if !reflect.DeepEqual(c.Body, tt.wantBody) {
				t.Errorf("body = %v, want %v", c.Body, tt.wantBody)
			}
			if out != "Successfully updated repository 'repo' on workspace 'ws'.\n" {
				t.Errorf("output = %q", out)
			}
		})
	}
}

func TestRepositoryUpdateJSONOutput(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusOK, `{"id":"r1","name":"renamed"}`)
	u.Output = "json"

	out, err := run(t, RepositoryCmd(u), "update", "virtual", "repo", "-w", "ws", "--name", "renamed")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["name"] != "renamed" {
		t.Errorf("output = %q (%v)", out, err)
	}
}

func TestRepositoryUpdateInvalid(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"remote without flags", []string{"update", "remote", "repo", "-w", "ws"}, "nothing to update"},
		{"virtual without flags", []string{"update", "virtual", "repo", "-w", "ws"}, "nothing to update"},
		{"negative file ttr", []string{"update", "remote", "repo", "-w", "ws", "--file-cache-ttr", "-1"}, "--file-cache-ttr"},
		{"negative metadata ttr", []string{"update", "remote", "repo", "-w", "ws", "--metadata-cache-ttr", "-1"}, "--metadata-cache-ttr"},
		{"missing name", []string{"update", "remote", "-w", "ws", "-r", "https://x"}, "arg"},
		{"missing workspace", []string{"update", "remote", "repo", "-r", "https://x"}, "workspace"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{}`)

			_, err := run(t, RepositoryCmd(u), tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
			}
			if len(*calls) != 0 {
				t.Errorf("no API call expected, got %+v", *calls)
			}
		})
	}
}

func TestRepositoryUpdateAPIError(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusBadRequest, `{"errors":["not a remote repository"]}`)

	_, err := run(t, RepositoryCmd(u), "update", "remote", "repo", "-w", "ws", "-r", "https://x")
	if err == nil || err.Error() != "api error: not a remote repository" {
		t.Errorf("error = %v", err)
	}
}

func TestRepositoryVisibility(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		wantBody map[string]any
		wantOut  string
	}{
		{
			name:     "public default permission",
			args:     []string{"visibility", "repo", "public", "-w", "ws"},
			wantBody: map[string]any{"visibility": "public"},
			wantOut:  "Repository 'repo' on workspace 'ws' is now public.\n",
		},
		{
			name:     "public with permission",
			args:     []string{"visibility", "repo", "public", "-w", "ws", "--permission", "canDeploy"},
			wantBody: map[string]any{"visibility": "public", "repositoryPermissionLevel": "canDeploy"},
			wantOut:  "Repository 'repo' on workspace 'ws' is now public.\n",
		},
		{
			name:     "private",
			args:     []string{"visibility", "repo", "private", "-w", "ws"},
			wantBody: map[string]any{"visibility": "private"},
			wantOut:  "Repository 'repo' on workspace 'ws' is now private.\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{"repositoryId":"r1","visibility":"public"}`)

			out, err := run(t, RepositoryCmd(u), tt.args...)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			c := singleCall(t, calls)
			if c.Method != http.MethodPatch || c.Path != "/1/workspaces/ws/repositories/repo/visibility" {
				t.Errorf("call = %s %s", c.Method, c.Path)
			}
			if !reflect.DeepEqual(c.Body, tt.wantBody) {
				t.Errorf("body = %v, want %v", c.Body, tt.wantBody)
			}
			if out != tt.wantOut {
				t.Errorf("output = %q, want %q", out, tt.wantOut)
			}
		})
	}
}

func TestRepositoryVisibilityJSONOutput(t *testing.T) {
	u, _ := fakeAPI(t, http.StatusOK, `{"repositoryId":"r1","visibility":"public","repositoryPermissionLevel":"canView"}`)
	u.Output = "json"

	out, err := run(t, RepositoryCmd(u), "visibility", "repo", "public", "-w", "ws")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil || got["repositoryPermissionLevel"] != "canView" {
		t.Errorf("output = %q (%v)", out, err)
	}
}

func TestRepositoryVisibilityInvalid(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"unknown visibility", []string{"visibility", "repo", "internal", "-w", "ws"}, "invalid visibility"},
		{"unknown permission", []string{"visibility", "repo", "public", "-w", "ws", "--permission", "canDelete"}, "invalid permission"},
		{"permission with private", []string{"visibility", "repo", "private", "-w", "ws", "--permission", "canView"}, "only be used with public"},
		{"missing visibility", []string{"visibility", "repo", "-w", "ws"}, "arg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, calls := fakeAPI(t, http.StatusOK, `{}`)

			_, err := run(t, RepositoryCmd(u), tt.args...)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %v, want it to contain %q", err, tt.wantErr)
			}
			if len(*calls) != 0 {
				t.Errorf("no API call expected, got %+v", *calls)
			}
		})
	}
}
