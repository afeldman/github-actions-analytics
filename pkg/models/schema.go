package models

import (
	"fmt"
	"strings"
	"time"
)

// GetTableName returns the table name for a model
func (WorkflowRun) TableName() string {
	return "workflow_runs"
}

func (WorkflowJob) TableName() string {
	return "workflow_jobs"
}

func (Repository) TableName() string {
	return "repositories"
}

func (Workflow) TableName() string {
	return "workflows"
}

func (DailyStats) TableName() string {
	return "daily_stats"
}

func (FailureReason) TableName() string {
	return "failure_reasons"
}

// SQLMigration contains the database schema migrations (PostgreSQL-compatible)
var SQLMigration = []string{
	// workflow_runs table
	`CREATE TABLE IF NOT EXISTS workflow_runs (
		id BIGSERIAL PRIMARY KEY,
		run_id BIGINT NOT NULL,
		repository_id BIGINT NOT NULL,
		repository VARCHAR(255) NOT NULL,
		owner VARCHAR(255) NOT NULL,
		workflow_id BIGINT NOT NULL,
		workflow_name VARCHAR(255) NOT NULL,
		head_branch VARCHAR(255),
		head_sha CHAR(40),
		run_number INTEGER NOT NULL,
		event VARCHAR(100),
		status VARCHAR(50) NOT NULL,
		conclusion VARCHAR(50),
		created_at TIMESTAMP WITH TIME ZONE NOT NULL,
		updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
		run_started_at TIMESTAMP WITH TIME ZONE NOT NULL,
		run_attempt INTEGER DEFAULT 1,
		run_duration BIGINT,
		html_url TEXT,
		jobs_url TEXT,
		logs_url TEXT,
		failure_reason VARCHAR(255),
		failure_step VARCHAR(255),
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		processed_at TIMESTAMP WITH TIME ZONE,
		UNIQUE(run_id, repository_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_repository ON workflow_runs (repository)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_workflow_name ON workflow_runs (workflow_name)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_status ON workflow_runs (status)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_conclusion ON workflow_runs (conclusion)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_created_at ON workflow_runs (created_at)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_collected_at ON workflow_runs (collected_at)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_completed ON workflow_runs (status, conclusion, created_at DESC) WHERE status = 'completed'`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_runs_repo_stats ON workflow_runs (repository, status, conclusion, created_at DESC)`,

	// workflow_jobs table (no FK constraint to workflow_runs to allow flexible insert ordering)
	`CREATE TABLE IF NOT EXISTS workflow_jobs (
		id BIGSERIAL PRIMARY KEY,
		job_id BIGINT NOT NULL,
		workflow_run_id BIGINT,
		run_id BIGINT NOT NULL,
		name VARCHAR(255) NOT NULL,
		status VARCHAR(50) NOT NULL,
		conclusion VARCHAR(50),
		started_at TIMESTAMP WITH TIME ZONE,
		completed_at TIMESTAMP WITH TIME ZONE,
		job_duration BIGINT,
		runner_name VARCHAR(255),
		runner_group VARCHAR(255),
		steps JSONB,
		failure_reason VARCHAR(255),
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		UNIQUE(job_id, run_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_jobs_run_id ON workflow_jobs (run_id)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_jobs_status ON workflow_jobs (status)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_jobs_conclusion ON workflow_jobs (conclusion)`,
	`CREATE INDEX IF NOT EXISTS idx_workflow_jobs_collected_at ON workflow_jobs (collected_at)`,

	// repositories table
	`CREATE TABLE IF NOT EXISTS repositories (
		id BIGSERIAL PRIMARY KEY,
		repository_id BIGINT NOT NULL UNIQUE,
		name VARCHAR(255) NOT NULL,
		full_name VARCHAR(511) NOT NULL,
		owner VARCHAR(255) NOT NULL,
		private BOOLEAN DEFAULT FALSE,
		description TEXT,
		language VARCHAR(100),
		default_branch VARCHAR(255),
		created_at TIMESTAMP WITH TIME ZONE NOT NULL,
		updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
		pushed_at TIMESTAMP WITH TIME ZONE,
		size BIGINT,
		stars INTEGER DEFAULT 0,
		forks INTEGER DEFAULT 0,
		archived BOOLEAN DEFAULT FALSE,
		disabled BOOLEAN DEFAULT FALSE,
		total_runs BIGINT DEFAULT 0,
		success_runs BIGINT DEFAULT 0,
		failed_runs BIGINT DEFAULT 0,
		cancelled_runs BIGINT DEFAULT 0,
		avg_duration DOUBLE PRECISION DEFAULT 0,
		last_sync_at TIMESTAMP WITH TIME ZONE,
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_repositories_full_name ON repositories (full_name)`,
	`CREATE INDEX IF NOT EXISTS idx_repositories_owner ON repositories (owner)`,
	`CREATE INDEX IF NOT EXISTS idx_repositories_collected_at ON repositories (collected_at)`,

	// workflows table
	`CREATE TABLE IF NOT EXISTS workflows (
		id BIGSERIAL PRIMARY KEY,
		workflow_id BIGINT NOT NULL,
		repository_id BIGINT NOT NULL,
		repository VARCHAR(255) NOT NULL,
		name VARCHAR(255) NOT NULL,
		path VARCHAR(511) NOT NULL,
		state VARCHAR(50) NOT NULL,
		created_at TIMESTAMP WITH TIME ZONE NOT NULL,
		updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
		total_runs BIGINT DEFAULT 0,
		success_runs BIGINT DEFAULT 0,
		failed_runs BIGINT DEFAULT 0,
		cancelled_runs BIGINT DEFAULT 0,
		avg_duration DOUBLE PRECISION DEFAULT 0,
		last_run_at TIMESTAMP WITH TIME ZONE,
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		UNIQUE(workflow_id, repository_id)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_workflows_repository ON workflows (repository)`,
	`CREATE INDEX IF NOT EXISTS idx_workflows_name ON workflows (name)`,
	`CREATE INDEX IF NOT EXISTS idx_workflows_state ON workflows (state)`,
	`CREATE INDEX IF NOT EXISTS idx_workflows_collected_at ON workflows (collected_at)`,

	// daily_stats table
	`CREATE TABLE IF NOT EXISTS daily_stats (
		id BIGSERIAL PRIMARY KEY,
		date DATE NOT NULL,
		scope VARCHAR(255) NOT NULL,
		repository VARCHAR(255),
		workflow_name VARCHAR(255),
		total_runs BIGINT DEFAULT 0,
		success_runs BIGINT DEFAULT 0,
		failed_runs BIGINT DEFAULT 0,
		cancelled_runs BIGINT DEFAULT 0,
		timed_out_runs BIGINT DEFAULT 0,
		skipped_runs BIGINT DEFAULT 0,
		total_duration BIGINT DEFAULT 0,
		avg_duration DOUBLE PRECISION DEFAULT 0,
		min_duration BIGINT,
		max_duration BIGINT,
		p50_duration BIGINT,
		p90_duration BIGINT,
		p95_duration BIGINT,
		p99_duration BIGINT,
		failure_reasons JSONB,
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
		UNIQUE(date, scope)
	)`,
	`CREATE INDEX IF NOT EXISTS idx_daily_stats_date ON daily_stats (date)`,
	`CREATE INDEX IF NOT EXISTS idx_daily_stats_scope ON daily_stats (scope)`,
	`CREATE INDEX IF NOT EXISTS idx_daily_stats_repository ON daily_stats (repository)`,
	`CREATE INDEX IF NOT EXISTS idx_daily_stats_workflow_name ON daily_stats (workflow_name)`,

	// failure_reasons table
	`CREATE TABLE IF NOT EXISTS failure_reasons (
		id BIGSERIAL PRIMARY KEY,
		reason VARCHAR(255) NOT NULL,
		repository VARCHAR(255) NOT NULL,
		workflow_name VARCHAR(255) NOT NULL,
		count BIGINT DEFAULT 1,
		last_occurred TIMESTAMP WITH TIME ZONE NOT NULL,
		collected_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
	)`,
	`CREATE INDEX IF NOT EXISTS idx_failure_reasons_reason ON failure_reasons (reason)`,
	`CREATE INDEX IF NOT EXISTS idx_failure_reasons_repository ON failure_reasons (repository)`,
	`CREATE INDEX IF NOT EXISTS idx_failure_reasons_workflow_name ON failure_reasons (workflow_name)`,
	`CREATE INDEX IF NOT EXISTS idx_failure_reasons_last_occurred ON failure_reasons (last_occurred)`,

	// Materialized view for quick dashboard overview
	`CREATE MATERIALIZED VIEW IF NOT EXISTS overview_stats AS
	SELECT
		COUNT(*) as total_runs,
		COUNT(CASE WHEN conclusion = 'success' THEN 1 END) as success_runs,
		COUNT(CASE WHEN conclusion = 'failure' THEN 1 END) as failed_runs,
		COUNT(CASE WHEN conclusion = 'cancelled' THEN 1 END) as cancelled_runs,
		COUNT(CASE WHEN conclusion = 'timed_out' THEN 1 END) as timed_out_runs,
		COUNT(CASE WHEN conclusion = 'skipped' THEN 1 END) as skipped_runs,
		AVG(run_duration) as avg_duration_seconds,
		PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY run_duration) as p50_duration,
		PERCENTILE_CONT(0.9) WITHIN GROUP (ORDER BY run_duration) as p90_duration,
		PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY run_duration) as p95_duration,
		PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY run_duration) as p99_duration,
		MAX(collected_at) as last_collected
	FROM workflow_runs
	WHERE status = 'completed'`,
	`CREATE UNIQUE INDEX IF NOT EXISTS idx_overview_stats_unique ON overview_stats ((1))`,
}

// GetClickHouseSchema returns ClickHouse-specific schema
func GetClickHouseSchema() []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS workflow_runs (
			id UInt64,
			run_id UInt64,
			repository_id UInt64,
			repository String,
			owner String,
			workflow_id UInt64,
			workflow_name String,
			head_branch String,
			head_sha FixedString(40),
			run_number UInt32,
			event String,
			status String,
			conclusion String,
			created_at DateTime64(3),
			updated_at DateTime64(3),
			run_started_at DateTime64(3),
			run_attempt UInt8,
			run_duration UInt64,
			html_url String,
			jobs_url String,
			logs_url String,
			failure_reason String,
			failure_step String,
			collected_at DateTime64(3)
		) ENGINE = MergeTree()
		ORDER BY (repository, created_at, run_id)
		PARTITION BY toYYYYMM(created_at)`,
	}
}

