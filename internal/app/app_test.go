/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validCredentials = `{
  "installed": {
    "client_id": "test-client-id",
    "client_secret": "test-client-secret",
    "auth_uri": "https://accounts.google.com/o/oauth2/auth",
    "token_uri": "https://oauth2.googleapis.com/token",
    "redirect_uris": ["http://localhost"]
  }
}`

const validToken = `{
  "access_token": "test-access-token",
  "token_type": "Bearer",
  "refresh_token": "test-refresh-token",
  "expiry": "2099-01-01T00:00:00Z"
}`

type stubRunner struct {
	called bool
	ctx    context.Context
	err    error
}

func (r *stubRunner) Run(ctx context.Context) error {
	r.called = true
	r.ctx = ctx
	return r.err
}

type stubCloser struct {
	called int
	err    error
}

func (c *stubCloser) Close() error {
	c.called++
	return c.err
}

func newTestConfig(t *testing.T) config.Config {
	t.Helper()

	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	require.NoError(t, os.MkdirAll(source, 0o755))

	cfg := config.Config{
		SourceDir:       source,
		ArchiveDir:      filepath.Join(dir, "archives"),
		ArchiveName:     "archive.zip",
		ExtensionsFile:  filepath.Join(dir, "extensions", "extensions.json"),
		LogFile:         filepath.Join(dir, "logs", "app.log"),
		CredentialsFile: filepath.Join(dir, "credentials", "credentials.json"),
		TokenFile:       filepath.Join(dir, "token", "token.json"),
		MaxWorkers:      4,
	}

	require.NoError(t, os.MkdirAll(filepath.Dir(cfg.CredentialsFile), 0o755))
	require.NoError(t, os.WriteFile(cfg.CredentialsFile, []byte(validCredentials), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Dir(cfg.TokenFile), 0o755))
	require.NoError(t, os.WriteFile(cfg.TokenFile, []byte(validToken), 0o600))

	return cfg
}

func TestNew(t *testing.T) {
	t.Run("wires all dependencies and prepares runtime paths", func(t *testing.T) {
		cfg := newTestConfig(t)

		application, err := New(cfg)
		require.NoError(t, err)
		require.NotNil(t, application)
		assert.NotNil(t, application.runner)
		assert.NotNil(t, application.closer)

		info, err := os.Stat(cfg.ArchiveDir)
		require.NoError(t, err)
		assert.True(t, info.IsDir())

		content, err := os.ReadFile(cfg.ExtensionsFile)
		require.NoError(t, err)
		assert.Equal(t, "{}\n", string(content))

		_, err = os.Stat(cfg.LogFile)
		require.NoError(t, err)

		require.NoError(t, application.Close())
	})

	t.Run("keeps existing extensions file", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.MkdirAll(filepath.Dir(cfg.ExtensionsFile), 0o755))
		require.NoError(t, os.WriteFile(cfg.ExtensionsFile, []byte(`{".json":true}`), 0o600))

		application, err := New(cfg)
		require.NoError(t, err)
		require.NoError(t, application.Close())

		content, err := os.ReadFile(cfg.ExtensionsFile)
		require.NoError(t, err)
		assert.Equal(t, `{".json":true}`, string(content))
	})

	t.Run("rejects invalid config", func(t *testing.T) {
		cfg := newTestConfig(t)
		cfg.MaxWorkers = 0

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "invalid config")
		assert.ErrorContains(t, err, "max_workers")

		_, statErr := os.Stat(cfg.ExtensionsFile)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("extensions path is a directory", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.MkdirAll(cfg.ExtensionsFile, 0o755))

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "is a directory")
	})

	t.Run("logger creation error", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.MkdirAll(cfg.LogFile, 0o755))

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "failed to create logger")
	})

	t.Run("missing credentials", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.Remove(cfg.CredentialsFile))

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "failed to load credentials")
	})

	t.Run("invalid credentials", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.WriteFile(cfg.CredentialsFile, []byte("{not json"), 0o600))

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "failed to load credentials")
	})

	t.Run("invalid token", func(t *testing.T) {
		cfg := newTestConfig(t)
		require.NoError(t, os.WriteFile(cfg.TokenFile, []byte("{not json"), 0o600))

		application, err := New(cfg)
		require.Error(t, err)
		assert.Nil(t, application)
		assert.ErrorContains(t, err, "failed to read token")
	})
}

func TestApp_Run(t *testing.T) {
	t.Run("delegates to core runner with context", func(t *testing.T) {
		runner := &stubRunner{}
		application := &App{runner: runner}
		ctx := context.WithValue(context.Background(), struct{}{}, "value")

		require.NoError(t, application.Run(ctx))
		assert.True(t, runner.called)
		assert.Equal(t, ctx, runner.ctx)
	})

	t.Run("returns runner error", func(t *testing.T) {
		wantErr := errors.New("run failed")
		application := &App{runner: &stubRunner{err: wantErr}}

		err := application.Run(context.Background())
		require.ErrorIs(t, err, wantErr)
	})
}

func TestApp_Close(t *testing.T) {
	t.Run("closes resources once", func(t *testing.T) {
		closer := &stubCloser{}
		application := &App{closer: closer}

		require.NoError(t, application.Close())
		require.NoError(t, application.Close())
		assert.Equal(t, 1, closer.called)
	})

	t.Run("wraps close error", func(t *testing.T) {
		wantErr := errors.New("close failed")
		application := &App{closer: &stubCloser{err: wantErr}}

		err := application.Close()
		require.ErrorIs(t, err, wantErr)
		assert.ErrorContains(t, err, "failed to close resources")
	})

	t.Run("nil application", func(t *testing.T) {
		var application *App
		assert.NoError(t, application.Close())
	})

	t.Run("no closer", func(t *testing.T) {
		assert.NoError(t, (&App{}).Close())
	})
}
