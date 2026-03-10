package storage

import (
	"context"
	"fmt"
	"time"

	"github.com/afeldman/github-actions-analytics/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

// Storage defines the interface for data storage operations
type Storage interface {
	// Repository operations
	UpsertRepository(ctx context.Context, repo *models.Repository) error
	GetRepository(ctx context.Context, repoID int64) (*models.Repository, error)
	ListRepositories(ctx context.Context, limit, offset int) ([]*models.Repository, error)
	CountRepositories(ctx context.Context) (int64, error)
	UpdateRepositoryStats(ctx context.Context, repoID int64, stats *models.Repository) error

	// Workflow operations
	UpsertWorkflow(ctx context.Context, workflow *models.Workflow) error
	GetWorkflow(ctx context.Context, workflowID int64, repoID int64) (*models.Workflow, error)
	ListWorkflows(ctx context.Context, repository string, limit, offset int) ([]*models.Workflow, error)
	UpdateWorkflowStats(ctx context.Context, workflowID int64, repoID int64, stats *models.Workflow) error

	// WorkflowRun operations
	UpsertWorkflowRun(ctx context.Context, run *models.WorkflowRun) error
	GetWorkflowRun(ctx context.Context, runID int64, repoID int64) (*models.WorkflowRun, error)
	ListWorkflowRuns(ctx context.Context, filter WorkflowRunFilter) ([]*models.WorkflowRun, error)
	CountWorkflowRuns(ctx context.Context, filter WorkflowRunFilter) (int64, error)
	DeleteOldRuns(ctx context.Context, before time.Time) (int64, error)

	// WorkflowJob operations
	UpsertWorkflowJob(ctx context.Context, job *models.WorkflowJob) error
	GetWorkflowJob(ctx context.Context, jobID int64, runID int64) (*models.WorkflowJob, error)
	ListWorkflowJobs(ctx context.Context, runID int64) ([]*models.WorkflowJob, error)

	// DailyStats operations
	UpsertDailyStats(ctx context.Context, stats *models.DailyStats) error
	GetDailyStats(ctx context.Context, date time.Time, scope string) (*models.DailyStats, error)
	ListDailyStats(ctx context.Context, filter DailyStatsFilter) ([]*models.DailyStats, error)

	// FailureReason operations
	UpsertFailureReason(ctx context.Context, reason *models.FailureReason) error
	GetFailureReasons(ctx context.Context, filter FailureReasonFilter) ([]*models.FailureReason, error)

	// Aggregation operations
	CalculateDailyStats(ctx context.Context, date time.Time) error
	RefreshMaterializedViews(ctx context.Context) error

	// Migration operations
	Migrate(ctx context.Context) error
	Close() error
}

// WorkflowRunFilter defines filtering options for workflow runs
type WorkflowRunFilter struct {
	Repository   string
	WorkflowName string
	Status       string
	Conclusion   string
	Branch       string
	Event        string
	FromDate     time.Time
	ToDate       time.Time
	Limit        int
	Offset       int
	OrderBy      string // "created_at", "updated_at", "run_duration"
	OrderDesc    bool
}

// DailyStatsFilter defines filtering options for daily statistics
type DailyStatsFilter struct {
	FromDate     time.Time
	ToDate       time.Time
	Scope        string
	Repository   string
	WorkflowName string
	Limit        int
	Offset       int
}

// FailureReasonFilter defines filtering options for failure reasons
type FailureReasonFilter struct {
	Repository   string
	WorkflowName string
	Reason       string
	FromDate     time.Time
	ToDate       time.Time
	Limit        int
	Offset       int
}

// PostgreSQLStorage implements Storage interface using PostgreSQL
type PostgreSQLStorage struct {
	db *gorm.DB
}

// NewPostgreSQLStorage creates a new PostgreSQL storage instance
func NewPostgreSQLStorage(dsn string) (*PostgreSQLStorage, error) {
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		return nil, err
	}

	return &PostgreSQLStorage{db: db}, nil
}

// Migrate runs database migrations
func (s *PostgreSQLStorage) Migrate(ctx context.Context) error {
	for _, migration := range models.SQLMigration {
		if err := s.db.Exec(migration).Error; err != nil {
			return fmt.Errorf("failed to run migration: %w", err)
		}
	}
	return nil
}

