// SPDX-License-Identifier: AGPL-3.0-or-later

package bootstrap

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const defaultPort = 8080

type Config struct {
	CacheDir   string
	BinDir     string
	MpvSocket  string
	AppDataDir string
	DataDir    string
	ConfigPath string
	Port       int
}

func LoadConfig() (*Config, error) {
	userCache, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("failed to determine user cache directory: %w", err)
	}

	cacheDir := filepath.Join(userCache, "skaldi")

	dataDir := os.Getenv("XDG_DATA_HOME")
	if dataDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to determine user home directory: %w", err)
		}
		dataDir = filepath.Join(home, ".local", "share")
	}
	appDataDir := filepath.Join(dataDir, "skaldi")
	historyDir := filepath.Join(appDataDir, "history")

	configDir := os.Getenv("XDG_CONFIG_HOME")
	if configDir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("failed to determine user home directory: %w", err)
		}
		configDir = filepath.Join(home, ".config")
	}
	appConfigPath := filepath.Join(configDir, "skaldi", "config.json")
	if envPath := os.Getenv("SKALDI_CONFIG"); envPath != "" {
		appConfigPath = envPath
	}

	port, err := loadPort(appConfigPath)
	if err != nil {
		return nil, err
	}

	return &Config{
		CacheDir:   cacheDir,
		BinDir:     filepath.Join(cacheDir, "bin"),
		MpvSocket:  filepath.Join(cacheDir, "mpv.sock"),
		AppDataDir: appDataDir,
		DataDir:    historyDir,
		ConfigPath: appConfigPath,
		Port:       port,
	}, nil
}

func loadPort(path string) (int, error) {
	var settings struct {
		Server struct {
			Port int `json:"port"`
		} `json:"server"`
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return 0, fmt.Errorf("failed to read config %s: %w", path, err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &settings); err != nil {
			return 0, fmt.Errorf("invalid config JSON at %s: %w", path, err)
		}
	}
	if port, err := strconv.Atoi(os.Getenv("SKALDI_PORT")); err == nil && port > 0 {
		return port, nil
	}
	if settings.Server.Port > 0 {
		return settings.Server.Port, nil
	}
	return defaultPort, nil
}

func (c *Config) PlaybackStatePath() string {
	if c.AppDataDir != "" {
		return filepath.Join(c.AppDataDir, "playback.json")
	}
	if c.DataDir != "" {
		return filepath.Join(filepath.Dir(c.DataDir), "playback.json")
	}
	if c.CacheDir != "" {
		return filepath.Join(c.CacheDir, "playback.json")
	}
	return ""
}

func (c *Config) NodePath() string {
	return filepath.Join(c.BinDir, "node")
}

func (c *Config) YtDlpDir() string {
	return filepath.Join(c.BinDir, "yt-dlp-runtime")
}

func (c *Config) YtDlpPath() string {
	return filepath.Join(c.YtDlpDir(), "yt-dlp")
}

func (c *Config) ShimPath() string {
	return filepath.Join(c.BinDir, "yt-dlp")
}
