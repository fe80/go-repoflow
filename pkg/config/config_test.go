package config

import (
	"os"
	"path/filepath"
	"testing"
)

// clearEnv unsets the REPOFLOW_* variables for the test (restored on cleanup).
func clearEnv(t *testing.T) {
	t.Helper()
	t.Setenv("REPOFLOW_URL", "")
	os.Unsetenv("REPOFLOW_URL")
	t.Setenv("REPOFLOW_TOKEN", "")
	os.Unsetenv("REPOFLOW_TOKEN")
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)
	t.Chdir(t.TempDir())

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.URL != "https://127.0.0.1/api" {
		t.Errorf("URL = %q, want default", cfg.URL)
	}
	if cfg.Token != "" {
		t.Errorf("Token = %q, want empty", cfg.Token)
	}
}

func TestLoadExplicitFile(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "custom.yaml")
	if err := os.WriteFile(path, []byte("url: https://file.example.com\ntoken: filetoken\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.URL != "https://file.example.com" || cfg.Token != "filetoken" {
		t.Errorf("cfg = %+v", cfg)
	}
}

func TestLoadSearchPaths(t *testing.T) {
	clearEnv(t)
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "configs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "configs", "config.yaml"), []byte("token: fromconfigs\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)

	cfg, err := Load("")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Token != "fromconfigs" {
		t.Errorf("Token = %q", cfg.Token)
	}
	if cfg.URL != "https://127.0.0.1/api" {
		t.Errorf("URL = %q, want default", cfg.URL)
	}
}

func TestLoadEnvOverridesFile(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("url: https://file.example.com\ntoken: filetoken\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPOFLOW_URL", "https://env.example.com")
	t.Setenv("REPOFLOW_TOKEN", "envtoken")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.URL != "https://env.example.com" || cfg.Token != "envtoken" {
		t.Errorf("cfg = %+v, env vars should win", cfg)
	}
}

func TestLoadMissingExplicitFile(t *testing.T) {
	clearEnv(t)

	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("expected error for a missing explicit config file")
	}
}

func TestLoadInvalidFile(t *testing.T) {
	clearEnv(t)
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("url: [unterminated\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := Load(path); err == nil {
		t.Fatal("expected error for an invalid config file")
	}
}
