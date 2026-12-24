// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func discoveryRoute(path, tag string) stubRoute {
	return stubRoute{
		pathPrefix: path,
		status:     http.StatusOK,
		body:       []byte(fmt.Sprintf(`{"tag_name":%q}`, tag)),
	}
}

func TestFetchLatestVersionsChecksUpstreamDespiteFreshCache(t *testing.T) {
	cacheDir := t.TempDir()
	if err := SaveCachedVersions(cacheDir, &CachedVersions{
		Versions:  LatestVersions{YtDlp: "2099.01.01.000000", Deno: "9.9.9"},
		Channel:   versionChannel,
		CheckedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	requested := stubGitHub(t, map[string]string{
		nightlyReleasePath: "2026.09.27.232945",
		denoReleasePath:    "v2.9.1",
	}, http.StatusOK)

	ytDlp, deno := fetchLatestVersions(cacheDir, nil)
	if !ytDlp.Latest || ytDlp.Version != "2026.09.27.232945" {
		t.Errorf("yt-dlp = %+v, want upstream 2026.09.27.232945", ytDlp)
	}
	if !deno.Latest || deno.Version != "2.9.1" {
		t.Errorf("deno = %+v, want trimmed 2.9.1", deno)
	}
	if len(*requested) != 2 {
		t.Fatalf("upstream requests = %v, want one per repo despite a fresh cache", *requested)
	}

	saved, err := LoadCachedVersions(cacheDir)
	if err != nil || saved == nil {
		t.Fatalf("cache not readable after fetch: %v", err)
	}
	if saved.Versions.YtDlp != "2026.09.27.232945" || saved.Versions.Deno != deno.Version || saved.Channel != versionChannel {
		t.Errorf("cache not refreshed: %+v", saved)
	}
}

func TestFetchLatestVersionsUsesNightlyRepository(t *testing.T) {
	requested := stubGitHub(t, map[string]string{
		nightlyReleasePath: "2026.09.27.232945",
		denoReleasePath:    "v2.9.1",
	}, http.StatusOK)

	ytDlp, _ := fetchLatestVersions(t.TempDir(), nil)
	if (*requested)[0] != nightlyReleasePath {
		t.Errorf("version discovery hit %q, want %q", (*requested)[0], nightlyReleasePath)
	}

	wantURL := "https://github.com/yt-dlp/yt-dlp-nightly-builds/releases/download/2026.09.27.232945/yt-dlp_linux.zip"
	if url := ConstructYtDlpURL(ytDlp.Version, "yt-dlp_linux.zip"); url != wantURL {
		t.Errorf("ConstructYtDlpURL = %q, want %q", url, wantURL)
	}
}

func TestFetchLatestVersionsOfflineFallback(t *testing.T) {
	t.Run("matching channel reuses cache", func(t *testing.T) {
		cacheDir := t.TempDir()
		if err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: "2026.09.26.232945", Deno: "2.8.3"},
			Channel:   versionChannel,
			CheckedAt: time.Now().Add(-48 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		stubGitHub(t, nil, http.StatusServiceUnavailable)

		ytDlp, deno := fetchLatestVersions(cacheDir, nil)
		if ytDlp.Latest || deno.Latest {
			t.Errorf("cached fallback reported as checked upstream: %+v %+v", ytDlp, deno)
		}
		if ytDlp.Version != "2026.09.26.232945" || deno.Version != "2.8.3" {
			t.Errorf("fallback = %+v %+v, want cached versions", ytDlp, deno)
		}
		if !errors.Is(ytDlp.Err, errUpstreamUnavailable) || !errors.Is(deno.Err, errUpstreamUnavailable) {
			t.Errorf("cached fallback lost the availability error: %v %v", ytDlp.Err, deno.Err)
		}
	})

	t.Run("stable channel cache is not mistaken for nightly", func(t *testing.T) {
		cacheDir := t.TempDir()
		if err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: "2026.09.27", Deno: "2.8.3"},
			CheckedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		stubGitHub(t, nil, http.StatusServiceUnavailable)

		ytDlp, _ := fetchLatestVersions(cacheDir, nil)
		if ytDlp.Version != "" {
			t.Fatalf("stable-channel cache used as nightly version: %+v", ytDlp)
		}
		if !errors.Is(ytDlp.Err, errUpstreamUnavailable) {
			t.Fatalf("expected an availability error, got %v", ytDlp.Err)
		}
	})

	t.Run("no cache leaves the source unresolved", func(t *testing.T) {
		stubGitHub(t, nil, http.StatusServiceUnavailable)

		ytDlp, deno := fetchLatestVersions(t.TempDir(), nil)
		if ytDlp.Version != "" || ytDlp.Latest || ytDlp.Err == nil {
			t.Errorf("yt-dlp = %+v, want an unresolved source", ytDlp)
		}
		if deno.Version != "" || deno.Latest || deno.Err == nil {
			t.Errorf("deno = %+v, want an unresolved source", deno)
		}
	})
}

func TestFetchLatestVersionsKeepsFreshSourceWhenOtherFails(t *testing.T) {
	unavailableStatus := http.StatusServiceUnavailable

	t.Run("yt-dlp unavailable, deno fresh", func(t *testing.T) {
		cacheDir := t.TempDir()
		if err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: "2026.09.26.232945", Deno: "2.8.3"},
			Channel:   versionChannel,
			CheckedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		requested := stubGitHubRoutes(t, []stubRoute{
			{pathPrefix: nightlyReleasePath, status: unavailableStatus},
			discoveryRoute(denoReleasePath, "v2.9.1"),
		})

		ytDlp, deno := fetchLatestVersions(cacheDir, nil)
		if ytDlp.Version != "2026.09.26.232945" || ytDlp.Latest {
			t.Errorf("yt-dlp = %+v, want the channel cache", ytDlp)
		}
		if !deno.Latest || deno.Version != "2.9.1" {
			t.Errorf("deno = %+v, want a fresh 2.9.1", deno)
		}
		if len(*requested) != 2 {
			t.Fatalf("upstream requests = %v, want both repos checked", *requested)
		}

		saved, err := LoadCachedVersions(cacheDir)
		if err != nil || saved == nil {
			t.Fatalf("cache not readable: %v", err)
		}
		if saved.Versions.Deno == "2.9.1" {
			t.Errorf("partial check recorded as a complete one: %+v", saved)
		}
	})

	t.Run("deno unavailable, yt-dlp fresh", func(t *testing.T) {
		cacheDir := t.TempDir()
		if err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: "2026.09.26.232945", Deno: "2.8.3"},
			Channel:   versionChannel,
			CheckedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		requested := stubGitHubRoutes(t, []stubRoute{
			{pathPrefix: denoReleasePath, status: unavailableStatus},
			discoveryRoute(nightlyReleasePath, "2026.09.27.232945"),
		})

		ytDlp, deno := fetchLatestVersions(cacheDir, nil)
		if !ytDlp.Latest || ytDlp.Version != "2026.09.27.232945" {
			t.Errorf("yt-dlp = %+v, want a fresh 2026.09.27.232945", ytDlp)
		}
		if deno.Version != "2.8.3" || deno.Latest {
			t.Errorf("deno = %+v, want the channel cache", deno)
		}
		if len(*requested) != 2 {
			t.Fatalf("upstream requests = %v, want both repos checked", *requested)
		}
	})

	t.Run("wrong-channel cache is not reused", func(t *testing.T) {
		cacheDir := t.TempDir()
		if err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: "2026.09.26", Deno: "2.8.3"},
			CheckedAt: time.Now(),
		}); err != nil {
			t.Fatal(err)
		}
		stubGitHub(t, nil, http.StatusServiceUnavailable)

		ytDlp, deno := fetchLatestVersions(cacheDir, nil)
		if ytDlp.Version != "" {
			t.Errorf("stable-channel yt-dlp cache reused: %+v", ytDlp)
		}
		if deno.Version != "" {
			t.Errorf("untagged deno cache reused: %+v", deno)
		}
	})
}