// GenerateScope generates a scope string for DailyStats
func GenerateScope(repository, workflow string) string {
	if repository == "" && workflow == "" {
		return "global"
	}
	if workflow == "" {
		return fmt.Sprintf("repo:%s", repository)
	}
	return fmt.Sprintf("workflow:%s:%s", repository, workflow)
}

// ParseScope parses a scope string into repository and workflow
func ParseScope(scope string) (repository, workflow string) {
	if scope == "global" {
		return "", ""
	}

	if strings.HasPrefix(scope, "repo:") {
		return strings.TrimPrefix(scope, "repo:"), ""
	}

	if strings.HasPrefix(scope, "workflow:") {
		parts := strings.SplitN(strings.TrimPrefix(scope, "workflow:"), ":", 2)
		if len(parts) == 2 {
			return parts[0], parts[1]
		}
	}

	return "", ""
}

// CalculateDuration calculates run duration in seconds
func CalculateDuration(startedAt, completedAt time.Time) int64 {
	if startedAt.IsZero() || completedAt.IsZero() {
		return 0
	}
	return int64(completedAt.Sub(startedAt).Seconds())
}

// IsFailedConclusion checks if a conclusion is considered a failure
func IsFailedConclusion(conclusion string) bool {
	failedConclusions := map[string]bool{
		ConclusionFailure:        true,
		ConclusionTimedOut:       true,
		ConclusionStartupFailure: true,
		ConclusionCancelled:      true,
	}
	return failedConclusions[conclusion]
}

// IsSuccessfulConclusion checks if a conclusion is considered successful
func IsSuccessfulConclusion(conclusion string) bool {
	return conclusion == ConclusionSuccess
}
