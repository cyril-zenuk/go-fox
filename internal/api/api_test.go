/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package api

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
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

func TestLoadCredentials(t *testing.T) {
	t.Run("returns valid credentials from first matching path", func(t *testing.T) {
		dir := t.TempDir()
		validPath := filepath.Join(dir, "credentials.json")
		require.NoError(t, os.WriteFile(validPath, []byte(validCredentials), 0o600))

		got, err := LoadCredentials(filepath.Join(dir, "missing.json"), validPath)
		require.NoError(t, err)
		assert.JSONEq(t, validCredentials, string(got))
	})

	t.Run("skips empty paths", func(t *testing.T) {
		validPath := filepath.Join(t.TempDir(), "credentials.json")
		require.NoError(t, os.WriteFile(validPath, []byte(validCredentials), 0o600))

		got, err := LoadCredentials("", validPath)
		require.NoError(t, err)
		assert.JSONEq(t, validCredentials, string(got))
	})

	t.Run("returns error for invalid JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "credentials.json")
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		got, err := LoadCredentials(path)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.ErrorContains(t, err, "not valid JSON")
	})

	t.Run("returns read error for directory", func(t *testing.T) {
		dir := t.TempDir()

		got, err := LoadCredentials(dir)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.ErrorContains(t, err, "failed to read credentials")
	})

	t.Run("returns error when no file is found", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")

		got, err := LoadCredentials(path)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.EqualError(t, err, "credentials not found")
	})
}

func TestDefaultCredentialPaths(t *testing.T) {
	customPath := filepath.Join(t.TempDir(), "custom-credentials.json")
	t.Setenv("GO_FOX_CREDENTIALS", customPath)

	paths := defaultCredentialPaths()

	assert.Contains(t, paths, "credentials.json")
	assert.Contains(t, paths, customPath)
}

func TestTokenFile(t *testing.T) {
	t.Run("saves and reads token", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "token.json")
		want := &oauth2.Token{
			AccessToken:  "access-token",
			TokenType:    "Bearer",
			RefreshToken: "refresh-token",
			Expiry:       time.Now().Add(time.Hour).UTC().Truncate(time.Second),
		}

		require.NoError(t, saveToken(path, want))

		got, err := getTokenFromFile(path)
		require.NoError(t, err)
		assert.Equal(t, want.AccessToken, got.AccessToken)
		assert.Equal(t, want.TokenType, got.TokenType)
		assert.Equal(t, want.RefreshToken, got.RefreshToken)
		assert.True(t, want.Expiry.Equal(got.Expiry))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	})

	t.Run("missing token file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing.json")

		got, err := getTokenFromFile(path)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.ErrorIs(t, err, os.ErrNotExist)
		assert.ErrorContains(t, err, "token file")
	})

	t.Run("invalid token JSON", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "token.json")
		require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

		got, err := getTokenFromFile(path)
		require.Error(t, err)
		assert.Nil(t, got)
		assert.ErrorContains(t, err, "failed to decode token file")
	})

	t.Run("save token error", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "missing-dir", "token.json")

		err := saveToken(path, &oauth2.Token{AccessToken: "token"})
		require.Error(t, err)
		assert.ErrorIs(t, err, os.ErrNotExist)
	})
}

func TestNewOAuthConfig(t *testing.T) {
	t.Run("valid credentials", func(t *testing.T) {
		config, err := newOAuthConfig([]byte(validCredentials))
		require.NoError(t, err)
		assert.Equal(t, "urn:ietf:wg:oauth:2.0:oob", config.RedirectURL)
	})

	t.Run("invalid credentials", func(t *testing.T) {
		config, err := newOAuthConfig([]byte("{not json"))
		require.Error(t, err)
		assert.Nil(t, config)
		assert.ErrorContains(t, err, "failed to parse credentials")
	})
}

func TestNewGoogleDriveAPI(t *testing.T) {
	t.Run("empty token path", func(t *testing.T) {
		api, err := NewGoogleDriveAPI([]byte(validCredentials), "")
		require.Error(t, err)
		assert.Nil(t, api)
		assert.ErrorContains(t, err, "token path is empty")
	})

	t.Run("invalid credentials", func(t *testing.T) {
		api, err := NewGoogleDriveAPI([]byte("{not json"), filepath.Join(t.TempDir(), "token.json"))
		require.Error(t, err)
		assert.Nil(t, api)
		assert.ErrorContains(t, err, "failed to create oauth config")
	})
}

