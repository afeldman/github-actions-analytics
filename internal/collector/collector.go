package collector

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/afeldman/github-actions-analytics/internal/config"
	"github.com/afeldman/github-actions-analytics/internal/storage"
	"github.com/afeldman/github-actions-analytics/pkg/github"
	"github.com/afeldman/github-actions-analytics/pkg/models"
	"github.com/sirupsen/logrus"
)

// Collector orchestrates the collection of GitHub Actions data
type Collector struct {
	config  *config.Config
	storage storage.Storage
	client  *github.Client
	logger  *logrus.Logger
	metrics *Metrics
}

// NewCollector creates a new collector instance
func NewCollector(cfg *config.Config, store storage.Storage, ghClient *github.Client) (*Collector, error) {
	logger := logrus.New()
	if cfg.Logging.Format == "json" {
		logger.SetFormatter(&logrus.JSONFormatter{})
	} else {
		logger.SetFormatter(&logrus.TextFormatter{
			FullTimestamp: true,
		})
	}

	level, err := logrus.ParseLevel(cfg.Logging.Level)
	if err != nil {
		level = logrus.InfoLevel
	}
	logger.SetLevel(level)

	metrics := NewMetrics()

	return &Collector{
		config:  cfg,
		storage: store,
		client:  ghClient,
		logger:  logger,
		metrics: metrics,
	}, nil
}

// Run executes a single collection cycle
func (c *Collector) Run(ctx context.Context) error {
	c.logger.Info("Starting GitHub Actions data collection")

	startTime := time.Now()
	c.metrics.CollectionStarted()

	// Step 1: Collect repositories
	if err := c.collectRepositories(ctx); err != nil {
		c.metrics.CollectionFailed("repositories")
		return fmt.Errorf("failed to collect repositories: %w", err)
	}

	// Step 2: Collect workflow runs for each repository
	if err := c.collectWorkflowRuns(ctx); err != nil {
		c.metrics.CollectionFailed("workflow_runs")
		return fmt.Errorf("failed to collect workflow runs: %w", err)
	}

	// Step 3: Calculate daily statistics
	if err := c.calculateDailyStats(ctx); err != nil {
		c.logger.WithError(err).Warn("Failed to calculate daily stats")
		// Don't fail the entire run for stats calculation errors
	}

	// Step 4: Clean up old data
	if err := c.cleanupOldData(ctx); err != nil {
		c.logger.WithError(err).Warn("Failed to clean up old data")
	}

	// Step 5: Refresh materialized views
	if err := c.storage.RefreshMaterializedViews(ctx); err != nil {
		c.logger.WithError(err).Warn("Failed to refresh materialized views")
	}

	duration := time.Since(startTime)
	c.metrics.CollectionCompleted(duration)
	c.logger.WithField("duration", duration).Info("Collection completed successfully")

	return nil
}

// collectRepositories collects all repositories in the organization
func (c *Collector) collectRepositories(ctx context.Context) error {
	c.logger.Info("Collecting repositories")

	repos, err := c.client.ListRepositories(ctx)
	if err != nil {
		return fmt.Errorf("failed to list repositories: %w", err)
	}

	c.logger.WithField("count", len(repos)).Info("Found repositories")

	// Process repositories in batches
	batchSize := 10
	for i := 0; i < len(repos); i += batchSize {
		end := i + batchSize
		if end > len(repos) {
			end = len(repos)
		}

		batch := repos[i:end]
		if err := c.processRepositoryBatch(ctx, batch); err != nil {
			c.logger.WithError(err).Warn("Failed to process repository batch")
			// Continue with next batch
		}

		// Rate limiting between batches
		time.Sleep(100 * time.Millisecond)
	}

	c.metrics.RepositoriesCollected(len(repos))
	return nil
}

