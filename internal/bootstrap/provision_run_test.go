// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var offlineDiscovery = []stubRoute{{pathPrefix: "/repos/", status: http.StatusServiceUnavailable}}

var downloadsUnavailable = &stubRoute{err: errors.New("network is unreachable")}

type provisionHarness struct {
	cfg           *Config
	toolsDir      string
	logs          *bytes.Buffer
	logger        *slog.Logger
	discoveryReqs *[]string
	downloadReqs  *[]string
}

func newProvisionHarness(t *testing.T) *provisionHarness {
	t.Helper()

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("SKALDI_CONFIG", filepath.Join(home, "config", "skaldi", "config.json"))
	t.Setenv("SKALDI_PORT", "")
	t.Setenv("SKALDI_PROVISION", "")

	toolsDir := t.TempDir()
	for _, tool := range []string{"mpv", "ffmpeg", "yt-dlp"} {
		writeExecutable(t, filepath.Join(toolsDir, tool), shellScript("exit 0"))
	}
	writeExecutable(t, filepath.Join(toolsDir, "deno"), denoVersionScript("2.9.1"))
	t.Setenv("PATH", toolsDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig failed: %v", err)
	}
	if err := createDirectories(cfg); err != nil {
		t.Fatalf("createDirectories failed: %v", err)
	}

	logs := &bytes.Buffer{}
	return &provisionHarness{
		cfg:      cfg,
		toolsDir: toolsDir,
		logs:     logs,
		logger:   slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	}
}

func (h *provisionHarness) run(t *testing.T, discovery, downloads []stubRoute, downloadFallback *stubRoute) error {
	t.Helper()
	h.discoveryReqs = stubClient(t, &httpClient, discovery, nil)
	h.downloadReqs = stubClient(t, &downloadClient, downloads, downloadFallback)
	return Run(h.logger)
}

func (h *provisionHarness) seedInstalled(t *testing.T, ytDlpVersion, denoVersion string) {
	t.Helper()
	if err := SaveState(h.cfg.CacheDir, &State{YtDlp: ytDlpVersion, Deno: denoVersion}); err != nil {
		t.Fatal(err)
	}
	h.installYtDlp(t, "echo "+ytDlpVersion)
	writeExecutable(t, h.cfg.DenoPath(), denoVersionScript(denoVersion))
}