func TestUploadValidation(t *testing.T) {
	api := &GoogleDriveAPI{}

	t.Run("nil reader", func(t *testing.T) {
		err := api.Upload(context.Background(), nil, "archive.zip")
		require.Error(t, err)
		assert.ErrorContains(t, err, "reader is nil")
	})

	t.Run("empty file name", func(t *testing.T) {
		err := api.Upload(context.Background(), strings.NewReader("data"), "")
		require.Error(t, err)
		assert.ErrorContains(t, err, "invalid file name")
	})

	t.Run("separator as file name", func(t *testing.T) {
		err := api.Upload(context.Background(), strings.NewReader("data"), string(filepath.Separator))
		require.Error(t, err)
		assert.ErrorContains(t, err, "invalid file name")
	})

	t.Run("dot dot as file name", func(t *testing.T) {
		err := api.Upload(context.Background(), strings.NewReader("data"), "..")
		require.Error(t, err)
		assert.ErrorContains(t, err, "invalid file name")
	})
}

func newTestAPI(t *testing.T, handler http.HandlerFunc) *GoogleDriveAPI {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	service, err := drive.NewService(
		context.Background(),
		option.WithEndpoint(server.URL),
		option.WithHTTPClient(server.Client()),
		option.WithoutAuthentication(),
	)
	require.NoError(t, err)

	return &GoogleDriveAPI{service: service}
}

func TestGoogleDriveAPI_Ping(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		var gotPath, gotFields string

		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			gotFields = r.URL.Query().Get("fields")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"user":{"displayName":"Test User"}}`))
		})

		require.NoError(t, api.Ping(context.Background()))
		assert.Equal(t, "/about", gotPath)
		assert.Equal(t, "user", gotFields)
	})

	t.Run("server error", func(t *testing.T) {
		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "drive unavailable", http.StatusServiceUnavailable)
		})

		err := api.Ping(context.Background())
		require.Error(t, err)
		assert.ErrorContains(t, err, "failed to connect to google drive")
	})

	t.Run("context timeout cancels request", func(t *testing.T) {
		requestStarted := make(chan struct{})

		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			close(requestStarted)
			<-r.Context().Done()
		})

		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()

		start := time.Now()
		err := api.Ping(ctx)
		elapsed := time.Since(start)

		require.Error(t, err)
		assert.ErrorIs(t, err, context.DeadlineExceeded)
		assert.Less(t, elapsed, time.Second)

		select {
		case <-requestStarted:
		case <-time.After(time.Second):
			t.Fatal("request to Google Drive was not sent")
		}
	})
}

func TestGoogleDriveAPI_Upload(t *testing.T) {
	t.Run("uploads stream with base name", func(t *testing.T) {
		var (
			gotMethod string
			gotPath   string
			gotBody   string
		)

		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("failed to read request body: %v", err)
				http.Error(w, "read error", http.StatusInternalServerError)
				return
			}

			gotMethod = r.Method
			gotPath = r.URL.Path
			gotBody = string(body)

			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"file-id","name":"archive.zip"}`))
		})

		err := api.Upload(context.Background(), strings.NewReader("archive-data"), "/tmp/out/archive.zip")
		require.NoError(t, err)
		assert.Equal(t, http.MethodPost, gotMethod)
		assert.Contains(t, gotPath, "/upload/drive/v3/files")
		assert.Contains(t, gotBody, `"name":"archive.zip"`)
		assert.NotContains(t, gotBody, "/tmp/out")
		assert.Contains(t, gotBody, "archive-data")
	})

	t.Run("server error", func(t *testing.T) {
		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			http.Error(w, "upload failed", http.StatusInternalServerError)
		})

		err := api.Upload(context.Background(), strings.NewReader("archive-data"), "archive.zip")
		require.Error(t, err)
		assert.ErrorContains(t, err, "failed to upload file")
	})

	t.Run("canceled context", func(t *testing.T) {
		api := newTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
			<-r.Context().Done()
		})

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		err := api.Upload(ctx, strings.NewReader("archive-data"), "archive.zip")
		require.Error(t, err)
		assert.ErrorIs(t, err, context.Canceled)
	})
}