// ── Repository operations ────────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertRepository(ctx context.Context, repo *models.Repository) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "repository_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"name", "full_name", "owner", "private", "description", "language",
			"default_branch", "created_at", "updated_at", "pushed_at", "size",
			"stars", "forks", "archived", "disabled", "last_sync_at", "collected_at",
		}),
	}).Create(repo).Error
}

func (s *PostgreSQLStorage) GetRepository(ctx context.Context, repoID int64) (*models.Repository, error) {
	var repo models.Repository
	err := s.db.WithContext(ctx).Where("repository_id = ?", repoID).First(&repo).Error
	if err != nil {
		return nil, err
	}
	return &repo, nil
}

func (s *PostgreSQLStorage) ListRepositories(ctx context.Context, limit, offset int) ([]*models.Repository, error) {
	var repos []*models.Repository
	err := s.db.WithContext(ctx).
		Order("full_name ASC").
		Limit(limit).
		Offset(offset).
		Find(&repos).Error
	return repos, err
}

func (s *PostgreSQLStorage) CountRepositories(ctx context.Context) (int64, error) {
	var count int64
	err := s.db.WithContext(ctx).Model(&models.Repository{}).Count(&count).Error
	return count, err
}

func (s *PostgreSQLStorage) UpdateRepositoryStats(ctx context.Context, repoID int64, stats *models.Repository) error {
	return s.db.WithContext(ctx).Model(&models.Repository{}).
		Where("repository_id = ?", repoID).
		Updates(map[string]interface{}{
			"total_runs":     stats.TotalRuns,
			"success_runs":   stats.SuccessRuns,
			"failed_runs":    stats.FailedRuns,
			"cancelled_runs": stats.CancelledRuns,
			"avg_duration":   stats.AvgDuration,
			"last_sync_at":   stats.LastSyncAt,
		}).Error
}

// ── Workflow operations ──────────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertWorkflow(ctx context.Context, workflow *models.Workflow) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "workflow_id"}, {Name: "repository_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"repository", "name", "path", "state", "created_at", "updated_at", "collected_at",
		}),
	}).Create(workflow).Error
}

func (s *PostgreSQLStorage) GetWorkflow(ctx context.Context, workflowID int64, repoID int64) (*models.Workflow, error) {
	var workflow models.Workflow
	err := s.db.WithContext(ctx).
		Where("workflow_id = ? AND repository_id = ?", workflowID, repoID).
		First(&workflow).Error
	if err != nil {
		return nil, err
	}
	return &workflow, nil
}

func (s *PostgreSQLStorage) ListWorkflows(ctx context.Context, repository string, limit, offset int) ([]*models.Workflow, error) {
	query := s.db.WithContext(ctx).Model(&models.Workflow{})
	if repository != "" {
		query = query.Where("repository = ?", repository)
	}
	var workflows []*models.Workflow
	err := query.Order("name ASC").Limit(limit).Offset(offset).Find(&workflows).Error
	return workflows, err
}

func (s *PostgreSQLStorage) UpdateWorkflowStats(ctx context.Context, workflowID int64, repoID int64, stats *models.Workflow) error {
	return s.db.WithContext(ctx).Model(&models.Workflow{}).
		Where("workflow_id = ? AND repository_id = ?", workflowID, repoID).
		Updates(map[string]interface{}{
			"total_runs":     stats.TotalRuns,
			"success_runs":   stats.SuccessRuns,
			"failed_runs":    stats.FailedRuns,
			"cancelled_runs": stats.CancelledRuns,
			"avg_duration":   stats.AvgDuration,
			"last_run_at":    stats.LastRunAt,
		}).Error
}

// ── WorkflowRun operations ───────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertWorkflowRun(ctx context.Context, run *models.WorkflowRun) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "run_id"}, {Name: "repository_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"workflow_id", "workflow_name", "head_branch", "head_sha", "run_number",
			"event", "status", "conclusion", "created_at", "updated_at", "run_started_at",
			"run_attempt", "run_duration", "html_url", "jobs_url", "logs_url",
			"failure_reason", "failure_step", "collected_at", "processed_at",
		}),
	}).Create(run).Error
}

