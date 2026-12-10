// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Upstream recommends nightly for streaming-site fixes.
const ytDlpRepo = "yt-dlp/yt-dlp-nightly-builds"

const bunRepo = "oven-sh/bun"

// Set by release-build-legacy-darwin; newer Deno binaries require macOS 12.
var pinnedDenoVersion string

// Ignore stable-channel caches when selecting nightly downloads.
const versionChannel = "nightly"

type LatestVersions struct {
	YtDlp string
	Bun   string
}

// Latest marks an authoritative selection (fresh check or build pin), not a cache hit.
type sourceVersion struct {
	Version string
	Latest  bool
	Err     error
}

type githubRelease struct {
	TagName string `json:"tag_name"`
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func fetchLatestVersions(cacheDir string, logger interface {
	Debug(string, ...any)
	Warn(string, ...any)
}) (sourceVersion, sourceVersion) {
	cached := cachedNightlyVersions(cacheDir)

	if logger != nil {
		logger.Debug("Fetching latest versions from GitHub API")
	}

	ytDlpTag, ytDlpErr := fetchLatestTag(ytDlpRepo)
	var cachedYtDlp, cachedBun string
	if cached != nil {
		cachedYtDlp, cachedBun = cached.Versions.YtDlp, cached.Versions.Bun
	}
	ytDlp := selectSourceVersion(ytDlpTag, ytDlpErr, cachedYtDlp)

	js := sourceVersion{Version: pinnedDenoVersion, Latest: true}
	var bunVersion string
	if pinnedDenoVersion == "" {
		tag, err := fetchLatestTag(bunRepo)
		bunVersion = strings.TrimPrefix(tag, "bun-v")
		js = selectSourceVersion(bunVersion, err, cachedBun)
	}

	// Only complete checks share a cache timestamp; cache versions are not installed versions.
	if ytDlp.Latest && js.Latest {
		err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: ytDlp.Version, Bun: bunVersion},
			Channel:   versionChannel + pinnedDenoVersion,
			CheckedAt: time.Now(),
		})
		if err != nil && logger != nil {
			logger.Warn("failed to record version check", "error", err)
		}
	}

	return ytDlp, js
}

func selectSourceVersion(tag string, err error, cached string) sourceVersion {
	if err == nil {
		return sourceVersion{Version: tag, Latest: true}
	}
	if !errors.Is(err, errUpstreamUnavailable) {
		return sourceVersion{Err: err}
	}
	return sourceVersion{Version: cached, Err: err}
}

func cachedNightlyVersions(cacheDir string) *CachedVersions {
	cv, err := LoadCachedVersions(cacheDir)
	if err != nil || cv == nil || cv.Channel != versionChannel+pinnedDenoVersion {
		return nil
	}
	return cv
}

func fetchLatestTag(repo string) (string, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/releases/latest", repo)
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("%w: request for %s: %v", errUpstreamUnavailable, repo, err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%w: GitHub API returned %s for %s", errUpstreamUnavailable, resp.Status, repo)
	}

	// Unreadable responses allow offline reuse; malformed release metadata remains fatal.
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("%w: reading response for %s: %v", errUpstreamUnavailable, repo, err)
	}

	var rel githubRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", fmt.Errorf("malformed release metadata for %s: %w", repo, err)
	}
	if rel.TagName == "" {
		return "", fmt.Errorf("empty tag_name for %s", repo)
	}
	return rel.TagName, nil
}
