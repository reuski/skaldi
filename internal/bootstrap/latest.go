// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	ytDlpRepo = "yt-dlp/yt-dlp-nightly-builds"
	nodeDist  = "https://nodejs.org/dist/"
)

func metadata(url string) ([]byte, error) {
	var body bytes.Buffer
	if err := fetch(url, &body, 10*time.Second, 1<<20); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}

func latestYtDlp() (string, error) {
	body, err := metadata("https://api.github.com/repos/" + ytDlpRepo + "/releases/latest")
	if err != nil {
		return "", err
	}
	var rel struct {
		TagName string `json:"tag_name"`
	}
	if err := json.Unmarshal(body, &rel); err != nil {
		return "", err
	}
	if rel.TagName == "" {
		return "", fmt.Errorf("empty nightly yt-dlp tag")
	}
	return rel.TagName, nil
}

var (
	nodeChannel = "latest"
	nodeVersion = regexp.MustCompile(`^v([1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

func supportedNode(version string) bool {
	parts := nodeVersion.FindStringSubmatch(version)
	if parts == nil {
		return false
	}
	major, err := strconv.Atoi(parts[1])
	return err == nil && major >= 22 && (nodeChannel == "latest" || nodeChannel == "latest-v"+parts[1]+".x")
}

type nodeRelease struct {
	version, archive, digest string
}

func latestNode(target string) (nodeRelease, error) {
	data, err := metadata(nodeDist + nodeChannel + "/SHASUMS256.txt")
	if err != nil {
		return nodeRelease{}, err
	}
	return parseNodeRelease(string(data), target)
}

func parseNodeRelease(manifest, target string) (nodeRelease, error) {
	var release nodeRelease
	suffix := "-" + target + ".tar.gz"
	for line := range strings.Lines(manifest) {
		fields := strings.Fields(line)
		if len(fields) != 2 || !strings.HasSuffix(fields[1], suffix) {
			continue
		}
		name, ok := strings.CutPrefix(fields[1], "node-")
		version := strings.TrimSuffix(name, suffix)
		if release.version != "" || !ok || !supportedNode(version) {
			return nodeRelease{}, fmt.Errorf("invalid or duplicate Node.js archive for %s", target)
		}
		if digest, err := hex.DecodeString(fields[0]); err != nil || len(digest) != 32 {
			return nodeRelease{}, fmt.Errorf("invalid Node.js checksum manifest for %s", target)
		}
		release = nodeRelease{version, fields[1], fields[0]}
	}
	if release.version == "" {
		return nodeRelease{}, fmt.Errorf("no Node.js archive for %s", target)
	}
	return release, nil
}
