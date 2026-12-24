// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"strings"
	"time"
)

var errUpstreamUnavailable = errors.New("upstream unavailable")

func fetch(url string, dest io.Writer, timeout time.Duration, limit int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", errUpstreamUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s: %s", errUpstreamUnavailable, url, resp.Status)
	}
	n, err := io.Copy(dest, io.LimitReader(resp.Body, limit+1))
	if err != nil {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			return err
		}
		return fmt.Errorf("%w: reading %s: %v", errUpstreamUnavailable, url, err)
	}
	if n > limit {
		return fmt.Errorf("response exceeds %d bytes: %s", limit, url)
	}
	return nil
}

func download(url, path, digest string) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	var dest io.Writer = out
	hash := sha256.New()
	if digest != "" {
		dest = io.MultiWriter(out, hash)
	}
	err = fetch(url, dest, 10*time.Minute, 256<<20)
	if closeErr := out.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}
	if digest != "" && !strings.EqualFold(fmt.Sprintf("%x", hash.Sum(nil)), digest) {
		return fmt.Errorf("SHA-256 mismatch for %s", url)
	}
	return nil
}