// processRepositoryBatch processes a batch of repositories
func (c *Collector) processRepositoryBatch(ctx context.Context, repos []*github.Repository) error {
	for _, repo := range repos {
		// Skip archived repositories if configured
		if repo.GetArchived() && c.config.Collector.SkipArchived {
			continue
		}

		// Convert to our model
		repoModel := github.ConvertToRepository(repo)
		if repoModel == nil {
			continue
		}

		// Update last sync time
		repoModel.LastSyncAt = time.Now()

		// Store in database
		if err := c.storage.UpsertRepository(ctx, repoModel); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.GetFullName(),
				"error":      err,
			}).Error("Failed to upsert repository")
			return err
		}

		// Collect workflow definitions
		if err := c.collectWorkflows(ctx, repoModel); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.GetFullName(),
				"error":      err,
			}).Warn("Failed to collect workflows")
		}

		c.metrics.RepositoryProcessed()
	}

	return nil
}

// collectWorkflows collects workflow definitions for a repository
func (c *Collector) collectWorkflows(ctx context.Context, repo *models.Repository) error {
	if !c.config.Collector.CollectWorkflows {
		return nil
	}

	workflows, err := c.client.ListWorkflows(ctx, repo.Owner, repo.Name)
	if err != nil {
		return fmt.Errorf("failed to list workflows: %w", err)
	}

	for _, ghWorkflow := range workflows {
		wf := github.ConvertToWorkflow(ghWorkflow, repo.RepositoryID, repo.FullName)
		if wf == nil {
			continue
		}
		if err := c.storage.UpsertWorkflow(ctx, wf); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository":  repo.FullName,
				"workflow_id": ghWorkflow.GetID(),
				"error":       err,
			}).Warn("Failed to upsert workflow")
		}
	}

	return nil
}

// collectWorkflowRuns collects workflow runs for all repositories
func (c *Collector) collectWorkflowRuns(ctx context.Context) error {
	c.logger.Info("Collecting workflow runs")

	// Get repositories from database
	repos, err := c.storage.ListRepositories(ctx, c.config.Collector.MaxReposPerRun, 0)
	if err != nil {
		return fmt.Errorf("failed to list repositories from database: %w", err)
	}

	c.logger.WithField("count", len(repos)).Info("Processing repositories for workflow runs")

	// Use worker pool for parallel processing
	var wg sync.WaitGroup
	workChan := make(chan *models.Repository, len(repos))
	errorChan := make(chan error, len(repos))

	// Start workers
	for i := 0; i < c.config.Collector.Workers; i++ {
		wg.Add(1)
		go c.workflowRunWorker(ctx, &wg, workChan, errorChan)
	}

	// Send work to workers
	for _, repo := range repos {
		workChan <- repo
	}
	close(workChan)

	// Wait for all workers to complete
	wg.Wait()
	close(errorChan)

	// Check for errors
	var errors []error
	for err := range errorChan {
		errors = append(errors, err)
	}

	if len(errors) > 0 {
		return fmt.Errorf("encountered %d errors during workflow run collection", len(errors))
	}

	return nil
}

// workflowRunWorker processes workflow runs for repositories
func (c *Collector) workflowRunWorker(ctx context.Context, wg *sync.WaitGroup, workChan <-chan *models.Repository, errorChan chan<- error) {
	defer wg.Done()

	for repo := range workChan {
		if err := c.collectRepositoryWorkflowRuns(ctx, repo); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.FullName,
				"error":      err,
			}).Error("Failed to collect workflow runs for repository")
			errorChan <- err
		}
	}
}

