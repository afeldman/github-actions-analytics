package config

import (
	"fmt"
	"time"

	githubclient "github.com/afeldman/github-actions-analytics/pkg/github"
	"github.com/spf13/viper"
)

// Config holds all configuration for the application
type Config struct {
	// Server configuration
	Server struct {
		Host string `mapstructure:"host"`
		Port int    `mapstructure:"port"`
	} `mapstructure:"server"`

	// Database configuration
	Database struct {
		Host     string `mapstructure:"host"`
		Port     int    `mapstructure:"port"`
		User     string `mapstructure:"user"`
		Password string `mapstructure:"password"`
		Name     string `mapstructure:"name"`
		SSLMode  string `mapstructure:"ssl_mode"`
		MaxConns int    `mapstructure:"max_conns"`
	} `mapstructure:"database"`

	// GitHub configuration
	GitHub struct {
		Token           string        `mapstructure:"token"`
		Organization    string        `mapstructure:"organization"`
		BaseURL         string        `mapstructure:"base_url"`
		UploadURL       string        `mapstructure:"upload_url"`
		RequestsPerHour int           `mapstructure:"requests_per_hour"`
		CacheTTL        time.Duration `mapstructure:"cache_ttl"`
	} `mapstructure:"github"`

	// Collector configuration
	Collector struct {
		// Collection interval
		Interval time.Duration `mapstructure:"interval"`

		// How far back to collect data on first run
		InitialLookbackDays int `mapstructure:"initial_lookback_days"`

		// How many days of history to keep
		RetentionDays int `mapstructure:"retention_days"`

		// Maximum number of repositories to process per run
		MaxReposPerRun int `mapstructure:"max_repos_per_run"`

		// Maximum number of workflow runs to collect per repository
		MaxRunsPerRepo int `mapstructure:"max_runs_per_repo"`

		// Whether to collect job details
		CollectJobDetails bool `mapstructure:"collect_job_details"`

		// Whether to collect workflow definitions
		CollectWorkflows bool `mapstructure:"collect_workflows"`

		// Whether to skip archived repositories
		SkipArchived bool `mapstructure:"skip_archived"`

		// Parallel workers for collection
		Workers int `mapstructure:"workers"`
	} `mapstructure:"collector"`

	// Logging configuration
	Logging struct {
		Level  string `mapstructure:"level"`
		Format string `mapstructure:"format"` // json or text
	} `mapstructure:"logging"`

	// Metrics configuration
	Metrics struct {
		Enabled bool   `mapstructure:"enabled"`
		Path    string `mapstructure:"path"`
	} `mapstructure:"metrics"`
}

// LoadConfig loads configuration from file and environment variables
func LoadConfig(configPath string) (*Config, error) {
	v := viper.New()

	// Set default values
	setDefaults(v)

	// Read from config file if provided
	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("failed to read config file: %w", err)
		}
	}

	// Read from environment variables
	v.AutomaticEnv()
	v.SetEnvPrefix("GHA_ANALYTICS")

	// Bind environment variables
	bindEnvVars(v)

	// Unmarshal config
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	// Validate config
	if err := validateConfig(&cfg); err != nil {
		return nil, fmt.Errorf("invalid config: %w", err)
	}

	return &cfg, nil
}

// setDefaults sets default configuration values
func setDefaults(v *viper.Viper) {
	// Server defaults
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)

	// Database defaults
	v.SetDefault("database.host", "localhost")
	v.SetDefault("database.port", 5432)
	v.SetDefault("database.user", "postgres")
	v.SetDefault("database.name", "github_actions_analytics")
	v.SetDefault("database.ssl_mode", "disable")
	v.SetDefault("database.max_conns", 10)

	// GitHub defaults
	v.SetDefault("github.requests_per_hour", 4000)
	v.SetDefault("github.cache_ttl", "5m")

	// Collector defaults
	v.SetDefault("collector.interval", "15m")
	v.SetDefault("collector.initial_lookback_days", 30)
	v.SetDefault("collector.retention_days", 90)
	v.SetDefault("collector.max_repos_per_run", 50)
	v.SetDefault("collector.max_runs_per_repo", 100)
	v.SetDefault("collector.collect_job_details", true)
	v.SetDefault("collector.collect_workflows", true)
	v.SetDefault("collector.skip_archived", false)
	v.SetDefault("collector.workers", 5)

	// Logging defaults
	v.SetDefault("logging.level", "info")
	v.SetDefault("logging.format", "json")

	// Metrics defaults
	v.SetDefault("metrics.enabled", true)
	v.SetDefault("metrics.path", "/metrics")
}