func TestFetchLatestVersionsRejectsMalformedReleaseMetadata(t *testing.T) {
	requested := stubGitHubRoutes(t, []stubRoute{
		{pathPrefix: nightlyReleasePath, status: http.StatusOK, body: []byte("not json")},
		discoveryRoute(denoReleasePath, "v2.9.1"),
	})

	ytDlp, deno := fetchLatestVersions(t.TempDir(), nil)
	if ytDlp.Err == nil {
		t.Fatal("malformed release metadata accepted")
	}
	if errors.Is(ytDlp.Err, errUpstreamUnavailable) {
		t.Errorf("malformed metadata classified as an availability failure: %v", ytDlp.Err)
	}
	if ytDlp.Version != "" || ytDlp.Latest {
		t.Errorf("yt-dlp = %+v, want no version", ytDlp)
	}
	if !deno.Latest {
		t.Errorf("deno = %+v, want a fresh version despite the other source failing", deno)
	}
	if len(*requested) != 2 {
		t.Fatalf("upstream requests = %v, want both repos checked", *requested)
	}
}

func TestFetchLatestVersionsRejectsMalformedDenoTag(t *testing.T) {
	for _, tag := range []string{"v", "2.9.1", "v2.9.1/other", "v2.2.9"} {
		stubGitHub(t, map[string]string{nightlyReleasePath: "2026.09.27.232945", denoReleasePath: tag}, http.StatusOK)
		_, deno := fetchLatestVersions(t.TempDir(), nil)
		if deno.Err == nil || errors.Is(deno.Err, errUpstreamUnavailable) || deno.Version != "" {
			t.Errorf("Deno tag %q: %+v, want fatal metadata error", tag, deno)
		}
	}
}