func (s *PostgreSQLStorage) GetWorkflowRun(ctx context.Context, runID int64, repoID int64) (*models.WorkflowRun, error) {
	var run models.WorkflowRun
	err := s.db.WithContext(ctx).
		Where("run_id = ? AND repository_id = ?", runID, repoID).
		First(&run).Error
	if err != nil {
		return nil, err
	}
	return &run, nil
}

func (s *PostgreSQLStorage) ListWorkflowRuns(ctx context.Context, filter WorkflowRunFilter) ([]*models.WorkflowRun, error) {
	query := s.db.WithContext(ctx).Model(&models.WorkflowRun{})
	query = applyWorkflowRunFilter(query, filter)

	orderBy := filter.OrderBy
	if orderBy == "" {
		orderBy = "created_at"
	}
	if filter.OrderDesc {
		orderBy += " DESC"
	}
	query = query.Order(orderBy)

	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	var runs []*models.WorkflowRun
	err := query.Find(&runs).Error
	return runs, err
}

func (s *PostgreSQLStorage) CountWorkflowRuns(ctx context.Context, filter WorkflowRunFilter) (int64, error) {
	query := s.db.WithContext(ctx).Model(&models.WorkflowRun{})
	query = applyWorkflowRunFilter(query, filter)
	var count int64
	err := query.Count(&count).Error
	return count, err
}

func applyWorkflowRunFilter(query *gorm.DB, filter WorkflowRunFilter) *gorm.DB {
	if filter.Repository != "" {
		query = query.Where("repository = ?", filter.Repository)
	}
	if filter.WorkflowName != "" {
		query = query.Where("workflow_name = ?", filter.WorkflowName)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.Conclusion != "" {
		query = query.Where("conclusion = ?", filter.Conclusion)
	}
	if filter.Branch != "" {
		query = query.Where("head_branch = ?", filter.Branch)
	}
	if filter.Event != "" {
		query = query.Where("event = ?", filter.Event)
	}
	if !filter.FromDate.IsZero() {
		query = query.Where("created_at >= ?", filter.FromDate)
	}
	if !filter.ToDate.IsZero() {
		query = query.Where("created_at <= ?", filter.ToDate)
	}
	return query
}

func (s *PostgreSQLStorage) DeleteOldRuns(ctx context.Context, before time.Time) (int64, error) {
	result := s.db.WithContext(ctx).
		Where("created_at < ?", before).
		Delete(&models.WorkflowRun{})
	return result.RowsAffected, result.Error
}

// ── WorkflowJob operations ───────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertWorkflowJob(ctx context.Context, job *models.WorkflowJob) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "job_id"}, {Name: "run_id"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"workflow_run_id", "name", "status", "conclusion", "started_at", "completed_at",
			"job_duration", "runner_name", "runner_group", "steps", "failure_reason", "collected_at",
		}),
	}).Create(job).Error
}

func (s *PostgreSQLStorage) GetWorkflowJob(ctx context.Context, jobID int64, runID int64) (*models.WorkflowJob, error) {
	var job models.WorkflowJob
	err := s.db.WithContext(ctx).
		Where("job_id = ? AND run_id = ?", jobID, runID).
		First(&job).Error
	if err != nil {
		return nil, err
	}
	return &job, nil
}

func (s *PostgreSQLStorage) ListWorkflowJobs(ctx context.Context, runID int64) ([]*models.WorkflowJob, error) {
	var jobs []*models.WorkflowJob
	err := s.db.WithContext(ctx).
		Where("run_id = ?", runID).
		Order("started_at ASC").
		Find(&jobs).Error
	return jobs, err
}

// ── DailyStats operations ────────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertDailyStats(ctx context.Context, stats *models.DailyStats) error {
	return s.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "date"}, {Name: "scope"}},
		DoUpdates: clause.AssignmentColumns([]string{
			"repository", "workflow_name", "total_runs", "success_runs", "failed_runs",
			"cancelled_runs", "timed_out_runs", "skipped_runs", "total_duration",
			"avg_duration", "min_duration", "max_duration", "p50_duration",
			"p90_duration", "p95_duration", "p99_duration", "failure_reasons",
			"collected_at",
		}),
	}).Create(stats).Error
}

