// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"fmt"
	"runtime"
)

type PlatformInfo struct {
	YtDlpArtifact   string
	YtDlpExecutable string
	NodeTarget      string
}

func GetPlatformInfo() (*PlatformInfo, error) {
	return platformInfo(runtime.GOOS, runtime.GOARCH)
}

func platformInfo(goos, arch string) (*PlatformInfo, error) {
	var ytDlpExecutable, node string

	switch goos + "/" + arch {
	case "linux/amd64":
		ytDlpExecutable = "yt-dlp_linux"
		node = "linux-x64"
	case "linux/arm64":
		ytDlpExecutable = "yt-dlp_linux_aarch64"
		node = "linux-arm64"
	case "darwin/amd64":
		ytDlpExecutable = "yt-dlp_macos"
		node = "darwin-x64"
	case "darwin/arm64":
		ytDlpExecutable = "yt-dlp_macos"
		node = "darwin-arm64"
	default:
		return nil, fmt.Errorf("unsupported platform: %s/%s", goos, arch)
	}

	return &PlatformInfo{
		YtDlpArtifact:   ytDlpExecutable + ".zip",
		YtDlpExecutable: ytDlpExecutable,
		NodeTarget:      node,
	}, nil
}