func (h *provisionHarness) seedCache(t *testing.T, ytDlpVersion, denoVersion string) {
	t.Helper()
	if err := SaveCachedVersions(h.cfg.CacheDir, &CachedVersions{
		Versions:  LatestVersions{YtDlp: ytDlpVersion, Deno: denoVersion},
		Channel:   versionChannel,
		CheckedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
}

func (h *provisionHarness) installYtDlp(t *testing.T, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(h.cfg.YtDlpDir(), "_internal"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeExecutable(t, h.cfg.YtDlpPath(), shellScript(body))
}

func (h *provisionHarness) state(t *testing.T) State {
	t.Helper()
	state, err := LoadState(h.cfg.CacheDir)
	if err != nil {
		t.Fatalf("LoadState failed: %v", err)
	}
	return *state
}

func (h *provisionHarness) readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return string(data)
}

func (h *provisionHarness) assertShim(t *testing.T) {
	t.Helper()
	want := shimContent(h.cfg.YtDlpPath(), h.cfg.DenoPath())
	if got := h.readFile(t, h.cfg.ShimPath()); got != want {
		t.Errorf("shim = %q, want %q", got, want)
	}
}

func (h *provisionHarness) assertNoStagedCandidates(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(h.cfg.BinDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".deno-candidate-") {
			t.Errorf("staged deno candidate left behind: %s", entry.Name())
		}
	}
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestRunProvisionDisabledSkipsUpstreamAndGeneratesShim(t *testing.T) {
	h := newProvisionHarness(t)
	t.Setenv("SKALDI_PROVISION", "0")

	if err := h.run(t, nil, nil, nil); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(*h.discoveryReqs) != 0 || len(*h.downloadReqs) != 0 {
		t.Fatalf("provisioning bypass made upstream requests: %v %v", *h.discoveryReqs, *h.downloadReqs)
	}

	ytDlpPath := filepath.Join(h.toolsDir, "yt-dlp")
	denoPath := filepath.Join(h.toolsDir, "deno")
	if got, want := h.readFile(t, h.cfg.ShimPath()), shimContent(ytDlpPath, denoPath); got != want {
		t.Errorf("shim = %q, want %q", got, want)
	}
	if _, err := os.Stat(h.cfg.DenoPath()); !os.IsNotExist(err) {
		t.Errorf("system mode wrote to managed Deno path: stat error %v", err)
	}
}

func TestRunRecordsInstalledVersionsAfterInstallingFreshVersions(t *testing.T) {
	h := newProvisionHarness(t)

	discovery := []stubRoute{
		discoveryRoute(nightlyReleasePath, "2026.09.28.000000"),
		discoveryRoute(denoReleasePath, "v2.9.1"),
	}
	downloads := []stubRoute{
		{pathPrefix: ytDlpArtifactPrefix, status: http.StatusOK, body: ytDlpArchive(t)},
		denoDownload(t, "2.9.1"),
	}
	if err := h.run(t, discovery, downloads, nil); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if got := h.state(t); got.YtDlp != "2026.09.28.000000" || got.Deno != "2.9.1" {
		t.Errorf("recorded state = %+v, want the installed versions", got)
	}
	if _, err := os.Stat(filepath.Join(h.cfg.YtDlpDir(), "_internal")); err != nil {
		t.Errorf("yt-dlp runtime layout missing: %v", err)
	}
	h.assertShim(t)
	h.assertNoStagedCandidates(t)
}

func TestRunWithPinnedDeno(t *testing.T) {
	h := newProvisionHarness(t)
	const nightly = "2026.12.09.232724"
	h.seedInstalled(t, nightly, "2.9.9")
	h.seedCache(t, nightly, "2.9.9")

	previous := pinnedDenoVersion
	pinnedDenoVersion = "2.8.3"
	t.Cleanup(func() { pinnedDenoVersion = previous })

	// A newer installed Deno may not override the legacy pin.
	state := h.state(t)
	if err := h.run(t, offlineDiscovery, nil, downloadsUnavailable); err == nil {
		t.Fatal("accepted an incompatible installed Deno while offline")
	}
	if h.state(t) != state {
		t.Fatal("failed download changed installed state")
	}

	downloads := []stubRoute{denoDownload(t, pinnedDenoVersion)}
	if err := h.run(t, []stubRoute{discoveryRoute(nightlyReleasePath, nightly)}, downloads, nil); err != nil {
		t.Fatal(err)
	}
	if got := *h.discoveryReqs; len(got) != 1 || got[0] != nightlyReleasePath {
		t.Errorf("unexpected discovery requests: %v", got)
	}
	if got := h.state(t); got.Deno != pinnedDenoVersion || got.YtDlp != nightly {
		t.Fatalf("legacy install changed the wrong version: %+v", got)
	}
	if err := h.run(t, offlineDiscovery, nil, downloadsUnavailable); err != nil || len(*h.downloadReqs) != 0 {
		t.Fatalf("pinned offline restart: downloads %v, error %v", *h.downloadReqs, err)
	}
	h.assertShim(t)
}

func TestRunMigratesBunOnlyState(t *testing.T) {
	h := newProvisionHarness(t)
	const nightly = "2026.09.26.232945"
	h.installYtDlp(t, "echo "+nightly)
	writeExecutable(t, filepath.Join(h.cfg.BinDir, "bun"), shellScript("echo 1.3.14"))
	if err := SaveState(h.cfg.CacheDir, &State{YtDlp: nightly, Bun: "1.3.14"}); err != nil {
		t.Fatal(err)
	}
	oldCache := `{"versions":{"YtDlp":"2026.09.27.232945","Bun":"1.3.14"},"channel":"nightly"}`
	if err := os.WriteFile(filepath.Join(h.cfg.CacheDir, "version-check.json"), []byte(oldCache), 0o644); err != nil {
		t.Fatal(err)
	}
	err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
	if err == nil || !strings.Contains(err.Error(), "no previously installed deno") || len(*h.downloadReqs) != 0 {
		t.Fatalf("offline Bun-only migration: downloads %v, error %v", *h.downloadReqs, err)
	}
	discovery := []stubRoute{
		discoveryRoute(nightlyReleasePath, nightly),
		discoveryRoute(denoReleasePath, "v2.9.1"),
	}
	downloads := []stubRoute{denoDownload(t, "2.9.1")}
	if err := h.run(t, discovery, downloads, nil); err != nil {
		t.Fatal(err)
	}
	if got := h.state(t); got.Deno != "2.9.1" || got.Bun != "1.3.14" || got.YtDlp != nightly {
		t.Errorf("migrated state = %+v", got)
	}
	h.assertShim(t)
}

func TestRunReusesVerifiedRuntimesWhenDownloadsUnavailable(t *testing.T) {
	h := newProvisionHarness(t)
	h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
	h.seedCache(t, "2099.01.01.000000", "9.9.9")

	if err := h.run(t, offlineDiscovery, nil, downloadsUnavailable); err != nil {
		t.Fatalf("Run failed instead of reusing verified runtimes: %v", err)
	}

	if got := h.state(t); got.YtDlp != "2026.09.26.232945" || got.Deno != "2.8.3" {
		t.Errorf("recorded state advanced past what was installed: %+v", got)
	}
	if got := h.readFile(t, h.cfg.YtDlpPath()); got != shellScript("echo 2026.09.26.232945") {
		t.Errorf("installed yt-dlp replaced during fallback: %q", got)
	}
	if got := h.readFile(t, h.cfg.DenoPath()); got != denoVersionScript("2.8.3") {
		t.Errorf("installed deno replaced during fallback: %q", got)
	}
	h.assertShim(t)

	logs := h.logs.String()
	for _, runtime := range []string{"yt-dlp", "deno"} {
		if !strings.Contains(logs, runtime+" download unavailable, reusing installed version") {
			t.Errorf("fallback for %s not visible in logs:\n%s", runtime, logs)
		}
	}
	if strings.Contains(logs, "level=ERROR") {
		t.Errorf("fallback reported as a failure:\n%s", logs)
	}
}

func TestRunFallsBackToInstalledYtDlpWhenOnlyDenoUpdates(t *testing.T) {
	h := newProvisionHarness(t)
	h.seedInstalled(t, "2026.09.26.232945", "2.8.3")

	discovery := []stubRoute{
		discoveryRoute(nightlyReleasePath, "2026.09.28.000000"),
		discoveryRoute(denoReleasePath, "v2.9.1"),
	}
	downloads := []stubRoute{denoDownload(t, "2.9.1")}
	if err := h.run(t, discovery, downloads, downloadsUnavailable); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	got := h.state(t)
	if got.YtDlp != "2026.09.26.232945" {
		t.Errorf("yt-dlp recorded as %q, want the still-installed version", got.YtDlp)
	}
	if got.Deno != "2.9.1" {
		t.Errorf("deno recorded as %q, want the installed 2.9.1", got.Deno)
	}
	if content := h.readFile(t, h.cfg.YtDlpPath()); content != shellScript("echo 2026.09.26.232945") {
		t.Errorf("installed yt-dlp replaced during fallback: %q", content)
	}
	h.assertShim(t)
	h.assertNoStagedCandidates(t)
}

func TestRunChecksBothUpstreamsOnEveryStartup(t *testing.T) {
	h := newProvisionHarness(t)
	h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
	h.seedCache(t, "2026.09.26.232945", "2.8.3")

	discovery := []stubRoute{
		{pathPrefix: nightlyReleasePath, status: http.StatusServiceUnavailable},
		discoveryRoute(denoReleasePath, "v2.8.3"),
	}
	if err := h.run(t, discovery, nil, nil); err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	if len(*h.discoveryReqs) != 2 {
		t.Fatalf("discovery requests = %v, want both repositories", *h.discoveryReqs)
	}
	if len(*h.downloadReqs) != 0 {
		t.Errorf("downloads requested for unchanged versions: %v", *h.downloadReqs)
	}
	if got := h.state(t); got.YtDlp != "2026.09.26.232945" || got.Deno != "2.8.3" {
		t.Errorf("recorded state = %+v, want it unchanged", got)
	}
	if logs := h.logs.String(); !strings.Contains(logs, "cannot be guaranteed") {
		t.Errorf("unconfirmed latest version not warned about:\n%s", logs)
	}
}

func TestRunWarnsWhenCachedVersionsAreInstalled(t *testing.T) {
	h := newProvisionHarness(t)
	h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
	h.seedCache(t, "2026.09.27.232945", "2.9.1")

	downloads := []stubRoute{
		{pathPrefix: ytDlpArtifactPrefix, status: http.StatusOK, body: ytDlpArchive(t)},
		denoDownload(t, "2.9.1"),
	}
	if err := h.run(t, offlineDiscovery, downloads, nil); err != nil {
		t.Fatalf("Run failed: %v", err)
	}

	if got := h.state(t); got.YtDlp != "2026.09.27.232945" || got.Deno != "2.9.1" {
		t.Errorf("recorded state = %+v, want the cached versions", got)
	}
	logs := h.logs.String()
	for _, runtime := range []string{"yt-dlp", "deno"} {
		if !strings.Contains(logs, "latest "+runtime+" cannot be guaranteed") {
			t.Errorf("unconfirmed latest %s not warned about:\n%s", runtime, logs)
		}
	}
}

func TestRunFailsWithoutUsableRecordedRuntimes(t *testing.T) {
	t.Run("no recorded state", func(t *testing.T) {
		h := newProvisionHarness(t)
		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure without a recorded runtime and no upstream")
		}
		if !strings.Contains(err.Error(), "no previously installed yt-dlp is recorded") {
			t.Errorf("error = %v", err)
		}
		if len(*h.downloadReqs) != 0 {
			t.Errorf("downloads attempted without a resolved version: %v", *h.downloadReqs)
		}
	})

	t.Run("recorded yt-dlp runtime missing", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		if err := os.RemoveAll(h.cfg.YtDlpDir()); err != nil {
			t.Fatal(err)
		}
		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure with the recorded yt-dlp runtime missing")
		}
		if !strings.Contains(err.Error(), "is missing") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("recorded yt-dlp does not run", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.installYtDlp(t, "exit 1")
		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure when the recorded yt-dlp fails validation")
		}
		if !strings.Contains(err.Error(), "failed validation") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("recorded deno does not run", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		writeExecutable(t, h.cfg.DenoPath(), shellScript("exit 1"))
		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure when the recorded deno fails its probe")
		}
		if !strings.Contains(err.Error(), "deno --version failed") {
			t.Errorf("error = %v", err)
		}
	})
}

