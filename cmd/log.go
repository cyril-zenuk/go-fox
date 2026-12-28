/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/spf13/cobra"
)

func newLogCmd() *cobra.Command {
	var lines int

	cmd := &cobra.Command{
		Use:   "log",
		Short: "Show application logs",
		Long:  "Prints the application log file. By default, only the last 100 lines are shown.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if lines < 0 {
				return errors.New("log: --lines must be zero or greater")
			}

			configPath, err := resolveConfigPath(cmd)
			if err != nil {
				return fmt.Errorf("log: %w", err)
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("log: %w", err)
			}

			content, err := os.ReadFile(cfg.LogFile)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("log: log file %s does not exist", cfg.LogFile)
				}
				return fmt.Errorf("log: failed to read log file: %w", err)
			}

			if _, err := cmd.OutOrStdout().Write(lastLines(content, lines)); err != nil {
				return fmt.Errorf("log: failed to write output: %w", err)
			}

			return nil
		},
	}

	cmd.Flags().IntVarP(&lines, "lines", "n", 100, "number of last lines to show (0 shows all)")

	return cmd
}

func lastLines(content []byte, lines int) []byte {
	if lines == 0 || len(content) == 0 {
		return content
	}

	pos := len(content)
	if content[pos-1] == '\n' {
		pos--
	}

	found := 0
	for i := pos - 1; i >= 0; i-- {
		if content[i] != '\n' {
			continue
		}

		found++
		if found == lines {
			return content[i+1:]
		}
	}

	return content
}
