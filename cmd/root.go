/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

// Package cmd implements the go-fox command-line interface.
package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/spf13/cobra"
)

const configFlag = "config"

// Version is the application version. It can be overridden at build time with
// -ldflags "-X github.com/cyril-zenuk/go-fox/cmd.Version=<version>".
var Version = "dev"

func newRootCmd() *cobra.Command {
	return newRootCmdWithFactory(defaultAppFactory)
}

func newRootCmdWithFactory(factory appFactory) *cobra.Command {
	root := &cobra.Command{
		Use:          "go-fox",
		Short:        "Archive files and upload them to Google Drive",
		Long:         "go-fox archives selected files from a source directory and uploads the resulting ZIP archive to Google Drive.",
		Version:      Version,
		SilenceUsage: true,
	}

	root.PersistentFlags().String(
		configFlag,
		"",
		"path to configuration file (default ~/.go-fox/config.yaml or $GO_FOX_CONFIG)",
	)

	root.AddCommand(newRunCmd(factory))
	root.AddCommand(newLogCmd())
	root.AddCommand(newSettingsCmd())

	return root
}

// Execute runs the root command and exits with a non-zero status on error.
func Execute() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := newRootCmd().ExecuteContext(ctx); err != nil {
		os.Exit(1)
	}
}

func resolveConfigPath(cmd *cobra.Command) (string, error) {
	root := cmd.Root()
	if root.PersistentFlags().Lookup(configFlag) == nil {
		return config.DefaultPath()
	}

	path, err := root.PersistentFlags().GetString(configFlag)
	if err != nil {
		return "", fmt.Errorf("failed to read --%s flag: %w", configFlag, err)
	}

	if strings.TrimSpace(path) == "" {
		return config.DefaultPath()
	}

	return path, nil
}
