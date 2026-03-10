package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/afeldman/github-actions-analytics/internal/collector"
	"github.com/afeldman/github-actions-analytics/internal/config"
	"github.com/afeldman/github-actions-analytics/internal/storage"
	"github.com/afeldman/github-actions-analytics/pkg/github"
	"github.com/prometheus/client_golang/prometheus/promhttp"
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
		Use:   "github-actions-collector",
		Short: "Collect GitHub Actions workflow data for analytics",
		Long: `GitHub Actions Collector is a tool that collects workflow run data
from GitHub repositories and stores it for analytics and monitoring.`,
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
	}

	rootCmd.PersistentFlags().StringVarP(&configPath, "config", "c", "", "Path to config file")
	rootCmd.PersistentFlags().StringVarP(&logLevel, "log-level", "l", "info", "Log level (debug, info, warn, error)")

	rootCmd.AddCommand(
		newRunCommand(),
		newMigrateCommand(),
		newVersionCommand(),
	)

	if err := rootCmd.Execute(); err != nil {
		logrus.WithError(err).Fatal("Command execution failed")
		os.Exit(1)
	}
}

func newRunCommand() *cobra.Command {
	var once bool
	var interval time.Duration

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Run the collector",
		Long:  "Run the GitHub Actions collector in scheduled or one-time mode",
		Run: func(cmd *cobra.Command, args []string) {
			runCollector(once, interval)
		},
	}

	cmd.Flags().BoolVarP(&once, "once", "o", false, "Run once and exit")
	cmd.Flags().DurationVarP(&interval, "interval", "i", 15*time.Minute, "Collection interval")

	return cmd
}

func newMigrateCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "migrate",
		Short: "Run database migrations",
		Long:  "Create or update database schema",
		Run: func(cmd *cobra.Command, args []string) {
			migrateDatabase()
		},
	}
}

func newVersionCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Show version information",
		Long:  "Display version and build information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("github-actions-collector %s\n", version)
			fmt.Printf("commit: %s\n", commit)
			fmt.Printf("built:  %s\n", date)
		},
	}
}

func runCollector(once bool, interval time.Duration) {
	logrus.Info("Starting GitHub Actions Collector")

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to load configuration")
	}

	store, err := storage.NewPostgreSQLStorage(cfg.GetDSN())
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize storage")
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		logrus.WithError(err).Fatal("Failed to run migrations")
	}

	ghClient, err := github.NewClient(cfg.GetGitHubConfig())
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize GitHub client")
	}

	col, err := collector.NewCollector(cfg, store, ghClient)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize collector")
	}

	// Start metrics + health HTTP server
	if cfg.Metrics.Enabled {
		mux := http.NewServeMux()
		mux.Handle(cfg.Metrics.Path, promhttp.Handler())
		mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			fmt.Fprint(w, "ok")
		})
		addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
		srv := &http.Server{Addr: addr, Handler: mux}
		go func() {
			logrus.WithField("addr", addr).Info("Metrics server listening")
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logrus.WithError(err).Error("Metrics server error")
			}
		}()
	}

	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	if once {
		logrus.Info("Running collector once")
		if err := col.Run(ctx); err != nil {
			logrus.WithError(err).Error("Collection failed")
			os.Exit(1)
		}
		logrus.Info("Collection completed successfully")
		return
	}

	logrus.WithField("interval", interval).Info("Starting scheduled collection")

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logrus.Info("Running initial collection")
	if err := col.Run(ctx); err != nil {
		logrus.WithError(err).Error("Initial collection failed")
	}

	for {
		select {
		case <-ticker.C:
			logrus.Info("Running scheduled collection")
			if err := col.Run(ctx); err != nil {
				logrus.WithError(err).Error("Scheduled collection failed")
			}

		case sig := <-sigChan:
			logrus.WithField("signal", sig).Info("Received signal, shutting down")
			return
		}
	}
}

func migrateDatabase() {
	logrus.Info("Running database migrations")

	cfg, err := config.LoadConfig(configPath)
	if err != nil {
		logrus.WithError(err).Fatal("Failed to load configuration")
	}

	store, err := storage.NewPostgreSQLStorage(cfg.GetDSN())
	if err != nil {
		logrus.WithError(err).Fatal("Failed to initialize storage")
	}
	defer store.Close()

	ctx := context.Background()
	if err := store.Migrate(ctx); err != nil {
		logrus.WithError(err).Fatal("Failed to run migrations")
	}

	logrus.Info("Migrations completed successfully")
}
