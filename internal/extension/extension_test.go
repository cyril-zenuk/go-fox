/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package extension

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIsValidExtension(t *testing.T) {
	tests := []struct {
		name string
		ext  string
		want bool
	}{
		{name: "simple extension", ext: ".json", want: true},
		{name: "compound extension", ext: ".tar.gz", want: true},
		{name: "single character", ext: ".c", want: true},
		{name: "empty", ext: "", want: false},
		{name: "dot only", ext: ".", want: false},
		{name: "two dots", ext: "..", want: false},
		{name: "missing leading dot", ext: "json", want: false},
		{name: "filename instead of extension", ext: "file.json", want: false},
		{name: "trailing dot", ext: ".json.", want: false},
		{name: "consecutive dots", ext: ".tar..gz", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, isValidExtension(tt.ext))
		})
	}
}

func TestCutExtension(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]bool
		wantErr string
	}{
		{
			name:  "single extension",
			input: ".json",
			want:  map[string]bool{".json": true},
		},
		{
			name:  "multiple extensions with extra spaces",
			input: "  .json   .exe\t.txt  ",
			want:  map[string]bool{".json": true, ".exe": true, ".txt": true},
		},
		{
			name:  "duplicate extensions",
			input: ".json .json .exe",
			want:  map[string]bool{".json": true, ".exe": true},
		},
		{
			name:  "compound extension",
			input: ".tar.gz .json",
			want:  map[string]bool{".tar.gz": true, ".json": true},
		},
		{
			name:    "empty input",
			input:   "",
			wantErr: "the user input is empty",
		},
		{
			name:    "whitespace only",
			input:   " \t\n ",
			wantErr: "the user input is empty",
		},
		{
			name:    "comma separated",
			input:   ".json,.exe",
			wantErr: "invalid format",
		},
		{
			name:    "comma with spaces",
			input:   ".json, .exe",
			wantErr: "invalid format",
		},
		{
			name:    "missing leading dot",
			input:   "json",
			wantErr: "not a valid extension",
		},
		{
			name:    "filename instead of extension",
			input:   "file.json",
			wantErr: "not a valid extension",
		},
		{
			name:    "dot only",
			input:   ".",
			wantErr: "not a valid extension",
		},
		{
			name:    "multiple dots only",
			input:   "..",
			wantErr: "not a valid extension",
		},
		{
			name:    "one invalid item among valid ones",
			input:   ".json nope .txt",
			wantErr: "not a valid extension",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CutExtension(tt.input)

			if tt.wantErr != "" {
				require.Error(t, err)
				assert.ErrorContains(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestCreateExtension(t *testing.T) {
	t.Run("writes valid extensions as JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")

		err := CreateExtension(path, " .json .exe .json .tar.gz ")
		require.NoError(t, err)

		extensions, err := GetExtension(path)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			".json":   true,
			".exe":    true,
			".tar.gz": true,
		}, extensions)
	})

	t.Run("overwrites existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(".old"), 0o600))

		err := CreateExtension(path, ".txt")
		require.NoError(t, err)

		extensions, err := GetExtension(path)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{".txt": true}, extensions)
	})

	t.Run("invalid input does not create file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")

		err := CreateExtension(path, "json")
		require.Error(t, err)
		assert.ErrorContains(t, err, "not a valid extension")

		_, statErr := os.Stat(path)
		assert.True(t, os.IsNotExist(statErr))
	})

	t.Run("invalid input does not modify existing file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte("keep me"), 0o600))

		err := CreateExtension(path, ".json, .exe")
		require.Error(t, err)
		assert.ErrorContains(t, err, "invalid format")

		content, readErr := os.ReadFile(path)
		require.NoError(t, readErr)
		assert.Equal(t, "keep me", string(content))
	})

	t.Run("open error is wrapped", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing-dir", "extensions.json")

		err := CreateExtension(path, ".json")
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "CreateExtension")
	})
}