// collectRepositoryWorkflowRuns collects workflow runs for a specific repository
func (c *Collector) collectRepositoryWorkflowRuns(ctx context.Context, repo *models.Repository) error {
	// Calculate lookback period
	lookbackDays := c.config.Collector.InitialLookbackDays
	if !repo.LastSyncAt.IsZero() {
		// If we've synced before, only look back 1 day
		lookbackDays = 1
	}

	since := time.Now().AddDate(0, 0, -lookbackDays)

	c.logger.WithFields(logrus.Fields{
		"repository": repo.FullName,
		"since":      since,
	}).Debug("Collecting workflow runs")

	// Get workflow runs from GitHub
	runs, err := c.client.ListWorkflowRuns(ctx, repo.Owner, repo.Name, since)
	if err != nil {
		return fmt.Errorf("failed to list workflow runs: %w", err)
	}

	// Limit number of runs if configured
	if c.config.Collector.MaxRunsPerRepo > 0 && len(runs) > c.config.Collector.MaxRunsPerRepo {
		runs = runs[:c.config.Collector.MaxRunsPerRepo]
	}

	c.logger.WithFields(logrus.Fields{
		"repository": repo.FullName,
		"count":      len(runs),
	}).Debug("Processing workflow runs")

	// Process each run
	for _, run := range runs {
		if err := c.processWorkflowRun(ctx, run, repo); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.FullName,
				"run_id":     run.GetID(),
				"error":      err,
			}).Warn("Failed to process workflow run")
			// Continue with next run
		}

		// Rate limiting between runs
		time.Sleep(50 * time.Millisecond)
	}

	// Update repository sync time
	repo.LastSyncAt = time.Now()
	if err := c.storage.UpsertRepository(ctx, repo); err != nil {
		c.logger.WithFields(logrus.Fields{
			"repository": repo.FullName,
			"error":      err,
		}).Warn("Failed to update repository sync time")
	}

	c.metrics.WorkflowRunsCollected(len(runs))
	return nil
}

// processWorkflowRun processes a single workflow run
func (c *Collector) processWorkflowRun(ctx context.Context, ghRun *github.WorkflowRun, repo *models.Repository) error {
	// Extract failure reason if run failed
	var failureReason, failureStep string
	if ghRun.GetConclusion() == "failure" && c.config.Collector.CollectJobDetails {
		failureReason, failureStep = c.analyzeFailure(ctx, ghRun, repo)
	}

	// Convert to our model
	run := github.ConvertToWorkflowRun(ghRun, failureReason, failureStep)
	if run == nil {
		return fmt.Errorf("failed to convert workflow run")
	}

	// Store workflow run
	if err := c.storage.UpsertWorkflowRun(ctx, run); err != nil {
		return fmt.Errorf("failed to upsert workflow run: %w", err)
	}

	// Track failure reasons for analytics
	if failureReason != "" && failureReason != models.FailureUnknown {
		fr := &models.FailureReason{
			Reason:       failureReason,
			Repository:   repo.FullName,
			WorkflowName: ghRun.GetName(),
			LastOccurred: ghRun.GetCreatedAt().Time,
			CollectedAt:  time.Now(),
		}
		if err := c.storage.UpsertFailureReason(ctx, fr); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.FullName,
				"reason":     failureReason,
				"error":      err,
			}).Warn("Failed to upsert failure reason")
		}
	}

	// Collect job details if configured
	if c.config.Collector.CollectJobDetails {
		if err := c.collectWorkflowRunJobs(ctx, ghRun, repo); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.FullName,
				"run_id":     ghRun.GetID(),
				"error":      err,
			}).Warn("Failed to collect job details")
		}
	}

	c.metrics.WorkflowRunProcessed()
	return nil
}

// analyzeFailure analyzes a failed workflow run to determine failure reason
func (c *Collector) analyzeFailure(ctx context.Context, ghRun *github.WorkflowRun, repo *models.Repository) (string, string) {
	// Try to get job details for failure analysis
	jobs, err := c.client.ListWorkflowRunJobs(ctx, repo.Owner, repo.Name, ghRun.GetID())
	if err != nil {
		c.logger.WithFields(logrus.Fields{
			"repository": repo.FullName,
			"run_id":     ghRun.GetID(),
			"error":      err,
		}).Debug("Failed to get jobs for failure analysis")
		return "unknown", ""
	}

	// Look for failed jobs
	for _, job := range jobs {
		if job.GetConclusion() == "failure" {
			// Analyze job steps to determine failure reason
			for _, step := range job.Steps {
				if step.GetConclusion() == "failure" {
					// Simple heuristic: check step name for common failure patterns
					stepName := step.GetName()
					failureReason := c.classifyFailureReason(stepName)
					return failureReason, stepName
				}
			}
		}
	}

	return "unknown", ""
}

