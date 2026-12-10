// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadState_NotExists(t *testing.T) {
	tmpDir := t.TempDir()

	state, err := LoadState(tmpDir)
	if err != nil {
		t.Fatalf("LoadState on non-existent file should return empty state: %v", err)
	}

	if state.Deno != "" || state.YtDlp != "" {
		t.Error("Expected empty state for non-existent file")
	}
}

func TestLoadState_ValidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	statePath := filepath.Join(tmpDir, "versions.json")

	jsonData := `{
  "deno": "1.1.0",
  "yt-dlp": "2024.01.01"
}`
	if err := os.WriteFile(statePath, []byte(jsonData), 0o644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	state, err := LoadState(tmpDir)
	if err != nil {
		t.Fatalf("LoadState failed: %v", err)
	}

	if state.Deno != "1.1.0" {
		t.Errorf("Deno = %q, want %q", state.Deno, "1.1.0")
	}

	if state.YtDlp != "2024.01.01" {
		t.Errorf("YtDlp = %q, want %q", state.YtDlp, "2024.01.01")
	}
}

func TestLoadState_InvalidJSON(t *testing.T) {
	tmpDir := t.TempDir()
	statePath := filepath.Join(tmpDir, "versions.json")

	if err := os.WriteFile(statePath, []byte("not valid json"), 0o644); err != nil {
		t.Fatalf("Failed to write test file: %v", err)
	}

	_, err := LoadState(tmpDir)
	if err == nil {
		t.Error("LoadState should fail with invalid JSON")
	}
}

func TestSaveState(t *testing.T) {
	tmpDir := t.TempDir()

	state := &State{
		Deno:  "1.1.10",
		YtDlp: "2024.02.15",
	}

	if err := SaveState(tmpDir, state); err != nil {
		t.Fatalf("SaveState failed: %v", err)
	}

	statePath := filepath.Join(tmpDir, "versions.json")
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("Failed to read saved state: %v", err)
	}

	if len(data) == 0 {
		t.Error("Saved state file is empty")
	}

	loaded, err := LoadState(tmpDir)
	if err != nil {
		t.Fatalf("LoadState after save failed: %v", err)
	}

	if loaded.Deno != state.Deno {
		t.Errorf("Loaded Deno = %q, want %q", loaded.Deno, state.Deno)
	}

	if loaded.YtDlp != state.YtDlp {
		t.Errorf("Loaded YtDlp = %q, want %q", loaded.YtDlp, state.YtDlp)
	}
}

func TestSaveState_EmptyState(t *testing.T) {
	tmpDir := t.TempDir()

	state := &State{}

	if err := SaveState(tmpDir, state); err != nil {
		t.Fatalf("SaveState with empty state failed: %v", err)
	}

	loaded, err := LoadState(tmpDir)
	if err != nil {
		t.Fatalf("LoadState after save failed: %v", err)
	}

	if loaded.Deno != "" || loaded.YtDlp != "" {
		t.Error("Empty state should load as empty values")
	}
}

func TestState_RoundTrip(t *testing.T) {
	tmpDir := t.TempDir()

	testCases := []struct {
		name  string
		state State
	}{
		{
			name: "full",
			state: State{
				Deno:  "1.0.0",
				YtDlp: "2024.01.01",
			},
		},
		{
			name: "partial",
			state: State{
				Deno: "0.5.0",
			},
		},
		{
			name:  "empty",
			state: State{},
		},
		{
			name: "with_special_chars",
			state: State{
				YtDlp: "2024.12.25-nightly",
			},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := SaveState(tmpDir, &tc.state); err != nil {
				t.Fatalf("SaveState failed: %v", err)
			}

			loaded, err := LoadState(tmpDir)
			if err != nil {
				t.Fatalf("LoadState failed: %v", err)
			}

			if loaded.Deno != tc.state.Deno {
				t.Errorf("Deno mismatch: got %q, want %q", loaded.Deno, tc.state.Deno)
			}

			if loaded.YtDlp != tc.state.YtDlp {
				t.Errorf("YtDlp mismatch: got %q, want %q", loaded.YtDlp, tc.state.YtDlp)
			}
		})
	}
}
