/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package walker

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cyril-zenuk/go-fox/internal/extension"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTestFile(t *testing.T, path string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("content"), 0o600))
}

func createExtensionConfig(t *testing.T, input string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "extensions.json")
	require.NoError(t, extension.CreateExtension(path, input))

	return path
}

func TestWalker_Walk(t *testing.T) {
	t.Run("filters out files with excluded extensions", func(t *testing.T) {
		root := t.TempDir()
		configPath := createExtensionConfig(t, ".json .exe .tar.gz")

		writeTestFile(t, filepath.Join(root, "keep.txt"))
		writeTestFile(t, filepath.Join(root, "skip.json"))
		writeTestFile(t, filepath.Join(root, "skip.exe"))
		writeTestFile(t, filepath.Join(root, "archive.tar.gz"))
		writeTestFile(t, filepath.Join(root, "nested", "keep.go"))
		writeTestFile(t, filepath.Join(root, "nested", "skip.json"))
		writeTestFile(t, filepath.Join(root, "nested", "archive.tar.gz"))
		writeTestFile(t, filepath.Join(root, "nested", "no-extension"))
		writeTestFile(t, filepath.Join(root, "dir.json", "inner.txt"))

		w := New(root, configPath)

		paths, err := w.Walk()
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{
			filepath.Join(root, "keep.txt"),
			filepath.Join(root, "nested", "keep.go"),
			filepath.Join(root, "nested", "no-extension"),
			filepath.Join(root, "dir.json", "inner.txt"),
		}, paths)
	})

	t.Run("returns all files when extension config is empty", func(t *testing.T) {
		root := t.TempDir()
		configPath := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(configPath, []byte("{}"), 0o600))

		writeTestFile(t, filepath.Join(root, "file.json"))
		writeTestFile(t, filepath.Join(root, "nested", "file.exe"))

		w := New(root, configPath)

		paths, err := w.Walk()
		require.NoError(t, err)
		assert.ElementsMatch(t, []string{
			filepath.Join(root, "file.json"),
			filepath.Join(root, "nested", "file.exe"),
		}, paths)
	})

	t.Run("returns empty result when all files are excluded", func(t *testing.T) {
		root := t.TempDir()
		configPath := createExtensionConfig(t, ".json")

		writeTestFile(t, filepath.Join(root, "only.json"))

		w := New(root, configPath)

		paths, err := w.Walk()
		require.NoError(t, err)
		assert.Empty(t, paths)
	})

	t.Run("missing folder", func(t *testing.T) {
		configPath := createExtensionConfig(t, ".json")
		w := New(filepath.Join(t.TempDir(), "missing"), configPath)

		paths, err := w.Walk()
		require.Error(t, err)
		assert.Nil(t, paths)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "does not exist")
	})

	t.Run("path is not a folder", func(t *testing.T) {
		root := t.TempDir()
		filePath := filepath.Join(root, "file.txt")
		writeTestFile(t, filePath)
		configPath := createExtensionConfig(t, ".json")
		w := New(filePath, configPath)

		paths, err := w.Walk()
		require.Error(t, err)
		assert.Nil(t, paths)
		assert.ErrorContains(t, err, "is not a folder")
	})

	t.Run("missing extension config", func(t *testing.T) {
		root := t.TempDir()
		w := New(root, filepath.Join(t.TempDir(), "missing.json"))

		paths, err := w.Walk()
		require.Error(t, err)
		assert.Nil(t, paths)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "GetExtension")
	})

	t.Run("invalid extension config", func(t *testing.T) {
		root := t.TempDir()
		configPath := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(configPath, []byte("{not json"), 0o600))
		w := New(root, configPath)

		paths, err := w.Walk()
		require.Error(t, err)
		assert.Nil(t, paths)
		assert.ErrorContains(t, err, "GetExtension")
	})
}
