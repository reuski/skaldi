// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	ytDlpWarmupTimeout  = 30 * time.Second
	ytDlpStartupTimeout = 3 * time.Second
	nodeProbeTimeout    = 5 * time.Second
)

var packagedYtDlp, packagedNode string

func Run(cfg *Config, logger *slog.Logger) error {
	if err := CheckPrerequisites(); err != nil {
		return fmt.Errorf("prerequisites check failed: %w", err)
	}

	for _, dir := range []string{cfg.BinDir, cfg.DataDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}

	if packagedYtDlp != "" || packagedNode != "" {
		if !filepath.IsAbs(packagedYtDlp) || !filepath.IsAbs(packagedNode) {
			return errors.New("packaged yt-dlp and Node.js paths must be absolute")
		}
		if err := probeNode(packagedNode, ""); err != nil {
			return err
		}
		if err := writeShim(cfg.ShimPath(), packagedYtDlp, packagedNode); err != nil {
			return err
		}
		return validateYtDlpRuntime(cfg.ShimPath())
	}

	info, err := GetPlatformInfo()
	if err != nil {
		return err
	}
	state, err := LoadState(cfg.CacheDir)
	if err != nil {
		return fmt.Errorf("load installed versions: %w", err)
	}
	if err := ensureYtDlp(cfg, info, state, logger); err != nil {
		return fmt.Errorf("yt-dlp provisioning failed: %w", err)
	}
	if err := ensureNode(cfg, info.NodeTarget, state, logger); err != nil {
		return fmt.Errorf("failed to provision Node.js: %w", err)
	}
	return writeShim(cfg.ShimPath(), cfg.YtDlpPath(), cfg.NodePath())
}

func ensureYtDlp(cfg *Config, info *PlatformInfo, state *State, logger *slog.Logger) error {
	tag, err := latestYtDlp()
	if err == nil {
		if tag == state.YtDlp && ytDlpRuntimeExists(cfg) {
			return nil
		}
		logger.Debug("Installing yt-dlp", "version", tag)
		err = installYtDlp(cfg, info, tag)
		if err == nil {
			state.YtDlp = tag
			return SaveState(cfg.CacheDir, state)
		}
	}
	if !errors.Is(err, errUpstreamUnavailable) || state.YtDlp == "" || !ytDlpRuntimeExists(cfg) {
		return err
	}
	logger.Warn("Checking installed yt-dlp", "version", state.YtDlp, "error", err)
	return validateYtDlpRuntime(cfg.YtDlpPath())
}