func (s *PostgreSQLStorage) GetDailyStats(ctx context.Context, date time.Time, scope string) (*models.DailyStats, error) {
	var stats models.DailyStats
	err := s.db.WithContext(ctx).
		Where("date = ? AND scope = ?", date.Format("2006-01-02"), scope).
		First(&stats).Error
	if err != nil {
		return nil, err
	}
	return &stats, nil
}

func (s *PostgreSQLStorage) ListDailyStats(ctx context.Context, filter DailyStatsFilter) ([]*models.DailyStats, error) {
	query := s.db.WithContext(ctx).Model(&models.DailyStats{})

	if !filter.FromDate.IsZero() {
		query = query.Where("date >= ?", filter.FromDate.Format("2006-01-02"))
	}
	if !filter.ToDate.IsZero() {
		query = query.Where("date <= ?", filter.ToDate.Format("2006-01-02"))
	}
	if filter.Scope != "" {
		query = query.Where("scope = ?", filter.Scope)
	}
	if filter.Repository != "" {
		query = query.Where("repository = ?", filter.Repository)
	}
	if filter.WorkflowName != "" {
		query = query.Where("workflow_name = ?", filter.WorkflowName)
	}

	query = query.Order("date DESC")
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	var stats []*models.DailyStats
	err := query.Find(&stats).Error
	return stats, err
}

// ── FailureReason operations ─────────────────────────────────────────────────

func (s *PostgreSQLStorage) UpsertFailureReason(ctx context.Context, reason *models.FailureReason) error {
	// Use raw SQL to increment count on conflict
	return s.db.WithContext(ctx).Exec(`
		INSERT INTO failure_reasons (reason, repository, workflow_name, count, last_occurred, collected_at)
		VALUES (?, ?, ?, 1, ?, NOW())
		ON CONFLICT DO NOTHING`,
		reason.Reason, reason.Repository, reason.WorkflowName, reason.LastOccurred,
	).Error
}

func (s *PostgreSQLStorage) GetFailureReasons(ctx context.Context, filter FailureReasonFilter) ([]*models.FailureReason, error) {
	query := s.db.WithContext(ctx).Model(&models.FailureReason{})

	if filter.Repository != "" {
		query = query.Where("repository = ?", filter.Repository)
	}
	if filter.WorkflowName != "" {
		query = query.Where("workflow_name = ?", filter.WorkflowName)
	}
	if filter.Reason != "" {
		query = query.Where("reason = ?", filter.Reason)
	}
	if !filter.FromDate.IsZero() {
		query = query.Where("last_occurred >= ?", filter.FromDate)
	}
	if !filter.ToDate.IsZero() {
		query = query.Where("last_occurred <= ?", filter.ToDate)
	}

	query = query.Order("count DESC")
	if filter.Limit > 0 {
		query = query.Limit(filter.Limit)
	}
	if filter.Offset > 0 {
		query = query.Offset(filter.Offset)
	}

	var reasons []*models.FailureReason
	err := query.Find(&reasons).Error
	return reasons, err
}

// ── Aggregation operations ───────────────────────────────────────────────────

// CalculateDailyStats calculates and stores daily statistics for a specific date
func (s *PostgreSQLStorage) CalculateDailyStats(ctx context.Context, date time.Time) error {
	globalStats, err := s.calculateGlobalDailyStats(ctx, date)
	if err != nil {
		return fmt.Errorf("global stats: %w", err)
	}
	if err := s.UpsertDailyStats(ctx, globalStats); err != nil {
		return fmt.Errorf("upserting global stats: %w", err)
	}

	repos, err := s.ListRepositories(ctx, 1000, 0)
	if err != nil {
		return fmt.Errorf("listing repositories: %w", err)
	}

	for _, repo := range repos {
		repoStats, err := s.calculateRepositoryDailyStats(ctx, date, repo.FullName)
		if err != nil || repoStats == nil {
			continue
		}
		_ = s.UpsertDailyStats(ctx, repoStats)
	}

	return nil
}

