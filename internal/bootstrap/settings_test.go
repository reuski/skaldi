// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("SKALDI_PORT", "")
	if port, err := loadPort(path); err != nil || port != defaultPort {
		t.Fatalf("default port = %d, %v", port, err)
	}
	if err := os.WriteFile(path, []byte(`{"server":{"port":9090},"opensubsonic":{"enabled":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for env, want := range map[string]int{"": 9090, "bad": 9090, "7000": 7000} {
		t.Setenv("SKALDI_PORT", env)
		if got, err := loadPort(path); err != nil || got != want {
			t.Errorf("SKALDI_PORT=%q: got %d, %v; want %d", env, got, err, want)
		}
	}
}
