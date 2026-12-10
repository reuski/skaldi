// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import "testing"

func TestPlatformInfo(t *testing.T) {
	for _, tc := range []struct {
		os, arch, executable, bun string
	}{
		{"linux", "amd64", "yt-dlp_linux", "bun-linux-x64.zip"},
		{"linux", "arm64", "yt-dlp_linux_aarch64", "bun-linux-aarch64.zip"},
		{"darwin", "amd64", "yt-dlp_macos", "bun-darwin-x64.zip"},
		{"darwin", "arm64", "yt-dlp_macos", "bun-darwin-aarch64.zip"},
	} {
		t.Run(tc.os+"/"+tc.arch, func(t *testing.T) {
			got, err := platformInfo(tc.os, tc.arch)
			if err != nil {
				t.Fatal(err)
			}
			want := PlatformInfo{YtDlpArtifact: tc.executable + ".zip", YtDlpExecutable: tc.executable, BunArtifact: tc.bun}
			if *got != want {
				t.Errorf("got %+v, want %+v", *got, want)
			}
		})
	}
}
