package repoflow

import (
	"net/http"
	"reflect"
	"testing"
)

func intPtr(i int) *int       { return &i }
func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func TestListWorkspaces(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `[{"id":"1","name":"a"},{"id":"2","name":"b"}]`)
	c := NewClient(srv.URL, "tok")

	got, err := c.ListWorkspaces()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodGet || rec.Path != "/1/workspaces" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}
	want := []Workspaces{{Id: "1", Name: "a"}, {Id: "2", Name: "b"}}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestCreateWorkspace(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `{"id":"1","name":"ws","packageLimit":10}`)
	c := NewClient(srv.URL, "tok")

	got, err := c.CreateWorkspace(WorkspaceOptions{
		Name:         "ws",
		PackageLimit: intPtr(10),
		Comments:     strPtr("hello"),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodPost || rec.Path != "/1/workspaces" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}

	body := decodeJSON(t, rec.Body)
	wantBody := map[string]any{"name": "ws", "packageLimit": float64(10), "comment": "hello"}
	if !reflect.DeepEqual(body, wantBody) {
		t.Errorf("body = %v, want %v (nil limits must be omitted)", body, wantBody)
	}
	if got.Id != "1" || got.PackageLimit == nil || *got.PackageLimit != 10 {
		t.Errorf("decoded = %+v", got)
	}
}

func TestGetWorkspace(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `{"id":"1","name":"ws","storageLimitInByte":null}`)
	c := NewClient(srv.URL, "tok")

	got, err := c.GetWorkspace("ws")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodGet || rec.Path != "/1/workspaces/ws" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}
	if got.Name != "ws" || got.StorageLimitInByte != nil {
		t.Errorf("decoded = %+v", got)
	}
}

func TestDeleteWorkspace(t *testing.T) {
	srv, rec := newTestServer(t, http.StatusOK, `{"id":"1","name":"ws"}`)
	c := NewClient(srv.URL, "tok")

	if _, err := c.DeleteWorkspace("ws"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodDelete || rec.Path != "/1/workspaces/ws" {
		t.Errorf("request = %s %s", rec.Method, rec.Path)
	}
}

func TestWorkspaceAPIError(t *testing.T) {
	srv, _ := newTestServer(t, http.StatusNotFound, `{"errors":["workspace not found"]}`)
	c := NewClient(srv.URL, "tok")

	if _, err := c.GetWorkspace("missing"); err == nil {
		t.Fatal("expected error")
	}
}
