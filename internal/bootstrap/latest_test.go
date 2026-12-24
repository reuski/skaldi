// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"strings"
	"testing"
)

func TestNodeManifest(t *testing.T) {
	hash := strings.Repeat("d", 64)
	line := hash + "  node-v22.1.4-linux-x64.tar.gz\n"
	release, err := parseNodeRelease(hash+"  node-v22.1.4-linux-arm64.tar.gz\n"+line, "linux-x64")
	if err != nil || release.version != "v22.1.4" || release.digest != hash {
		t.Fatalf("release %+v: %v", release, err)
	}
	for _, bad := range []string{"", line + line, line[1:], strings.Replace(line, "v22", "v21", 1), strings.Replace(line, "v22", "../v33", 1)} {
		if _, err := parseNodeRelease(bad, "linux-x64"); err == nil {
			t.Errorf("accepted manifest %q", bad)
		}
	}
}
