/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package cmd

import (
	"context"
	"errors"
	"fmt"

	"github.com/cyril-zenuk/go-fox/internal/app"
	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/spf13/cobra"
)

type application interface {
	Run(ctx context.Context) error
	Close() error
}

type appFactory func(cfg config.Config) (application, error)

func defaultAppFactory(cfg config.Config) (application, error) {
	return app.New(cfg)
}

func newRunCmd(factory appFactory) *cobra.Command {
	return &cobra.Command{
		Use:   "run",
		Short: "Archive source files and upload them to Google Drive",
		Long: `Loads the application configuration, collects source files, creates a ZIP
archive, and uploads it to Google Drive.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, err := resolveConfigPath(cmd)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}

			application, err := factory(cfg)
			if err != nil {
				return fmt.Errorf("run: %w", err)
			}

			runErr := application.Run(cmd.Context())
			closeErr := application.Close()

			if runErr != nil || closeErr != nil {
				return fmt.Errorf("run: %w", errors.Join(runErr, closeErr))
			}

			fmt.Fprintln(cmd.OutOrStdout(), "Archive uploaded successfully.")
			return nil
		},
	}
}
