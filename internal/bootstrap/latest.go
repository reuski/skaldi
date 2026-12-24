// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Upstream recommends nightly for streaming-site fixes.
const ytDlpRepo = "yt-dlp/yt-dlp-nightly-builds"

const denoRepo = "denoland/deno"

// Set by release-build-legacy-darwin; newer Deno binaries require macOS 12.
var pinnedDenoVersion string

// Do not reuse discovery records from stable yt-dlp or the old Bun channel.
const versionChannel = "nightly-deno"

type LatestVersions struct {
	YtDlp string
	Deno  string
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

func fetchLatestVersions(cacheDir string, logger *slog.Logger) (sourceVersion, sourceVersion) {
	channel := versionChannel + pinnedDenoVersion
	var cached LatestVersions
	if cv, err := LoadCachedVersions(cacheDir); err == nil && cv != nil && cv.Channel == channel {
		cached = cv.Versions
	}

	if logger != nil {
		logger.Debug("Fetching latest versions from GitHub API")
	}

	tag, err := fetchLatestTag(ytDlpRepo)
	ytDlp := selectSourceVersion(tag, err, cached.YtDlp)

	deno := sourceVersion{Version: pinnedDenoVersion, Latest: true}
	if pinnedDenoVersion == "" {
		tag, err := fetchLatestTag(denoRepo)
		version, ok := strings.CutPrefix(tag, "v")
		if err == nil && (!ok || !supportedDeno(version)) {
			err = fmt.Errorf("invalid or unsupported Deno release %q", tag)
		}
		deno = selectSourceVersion(version, err, cached.Deno)
	}

	// Only complete checks share a cache timestamp; cache versions are not installed versions.
	if ytDlp.Latest && deno.Latest {
		err := SaveCachedVersions(cacheDir, &CachedVersions{
			Versions:  LatestVersions{YtDlp: ytDlp.Version, Deno: deno.Version},
			Channel:   channel,
			CheckedAt: time.Now(),
		})
		if err != nil && logger != nil {
			logger.Warn("failed to record version check", "error", err)
		}
	}

	return ytDlp, deno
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

var denoVersionPattern = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.[0-9]+$`)

// yt-dlp's Deno challenge provider requires 2.3.0 or newer.
func supportedDeno(version string) bool {
	parts := denoVersionPattern.FindStringSubmatch(version)
	if parts == nil {
		return false
	}
	major, err := strconv.Atoi(parts[1])
	if err != nil {
		return false
	}
	minor, err := strconv.Atoi(parts[2])
	return err == nil && (major > 2 || major == 2 && minor >= 3)
}
