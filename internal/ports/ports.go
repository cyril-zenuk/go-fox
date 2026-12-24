/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package ports defines the interfaces (ports) between the application's
// core logic and external adapters such as logging.
package ports

import (
	"context"
	"io"
)

// Walker walks directories and returns file paths.
type Walker interface {
	Walk() ([]string, error)
}

// Archiver creates archives from the given paths.
type Archiver interface {
	// Start starts archiving and returns the path to the archive file.
	Start(paths ...string) (string, error)
}

type Logger interface {
	Info(msg string, arg ...any)
	Error(msg string, arg ...any)
	Warn(msg string, arg ...any)
	Debug(msg string, arg ...any)
}

// API represents the remote storage service.
type API interface {
	Ping(ctx context.Context) error
	Upload(ctx context.Context, r io.Reader, name string) error
}
