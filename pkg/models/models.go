package models

import (
	"time"
)

// WorkflowRun represents a GitHub Actions workflow run
type WorkflowRun struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	RunID        int64     `json:"run_id" gorm:"uniqueIndex:idx_run_repo"`
	RepositoryID int64     `json:"repository_id"`
	Repository   string    `json:"repository"`
	Owner        string    `json:"owner"`
	WorkflowID   int64     `json:"workflow_id"`
	WorkflowName string    `json:"workflow_name"`
	HeadBranch   string    `json:"head_branch"`
	HeadSHA      string    `json:"head_sha"`
	RunNumber    int       `json:"run_number"`
	Event        string    `json:"event"`
	Status       string    `json:"status"`      // queued, in_progress, completed
	Conclusion   string    `json:"conclusion"`  // success, failure, cancelled, skipped, timed_out, action_required
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	RunStartedAt time.Time `json:"run_started_at"`
	RunAttempt   int       `json:"run_attempt"`
	RunDuration  int64     `json:"run_duration"` // in seconds
	HTMLURL      string    `json:"html_url"`
	JobsURL      string    `json:"jobs_url"`
	LogsURL      string    `json:"logs_url"`
	
	// Failure details
	FailureReason string    `json:"failure_reason,omitempty"`
	FailureStep   string    `json:"failure_step,omitempty"`
	
	// Timestamps for our tracking
	CollectedAt   time.Time `json:"collected_at" gorm:"index"`
	ProcessedAt   time.Time `json:"processed_at,omitempty"`
}

// WorkflowJob represents a job within a workflow run
type WorkflowJob struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	JobID        int64     `json:"job_id" gorm:"uniqueIndex:idx_job_run"`
	WorkflowRunID int64    `json:"workflow_run_id" gorm:"index"`
	RunID        int64     `json:"run_id"`
	Name         string    `json:"name"`
	Status       string    `json:"status"`      // queued, in_progress, completed
	Conclusion   string    `json:"conclusion"`  // success, failure, cancelled, skipped, timed_out, action_required
	StartedAt    time.Time `json:"started_at"`
	CompletedAt  time.Time `json:"completed_at"`
	JobDuration  int64     `json:"job_duration"` // in seconds
	RunnerName   string    `json:"runner_name,omitempty"`
	RunnerGroup  string    `json:"runner_group,omitempty"`
	
	// Steps information (stored as JSON)
	Steps        string    `json:"steps,omitempty"` // JSON array of steps
	
	// Failure details
	FailureReason string    `json:"failure_reason,omitempty"`
	
	CollectedAt   time.Time `json:"collected_at" gorm:"index"`
}

// Repository represents a GitHub repository in the organization
type Repository struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	RepositoryID int64     `json:"repository_id" gorm:"uniqueIndex"`
	Name         string    `json:"name"`
	FullName     string    `json:"full_name"`
	Owner        string    `json:"owner"`
	Private      bool      `json:"private"`
	Description  string    `json:"description,omitempty"`
	Language     string    `json:"language,omitempty"`
	DefaultBranch string   `json:"default_branch"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	PushedAt     time.Time `json:"pushed_at,omitempty"`
	Size         int64     `json:"size"`
	Stars        int       `json:"stars"`
	Forks        int       `json:"forks"`
	Archived     bool      `json:"archived"`
	Disabled     bool      `json:"disabled"`
	
	// CI stats (cached)
	TotalRuns    int64     `json:"total_runs"`
	SuccessRuns  int64     `json:"success_runs"`
	FailedRuns   int64     `json:"failed_runs"`
	CancelledRuns int64    `json:"cancelled_runs"`
	AvgDuration  float64   `json:"avg_duration"`
	
	LastSyncAt   time.Time `json:"last_sync_at"`
	CollectedAt  time.Time `json:"collected_at" gorm:"index"`
}

// Workflow represents a GitHub Actions workflow
type Workflow struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	WorkflowID   int64     `json:"workflow_id" gorm:"uniqueIndex:idx_workflow_repo"`
	RepositoryID int64     `json:"repository_id"`
	Repository   string    `json:"repository"`
	Name         string    `json:"name"`
	Path         string    `json:"path"`
	State        string    `json:"state"` // active, deleted, disabled_inactivity, disabled_manually
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	
	// Stats (cached)
	TotalRuns    int64     `json:"total_runs"`
	SuccessRuns  int64     `json:"success_runs"`
	FailedRuns   int64     `json:"failed_runs"`
	CancelledRuns int64    `json:"cancelled_runs"`
	AvgDuration  float64   `json:"avg_duration"`
	
	LastRunAt    time.Time `json:"last_run_at,omitempty"`
	CollectedAt  time.Time `json:"collected_at" gorm:"index"`
}

// DailyStats represents aggregated daily statistics
type DailyStats struct {
	ID           int64     `json:"id" gorm:"primaryKey"`
	Date         time.Time `json:"date" gorm:"uniqueIndex:idx_date_scope"`
	Scope        string    `json:"scope" gorm:"uniqueIndex:idx_date_scope"` // "global", "repo:{name}", "workflow:{name}"
	Repository   string    `json:"repository,omitempty"`
	WorkflowName string    `json:"workflow_name,omitempty"`
	
	// Metrics
	TotalRuns    int64     `json:"total_runs"`
	SuccessRuns  int64     `json:"success_runs"`
	FailedRuns   int64     `json:"failed_runs"`
	CancelledRuns int64    `json:"cancelled_runs"`
	TimedOutRuns int64     `json:"timed_out_runs"`
	SkippedRuns  int64     `json:"skipped_runs"`
	
	// Duration metrics (in seconds)
	TotalDuration int64     `json:"total_duration"`
	AvgDuration   float64   `json:"avg_duration"`
	MinDuration   int64     `json:"min_duration"`
	MaxDuration   int64     `json:"max_duration"`
	P50Duration   int64     `json:"p50_duration"`
	P90Duration   int64     `json:"p90_duration"`
	P95Duration   int64     `json:"p95_duration"`
	P99Duration   int64     `json:"p99_duration"`
	
	// Failure reasons
	FailureReasons map[string]int64 `json:"failure_reasons" gorm:"serializer:json;type:jsonb"`
	
	CollectedAt    time.Time `json:"collected_at"`
}

// FailureReason represents aggregated failure reasons
type FailureReason struct {
	ID            int64     `json:"id" gorm:"primaryKey"`
	Reason        string    `json:"reason" gorm:"index"`
	Repository    string    `json:"repository" gorm:"index"`
	WorkflowName  string    `json:"workflow_name" gorm:"index"`
	Count         int64     `json:"count"`
	LastOccurred  time.Time `json:"last_occurred"`
	CollectedAt   time.Time `json:"collected_at" gorm:"index"`
}

// Constants for status and conclusions
const (
	StatusQueued     = "queued"
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
	
	ConclusionSuccess         = "success"
	ConclusionFailure         = "failure"
	ConclusionCancelled       = "cancelled"
	ConclusionSkipped         = "skipped"
	ConclusionTimedOut        = "timed_out"
	ConclusionActionRequired  = "action_required"
	ConclusionNeutral         = "neutral"
	ConclusionStartupFailure  = "startup_failure"
	
	// Failure reasons
	FailureTimeout     = "timeout"
	FailureScriptError = "script_error"
	FailureInfraError  = "infrastructure_error"
	FailureDependency  = "dependency_failure"
	FailureConfigError = "configuration_error"
	FailureTestFailure = "test_failure"
	FailureBuildError  = "build_error"
	FailureLintError   = "lint_error"
	FailureUnknown     = "unknown"
)