type dailyAggResult struct {
	TotalRuns     int64   `gorm:"column:total_runs"`
	SuccessRuns   int64   `gorm:"column:success_runs"`
	FailedRuns    int64   `gorm:"column:failed_runs"`
	CancelledRuns int64   `gorm:"column:cancelled_runs"`
	TimedOutRuns  int64   `gorm:"column:timed_out_runs"`
	SkippedRuns   int64   `gorm:"column:skipped_runs"`
	TotalDuration int64   `gorm:"column:total_duration"`
	AvgDuration   float64 `gorm:"column:avg_duration"`
	MinDuration   int64   `gorm:"column:min_duration"`
	MaxDuration   int64   `gorm:"column:max_duration"`
	P50Duration   int64   `gorm:"column:p50_duration"`
	P90Duration   int64   `gorm:"column:p90_duration"`
	P95Duration   int64   `gorm:"column:p95_duration"`
	P99Duration   int64   `gorm:"column:p99_duration"`
}

func (s *PostgreSQLStorage) calculateGlobalDailyStats(ctx context.Context, date time.Time) (*models.DailyStats, error) {
	dateStr := date.Format("2006-01-02")
	var result dailyAggResult

	err := s.db.WithContext(ctx).Raw(`
		SELECT
			COUNT(*) as total_runs,
			COUNT(CASE WHEN conclusion = 'success' THEN 1 END) as success_runs,
			COUNT(CASE WHEN conclusion = 'failure' THEN 1 END) as failed_runs,
			COUNT(CASE WHEN conclusion = 'cancelled' THEN 1 END) as cancelled_runs,
			COUNT(CASE WHEN conclusion = 'timed_out' THEN 1 END) as timed_out_runs,
			COUNT(CASE WHEN conclusion = 'skipped' THEN 1 END) as skipped_runs,
			COALESCE(SUM(run_duration), 0) as total_duration,
			COALESCE(AVG(run_duration), 0) as avg_duration,
			COALESCE(MIN(run_duration), 0) as min_duration,
			COALESCE(MAX(run_duration), 0) as max_duration,
			COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p50_duration,
			COALESCE(PERCENTILE_CONT(0.9) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p90_duration,
			COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p95_duration,
			COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p99_duration
		FROM workflow_runs
		WHERE DATE(created_at) = ? AND status = 'completed'
	`, dateStr).Scan(&result).Error
	if err != nil {
		return nil, err
	}

	stats := &models.DailyStats{
		Date:          date,
		Scope:         "global",
		TotalRuns:     result.TotalRuns,
		SuccessRuns:   result.SuccessRuns,
		FailedRuns:    result.FailedRuns,
		CancelledRuns: result.CancelledRuns,
		TimedOutRuns:  result.TimedOutRuns,
		SkippedRuns:   result.SkippedRuns,
		TotalDuration: result.TotalDuration,
		AvgDuration:   result.AvgDuration,
		MinDuration:   result.MinDuration,
		MaxDuration:   result.MaxDuration,
		P50Duration:   result.P50Duration,
		P90Duration:   result.P90Duration,
		P95Duration:   result.P95Duration,
		P99Duration:   result.P99Duration,
		CollectedAt:   time.Now(),
	}

	stats.FailureReasons = s.aggregateFailureReasons(ctx, dateStr, "")
	return stats, nil
}

