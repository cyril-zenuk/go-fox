/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package logger provides a ports.Logger implementation backed by log/slog.
package logger

import (
	"fmt"
	"log/slog"
	"os"
)

// Logger writes structured logs to a file using log/slog.
type Logger struct {
	file   *os.File
	logger *slog.Logger
}

// New opens or creates the log file at path in append mode and returns a
// Logger that writes to it. The Debug level is enabled.
func New(path string) (*Logger, error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("logger: failed to open log file: %w", err)
	}

	handler := slog.NewTextHandler(file, &slog.HandlerOptions{
		Level: slog.LevelDebug,
	})

	return &Logger{
		file:   file,
		logger: slog.New(handler),
	}, nil
}

// Info logs a message at the INFO level.
func (l *Logger) Info(msg string, arg ...any) {
	l.logger.Info(msg, normalizeArgs(arg)...)
}

// Error logs a message at the ERROR level.
func (l *Logger) Error(msg string, arg ...any) {
	l.logger.Error(msg, normalizeArgs(arg)...)
}

// Warn logs a message at the WARN level.
func (l *Logger) Warn(msg string, arg ...any) {
	l.logger.Warn(msg, normalizeArgs(arg)...)
}

// Debug logs a message at the DEBUG level.
func (l *Logger) Debug(msg string, arg ...any) {
	l.logger.Debug(msg, normalizeArgs(arg)...)
}

// Close closes the underlying log file.
func (l *Logger) Close() error {
	if err := l.file.Close(); err != nil {
		return fmt.Errorf("logger: failed to close log file: %w", err)
	}
	return nil
}

func normalizeArgs(args []any) []any {
	if len(args) != 1 {
		return args
	}

	switch value := args[0].(type) {
	case slog.Attr:
		return args
	case error:
		return []any{"error", value}
	default:
		return []any{"value", value}
	}
}
