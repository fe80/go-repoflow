package factory

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/fe80/go-repoflow/pkg/config"
)

type row struct {
	Id    string  `json:"id"`
	Name  string  `json:"name"`
	Limit *int    `json:"limit"`
	Note  *string `json:"-"`
	Plain int
}

// captureStdout runs fn and returns what it wrote to os.Stdout.
func captureStdout(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = w
	defer func() { os.Stdout = orig }()

	fnErr := fn()
	w.Close()
	out, _ := io.ReadAll(r)
	return string(out), fnErr
}

func TestGetClient(t *testing.T) {
	c := GetClient(&config.Config{URL: "https://x", Token: "t"})
	if c.BaseURL != "https://x" || c.Token != "t" {
		t.Errorf("client = %+v", c)
	}
}

func TestGetAPIClientIsCached(t *testing.T) {
	u := &Utils{Cfg: &config.Config{URL: "https://x"}}
	first := u.GetAPIClient()
	if first != u.GetAPIClient() {
		t.Error("GetAPIClient should return the same client on every call")
	}
}

func TestEnsureSlice(t *testing.T) {
	r := row{Id: "1"}
	rows := []row{{Id: "1"}, {Id: "2"}}

	tests := []struct {
		name string
		in   any
		want any
	}{
		{"struct", r, []row{r}},
		{"pointer to struct", &r, []row{r}},
		{"slice", rows, rows},
		{"pointer to slice", &rows, rows},
		{"scalar unchanged", 42, 42},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ensureSlice(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ensureSlice() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestTableFormat(t *testing.T) {
	limit := 5
	data := []row{
		{Id: "1", Name: "first", Limit: &limit, Plain: 7},
		{Id: "2", Name: "second"},
	}

	var buf bytes.Buffer
	if err := (&Utils{}).TableFormat(&buf, &data); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	lines := strings.Split(strings.TrimRight(buf.String(), "\n"), "\n")
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d:\n%s", len(lines), buf.String())
	}
	if got := strings.Fields(lines[0]); !reflect.DeepEqual(got, []string{"ID", "NAME", "LIMIT", "NOTE", "PLAIN"}) {
		t.Errorf("headers = %v", got)
	}
	if got := strings.Fields(lines[1]); !reflect.DeepEqual(got, []string{"--", "----", "-----", "----", "-----"}) {
		t.Errorf("separators = %v", got)
	}
	if got := strings.Fields(lines[2]); !reflect.DeepEqual(got, []string{"1", "first", "5", "<nil>", "7"}) {
		t.Errorf("row 1 = %v", got)
	}
	if got := strings.Fields(lines[3]); !reflect.DeepEqual(got, []string{"2", "second", "<nil>", "<nil>", "0"}) {
		t.Errorf("row 2 = %v", got)
	}
}

func TestTableFormatEmpty(t *testing.T) {
	var buf bytes.Buffer
	if err := (&Utils{}).TableFormat(&buf, []row{}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if buf.String() != "No data available.\n" {
		t.Errorf("output = %q", buf.String())
	}
}

func TestTableFormatErrors(t *testing.T) {
	tests := []struct {
		name string
		in   any
	}{
		{"not a slice", row{}},
		{"slice of scalars", []int{1, 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := (&Utils{}).TableFormat(io.Discard, tt.in); err == nil {
				t.Error("expected error")
			}
		})
	}
}

func TestHandleOutput(t *testing.T) {
	data := &row{Id: "1", Name: "n"}

	t.Run("json", func(t *testing.T) {
		out, err := captureStdout(t, func() error { return HandleOutput(&Utils{Output: "json"}, data) })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("invalid json %q: %v", out, err)
		}
		if got["id"] != "1" || got["name"] != "n" {
			t.Errorf("json = %v", got)
		}
	})

	t.Run("yaml", func(t *testing.T) {
		out, err := captureStdout(t, func() error { return HandleOutput(&Utils{Output: "yaml"}, data) })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(out, "---\n") || !strings.Contains(out, "id: \"1\"") {
			t.Errorf("yaml = %q", out)
		}
	})

	t.Run("table by default", func(t *testing.T) {
		out, err := captureStdout(t, func() error { return HandleOutput(&Utils{Output: "text"}, data) })
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(out, "ID") || !strings.Contains(out, "n") {
			t.Errorf("table = %q", out)
		}
	})

	t.Run("json marshal error", func(t *testing.T) {
		_, err := captureStdout(t, func() error { return HandleOutput(&Utils{Output: "json"}, make(chan int)) })
		if err == nil {
			t.Error("expected error")
		}
	})
}
