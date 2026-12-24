// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func ExtractZipTree(archivePath, destDir string) error {
	r, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("failed to open zip archive: %w", err)
	}
	defer func() { _ = r.Close() }()

	root, err := filepath.Abs(destDir)
	if err != nil {
		return err
	}

	for _, f := range r.File {
		path := filepath.Join(root, filepath.FromSlash(f.Name))
		if path != root && !strings.HasPrefix(path, root+string(filepath.Separator)) {
			return fmt.Errorf("zip entry escapes destination: %s", f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0o755); err != nil {
				return err
			}
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("zip entry is a symlink: %s", f.Name)
		}
		if err := extractZipFile(f, path); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(f *zip.File, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	rc, err := f.Open()
	if err != nil {
		return fmt.Errorf("failed to open file inside zip: %w", err)
	}
	defer func() { _ = rc.Close() }()

	mode := f.Mode().Perm()
	if mode == 0 {
		mode = 0o644
	}
	outFile, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return fmt.Errorf("failed to create output file %s: %w", path, err)
	}
	if _, err := io.Copy(outFile, rc); err != nil {
		_ = outFile.Close()
		return fmt.Errorf("failed to copy content: %w", err)
	}
	return outFile.Close()
}

const maxNodeSize = 256 << 20

func extractNode(archivePath, member string, dest io.Writer) error {
	file, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	gz, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer func() { _ = gz.Close() }()
	stream := &io.LimitedReader{R: gz, N: 512 << 20}
	tr := tar.NewReader(stream)
	found := false
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Name != member {
			continue
		}
		if found || hdr.Typeflag != tar.TypeReg || hdr.Size > maxNodeSize {
			return fmt.Errorf("invalid or duplicate Node.js archive member: %s", member)
		}
		if _, err := io.CopyN(dest, tr, hdr.Size); err != nil {
			return err
		}
		found = true
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return err
	}
	if !found || stream.N == 0 {
		return fmt.Errorf("missing %s or oversized Node.js archive", member)
	}
	return nil
}
