/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package archiver

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func readZipEntries(t *testing.T, path string) map[string]string {
	t.Helper()

	reader, err := zip.OpenReader(path)
	require.NoError(t, err)
	defer reader.Close()

	entries := make(map[string]string, len(reader.File))
	for _, file := range reader.File {
		rc, err := file.Open()
		require.NoError(t, err)

		data, err := io.ReadAll(rc)
		require.NoError(t, rc.Close())
		require.NoError(t, err)

		entries[file.Name] = string(data)
	}

	return entries
}

func TestNewZipArchiver(t *testing.T) {
	t.Run("keeps positive worker count", func(t *testing.T) {
		a := NewZipArchiver("dst", "base", "archive.zip", 4)

		assert.Equal(t, 4, a.maxWorkers)
		assert.Equal(t, "dst", a.pathToFolder)
		assert.Equal(t, "base", a.basePath)
		assert.Equal(t, "archive.zip", a.nameZip)
	})

	t.Run("defaults non-positive worker count to one", func(t *testing.T) {
		assert.Equal(t, 1, NewZipArchiver("dst", "base", "a.zip", 0).maxWorkers)
		assert.Equal(t, 1, NewZipArchiver("dst", "base", "a.zip", -5).maxWorkers)
	})
}

func TestZipArchiver_Start(t *testing.T) {
	t.Run("archives nested files with relative paths", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()

		aPath := filepath.Join(src, "a.txt")
		bPath := filepath.Join(src, "sub", "b.txt")
		writeTestFile(t, aPath, "alpha")
		writeTestFile(t, bPath, "beta")

		a := NewZipArchiver(dst, src, "archive.zip", 4)

		archivePath, err := a.Start(aPath, bPath)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dst, "archive.zip"), archivePath)

		assert.Equal(t, map[string]string{
			"a.txt":     "alpha",
			"sub/b.txt": "beta",
		}, readZipEntries(t, archivePath))
	})

	t.Run("archives a single file", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()

		filePath := filepath.Join(src, "only.txt")
		writeTestFile(t, filePath, "content")

		a := NewZipArchiver(dst, src, "single.zip", 4)

		archivePath, err := a.Start(filePath)
		require.NoError(t, err)
		assert.Equal(t, map[string]string{"only.txt": "content"}, readZipEntries(t, archivePath))
	})

	t.Run("overwrites existing archive", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()

		filePath := filepath.Join(src, "file.txt")
		writeTestFile(t, filePath, "new content")

		archivePath := filepath.Join(dst, "archive.zip")
		require.NoError(t, os.WriteFile(archivePath, []byte("stale data that must be removed"), 0o600))

		a := NewZipArchiver(dst, src, "archive.zip", 2)

		gotPath, err := a.Start(filePath)
		require.NoError(t, err)
		assert.Equal(t, archivePath, gotPath)
		assert.Equal(t, map[string]string{"file.txt": "new content"}, readZipEntries(t, archivePath))
	})

	t.Run("archives many files concurrently", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()

		const fileCount = 100
		paths := make([]string, 0, fileCount)
		expected := make(map[string]string, fileCount)

		for i := 0; i < fileCount; i++ {
			relative := filepath.ToSlash(filepath.Join(fmt.Sprintf("dir_%02d", i%10), fmt.Sprintf("file_%03d.txt", i)))
			content := fmt.Sprintf("content-%d", i)
			path := filepath.Join(src, filepath.FromSlash(relative))

			writeTestFile(t, path, content)
			paths = append(paths, path)
			expected[relative] = content
		}

		a := NewZipArchiver(dst, src, "many.zip", 8)

		archivePath, err := a.Start(paths...)
		require.NoError(t, err)
		assert.Equal(t, expected, readZipEntries(t, archivePath))
	})

	t.Run("removes archive when adding a file fails", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()

		validPath := filepath.Join(src, "valid.txt")
		writeTestFile(t, validPath, "valid")
		missingPath := filepath.Join(src, "missing.txt")

		a := NewZipArchiver(dst, src, "archive.zip", 4)

		archivePath, err := a.Start(validPath, missingPath)
		require.Error(t, err)
		assert.Empty(t, archivePath)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "missing.txt")

		_, statErr := os.Stat(filepath.Join(dst, "archive.zip"))
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("rejects empty file list", func(t *testing.T) {
		dst := t.TempDir()
		src := t.TempDir()

		a := NewZipArchiver(dst, src, "archive.zip", 2)

		archivePath, err := a.Start()
		require.Error(t, err)
		assert.Empty(t, archivePath)
		assert.ErrorContains(t, err, "no files to archive")
	})

	t.Run("missing destination folder", func(t *testing.T) {
		src := t.TempDir()
		filePath := filepath.Join(src, "file.txt")
		writeTestFile(t, filePath, "content")

		a := NewZipArchiver(filepath.Join(t.TempDir(), "missing"), src, "archive.zip", 2)

		archivePath, err := a.Start(filePath)
		require.Error(t, err)
		assert.Empty(t, archivePath)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "does not exist")
	})

	t.Run("destination path is not a folder", func(t *testing.T) {
		src := t.TempDir()
		filePath := filepath.Join(src, "file.txt")
		writeTestFile(t, filePath, "content")

		dstFile := filepath.Join(t.TempDir(), "not-a-folder")
		writeTestFile(t, dstFile, "content")

		a := NewZipArchiver(dstFile, src, "archive.zip", 2)

		archivePath, err := a.Start(filePath)
		require.Error(t, err)
		assert.Empty(t, archivePath)
		assert.ErrorContains(t, err, "is not a folder")
	})

	t.Run("archive path cannot be opened", func(t *testing.T) {
		src := t.TempDir()
		dst := t.TempDir()
		filePath := filepath.Join(src, "file.txt")
		writeTestFile(t, filePath, "content")

		require.NoError(t, os.Mkdir(filepath.Join(dst, "archive.zip"), 0o755))

		a := NewZipArchiver(dst, src, "archive.zip", 2)

		archivePath, err := a.Start(filePath)
		require.Error(t, err)
		assert.Empty(t, archivePath)
		assert.ErrorContains(t, err, "failed to open archive file")
	})
}

func TestIsZip(t *testing.T) {
	tests := []struct {
		name string
		path string
		want bool
	}{
		{name: "zip file", path: "archive.zip", want: true},
		{name: "uppercase extension", path: "ARCHIVE.ZIP", want: true},
		{name: "zip in folder path", path: "/tmp/archive.zip", want: true},
		{name: "zip in the middle", path: "archive.zip.txt", want: false},
		{name: "other extension", path: "archive.tar.gz", want: false},
		{name: "no extension", path: "zip", want: false},
		{name: "empty path", path: "", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsZip(tt.path))
		})
	}
}
