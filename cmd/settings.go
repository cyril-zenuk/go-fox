/*
Copyright © 2026 Kirill Zenuk <wishpersofthedev@gmail.com>
*/

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/cyril-zenuk/go-fox/internal/config"
	"github.com/cyril-zenuk/go-fox/internal/extension"
	"github.com/spf13/cobra"
)

func newSettingsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "settings",
		Short: "Manage application configuration",
		Long:  "Shows the current configuration and provides commands to initialize or update it.",
		Args:  cobra.NoArgs,
		RunE:  runSettingsShow,
	}

	cmd.AddCommand(newSettingsShowCmd())
	cmd.AddCommand(newSettingsInitCmd())
	cmd.AddCommand(newSettingsExtensionsCmd())

	return cmd
}

func newSettingsShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show",
		Short: "Show the effective application configuration",
		Args:  cobra.NoArgs,
		RunE:  runSettingsShow,
	}
}

func runSettingsShow(cmd *cobra.Command, args []string) error {
	configPath, err := resolveConfigPath(cmd)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("settings: %w", err)
	}

	out := cmd.OutOrStdout()
	fmt.Fprintf(out, "Config file: %s\n", configPath)
	fmt.Fprintf(out, "Source directory: %s\n", cfg.SourceDir)
	fmt.Fprintf(out, "Archive directory: %s\n", cfg.ArchiveDir)
	fmt.Fprintf(out, "Archive name: %s\n", cfg.ArchiveName)
	fmt.Fprintf(out, "Extensions file: %s\n", cfg.ExtensionsFile)
	fmt.Fprintf(out, "Log file: %s\n", cfg.LogFile)
	fmt.Fprintf(out, "Credentials file: %s\n", cfg.CredentialsFile)
	fmt.Fprintf(out, "Token file: %s\n", cfg.TokenFile)
	fmt.Fprintf(out, "Max workers: %d\n", cfg.MaxWorkers)

	return nil
}

func newSettingsInitCmd() *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create a default configuration file",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, err := resolveConfigPath(cmd)
			if err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			if !force {
				if _, err := os.Stat(configPath); err == nil {
					return fmt.Errorf("settings: config file %s already exists (use --force to overwrite)", configPath)
				} else if !errors.Is(err, os.ErrNotExist) {
					return fmt.Errorf("settings: failed to check config file %s: %w", configPath, err)
				}
			}

			cfg, err := config.Default()
			if err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			if err := config.Save(configPath, cfg); err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			if err := ensureExtensionConfig(cfg.ExtensionsFile); err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Configuration created at %s\n", configPath)
			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "overwrite an existing configuration file")

	return cmd
}

func newSettingsExtensionsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "extensions [extension ...]",
		Short: "Show or update excluded file extensions",
		Long: `Without arguments, shows the currently excluded file extensions. With
arguments, validates and saves them, for example: go-fox settings extensions .json .exe`,
		RunE: func(cmd *cobra.Command, args []string) error {
			configPath, err := resolveConfigPath(cmd)
			if err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			if len(args) == 0 {
				extensions, err := extension.GetExtension(cfg.ExtensionsFile)
				if err != nil {
					return fmt.Errorf("settings: %w", err)
				}

				keys := make([]string, 0, len(extensions))
				for ext, excluded := range extensions {
					if excluded {
						keys = append(keys, ext)
					}
				}
				sort.Strings(keys)

				if len(keys) == 0 {
					fmt.Fprintln(cmd.OutOrStdout(), "No excluded extensions.")
					return nil
				}

				fmt.Fprintln(cmd.OutOrStdout(), strings.Join(keys, " "))
				return nil
			}

			if err := os.MkdirAll(filepath.Dir(cfg.ExtensionsFile), 0o755); err != nil {
				return fmt.Errorf("settings: failed to create extensions directory: %w", err)
			}

			if err := extension.CreateExtension(cfg.ExtensionsFile, strings.Join(args, " ")); err != nil {
				return fmt.Errorf("settings: %w", err)
			}

			fmt.Fprintf(cmd.OutOrStdout(), "Excluded extensions saved to %s\n", cfg.ExtensionsFile)
			return nil
		},
	}
}

func ensureExtensionConfig(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("failed to create extensions directory: %w", err)
	}

	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to check extensions file %s: %w", path, err)
	}

	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		return fmt.Errorf("failed to create extensions file %s: %w", path, err)
	}

	return nil
}