func TestGetExtension(t *testing.T) {
	t.Run("reads stored extensions", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(`{".json":true,".exe":true}`), 0o600))

		extensions, err := GetExtension(path)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{".json": true, ".exe": true}, extensions)
	})

	t.Run("missing file error is wrapped", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")

		extensions, err := GetExtension(path)
		require.Error(t, err)
		assert.Nil(t, extensions)
		assert.True(t, errors.Is(err, os.ErrNotExist))
		assert.ErrorContains(t, err, "GetExtension")
	})

	t.Run("invalid JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		extensions, err := GetExtension(path)
		require.Error(t, err)
		assert.Nil(t, extensions)
		assert.ErrorContains(t, err, "GetExtension")
	})

	t.Run("invalid extension key", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"json":true}`), 0o600))

		extensions, err := GetExtension(path)
		require.Error(t, err)
		assert.Nil(t, extensions)
		assert.ErrorContains(t, err, "not a valid extension")
	})
}

func TestRemoveByKey(t *testing.T) {
	t.Run("removes existing extension and keeps others", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(`{".json":true,".exe":true,".txt":true}`), 0o600))

		err := RemoveByKey(path, ".exe")
		require.NoError(t, err)

		extensions, err := GetExtension(path)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{
			".json": true,
			".txt":  true,
		}, extensions)
	})

	t.Run("missing key is a no-op", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(`{".json":true}`), 0o600))

		err := RemoveByKey(path, ".exe")
		require.NoError(t, err)

		extensions, err := GetExtension(path)
		require.NoError(t, err)
		assert.Equal(t, map[string]bool{".json": true}, extensions)
	})

	t.Run("missing file error is wrapped", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")

		err := RemoveByKey(path, ".json")
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "GetExtension")
	})

	t.Run("invalid JSON error is wrapped", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		err := RemoveByKey(path, ".json")
		require.Error(t, err)
		assert.ErrorContains(t, err, "GetExtension")
	})

	t.Run("invalid extension key in file error is wrapped", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "extensions.json")
		require.NoError(t, os.WriteFile(path, []byte(`{"json":true}`), 0o600))

		err := RemoveByKey(path, ".json")
		require.Error(t, err)
		assert.ErrorContains(t, err, "not a valid extension")
	})
}

func TestIsExcluded(t *testing.T) {
	tests := []struct {
		name       string
		fileName   string
		extensions map[string]bool
		want       bool
	}{
		{
			name:       "simple extension matches",
			fileName:   "file.json",
			extensions: map[string]bool{".json": true},
			want:       true,
		},
		{
			name:       "simple extension does not match other extension",
			fileName:   "file.txt",
			extensions: map[string]bool{".json": true},
			want:       false,
		},
		{
			name:       "file without extension",
			fileName:   "README",
			extensions: map[string]bool{".json": true},
			want:       false,
		},
		{
			name:       "file with multiple dots matches last extension",
			fileName:   "foo.bar.json",
			extensions: map[string]bool{".json": true},
			want:       true,
		},
		{
			name:       "file with multiple dots does not match incomplete suffix",
			fileName:   "archive.tar.gz",
			extensions: map[string]bool{".tar": true},
			want:       false,
		},
		{
			name:       "compound extension matches",
			fileName:   "archive.tar.gz",
			extensions: map[string]bool{".tar.gz": true},
			want:       true,
		},
		{
			name:       "last extension matches for compound file",
			fileName:   "archive.tar.gz",
			extensions: map[string]bool{".gz": true},
			want:       true,
		},
		{
			name:       "dotfile matches",
			fileName:   ".gitignore",
			extensions: map[string]bool{".gitignore": true},
			want:       true,
		},
		{
			name:       "similar suffix does not match",
			fileName:   "file.notjson",
			extensions: map[string]bool{".json": true},
			want:       false,
		},
		{
			name:       "extension in the middle does not match",
			fileName:   "file.json.bak",
			extensions: map[string]bool{".json": true},
			want:       false,
		},
		{
			name:       "empty extensions map",
			fileName:   "file.json",
			extensions: map[string]bool{},
			want:       false,
		},
		{
			name:       "nil extensions map",
			fileName:   "file.json",
			extensions: nil,
			want:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsExcluded(tt.fileName, tt.extensions))
		})
	}
}