func TestFetchLatestVersionsTreatsBodyReadFailureAsUnavailable(t *testing.T) {
	stubGitHubRoutes(t, []stubRoute{
		{pathPrefix: nightlyReleasePath, status: http.StatusOK, bodyErr: errors.New("connection reset")},
		discoveryRoute(denoReleasePath, "v2.9.1"),
	})

	ytDlp, deno := fetchLatestVersions(t.TempDir(), nil)
	if !errors.Is(ytDlp.Err, errUpstreamUnavailable) {
		t.Fatalf("body read failure not classified as unavailable: %v", ytDlp.Err)
	}
	if ytDlp.Version != "" {
		t.Errorf("yt-dlp = %+v, want no version without a cache", ytDlp)
	}
	if !deno.Latest {
		t.Errorf("deno = %+v, want a fresh version", deno)
	}
}

func TestSelectSourceVersion(t *testing.T) {
	t.Run("fresh check wins over cache", func(t *testing.T) {
		got := selectSourceVersion("2026.09.27.232945", nil, "2026.09.26.232945")
		if !got.Latest || got.Version != "2026.09.27.232945" {
			t.Errorf("selectSourceVersion = %+v, want the fresh tag", got)
		}
	})

	t.Run("availability failure reuses the cache", func(t *testing.T) {
		err := fmt.Errorf("%w: request failed", errUpstreamUnavailable)
		got := selectSourceVersion("", err, "2026.09.26.232945")
		if got.Latest || got.Version != "2026.09.26.232945" {
			t.Errorf("selectSourceVersion = %+v, want the cached version", got)
		}
		if !errors.Is(got.Err, errUpstreamUnavailable) {
			t.Errorf("selectSourceVersion dropped the availability error: %v", got.Err)
		}
	})

	t.Run("other failures are reported as-is", func(t *testing.T) {
		err := errors.New("malformed release metadata")
		got := selectSourceVersion("", err, "2026.09.26.232945")
		if got.Version != "" || got.Latest {
			t.Errorf("selectSourceVersion = %+v, want no version", got)
		}
		if !errors.Is(got.Err, err) {
			t.Errorf("selectSourceVersion = %v, want the original error", got.Err)
		}
	})
}
