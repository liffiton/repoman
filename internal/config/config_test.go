package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zalando/go-keyring"
)

func TestMain(m *testing.M) {
	keyring.MockInit()
	os.Exit(m.Run())
}

func TestConfigLoadSave(t *testing.T) {
	// Keep os.UserConfigDir() away from the user's real config.
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir)
	t.Setenv("HOME", tmpDir)    // macOS
	t.Setenv("AppData", tmpDir) // Windows

	// The key is saved in the (mock) keyring, and the URL in the config file.
	cfg := Config{APIKey: "test-api-key", BaseURL: "https://example.com"}
	if _, err := cfg.Save(); err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	loaded, err := Load()
	if err != nil {
		t.Fatalf("failed to load config: %v", err)
	}
	if *loaded != cfg {
		t.Errorf("loaded %+v, want %+v", *loaded, cfg)
	}
}

func TestFindWorkspaceRoot(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a workspace file in the temp dir
	wsFile := filepath.Join(tmpDir, workspaceFileName)
	if err := os.WriteFile(wsFile, []byte("{}"), 0o600); err != nil {
		t.Fatalf("failed to create workspace file: %v", err)
	}

	// Create a subdirectory
	subDir := filepath.Join(tmpDir, "sub", "dir")
	if err := os.MkdirAll(subDir, 0o700); err != nil {
		t.Fatalf("failed to create subdir: %v", err)
	}

	t.Chdir(subDir)

	// Find the workspace root
	root, err := FindWorkspaceRoot()
	if err != nil {
		t.Fatalf("FindWorkspaceRoot failed: %v", err)
	}

	absTmpDir, _ := filepath.Abs(tmpDir)
	absRoot, _ := filepath.Abs(root)
	if absRoot != absTmpDir {
		t.Errorf("expected root %s, got %s", absTmpDir, absRoot)
	}
}
