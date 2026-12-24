// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import "testing"

func TestPlatformInfo(t *testing.T) {
	for _, tc := range []struct {
		os, arch, executable, deno string
	}{
		{"linux", "amd64", "yt-dlp_linux", "deno-x86_64-unknown-linux-gnu.zip"},
		{"linux", "arm64", "yt-dlp_linux_aarch64", "deno-aarch64-unknown-linux-gnu.zip"},
		{"darwin", "amd64", "yt-dlp_macos", "deno-x86_64-apple-darwin.zip"},
		{"darwin", "arm64", "yt-dlp_macos", "deno-aarch64-apple-darwin.zip"},
	} {
		t.Run(tc.os+"/"+tc.arch, func(t *testing.T) {
			got, err := platformInfo(tc.os, tc.arch)
			if err != nil {
				t.Fatal(err)
			}
			want := PlatformInfo{YtDlpArtifact: tc.executable + ".zip", YtDlpExecutable: tc.executable, DenoArtifact: tc.deno}
			if *got != want {
				t.Errorf("got %+v, want %+v", *got, want)
			}
		})
	}
}
