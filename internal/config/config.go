/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package config loads, validates, and saves the application configuration.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	// DefaultMaxWorkers is the default number of archive workers.
	DefaultMaxWorkers = 4
	// EnvConfigPath overrides the default configuration file path.
	EnvConfigPath = "GO_FOX_CONFIG"
)

// Config contains all user-configurable application settings.
type Config struct {
	SourceDir       string `yaml:"source_dir"`
	ArchiveDir      string `yaml:"archive_dir"`
	ArchiveName     string `yaml:"archive_name"`
	ExtensionsFile  string `yaml:"extensions_file"`
	LogFile         string `yaml:"log_file"`
	CredentialsFile string `yaml:"credentials_file"`
	TokenFile       string `yaml:"token_file"`
	MaxWorkers      int    `yaml:"max_workers"`
}

// Default returns a configuration with default paths and values.
func Default() (Config, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("config: failed to determine working directory: %w", err)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, fmt.Errorf("config: failed to determine home directory: %w", err)
	}

	root := filepath.Join(home, ".go-fox")

	return Config{
		SourceDir:       cwd,
		ArchiveDir:      filepath.Join(root, "archives"),
		ArchiveName:     "go-fox-archive.zip",
		ExtensionsFile:  filepath.Join(root, "extensions.json"),
		LogFile:         filepath.Join(root, "go-fox.log"),
		CredentialsFile: filepath.Join(root, "credentials.json"),
		TokenFile:       filepath.Join(root, "token.json"),
		MaxWorkers:      DefaultMaxWorkers,
	}, nil
}

// DefaultPath returns the default configuration file path. The path can be
// overridden with the GO_FOX_CONFIG environment variable.
func DefaultPath() (string, error) {
	if envPath := strings.TrimSpace(os.Getenv(EnvConfigPath)); envPath != "" {
		return resolveInputPath(envPath)
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("config: failed to determine home directory: %w", err)
	}

	return filepath.Join(home, ".go-fox", "config.yaml"), nil
}

// Load reads configuration from path, applies defaults to omitted fields, and
// resolves paths relative to the configuration file directory.
func Load(path string) (Config, error) {
	configPath, err := resolveInputPath(path)
	if err != nil {
		return Config{}, err
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return Config{}, fmt.Errorf("config: failed to read %s: %w", configPath, err)
	}

	cfg, err := Default()
	if err != nil {
		return Config{}, err
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	if err := decoder.Decode(&cfg); err != nil {
		if errors.Is(err, io.EOF) {
			return Config{}, fmt.Errorf("config: %s is empty", configPath)
		}
		return Config{}, fmt.Errorf("config: failed to parse %s: %w", configPath, err)
	}

	if err := cfg.resolve(filepath.Dir(configPath)); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// Save validates cfg and writes it to path as YAML, creating parent
// directories when needed.
func Save(path string, cfg Config) error {
	configPath, err := resolveInputPath(path)
	if err != nil {
		return err
	}

	if err := cfg.resolve(filepath.Dir(configPath)); err != nil {
		return err
	}

	if err := cfg.Validate(); err != nil {
		return err
	}

	data, err := yaml.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("config: failed to marshal: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return fmt.Errorf("config: failed to create config directory: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0o644); err != nil {
		return fmt.Errorf("config: failed to write %s: %w", configPath, err)
	}

	return nil
}

// Validate checks that all required configuration fields are present and valid.
func (c Config) Validate() error {
	required := []struct {
		name  string
		value string
	}{
		{name: "source_dir", value: c.SourceDir},
		{name: "archive_dir", value: c.ArchiveDir},
		{name: "archive_name", value: c.ArchiveName},
		{name: "extensions_file", value: c.ExtensionsFile},
		{name: "log_file", value: c.LogFile},
		{name: "credentials_file", value: c.CredentialsFile},
		{name: "token_file", value: c.TokenFile},
	}

	for _, field := range required {
		if strings.TrimSpace(field.value) == "" {
			return fmt.Errorf("config: %s is required", field.name)
		}
	}

	if filepath.Base(c.ArchiveName) != c.ArchiveName {
		return errors.New("config: archive_name must not contain path separators")
	}

	ext := filepath.Ext(c.ArchiveName)
	if !strings.EqualFold(ext, ".zip") || len(c.ArchiveName) == len(ext) {
		return errors.New("config: archive_name must be a .zip file")
	}

	if c.MaxWorkers < 1 {
		return errors.New("config: max_workers must be greater than zero")
	}

	return nil
}

func (c *Config) resolve(baseDir string) error {
	paths := []*string{
		&c.SourceDir,
		&c.ArchiveDir,
		&c.ExtensionsFile,
		&c.LogFile,
		&c.CredentialsFile,
		&c.TokenFile,
	}

	for _, field := range paths {
		resolved, err := resolvePath(*field, baseDir)
		if err != nil {
			return err
		}
		*field = resolved
	}

	c.ArchiveName = strings.TrimSpace(c.ArchiveName)

	return nil
}

func resolveInputPath(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("config: path is empty")
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("config: failed to determine working directory: %w", err)
	}

	return resolvePath(path, cwd)
}

func resolvePath(path, baseDir string) (string, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return "", nil
	}

	path = os.ExpandEnv(path)

	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, "~"+string(filepath.Separator)) {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("config: failed to determine home directory: %w", err)
		}

		if path == "~" {
			path = home
		} else {
			path = filepath.Join(home, path[2:])
		}
	}

	if !filepath.IsAbs(path) {
		path = filepath.Join(baseDir, path)
	}

	return filepath.Clean(path), nil
}