func (s *PostgreSQLStorage) calculateRepositoryDailyStats(ctx context.Context, date time.Time, repository string) (*models.DailyStats, error) {
	dateStr := date.Format("2006-01-02")
	var result dailyAggResult

	err := s.db.WithContext(ctx).Raw(`
		SELECT
			COUNT(*) as total_runs,
			COUNT(CASE WHEN conclusion = 'success' THEN 1 END) as success_runs,
			COUNT(CASE WHEN conclusion = 'failure' THEN 1 END) as failed_runs,
			COUNT(CASE WHEN conclusion = 'cancelled' THEN 1 END) as cancelled_runs,
			COUNT(CASE WHEN conclusion = 'timed_out' THEN 1 END) as timed_out_runs,
			COUNT(CASE WHEN conclusion = 'skipped' THEN 1 END) as skipped_runs,
			COALESCE(SUM(run_duration), 0) as total_duration,
			COALESCE(AVG(run_duration), 0) as avg_duration,
			COALESCE(MIN(run_duration), 0) as min_duration,
			COALESCE(MAX(run_duration), 0) as max_duration,
			COALESCE(PERCENTILE_CONT(0.5) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p50_duration,
			COALESCE(PERCENTILE_CONT(0.9) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p90_duration,
			COALESCE(PERCENTILE_CONT(0.95) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p95_duration,
			COALESCE(PERCENTILE_CONT(0.99) WITHIN GROUP (ORDER BY run_duration), 0)::BIGINT as p99_duration
		FROM workflow_runs
		WHERE DATE(created_at) = ? AND status = 'completed' AND repository = ?
	`, dateStr, repository).Scan(&result).Error
	if err != nil {
		return nil, err
	}

	if result.TotalRuns == 0 {
		return nil, nil
	}

	stats := &models.DailyStats{
		Date:          date,
		Scope:         fmt.Sprintf("repo:%s", repository),
		Repository:    repository,
		TotalRuns:     result.TotalRuns,
		SuccessRuns:   result.SuccessRuns,
		FailedRuns:    result.FailedRuns,
		CancelledRuns: result.CancelledRuns,
		TimedOutRuns:  result.TimedOutRuns,
		SkippedRuns:   result.SkippedRuns,
		TotalDuration: result.TotalDuration,
		AvgDuration:   result.AvgDuration,
		MinDuration:   result.MinDuration,
		MaxDuration:   result.MaxDuration,
		P50Duration:   result.P50Duration,
		P90Duration:   result.P90Duration,
		P95Duration:   result.P95Duration,
		P99Duration:   result.P99Duration,
		CollectedAt:   time.Now(),
	}

	stats.FailureReasons = s.aggregateFailureReasons(ctx, dateStr, repository)
	return stats, nil
}

// aggregateFailureReasons returns a failure-reason count map for the given date/repo
func (s *PostgreSQLStorage) aggregateFailureReasons(ctx context.Context, dateStr, repository string) map[string]int64 {
	type row struct {
		Reason string `gorm:"column:reason"`
		Count  int64  `gorm:"column:count"`
	}

	query := s.db.WithContext(ctx).Raw(`
		SELECT failure_reason as reason, COUNT(*) as count
		FROM workflow_runs
		WHERE DATE(created_at) = ?
		  AND status = 'completed'
		  AND conclusion = 'failure'
		  AND failure_reason IS NOT NULL
		  AND failure_reason != ''
	`, dateStr)

	if repository != "" {
		query = s.db.WithContext(ctx).Raw(`
			SELECT failure_reason as reason, COUNT(*) as count
			FROM workflow_runs
			WHERE DATE(created_at) = ?
			  AND status = 'completed'
			  AND conclusion = 'failure'
			  AND failure_reason IS NOT NULL
			  AND failure_reason != ''
			  AND repository = ?
			GROUP BY failure_reason
		`, dateStr, repository)
	} else {
		query = s.db.WithContext(ctx).Raw(`
			SELECT failure_reason as reason, COUNT(*) as count
			FROM workflow_runs
			WHERE DATE(created_at) = ?
			  AND status = 'completed'
			  AND conclusion = 'failure'
			  AND failure_reason IS NOT NULL
			  AND failure_reason != ''
			GROUP BY failure_reason
		`, dateStr)
	}

	var rows []row
	if err := query.Scan(&rows).Error; err != nil || len(rows) == 0 {
		return nil
	}

	result := make(map[string]int64, len(rows))
	for _, r := range rows {
		result[r.Reason] = r.Count
	}
	return result
}

// RefreshMaterializedViews refreshes materialized views
func (s *PostgreSQLStorage) RefreshMaterializedViews(ctx context.Context) error {
	return s.db.WithContext(ctx).Exec("REFRESH MATERIALIZED VIEW CONCURRENTLY overview_stats").Error
}

// Close closes the database connection
func (s *PostgreSQLStorage) Close() error {
	db, err := s.db.DB()
	if err != nil {
		return err
	}
	return db.Close()
}
