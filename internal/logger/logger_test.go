/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package logger

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNew_OpenError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing-dir", "app.log")

	log, err := New(path)

	require.Error(t, err)
	assert.Nil(t, log)
	assert.ErrorIs(t, err, os.ErrNotExist)
	assert.ErrorContains(t, err, "logger")
}

func TestLogger_Levels(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")

	log, err := New(path)
	require.NoError(t, err)

	log.Info("info message")
	log.Warn("warn message")
	log.Error("error message", errors.New("boom"))
	log.Debug("debug message", "key", "value")

	require.NoError(t, log.Close())

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	logged := string(content)
	assert.Contains(t, logged, "level=INFO")
	assert.Contains(t, logged, `msg="info message"`)
	assert.Contains(t, logged, "level=WARN")
	assert.Contains(t, logged, `msg="warn message"`)
	assert.Contains(t, logged, "level=ERROR")
	assert.Contains(t, logged, `msg="error message"`)
	assert.Contains(t, logged, "error=boom")
	assert.Contains(t, logged, "level=DEBUG")
	assert.Contains(t, logged, `msg="debug message"`)
	assert.Contains(t, logged, "key=value")
}

func TestLogger_SingleNonErrorArg(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")

	log, err := New(path)
	require.NoError(t, err)

	log.Info("paths", []string{"a.txt", "b.txt"})
	log.Error("failed", errors.New("boom"))

	require.NoError(t, log.Close())

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	logged := string(content)
	assert.Contains(t, logged, `value="[a.txt b.txt]"`)
	assert.Contains(t, logged, "error=boom")
	assert.NotContains(t, logged, "!BADKEY")
}

func TestLogger_AppendsToExistingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	require.NoError(t, os.WriteFile(path, []byte("old line\n"), 0o600))

	log, err := New(path)
	require.NoError(t, err)

	log.Info("new line")
	require.NoError(t, log.Close())

	content, err := os.ReadFile(path)
	require.NoError(t, err)

	logged := string(content)
	assert.Contains(t, logged, "old line")
	assert.Contains(t, logged, `msg="new line"`)
}
