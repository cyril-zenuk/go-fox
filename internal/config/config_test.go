/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeConfigFile(t *testing.T, dir, content string) string {
	t.Helper()

	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func validConfig(t *testing.T) Config {
	t.Helper()

	dir := t.TempDir()
	return Config{
		SourceDir:       filepath.Join(dir, "source"),
		ArchiveDir:      filepath.Join(dir, "archives"),
		ArchiveName:     "backup.zip",
		ExtensionsFile:  filepath.Join(dir, "extensions.json"),
		LogFile:         filepath.Join(dir, "app.log"),
		CredentialsFile: filepath.Join(dir, "credentials.json"),
		TokenFile:       filepath.Join(dir, "token.json"),
		MaxWorkers:      4,
	}
}

func TestDefault(t *testing.T) {
	home := t.TempDir()
	cwd := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(cwd)

	cfg, err := Default()
	require.NoError(t, err)

	root := filepath.Join(home, ".go-fox")
	assert.Equal(t, cwd, cfg.SourceDir)
	assert.Equal(t, filepath.Join(root, "archives"), cfg.ArchiveDir)
	assert.Equal(t, "go-fox-archive.zip", cfg.ArchiveName)
	assert.Equal(t, filepath.Join(root, "extensions.json"), cfg.ExtensionsFile)
	assert.Equal(t, filepath.Join(root, "go-fox.log"), cfg.LogFile)
	assert.Equal(t, filepath.Join(root, "credentials.json"), cfg.CredentialsFile)
	assert.Equal(t, filepath.Join(root, "token.json"), cfg.TokenFile)
	assert.Equal(t, DefaultMaxWorkers, cfg.MaxWorkers)
	require.NoError(t, cfg.Validate())
}

func TestDefaultPath(t *testing.T) {
	t.Run("home directory", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv(EnvConfigPath, "")

		path, err := DefaultPath()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(home, ".go-fox", "config.yaml"), path)
	})

	t.Run("environment override", func(t *testing.T) {
		custom := filepath.Join(t.TempDir(), "custom.yaml")
		t.Setenv(EnvConfigPath, custom)

		path, err := DefaultPath()
		require.NoError(t, err)
		assert.Equal(t, custom, path)
	})

	t.Run("environment override expands tilde", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		t.Setenv(EnvConfigPath, "~/custom.yaml")

		path, err := DefaultPath()
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(home, "custom.yaml"), path)
	})
}

func TestSaveAndLoad(t *testing.T) {
	cfg := validConfig(t)
	path := filepath.Join(t.TempDir(), "nested", "config.yaml")

	require.NoError(t, Save(path, cfg))

	loaded, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, cfg, loaded)
}

func TestLoad_PartialConfigUsesDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	path := writeConfigFile(t, dir, "source_dir: "+source+"\n")

	cfg, err := Load(path)
	require.NoError(t, err)

	assert.Equal(t, source, cfg.SourceDir)
	assert.Equal(t, filepath.Join(home, ".go-fox", "archives"), cfg.ArchiveDir)
	assert.Equal(t, "go-fox-archive.zip", cfg.ArchiveName)
	assert.Equal(t, DefaultMaxWorkers, cfg.MaxWorkers)
}

func TestLoad_ResolvesPaths(t *testing.T) {
	home := t.TempDir()
	external := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("TEST_ARCHIVE_DIR", external)

	dir := t.TempDir()
	path := writeConfigFile(t, dir, `
source_dir: ~/documents
archive_dir: $TEST_ARCHIVE_DIR/archives
archive_name: backup.zip
extensions_file: extensions.json
log_file: logs/app.log
credentials_file: ./credentials.json
token_file: ../token.json
max_workers: 8
`)

	cfg, err := Load(path)
	require.NoError(t, err)

	assert.Equal(t, filepath.Join(home, "documents"), cfg.SourceDir)
	assert.Equal(t, filepath.Join(external, "archives"), cfg.ArchiveDir)
	assert.Equal(t, filepath.Join(dir, "extensions.json"), cfg.ExtensionsFile)
	assert.Equal(t, filepath.Join(dir, "logs", "app.log"), cfg.LogFile)
	assert.Equal(t, filepath.Join(dir, "credentials.json"), cfg.CredentialsFile)
	assert.Equal(t, filepath.Join(filepath.Dir(dir), "token.json"), cfg.TokenFile)
	assert.Equal(t, 8, cfg.MaxWorkers)
}

func TestLoad_ExpandsEnvironmentInConfigPath(t *testing.T) {
	dir := t.TempDir()
	path := writeConfigFile(t, dir, "max_workers: 2\n")
	t.Setenv("TEST_CONFIG_PATH", path)

	cfg, err := Load("$TEST_CONFIG_PATH")
	require.NoError(t, err)
	assert.Equal(t, 2, cfg.MaxWorkers)
}