func ensureNode(cfg *Config, target string, state *State, logger *slog.Logger) error {
	release, err := latestNode(target)
	if err == nil {
		if release.version == state.Node && fileExists(cfg.NodePath()) {
			return probeNode(cfg.NodePath(), state.Node)
		}
		logger.Debug("Installing Node.js", "version", release.version)
		err = installNode(cfg, release)
		if err == nil {
			state.Node = release.version
			return SaveState(cfg.CacheDir, state)
		}
	}
	if !errors.Is(err, errUpstreamUnavailable) {
		return err
	}
	if !supportedNode(state.Node) || !fileExists(cfg.NodePath()) {
		return fmt.Errorf("start online to install Node.js: %w", err)
	}
	logger.Warn("Checking installed Node.js", "version", state.Node, "error", err)
	return probeNode(cfg.NodePath(), state.Node)
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func installYtDlp(cfg *Config, info *PlatformInfo, version string) error {
	url := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", ytDlpRepo, version, info.YtDlpArtifact)
	stage, err := os.MkdirTemp(cfg.BinDir, ".yt-dlp-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	archivePath := filepath.Join(stage, "yt-dlp.zip")
	if err := download(url, archivePath, ""); err != nil {
		return err
	}
	runtimeDir := filepath.Join(stage, "runtime")
	if err := ExtractZipTree(archivePath, runtimeDir); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(runtimeDir, "_internal")); err != nil {
		return fmt.Errorf("yt-dlp runtime is not unpacked: %w", err)
	}

	executablePath := filepath.Join(runtimeDir, info.YtDlpExecutable)
	ytDlpPath := filepath.Join(runtimeDir, "yt-dlp")
	if err := os.Rename(executablePath, ytDlpPath); err != nil {
		return fmt.Errorf("failed to prepare yt-dlp executable: %w", err)
	}
	if err := os.Chmod(ytDlpPath, 0o755); err != nil {
		return err
	}
	if err := validateYtDlpRuntime(ytDlpPath); err != nil {
		return err
	}

	if err := os.RemoveAll(cfg.YtDlpDir()); err != nil {
		return err
	}
	return os.Rename(runtimeDir, cfg.YtDlpDir())
}

func installNode(cfg *Config, release nodeRelease) error {
	stage, err := os.MkdirTemp(cfg.BinDir, ".node-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()
	archive := filepath.Join(stage, release.archive)
	if err := download(nodeDist+release.version+"/"+release.archive, archive, release.digest); err != nil {
		return err
	}
	candidate := filepath.Join(stage, "node")
	file, err := os.OpenFile(candidate, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o755)
	if err != nil {
		return err
	}
	member := strings.TrimSuffix(release.archive, ".tar.gz") + "/bin/node"
	err = extractNode(archive, member, file)
	if closeErr := file.Close(); closeErr != nil {
		return closeErr
	}
	if err != nil {
		return err
	}
	if err := probeNode(candidate, release.version); err != nil {
		return err
	}
	return os.Rename(candidate, cfg.NodePath())
}

func probeNode(path, expected string) error {
	ctx, cancel := context.WithTimeout(context.Background(), nodeProbeTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, "--version")
	cmd.Env = slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "NODE_OPTIONS=") || strings.HasPrefix(v, "NODE_PATH=")
	})
	cmd.WaitDelay = time.Second
	output, err := cmd.CombinedOutput()
	version := strings.TrimSpace(string(output))
	if err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("node --version: %w", ctx.Err())
		}
		return fmt.Errorf("node --version failed: %s: %w", version, err)
	}
	if !supportedNode(version) {
		return fmt.Errorf("unsupported Node.js version %q (channel %s, minimum v22)", version, nodeChannel)
	}
	if expected != "" && version != expected {
		return fmt.Errorf("expected Node.js %s, got %s", expected, version)
	}
	return nil
}

func validateYtDlpRuntime(path string) error {
	warmupCtx, cancelWarmup := context.WithTimeout(context.Background(), ytDlpWarmupTimeout)
	defer cancelWarmup()
	if output, err := exec.CommandContext(warmupCtx, path, "--version").CombinedOutput(); err != nil {
		return fmt.Errorf("yt-dlp warm-up failed: %s: %w", string(output), err)
	}

	startupCtx, cancelStartup := context.WithTimeout(context.Background(), ytDlpStartupTimeout)
	defer cancelStartup()
	if output, err := exec.CommandContext(startupCtx, path, "--version").CombinedOutput(); err != nil {
		if startupCtx.Err() != nil {
			return fmt.Errorf("yt-dlp startup exceeds %s performance requirement", ytDlpStartupTimeout)
		}
		return fmt.Errorf("yt-dlp startup check failed: %s: %w", string(output), err)
	}
	return nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func writeShim(shimPath, ytDlpPath, nodePath string) error {
	script := fmt.Sprintf(`#!/bin/sh
unset NODE_OPTIONS NODE_PATH
exec %s --no-js-runtimes --js-runtimes %s "$@"
`, shellQuote(ytDlpPath), shellQuote("node:"+nodePath))
	return os.WriteFile(shimPath, []byte(script), 0o755)
}

func ytDlpRuntimeExists(cfg *Config) bool {
	return fileExists(cfg.YtDlpPath()) && fileExists(filepath.Join(cfg.YtDlpDir(), "_internal"))
}
