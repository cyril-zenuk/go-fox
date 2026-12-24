/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package core implements the application's core logic and wires together
// the external services defined in the ports package.
package core

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/cyril-zenuk/go-fox/internal/ports"
)

// coreService holds the dependencies required by the application's core logic.
type coreService struct {
	api      ports.API
	archiver ports.Archiver
	logger   ports.Logger
	walker   ports.Walker
}

// New creates a coreService with the given dependencies. It panics if any dependency is nil.
func New(api ports.API, archiver ports.Archiver, logger ports.Logger, walker ports.Walker) *coreService {
	if api == nil {
		panic("core: api is nil")
	}
	if archiver == nil {
		panic("core: archiver is nil")
	}
	if logger == nil {
		panic("core: logger is nil")
	}
	if walker == nil {
		panic("core: walker is nil")
	}

	return &coreService{
		api:      api,
		archiver: archiver,
		logger:   logger,
		walker:   walker,
	}
}

// Run executes the main application flow: it checks the API connection,
// walks the filesystem, archives the discovered paths, opens the archive,
// and uploads it to storage.
func (c *coreService) Run(ctx context.Context) error {
	c.logger.Info("core: service started")

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err := c.api.Ping(pingCtx)
	cancel()
	if err != nil {
		c.logger.Error("core: failed to connect to api", err)
		return err
	}

	c.logger.Debug("core: walker is starting...")
	paths, err := c.walker.Walk()
	if err != nil {
		c.logger.Error("core: walker failed", err)
		return err
	}
	// TODO: an empty folder is not an error; we should use another strategy to handle this case.
	if len(paths) < 1 {
		c.logger.Info("core: the list is empty", paths)
		return errors.New("core: the folder is empty")
	}

	c.logger.Debug("core: archiver is starting...")

	pathToArchive, err := c.archiver.Start(paths...)
	if err != nil {
		c.logger.Error("core: archiver failed", err)
		return err
	}

	archiveFile, err := os.Open(pathToArchive)
	if err != nil {
		if os.IsNotExist(err) {
			c.logger.Error("core: archive file does not exist", err)
			return err
		}
		c.logger.Error("core: failed to open archive file", err)
		return err
	}

	defer archiveFile.Close()

	if err = c.api.Upload(ctx, archiveFile, archiveFile.Name()); err != nil {
		c.logger.Error("core: failed to upload archive", err)
		return err
	}

	return nil
}
