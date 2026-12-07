package repoflow

import (
	"net/http"
	"reflect"
	"testing"
)

const repoJSON = `{"id":"r1","name":"repo","repositoryType":"local","packageType":"npm","status":"active"}`

// TestRepositoryEndpoints checks the method, path and payload sent by each
// repository call.
func TestRepositoryEndpoints(t *testing.T) {
	tests := []struct {
		name       string
		response   string
		call       func(c *Client) error
		wantMethod string
		wantPath   string
		wantBody   map[string]any
	}{
		{
			name:     "ListRepositories",
			response: `[` + repoJSON + `]`,
			call: func(c *Client) error {
				_, err := c.ListRepositories("ws")
				return err
			},
			wantMethod: http.MethodGet,
			wantPath:   "/1/workspaces/ws/repositories",
		},
		{
			name:     "GetRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.GetRepository("ws", "repo")
				return err
			},
			wantMethod: http.MethodGet,
			wantPath:   "/1/workspaces/ws/repositories/repo",
		},
		{
			name:     "ListRepositoryPackages",
			response: `{"total":1,"offset":0,"packages":[{"id":"p1","name":"pkg"}]}`,
			call: func(c *Client) error {
				_, err := c.ListRepositoryPackages("ws", "repo")
				return err
			},
			wantMethod: http.MethodGet,
			wantPath:   "/1/workspaces/ws/repositories/repo/packages",
		},
		{
			name:     "CreateRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.CreateRepository("ws", "local", RepositoryOptions{Name: "repo", PackageType: "npm"})
				return err
			},
			wantMethod: http.MethodPost,
			wantPath:   "/1/workspaces/ws/repositories/local",
			wantBody:   map[string]any{"name": "repo", "packageType": "npm"},
		},
		{
			name:     "CreateLocalRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.CreateLocalRepository("ws", RepositoryOptions{Name: "repo", PackageType: "npm"})
				return err
			},
			wantMethod: http.MethodPost,
			wantPath:   "/1/workspaces/ws/repositories/local",
			wantBody:   map[string]any{"name": "repo", "packageType": "npm"},
		},
		{
			name:     "CreateRemoteRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.CreateRemoteRepository("ws", RepositoryRemoteOptions{
					Name:                          "repo",
					PackageType:                   "npm",
					RemoteRepositoryUrl:           "https://registry.npmjs.org",
					IsRemoteCacheEnabled:          true,
					FileCacheTimeTillRevalidation: intPtr(1000),
				})
				return err
			},
			wantMethod: http.MethodPost,
			wantPath:   "/1/workspaces/ws/repositories/remote",
			wantBody: map[string]any{
				"name":                          "repo",
				"packageType":                   "npm",
				"remoteRepositoryUrl":           "https://registry.npmjs.org",
				"isRemoteCacheEnabled":          true,
				"fileCacheTimeTillRevalidation": float64(1000),
			},
		},
		{
			name:     "CreateVirtualRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.CreateVirtualRepository("ws", RepositoryVirtualOptions{
					Name:               "repo",
					PackageType:        "npm",
					ChildRepositoryIds: []string{"a", "b"},
				})
				return err
			},
			wantMethod: http.MethodPost,
			wantPath:   "/1/workspaces/ws/repositories/virtual",
			wantBody: map[string]any{
				"name":               "repo",
				"packageType":        "npm",
				"childRepositoryIds": []any{"a", "b"},
			},
		},
		{
			name:     "DeleteRepository",
			response: `{"repositoryId":"r1","status":"deleted"}`,
			call: func(c *Client) error {
				_, err := c.DeleteRepository("ws", "repo")
				return err
			},
			wantMethod: http.MethodDelete,
			wantPath:   "/1/workspaces/ws/repositories/repo",
		},
		{
			name:     "DeleteRepositoryContent",
			response: `{"repositoryId":"r1","status":"deleted"}`,
			call: func(c *Client) error {
				_, err := c.DeleteRepositoryContent("ws", "repo")
				return err
			},
			wantMethod: http.MethodDelete,
			wantPath:   "/1/workspaces/ws/repositories/repo/content",
		},
		{
			name:     "UpdateRemoteRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.UpdateRemoteRepository("ws", "repo", RepositoryRemoteUpdateOptions{
					RemoteRepositoryUrl:  strPtr("https://new.example.com"),
					IsRemoteCacheEnabled: boolPtr(false),
				})
				return err
			},
			wantMethod: http.MethodPatch,
			wantPath:   "/1/workspaces/ws/repositories/repo/remote",
			wantBody: map[string]any{
				"remoteRepositoryUrl":  "https://new.example.com",
				"isRemoteCacheEnabled": false,
			},
		},
		{
			name:     "UpdateVirtualRepository",
			response: repoJSON,
			call: func(c *Client) error {
				_, err := c.UpdateVirtualRepository("ws", "repo", RepositoryVirtualUpdateOptions{
					ChildRepositoryIds: []string{"c"},
				})
				return err
			},
			wantMethod: http.MethodPatch,
			wantPath:   "/1/workspaces/ws/repositories/repo/virtual",
			wantBody:   map[string]any{"childRepositoryIds": []any{"c"}},
		},
		{
			name:     "SetRepositoryVisibility",
			response: `{"repositoryId":"r1","visibility":"public","repositoryPermissionLevel":"canView"}`,
			call: func(c *Client) error {
				_, err := c.SetRepositoryVisibility("ws", "repo", RepositoryVisibilityOptions{Visibility: "public"})
				return err
			},
			wantMethod: http.MethodPatch,
			wantPath:   "/1/workspaces/ws/repositories/repo/visibility",
			wantBody:   map[string]any{"visibility": "public"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv, rec := newTestServer(t, http.StatusOK, tt.response)
			c := NewClient(srv.URL, "tok")

			if err := tt.call(c); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if rec.Method != tt.wantMethod {
				t.Errorf("method = %s, want %s", rec.Method, tt.wantMethod)
			}
			if rec.Path != tt.wantPath {
				t.Errorf("path = %s, want %s", rec.Path, tt.wantPath)
			}
			if body := decodeJSON(t, rec.Body); !reflect.DeepEqual(body, tt.wantBody) {
				t.Errorf("body = %v, want %v", body, tt.wantBody)
			}
		})
	}
}

