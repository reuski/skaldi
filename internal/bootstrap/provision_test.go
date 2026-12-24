// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func writeTool(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func setupProvision(t *testing.T) (*Config, map[string][]byte) {
	t.Helper()
	home := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"} {
		t.Setenv(key, home)
	}
	t.Setenv("SKALDI_CONFIG", filepath.Join(home, "config.json"))
	ytDlp, node, channel := packagedYtDlp, packagedNode, nodeChannel
	t.Cleanup(func() { packagedYtDlp, packagedNode, nodeChannel = ytDlp, node, channel })
	packagedYtDlp, packagedNode, nodeChannel = "", "", "latest"
	t.Setenv("PATH", home)
	for _, tool := range []string{"mpv", "ffmpeg"} {
		writeTool(t, filepath.Join(home, tool), "exit 0")
	}
	cfg, err := LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string][]byte{}
	previous := http.DefaultClient
	t.Cleanup(func() { http.DefaultClient = previous })
	http.DefaultClient = &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
		body, ok := routes[r.URL.String()]
		if !ok {
			t.Fatalf("unexpected request: %s", r.URL)
		}
		if body == nil {
			return nil, fmt.Errorf("offline")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body))}, nil
	})}
	return cfg, routes
}

func TestManagedProvision(t *testing.T) {
	cfg, routes := setupProvision(t)
	info, err := GetPlatformInfo()
	if err != nil {
		t.Fatal(err)
	}
	const nightly = "https://api.github.com/repos/yt-dlp/yt-dlp-nightly-builds/releases/latest"
	const checksums = "https://nodejs.org/dist/latest/SHASUMS256.txt"
	ytURL := "https://github.com/yt-dlp/yt-dlp-nightly-builds/releases/download/nightly/" + info.YtDlpArtifact
	archive := filepath.Join(t.TempDir(), "yt.zip")
	writeTestZip(t, archive, map[string]string{info.YtDlpExecutable: "#!/bin/sh\nexit 0\n", "_internal/data": "ok"})
	routes[ytURL], err = os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	routes[nightly] = []byte(`{"tag_name":"nightly"}`)
	serveNode := func(version, reported string) string {
		root := "node-" + version + "-" + info.NodeTarget
		url := "https://nodejs.org/dist/" + version + "/" + root + ".tar.gz"
		data := nodeArchive(t, "#!/bin/sh\necho "+reported+"\n", root+"/bin/node")
		routes[url] = data
		routes[checksums] = fmt.Appendf(nil, "%x  %s.tar.gz\n", sha256.Sum256(data), root)
		return url
	}
	run := func() {
		t.Helper()
		if err := Run(cfg, slog.Default()); err != nil {
			t.Fatal(err)
		}
	}
	url := serveNode("v25.1.0", "v25.1.0")
	run()
	delete(routes, ytURL)
	delete(routes, url)
	run()
	url = serveNode("v26.1.0", "v25.1.0")
	if err := Run(cfg, slog.Default()); err == nil || !strings.Contains(err.Error(), "expected Node.js") {
		t.Fatalf("wrong version: %v", err)
	}
	routes[url] = []byte("corrupt")
	if err := Run(cfg, slog.Default()); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("wrong checksum: %v", err)
	}
	routes[url] = nil
	run()
	routes[nightly], routes[checksums] = nil, nil
	run()
	state, err := LoadState(cfg.CacheDir)
	if err != nil || state.Node != "v25.1.0" || state.YtDlp != "nightly" {
		t.Fatalf("installed state: %+v, %v", state, err)
	}
	writeTool(t, cfg.NodePath(), "exit 1")
	if err := Run(cfg, slog.Default()); err == nil {
		t.Fatal("accepted broken offline runtime")
	}
	serveNode("v26.1.0", "v26.1.0")
	run()
	if err := probeNode(cfg.NodePath(), "v26.1.0"); err != nil {
		t.Fatal(err)
	}
}

func TestMacOS11NodeChannel(t *testing.T) {
	_, routes := setupProvision(t)
	nodeChannel = "latest-v22.x"
	const manifest = "https://nodejs.org/dist/latest-v22.x/SHASUMS256.txt"
	routes[manifest] = fmt.Appendf(nil, "%064d  node-v22.24.0-darwin-x64.tar.gz\n", 0)
	if release, err := latestNode("darwin-x64"); err != nil || release.version != "v22.24.0" {
		t.Fatalf("compatible release: %+v, %v", release, err)
	}
	if supportedNode("v26.1.0") {
		t.Fatal("macOS 11 build accepted an incompatible Node.js version")
	}
}

func TestPackagedTools(t *testing.T) {
	cfg, _ := setupProvision(t)
	t.Setenv("NODE_OPTIONS", "--invalid")
	t.Setenv("NODE_PATH", "invalid")
	tools := filepath.Join(t.TempDir(), "Bob's $tools")
	if err := os.Mkdir(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	const clean = `[ -z "$NODE_OPTIONS$NODE_PATH" ] || exit 1` + "\n"
	packagedYtDlp = filepath.Join(tools, "yt-dlp")
	packagedNode = filepath.Join(tools, "node")
	writeTool(t, packagedYtDlp, clean+`printf '%s\n' "$@"`)
	if err := Run(cfg, slog.Default()); err == nil {
		t.Fatal("accepted missing node")
	}
	writeTool(t, packagedNode, "echo v21.0.0")
	if err := Run(cfg, slog.Default()); err == nil {
		t.Fatal("accepted old node")
	}
	writeTool(t, packagedNode, clean+"echo v22.0.0")
	if err := Run(cfg, slog.Default()); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(t.Context(), cfg.ShimPath(), "two words", "*").Output()
	if err != nil || string(out) != "--no-js-runtimes\n--js-runtimes\nnode:"+packagedNode+"\ntwo words\n*\n" {
		t.Fatalf("shim output %q: %v", out, err)
	}
}