func TestLoad_Errors(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.yaml")

		cfg, err := Load(path)
		require.Error(t, err)
		assert.Equal(t, Config{}, cfg)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "failed to read")
	})

	t.Run("empty file", func(t *testing.T) {
		path := writeConfigFile(t, t.TempDir(), "")

		cfg, err := Load(path)
		require.Error(t, err)
		assert.Equal(t, Config{}, cfg)
		assert.ErrorContains(t, err, "is empty")
	})

	t.Run("invalid YAML", func(t *testing.T) {
		path := writeConfigFile(t, t.TempDir(), "source_dir: [")

		cfg, err := Load(path)
		require.Error(t, err)
		assert.Equal(t, Config{}, cfg)
		assert.ErrorContains(t, err, "failed to parse")
	})

	t.Run("unknown field", func(t *testing.T) {
		path := writeConfigFile(t, t.TempDir(), "unknown_field: value\n")

		cfg, err := Load(path)
		require.Error(t, err)
		assert.Equal(t, Config{}, cfg)
		assert.ErrorContains(t, err, "unknown_field")
	})

	t.Run("validation error", func(t *testing.T) {
		path := writeConfigFile(t, t.TempDir(), "max_workers: 0\n")

		cfg, err := Load(path)
		require.Error(t, err)
		assert.Equal(t, Config{}, cfg)
		assert.ErrorContains(t, err, "max_workers")
	})
}

func TestConfig_Validate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Config)
		wantErr string
	}{
		{
			name:    "missing source dir",
			mutate:  func(c *Config) { c.SourceDir = "" },
			wantErr: "source_dir is required",
		},
		{
			name:    "missing archive dir",
			mutate:  func(c *Config) { c.ArchiveDir = "" },
			wantErr: "archive_dir is required",
		},
		{
			name:    "missing archive name",
			mutate:  func(c *Config) { c.ArchiveName = "" },
			wantErr: "archive_name is required",
		},
		{
			name:    "path in archive name",
			mutate:  func(c *Config) { c.ArchiveName = filepath.Join("dir", "backup.zip") },
			wantErr: "must not contain path separators",
		},
		{
			name:    "non-zip archive name",
			mutate:  func(c *Config) { c.ArchiveName = "backup.tar" },
			wantErr: "must be a .zip file",
		},
		{
			name:    "empty archive name with zip extension",
			mutate:  func(c *Config) { c.ArchiveName = ".zip" },
			wantErr: "must be a .zip file",
		},
		{
			name:    "missing extensions file",
			mutate:  func(c *Config) { c.ExtensionsFile = "" },
			wantErr: "extensions_file is required",
		},
		{
			name:    "missing log file",
			mutate:  func(c *Config) { c.LogFile = "" },
			wantErr: "log_file is required",
		},
		{
			name:    "missing credentials file",
			mutate:  func(c *Config) { c.CredentialsFile = "" },
			wantErr: "credentials_file is required",
		},
		{
			name:    "missing token file",
			mutate:  func(c *Config) { c.TokenFile = "" },
			wantErr: "token_file is required",
		},
		{
			name:    "zero workers",
			mutate:  func(c *Config) { c.MaxWorkers = 0 },
			wantErr: "max_workers",
		},
		{
			name:    "negative workers",
			mutate:  func(c *Config) { c.MaxWorkers = -1 },
			wantErr: "max_workers",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := validConfig(t)
			tt.mutate(&cfg)

			err := cfg.Validate()
			require.Error(t, err)
			assert.ErrorContains(t, err, tt.wantErr)
		})
	}

	t.Run("valid config", func(t *testing.T) {
		cfg := validConfig(t)
		assert.NoError(t, cfg.Validate())
	})

	t.Run("uppercase zip extension", func(t *testing.T) {
		cfg := validConfig(t)
		cfg.ArchiveName = "BACKUP.ZIP"
		assert.NoError(t, cfg.Validate())
	})
}

func TestSave_Errors(t *testing.T) {
	t.Run("empty path", func(t *testing.T) {
		err := Save("", validConfig(t))
		require.Error(t, err)
		assert.ErrorContains(t, err, "path is empty")
	})

	t.Run("invalid config does not create file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		cfg := validConfig(t)
		cfg.MaxWorkers = 0

		err := Save(path, cfg)
		require.Error(t, err)
		assert.ErrorContains(t, err, "max_workers")

		_, statErr := os.Stat(path)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("write error", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "config.yaml")
		require.NoError(t, os.Mkdir(path, 0o755))

		err := Save(path, validConfig(t))
		require.Error(t, err)
		assert.ErrorContains(t, err, "failed to write")
	})
}
