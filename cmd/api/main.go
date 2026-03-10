package main

import (
	"fmt"
	"os"

	"github.com/afeldman/github-actions-analytics/internal/api"
	"github.com/afeldman/github-actions-analytics/internal/config"
	"github.com/afeldman/github-actions-analytics/internal/storage"
	"github.com/sirupsen/logrus"
	"github.com/spf13/cobra"
)

// Build-time variables set by GoReleaser via ldflags
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var (
	configPath string
	logLevel   string
)

func main() {
	rootCmd := &cobra.Command{
		Use:   "github-actions-api",
		Short: "REST API for GitHub Actions analytics",
		PersistentPreRun: func(cmd *cobra.Command, args []string) {
			if logLevel != "" {
				level, err := logrus.ParseLevel(logLevel)
				if err != nil {
					logrus.SetLevel(logrus.InfoLevel)
				} else {
					logrus.SetLevel(level)
				}
			}
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return runServer()
		},
	}

	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Path to config file")
	rootCmd.PersistentFlags().StringVarP(&logLevel, "log-level", "l", "info", "Log level (debug, info, warn, error)")

	rootCmd.AddCommand(newVersionCommand())

	if err := rootCmd.Execute(); err != nil {
		logrus.WithError(err).Fatal("Command execution failed")
		os.Exit(1)
	}
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("github-actions-api %s\n", version)
			fmt.Printf("commit: %s\n", commit)
			fmt.Printf("built:  %s\n", date)
		},
	}
}

func runServer() error {
	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		return fmt.Errorf("failed to load configuration: %w", err)
	}

	store, err := storage.NewPostgreSQLStorage(cfg.GetDSN())
	if err != nil {
		return fmt.Errorf("failed to initialize storage: %w", err)
	}
	defer store.Close()

	debug := cfg.Logging.Level == "debug"
	server := api.NewServer(store, debug)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	logrus.WithField("addr", addr).Info("Starting API server")

	return server.Run(addr)
}