// bindEnvVars binds environment variables to configuration keys
func bindEnvVars(v *viper.Viper) {
	// Server
	v.BindEnv("server.host", "GHA_ANALYTICS_SERVER_HOST")
	v.BindEnv("server.port", "GHA_ANALYTICS_SERVER_PORT")

	// Database
	v.BindEnv("database.host", "GHA_ANALYTICS_DB_HOST")
	v.BindEnv("database.port", "GHA_ANALYTICS_DB_PORT")
	v.BindEnv("database.user", "GHA_ANALYTICS_DB_USER")
	v.BindEnv("database.password", "GHA_ANALYTICS_DB_PASSWORD")
	v.BindEnv("database.name", "GHA_ANALYTICS_DB_NAME")
	v.BindEnv("database.ssl_mode", "GHA_ANALYTICS_DB_SSL_MODE")
	v.BindEnv("database.max_conns", "GHA_ANALYTICS_DB_MAX_CONNS")

	// GitHub
	v.BindEnv("github.token", "GHA_ANALYTICS_GITHUB_TOKEN")
	v.BindEnv("github.organization", "GHA_ANALYTICS_GITHUB_ORG")
	v.BindEnv("github.base_url", "GHA_ANALYTICS_GITHUB_BASE_URL")
	v.BindEnv("github.upload_url", "GHA_ANALYTICS_GITHUB_UPLOAD_URL")
	v.BindEnv("github.requests_per_hour", "GHA_ANALYTICS_GITHUB_REQUESTS_PER_HOUR")
	v.BindEnv("github.cache_ttl", "GHA_ANALYTICS_GITHUB_CACHE_TTL")

	// Collector
	v.BindEnv("collector.interval", "GHA_ANALYTICS_COLLECTOR_INTERVAL")
	v.BindEnv("collector.initial_lookback_days", "GHA_ANALYTICS_COLLECTOR_INITIAL_LOOKBACK_DAYS")
	v.BindEnv("collector.retention_days", "GHA_ANALYTICS_COLLECTOR_RETENTION_DAYS")
	v.BindEnv("collector.max_repos_per_run", "GHA_ANALYTICS_COLLECTOR_MAX_REPOS_PER_RUN")
	v.BindEnv("collector.max_runs_per_repo", "GHA_ANALYTICS_COLLECTOR_MAX_RUNS_PER_REPO")
	v.BindEnv("collector.collect_job_details", "GHA_ANALYTICS_COLLECTOR_JOB_DETAILS")
	v.BindEnv("collector.collect_workflows", "GHA_ANALYTICS_COLLECTOR_WORKFLOWS")
	v.BindEnv("collector.skip_archived", "GHA_ANALYTICS_COLLECTOR_SKIP_ARCHIVED")
	v.BindEnv("collector.workers", "GHA_ANALYTICS_COLLECTOR_WORKERS")

	// Logging
	v.BindEnv("logging.level", "GHA_ANALYTICS_LOG_LEVEL")
	v.BindEnv("logging.format", "GHA_ANALYTICS_LOG_FORMAT")

	// Metrics
	v.BindEnv("metrics.enabled", "GHA_ANALYTICS_METRICS_ENABLED")
	v.BindEnv("metrics.path", "GHA_ANALYTICS_METRICS_PATH")
}

// validateConfig validates the configuration
func validateConfig(cfg *Config) error {
	// Validate GitHub configuration
	if cfg.GitHub.Token == "" {
		return fmt.Errorf("github token is required")
	}
	if cfg.GitHub.Organization == "" {
		return fmt.Errorf("github organization is required")
	}

	// Validate collector configuration
	if cfg.Collector.InitialLookbackDays <= 0 {
		return fmt.Errorf("initial_lookback_days must be positive")
	}
	if cfg.Collector.RetentionDays <= 0 {
		return fmt.Errorf("retention_days must be positive")
	}
	if cfg.Collector.MaxReposPerRun <= 0 {
		return fmt.Errorf("max_repos_per_run must be positive")
	}
	if cfg.Collector.MaxRunsPerRepo <= 0 {
		return fmt.Errorf("max_runs_per_repo must be positive")
	}
	if cfg.Collector.Workers <= 0 {
		return fmt.Errorf("workers must be positive")
	}

	// Validate database configuration
	if cfg.Database.Host == "" {
		return fmt.Errorf("database host is required")
	}
	if cfg.Database.Name == "" {
		return fmt.Errorf("database name is required")
	}

	return nil
}

// GetDSN returns the PostgreSQL DSN string
func (c *Config) GetDSN() string {
	return fmt.Sprintf(
		"host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		c.Database.Host,
		c.Database.Port,
		c.Database.User,
		c.Database.Password,
		c.Database.Name,
		c.Database.SSLMode,
	)
}

// GetGitHubConfig returns GitHub client configuration
func (c *Config) GetGitHubConfig() githubclient.Config {
	return githubclient.Config{
		Token:           c.GitHub.Token,
		Organization:    c.GitHub.Organization,
		BaseURL:         c.GitHub.BaseURL,
		UploadURL:       c.GitHub.UploadURL,
		RequestsPerHour: c.GitHub.RequestsPerHour,
		CacheTTL:        c.GitHub.CacheTTL,
	}
}
