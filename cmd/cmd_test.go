/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package cmd

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/cyril-zenuk/go-fox/internal/extension"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeApplication struct {
	runFn       func(context.Context) error
	closeFn     func() error
	runCalled   bool
	runCtx      context.Context
	closeCalled int
}

func (a *fakeApplication) Run(ctx context.Context) error {
	a.runCalled = true
	a.runCtx = ctx
	if a.runFn != nil {
		return a.runFn(ctx)
	}
	return nil
}

func (a *fakeApplication) Close() error {
	a.closeCalled++
	if a.closeFn != nil {
		return a.closeFn()
	}
	return nil
}

func executeCommand(t *testing.T, factory appFactory, args ...string) (string, string, error) {
	t.Helper()

	if factory == nil {
		factory = func(config.Config) (application, error) {
			t.Fatal("unexpected application factory call")
			return nil, nil
		}
	}

	root := newRootCmdWithFactory(factory)
	var stdout, stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs(args)

	err := root.ExecuteContext(context.Background())
	return stdout.String(), stderr.String(), err
}

func writeTestConfig(t *testing.T) (config.Config, string) {
	t.Helper()

	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))

	cfg := config.Config{
		SourceDir:       source,
		ArchiveDir:      filepath.Join(dir, "archives"),
		ArchiveName:     "archive.zip",
		ExtensionsFile:  filepath.Join(dir, "extensions.json"),
		LogFile:         filepath.Join(dir, "app.log"),
		CredentialsFile: filepath.Join(dir, "credentials.json"),
		TokenFile:       filepath.Join(dir, "token.json"),
		MaxWorkers:      2,
	}

	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, config.Save(path, cfg))

	return cfg, path
}

func TestRunCmd_Success(t *testing.T) {
	cfg, configPath := writeTestConfig(t)
	appInstance := &fakeApplication{}

	var gotConfig config.Config
	factory := func(c config.Config) (application, error) {
		gotConfig = c
		return appInstance, nil
	}

	stdout, _, err := executeCommand(t, factory, "--config", configPath, "run")
	require.NoError(t, err)

	assert.Equal(t, "Archive uploaded successfully.\n", stdout)
	assert.Equal(t, cfg, gotConfig)
	assert.True(t, appInstance.runCalled)
	assert.NotNil(t, appInstance.runCtx)
	assert.Equal(t, 1, appInstance.closeCalled)
}

func TestRunCmd_Errors(t *testing.T) {
	t.Run("missing config", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "missing.yaml")

		_, _, err := executeCommand(t, nil, "--config", configPath, "run")
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "failed to read")
	})

	t.Run("factory error", func(t *testing.T) {
		_, configPath := writeTestConfig(t)
		factoryErr := errors.New("factory failed")
		factory := func(config.Config) (application, error) {
			return nil, factoryErr
		}

		_, _, err := executeCommand(t, factory, "--config", configPath, "run")
		require.ErrorIs(t, err, factoryErr)
		assert.ErrorContains(t, err, "run:")
	})

	t.Run("run error still closes application", func(t *testing.T) {
		_, configPath := writeTestConfig(t)
		runErr := errors.New("run failed")
		appInstance := &fakeApplication{
			runFn: func(context.Context) error { return runErr },
		}
		factory := func(config.Config) (application, error) {
			return appInstance, nil
		}

		stdout, _, err := executeCommand(t, factory, "--config", configPath, "run")
		require.ErrorIs(t, err, runErr)
		assert.Empty(t, stdout)
		assert.Equal(t, 1, appInstance.closeCalled)
	})

	t.Run("close error on success", func(t *testing.T) {
		_, configPath := writeTestConfig(t)
		closeErr := errors.New("close failed")
		appInstance := &fakeApplication{
			closeFn: func() error { return closeErr },
		}
		factory := func(config.Config) (application, error) {
			return appInstance, nil
		}

		stdout, _, err := executeCommand(t, factory, "--config", configPath, "run")
		require.ErrorIs(t, err, closeErr)
		assert.Empty(t, stdout)
	})

	t.Run("run and close errors are joined", func(t *testing.T) {
		_, configPath := writeTestConfig(t)
		runErr := errors.New("run failed")
		closeErr := errors.New("close failed")
		appInstance := &fakeApplication{
			runFn:   func(context.Context) error { return runErr },
			closeFn: func() error { return closeErr },
		}
		factory := func(config.Config) (application, error) {
			return appInstance, nil
		}

		_, _, err := executeCommand(t, factory, "--config", configPath, "run")
		require.ErrorIs(t, err, runErr)
		require.ErrorIs(t, err, closeErr)
	})
}

func TestLogCmd(t *testing.T) {
	cfg, configPath := writeTestConfig(t)
	require.NoError(t, os.WriteFile(cfg.LogFile, []byte("line1\nline2\nline3\n"), 0o600))

	t.Run("shows last lines", func(t *testing.T) {
		stdout, _, err := executeCommand(t, nil, "--config", configPath, "log", "--lines", "2")
		require.NoError(t, err)
		assert.Equal(t, "line2\nline3\n", stdout)
	})

	t.Run("default shows all when file is short", func(t *testing.T) {
		stdout, _, err := executeCommand(t, nil, "--config", configPath, "log")
		require.NoError(t, err)
		assert.Equal(t, "line1\nline2\nline3\n", stdout)
	})

	t.Run("zero lines shows all", func(t *testing.T) {
		stdout, _, err := executeCommand(t, nil, "--config", configPath, "log", "-n", "0")
		require.NoError(t, err)
		assert.Equal(t, "line1\nline2\nline3\n", stdout)
	})

	t.Run("negative lines", func(t *testing.T) {
		_, _, err := executeCommand(t, nil, "--config", configPath, "log", "-n", "-1")
		require.Error(t, err)
		assert.ErrorContains(t, err, "--lines must be zero or greater")
	})

	t.Run("missing log file", func(t *testing.T) {
		_, missingConfigPath := writeTestConfig(t)

		_, _, err := executeCommand(t, nil, "--config", missingConfigPath, "log")
		require.Error(t, err)
		assert.ErrorContains(t, err, "does not exist")
	})
}

