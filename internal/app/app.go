/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package app wires application configuration into concrete service
// implementations and exposes the assembled application.
package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cyril-zenuk/go-fox/internal/api"
	"github.com/cyril-zenuk/go-fox/internal/archiver"
	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/cyril-zenuk/go-fox/internal/core"
	"github.com/cyril-zenuk/go-fox/internal/logger"
	"github.com/cyril-zenuk/go-fox/internal/walker"
)

type runner interface {
	Run(ctx context.Context) error
}

// App holds the assembled application dependencies.
type App struct {
	runner runner
	closer io.Closer
}

// New creates an App from cfg, initializes required runtime directories and
// support files, and wires all service implementations together.
func New(cfg config.Config) (*App, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("app: invalid config: %w", err)
	}

	if err := createRuntimePaths(cfg); err != nil {
		return nil, err
	}

	if err := ensureExtensionsFile(cfg.ExtensionsFile); err != nil {
		return nil, err
	}

	log, err := logger.New(cfg.LogFile)
	if err != nil {
		return nil, fmt.Errorf("app: failed to create logger: %w", err)
	}

	ready := false
	defer func() {
		if !ready {
			_ = log.Close()
		}
	}()

	credentials, err := api.LoadCredentials(cfg.CredentialsFile)
	if err != nil {
		return nil, fmt.Errorf("app: failed to load credentials: %w", err)
	}

	driveAPI, err := api.NewGoogleDriveAPI(credentials, cfg.TokenFile)
	if err != nil {
		return nil, fmt.Errorf("app: failed to create google drive api: %w", err)
	}

	fileWalker := walker.New(cfg.SourceDir, cfg.ExtensionsFile)
	zipArchiver := archiver.NewZipArchiver(
		cfg.ArchiveDir,
		cfg.SourceDir,
		cfg.ArchiveName,
		cfg.MaxWorkers,
	)

	service := core.New(driveAPI, zipArchiver, log, &fileWalker)

	ready = true
	return &App{
		runner: service,
		closer: log,
	}, nil
}

// Run executes the main application workflow.
func (a *App) Run(ctx context.Context) error {
	return a.runner.Run(ctx)
}

// Close releases resources held by the application.
func (a *App) Close() error {
	if a == nil || a.closer == nil {
		return nil
	}

	err := a.closer.Close()
	a.closer = nil
	if err != nil {
		return fmt.Errorf("app: failed to close resources: %w", err)
	}

	return nil
}

func createRuntimePaths(cfg config.Config) error {
	dirs := []string{
		cfg.ArchiveDir,
		filepath.Dir(cfg.ExtensionsFile),
		filepath.Dir(cfg.LogFile),
		filepath.Dir(cfg.TokenFile),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("app: failed to create directory %s: %w", dir, err)
		}
	}

	return nil
}

func ensureExtensionsFile(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if info.IsDir() {
			return fmt.Errorf("app: extensions file %s is a directory", path)
		}
		return nil
	}

	if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("app: failed to inspect extensions file %s: %w", path, err)
	}

	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		return fmt.Errorf("app: failed to create extensions file %s: %w", path, err)
	}

	return nil
}