func TestRunVerifiesCachedMatchingRuntimesOffline(t *testing.T) {
	t.Run("working matching runtimes are reused without downloading", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.seedCache(t, "2026.09.26.232945", "2.8.3")

		if err := h.run(t, offlineDiscovery, nil, downloadsUnavailable); err != nil {
			t.Fatalf("Run failed: %v", err)
		}
		if len(*h.downloadReqs) != 0 {
			t.Errorf("downloads requested for matching versions: %v", *h.downloadReqs)
		}
		if got := h.state(t); got.YtDlp != "2026.09.26.232945" || got.Deno != "2.8.3" {
			t.Errorf("recorded state = %+v, want it unchanged", got)
		}
		h.assertShim(t)
	})

	t.Run("matching yt-dlp that fails to run is fatal", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.seedCache(t, "2026.09.26.232945", "2.8.3")
		h.installYtDlp(t, "exit 1")

		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for a recorded yt-dlp that does not run")
		}
		if !strings.Contains(err.Error(), "failed validation") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("matching yt-dlp that is not executable is fatal", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.seedCache(t, "2026.09.26.232945", "2.8.3")
		h.installYtDlp(t, "exit 0")
		if err := os.Chmod(h.cfg.YtDlpPath(), 0o644); err != nil {
			t.Fatal(err)
		}

		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for a non-executable recorded yt-dlp")
		}
		if !strings.Contains(err.Error(), "failed validation") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("matching yt-dlp exceeding the startup budget is fatal", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.seedCache(t, "2026.09.26.232945", "2.8.3")
		// Warm-up passes; the next probe exceeds the startup budget.
		marker := filepath.Join(t.TempDir(), "warmed")
		h.installYtDlp(t, fmt.Sprintf("if [ -f '%s' ]; then sleep 4; fi\ntouch '%s'\nexit 0", marker, marker))

		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for a recorded yt-dlp exceeding the startup budget")
		}
		if !strings.Contains(err.Error(), "performance requirement") {
			t.Errorf("error = %v", err)
		}
	})

	t.Run("matching deno that fails its probe is fatal", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")
		h.seedCache(t, "2026.09.26.232945", "2.8.3")
		writeExecutable(t, h.cfg.DenoPath(), shellScript("exit 1"))

		err := h.run(t, offlineDiscovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for a recorded deno that does not run")
		}
		if !strings.Contains(err.Error(), "deno --version failed") {
			t.Errorf("error = %v", err)
		}
	})
}

