// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import "testing"

func TestPlatformInfo(t *testing.T) {
	for _, tc := range []struct {
		os, arch, executable, node string
	}{
		{"linux", "amd64", "yt-dlp_linux", "linux-x64"},
		{"linux", "arm64", "yt-dlp_linux_aarch64", "linux-arm64"},
		{"darwin", "amd64", "yt-dlp_macos", "darwin-x64"},
		{"darwin", "arm64", "yt-dlp_macos", "darwin-arm64"},
	} {
		t.Run(tc.os+"/"+tc.arch, func(t *testing.T) {
			got, err := platformInfo(tc.os, tc.arch)
			if err != nil {
				t.Fatal(err)
			}
			want := PlatformInfo{YtDlpArtifact: tc.executable + ".zip", YtDlpExecutable: tc.executable, NodeTarget: tc.node}
			if *got != want {
				t.Errorf("got %+v, want %+v", *got, want)
			}
		})
	}
}
