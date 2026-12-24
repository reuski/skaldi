// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"fmt"
	"runtime"
)

type PlatformInfo struct {
	YtDlpArtifact   string
	YtDlpExecutable string
	DenoArtifact    string
}

func GetPlatformInfo() (*PlatformInfo, error) {
	return platformInfo(runtime.GOOS, runtime.GOARCH)
}

func platformInfo(goos, arch string) (*PlatformInfo, error) {
	var ytDlpExecutable, deno string

	switch goos + "/" + arch {
	case "linux/amd64":
		ytDlpExecutable = "yt-dlp_linux"
		deno = "deno-x86_64-unknown-linux-gnu.zip"
	case "linux/arm64":
		ytDlpExecutable = "yt-dlp_linux_aarch64"
		deno = "deno-aarch64-unknown-linux-gnu.zip"
	case "darwin/amd64":
		ytDlpExecutable = "yt-dlp_macos"
		deno = "deno-x86_64-apple-darwin.zip"
	case "darwin/arm64":
		ytDlpExecutable = "yt-dlp_macos"
		deno = "deno-aarch64-apple-darwin.zip"
	default:
		return nil, fmt.Errorf("unsupported platform: %s/%s", goos, arch)
	}

	return &PlatformInfo{
		YtDlpArtifact:   ytDlpExecutable + ".zip",
		YtDlpExecutable: ytDlpExecutable,
		DenoArtifact:    deno,
	}, nil
}