// classifyFailureReason classifies failure reason based on step name
func (c *Collector) classifyFailureReason(stepName string) string {
	lower := strings.ToLower(stepName)
	switch {
	case strings.Contains(lower, "test"):
		return models.FailureTestFailure
	case strings.Contains(lower, "build") || strings.Contains(lower, "compile"):
		return models.FailureBuildError
	case strings.Contains(lower, "lint") || strings.Contains(lower, "format"):
		return models.FailureLintError
	case strings.Contains(lower, "deploy") || strings.Contains(lower, "release"):
		return models.FailureDependency
	case strings.Contains(lower, "timeout"):
		return models.FailureTimeout
	default:
		return models.FailureUnknown
	}
}

// collectWorkflowRunJobs collects jobs for a workflow run
func (c *Collector) collectWorkflowRunJobs(ctx context.Context, ghRun *github.WorkflowRun, repo *models.Repository) error {
	jobs, err := c.client.ListWorkflowRunJobs(ctx, repo.Owner, repo.Name, ghRun.GetID())
	if err != nil {
		return fmt.Errorf("failed to list workflow run jobs: %w", err)
	}

	for _, job := range jobs {
		jobModel := github.ConvertToWorkflowJob(job, ghRun.GetID())
		if jobModel == nil {
			continue
		}

		// Set workflow run ID (we need to get it from database)
		// For now, we'll store with run_id only
		if err := c.storage.UpsertWorkflowJob(ctx, jobModel); err != nil {
			c.logger.WithFields(logrus.Fields{
				"repository": repo.FullName,
				"run_id":     ghRun.GetID(),
				"job_id":     job.GetID(),
				"error":      err,
			}).Warn("Failed to upsert workflow job")
			// Continue with next job
		}

		c.metrics.WorkflowJobProcessed()
	}

	return nil
}

// calculateDailyStats calculates daily statistics
func (c *Collector) calculateDailyStats(ctx context.Context) error {
	c.logger.Info("Calculating daily statistics")

	// Calculate for yesterday (most complete day)
	yesterday := time.Now().AddDate(0, 0, -1).Truncate(24 * time.Hour)

	if err := c.storage.CalculateDailyStats(ctx, yesterday); err != nil {
		return fmt.Errorf("failed to calculate daily stats: %w", err)
	}

	c.logger.WithField("date", yesterday.Format("2006-01-02")).Info("Daily statistics calculated")
	return nil
}

// cleanupOldData removes data older than retention period
func (c *Collector) cleanupOldData(ctx context.Context) error {
	c.logger.Info("Cleaning up old data")

	retentionDate := time.Now().AddDate(0, 0, -c.config.Collector.RetentionDays)

	rowsAffected, err := c.storage.DeleteOldRuns(ctx, retentionDate)
	if err != nil {
		return fmt.Errorf("failed to delete old runs: %w", err)
	}

	c.logger.WithFields(logrus.Fields{
		"retention_date": retentionDate,
		"rows_affected":  rowsAffected,
	}).Info("Old data cleanup completed")

	c.metrics.DataCleanedUp(rowsAffected)
	return nil
}

// GetMetrics returns the collector metrics
func (c *Collector) GetMetrics() *Metrics {
	return c.metrics
}

// Logger returns the collector logger
func (c *Collector) Logger() *logrus.Logger {
	return c.logger
}
