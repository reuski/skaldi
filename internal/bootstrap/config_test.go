// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"path/filepath"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SKALDI_CONFIG", filepath.Join(root, "config.json"))
	t.Setenv("XDG_DATA_HOME", root)
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ConfigPath != filepath.Join(root, "config.json") || cfg.DataDir != filepath.Join(root, "skaldi", "history") {
		t.Fatal("unexpected config or history location")
	}
	if !filepath.IsAbs(cfg.BinDir) || cfg.ShimPath() == cfg.YtDlpPath() {
		t.Fatal("expected separate absolute paths for shim and runtime")
	}
}