func TestGetRepositoryDecoding(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusOK, `{
		"id":"r1","name":"repo","repositoryType":"virtual","packageType":"npm",
		"workspaceId":"w1",
		"uploadTargetLocalRepository":{"id":"l1","name":"local"},
		"childRepositories":[{"id":"l1","name":"local"},{"id":"r2","name":"remote"}],
		"remoteRepositoryUrl":"https://registry.npmjs.org",
		"isRemoteCacheEnabled":true,
		"fileCacheTimeTillRevalidation":500
	}`)
	c := NewClient(srv.URL, "tok")

	got, err := c.GetRepository("ws", "repo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.UploadTargetLocalRepository.Id != "l1" {
		t.Errorf("uploadTargetLocalRepository = %+v", got.UploadTargetLocalRepository)
	}
	if len(got.ChildRepositories) != 2 {
		t.Errorf("childRepositories = %+v", got.ChildRepositories)
	}
	if got.RemoteRepositoryUrl == nil || *got.RemoteRepositoryUrl != "https://registry.npmjs.org" {
		t.Errorf("remoteRepositoryUrl = %v", got.RemoteRepositoryUrl)
	}
	if got.FileCacheTimeTillRevalidation == nil || *got.FileCacheTimeTillRevalidation != 500 {
		t.Errorf("fileCacheTimeTillRevalidation = %v", got.FileCacheTimeTillRevalidation)
	}
	if got.MetadataCacheTimeTillRevalidation != nil {
		t.Errorf("metadataCacheTimeTillRevalidation should be nil, got %v", *got.MetadataCacheTimeTillRevalidation)
	}
	if !got.IsRemoteCacheEnabled {
		t.Error("isRemoteCacheEnabled should be true")
	}
}

func TestListRepositoryPackagesDecoding(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusOK, `{
		"total":120,"offset":50,"limit":50,
		"packages":[{"id":"p1","name":"left-pad"},{"id":"p2","name":"lodash"}]
	}`)
	c := NewClient(srv.URL, "tok")

	got, err := c.ListRepositoryPackages("ws", "repo")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Total != 120 || got.Offset != 50 || got.Limit != 50 {
		t.Errorf("pagination = total %d, offset %d, limit %d; want 120, 50, 50", got.Total, got.Offset, got.Limit)
	}
	if len(got.Packages) != 2 || got.Packages[1].Name != "lodash" {
		t.Errorf("packages = %+v", got.Packages)
	}
}

func TestRepositoryAPIError(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusConflict, `{"errors":["repository already exists"]}`)
	c := NewClient(srv.URL, "tok")

	_, err := c.CreateLocalRepository("ws", RepositoryOptions{Name: "repo", PackageType: "npm"})
	if err == nil || err.Error() != "api error: repository already exists" {
		t.Fatalf("unexpected error: %v", err)
	}
}