func TestRunFailsOnBrokenUpstreamInsteadOfFallingBack(t *testing.T) {
	t.Run("corrupt yt-dlp archive", func(t *testing.T) {
		h := newProvisionHarness(t)
		h.seedInstalled(t, "2026.09.26.232945", "2.8.3")

		discovery := []stubRoute{discoveryRoute(nightlyReleasePath, "2026.09.28.000000")}
		downloads := []stubRoute{
			{pathPrefix: ytDlpArtifactPrefix, status: http.StatusOK, body: []byte("not a zip archive")},
		}
		err := h.run(t, discovery, downloads, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for a corrupt archive")
		}
		if !strings.Contains(err.Error(), "zip archive") {
			t.Errorf("error = %v", err)
		}
		if got := h.state(t); got.YtDlp != "2026.09.26.232945" {
			t.Errorf("recorded version advanced after a failed extraction: %+v", got)
		}
		if content := h.readFile(t, h.cfg.YtDlpPath()); content != shellScript("echo 2026.09.26.232945") {
			t.Errorf("installed yt-dlp replaced: %q", content)
		}
	})

	t.Run("malformed release metadata", func(t *testing.T) {
		h := newProvisionHarness(t)
		discovery := []stubRoute{
			{pathPrefix: nightlyReleasePath, status: http.StatusOK, body: []byte("not json")},
			discoveryRoute(denoReleasePath, "v2.9.1"),
		}
		err := h.run(t, discovery, nil, downloadsUnavailable)
		if err == nil {
			t.Fatal("expected failure for malformed release metadata")
		}
		if !strings.Contains(err.Error(), "malformed release metadata") {
			t.Errorf("error = %v", err)
		}
		if len(*h.discoveryReqs) != 2 {
			t.Errorf("discovery requests = %v, want both repositories", *h.discoveryReqs)
		}
		if len(*h.downloadReqs) != 0 {
			t.Errorf("downloads attempted after a fatal discovery failure: %v", *h.downloadReqs)
		}
	})

	for _, tc := range []struct{ name, script, want string }{
		{"staged deno fails its probe", shellScript("exit 1"), "deno --version failed"},
		{"staged deno reports the wrong version", denoVersionScript("2.8.3"), "expected Deno 2.9.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newProvisionHarness(t)
			h.seedInstalled(t, "2026.09.26.232945", "2.8.3")

			discovery := []stubRoute{
				discoveryRoute(nightlyReleasePath, "2026.09.26.232945"),
				discoveryRoute(denoReleasePath, "v2.9.1"),
			}
			downloads := []stubRoute{{
				pathPrefix: denoArtifactPrefix,
				status:     http.StatusOK,
				body:       zipArchive(t, map[string]string{"deno": tc.script}),
			}}
			err := h.run(t, discovery, downloads, downloadsUnavailable)
			if err == nil {
				t.Fatal("expected failure for a broken deno candidate")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v", err)
			}
			if content := h.readFile(t, h.cfg.DenoPath()); content != denoVersionScript("2.8.3") {
				t.Errorf("installed deno replaced by a broken candidate: %q", content)
			}
			if got := h.state(t); got.Deno != "2.8.3" {
				t.Errorf("recorded deno advanced after a failed install: %+v", got)
			}
			h.assertNoStagedCandidates(t)
		})
	}

	t.Run("installed versions cannot be recorded", func(t *testing.T) {
		h := newProvisionHarness(t)
		if err := os.MkdirAll(filepath.Join(h.cfg.CacheDir, "versions.json"), 0o755); err != nil {
			t.Fatal(err)
		}

		discovery := []stubRoute{
			discoveryRoute(nightlyReleasePath, "2026.09.28.000000"),
			discoveryRoute(denoReleasePath, "v2.9.1"),
		}
		downloads := []stubRoute{
			{pathPrefix: ytDlpArtifactPrefix, status: http.StatusOK, body: ytDlpArchive(t)},
			denoDownload(t, "2.9.1"),
		}
		err := h.run(t, discovery, downloads, nil)
		if err == nil {
			t.Fatal("expected failure when the installed version cannot be recorded")
		}
		if !strings.Contains(err.Error(), "failed to record installed versions") {
			t.Errorf("error = %v", err)
		}
	})
}