func TestLastLines(t *testing.T) {
	tests := []struct {
		name    string
		content string
		lines   int
		want    string
	}{
		{name: "empty", content: "", lines: 2, want: ""},
		{name: "zero returns all", content: "a\nb\n", lines: 0, want: "a\nb\n"},
		{name: "all when fewer lines", content: "a\nb\n", lines: 5, want: "a\nb\n"},
		{name: "last line", content: "a\nb\nc\n", lines: 1, want: "c\n"},
		{name: "last two lines", content: "a\nb\nc\n", lines: 2, want: "b\nc\n"},
		{name: "without trailing newline", content: "a\nb\nc", lines: 2, want: "b\nc"},
		{name: "single line", content: "only\n", lines: 1, want: "only\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, string(lastLines([]byte(tt.content), tt.lines)))
		})
	}
}

func TestSettingsInitCmd(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv(config.EnvConfigPath, "")

	configPath := filepath.Join(t.TempDir(), "nested", "config.yaml")

	stdout, _, err := executeCommand(t, nil, "--config", configPath, "settings", "init")
	require.NoError(t, err)
	assert.Contains(t, stdout, configPath)

	cfg, err := config.Load(configPath)
	require.NoError(t, err)
	assert.Equal(t, filepath.Join(home, ".go-fox", "extensions.json"), cfg.ExtensionsFile)

	content, err := os.ReadFile(cfg.ExtensionsFile)
	require.NoError(t, err)
	assert.Equal(t, "{}\n", string(content))

	t.Run("refuses to overwrite without force", func(t *testing.T) {
		_, _, err := executeCommand(t, nil, "--config", configPath, "settings", "init")
		require.Error(t, err)
		assert.ErrorContains(t, err, "already exists")
	})

	t.Run("overwrites with force", func(t *testing.T) {
		stdout, _, err := executeCommand(t, nil, "--config", configPath, "settings", "init", "--force")
		require.NoError(t, err)
		assert.Contains(t, stdout, configPath)
	})
}

func TestSettingsShowCmd(t *testing.T) {
	cfg, configPath := writeTestConfig(t)

	for _, args := range [][]string{
		{"--config", configPath, "settings", "show"},
		{"--config", configPath, "settings"},
	} {
		stdout, _, err := executeCommand(t, nil, args...)
		require.NoError(t, err)
		assert.Contains(t, stdout, "Config file: "+configPath)
		assert.Contains(t, stdout, "Source directory: "+cfg.SourceDir)
		assert.Contains(t, stdout, "Archive directory: "+cfg.ArchiveDir)
		assert.Contains(t, stdout, "Archive name: "+cfg.ArchiveName)
		assert.Contains(t, stdout, "Extensions file: "+cfg.ExtensionsFile)
		assert.Contains(t, stdout, "Log file: "+cfg.LogFile)
		assert.Contains(t, stdout, "Credentials file: "+cfg.CredentialsFile)
		assert.Contains(t, stdout, "Token file: "+cfg.TokenFile)
		assert.Contains(t, stdout, "Max workers: 2")
	}

	t.Run("missing config", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "missing.yaml")
		_, _, err := executeCommand(t, nil, "--config", missing, "settings", "show")
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestSettingsExtensionsCmd(t *testing.T) {
	_, configPath := writeTestConfig(t)
	cfg, err := config.Load(configPath)
	require.NoError(t, err)

	t.Run("saves extensions", func(t *testing.T) {
		stdout, _, err := executeCommand(
			t,
			nil,
			"--config", configPath,
			"settings", "extensions", ".json", ".exe", ".tar.gz",
		)
		require.NoError(t, err)
		assert.Contains(t, stdout, cfg.ExtensionsFile)

		extensions, err := extension.GetExtension(cfg.ExtensionsFile)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			".json":   true,
			".exe":    true,
			".tar.gz": true,
		}, extensions)
	})

	t.Run("shows extensions sorted", func(t *testing.T) {
		stdout, _, err := executeCommand(t, nil, "--config", configPath, "settings", "extensions")
		require.NoError(t, err)
		assert.Equal(t, ".exe .json .tar.gz\n", stdout)
	})

	t.Run("invalid extension leaves existing file intact", func(t *testing.T) {
		_, _, err := executeCommand(t, nil, "--config", configPath, "settings", "extensions", ".json", "nope")
		require.Error(t, err)
		assert.ErrorContains(t, err, "not a valid extension")

		extensions, readErr := extension.GetExtension(cfg.ExtensionsFile)
		require.NoError(t, readErr)
		assert.Contains(t, extensions, ".json")
	})

	t.Run("shows message for empty set", func(t *testing.T) {
		require.NoError(t, os.WriteFile(cfg.ExtensionsFile, []byte("{}"), 0o600))

		stdout, _, err := executeCommand(t, nil, "--config", configPath, "settings", "extensions")
		require.NoError(t, err)
		assert.Equal(t, "No excluded extensions.\n", stdout)
	})

	t.Run("missing extensions file", func(t *testing.T) {
		require.NoError(t, os.Remove(cfg.ExtensionsFile))

		_, _, err := executeCommand(t, nil, "--config", configPath, "settings", "extensions")
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestRootVersion(t *testing.T) {
	stdout, _, err := executeCommand(t, nil, "--version")
	require.NoError(t, err)
	assert.Contains(t, stdout, "go-fox version "+Version)
}
