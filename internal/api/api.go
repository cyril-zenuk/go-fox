/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package api provides a ports.API implementation backed by Google Drive.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
	"google.golang.org/api/drive/v3"
	"google.golang.org/api/option"
)

// GoogleDriveAPI implements ports.API using Google Drive.
type GoogleDriveAPI struct {
	service   *drive.Service
	tokenPath string
}

// NewGoogleDriveAPI creates a GoogleDriveAPI from OAuth client credentials.
// tokenPath is the path to the stored OAuth token; if it does not exist, the
// authorization flow is started and the token is saved to tokenPath.
func NewGoogleDriveAPI(credentials []byte, tokenPath string) (*GoogleDriveAPI, error) {
	if tokenPath == "" {
		return nil, errors.New("api: token path is empty")
	}

	config, err := newOAuthConfig(credentials)
	if err != nil {
		return nil, fmt.Errorf("api: failed to create oauth config: %w", err)
	}

	client, err := getClient(config, tokenPath)
	if err != nil {
		return nil, fmt.Errorf("api: failed to get http client: %w", err)
	}

	service, err := drive.NewService(context.Background(), option.WithHTTPClient(client))
	if err != nil {
		return nil, fmt.Errorf("api: failed to create google drive service: %w", err)
	}

	return &GoogleDriveAPI{
		service:   service,
		tokenPath: tokenPath,
	}, nil
}

// Reauth runs the OAuth authorization flow, saves the new token to the token
// path, and rebuilds the Google Drive client.
func (a *GoogleDriveAPI) Reauth(credentials []byte) error {
	config, err := newOAuthConfig(credentials)
	if err != nil {
		return fmt.Errorf("api: failed to create oauth config: %w", err)
	}

	token, err := getTokenFromWeb(config)
	if err != nil {
		return fmt.Errorf("api: failed to get token from web: %w", err)
	}

	if err := saveToken(a.tokenPath, token); err != nil {
		return fmt.Errorf("api: failed to save token: %w", err)
	}

	client := config.Client(context.Background(), token)

	service, err := drive.NewService(context.Background(), option.WithHTTPClient(client))
	if err != nil {
		return fmt.Errorf("api: failed to create google drive service: %w", err)
	}

	a.service = service
	return nil
}

// Ping checks the connection to Google Drive.
func (a *GoogleDriveAPI) Ping(ctx context.Context) error {
	if _, err := a.service.About.Get().Fields("user").Context(ctx).Do(); err != nil {
		return fmt.Errorf("api: failed to connect to google drive: %w", err)
	}
	return nil
}

// Upload uploads data from r to Google Drive under the given name.
func (a *GoogleDriveAPI) Upload(ctx context.Context, r io.Reader, name string) error {
	if r == nil {
		return errors.New("api: reader is nil")
	}

	fileName := filepath.Base(name)
	if name == "" || fileName == "." || fileName == ".." || fileName == string(filepath.Separator) {
		return errors.New("api: invalid file name")
	}

	file := &drive.File{Name: fileName}
	_, err := a.service.Files.Create(file).Media(r).Context(ctx).Do()
	if err != nil {
		return fmt.Errorf("api: failed to upload file %q: %w", fileName, err)
	}

	return nil
}

func newOAuthConfig(credentials []byte) (*oauth2.Config, error) {
	config, err := google.ConfigFromJSON(credentials, drive.DriveFileScope)
	if err != nil {
		return nil, fmt.Errorf("failed to parse credentials: %w", err)
	}

	config.RedirectURL = "urn:ietf:wg:oauth:2.0:oob"

	return config, nil
}

func getClient(config *oauth2.Config, tokenPath string) (*http.Client, error) {
	token, err := getTokenFromFile(tokenPath)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("failed to read token: %w", err)
		}

		token, err = getTokenFromWeb(config)
		if err != nil {
			return nil, fmt.Errorf("failed to get token from web: %w", err)
		}

		if err := saveToken(tokenPath, token); err != nil {
			return nil, fmt.Errorf("failed to save token: %w", err)
		}
	}

	return config.Client(context.Background(), token), nil
}

func getTokenFromWeb(config *oauth2.Config) (*oauth2.Token, error) {
	authURL := config.AuthCodeURL("state-token", oauth2.AccessTypeOffline)
	fmt.Printf("Go to the following link in your browser then type the authorization code:\n%v\n", authURL)

	var authCode string
	if _, err := fmt.Scan(&authCode); err != nil {
		return nil, fmt.Errorf("failed to read authorization code: %w", err)
	}

	token, err := config.Exchange(context.Background(), authCode)
	if err != nil {
		return nil, fmt.Errorf("failed to exchange authorization code: %w", err)
	}

	return token, nil
}

func getTokenFromFile(path string) (*oauth2.Token, error) {
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("token file %s not found: %w", path, err)
		}
		return nil, fmt.Errorf("failed to open token file %s: %w", path, err)
	}
	defer file.Close()

	token := &oauth2.Token{}
	if err := json.NewDecoder(file).Decode(token); err != nil {
		return nil, fmt.Errorf("failed to decode token file %s: %w", path, err)
	}

	return token, nil
}

func saveToken(path string, token *oauth2.Token) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("failed to open token file %s: %w", path, err)
	}

	if err := json.NewEncoder(file).Encode(token); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to encode token: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close token file %s: %w", path, err)
	}

	return nil
}

// LoadCredentials reads and validates Google OAuth client credentials from
// the given paths. If no paths are provided, default locations and the
// GO_FOX_CREDENTIALS environment variable are checked.
func LoadCredentials(paths ...string) ([]byte, error) {
	if len(paths) == 0 {
		paths = defaultCredentialPaths()
	}

	for _, path := range paths {
		if path == "" {
			continue
		}

		content, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("failed to read credentials file %s: %w", path, err)
		}

		if !json.Valid(content) {
			return nil, fmt.Errorf("credentials file %s is not valid JSON", path)
		}

		return content, nil
	}

	return nil, errors.New("credentials not found")
}

func defaultCredentialPaths() []string {
	paths := []string{
		"credentials.json",
		filepath.Join("config", "credentials.json"),
		filepath.Join("configuration", "credentials.json"),
		filepath.Join("settings", "credentials.json"),
	}

	if home, err := os.UserHomeDir(); err == nil {
		base := filepath.Join(home, ".go-fox")
		paths = append(paths,
			filepath.Join(base, "credentials.json"),
			filepath.Join(base, "config", "credentials.json"),
			filepath.Join(base, "configuration", "credentials.json"),
			filepath.Join(base, "settings", "credentials.json"),
		)
	}

	if envPath := os.Getenv("GO_FOX_CREDENTIALS"); envPath != "" {
		paths = append(paths, envPath)
	}

	return paths
}
