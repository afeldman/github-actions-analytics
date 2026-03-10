package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/go-github/v58/github"
	"github.com/gregjones/httpcache"
	"golang.org/x/time/rate"

	"github.com/afeldman/github-actions-analytics/pkg/models"
)

// Re-export go-github types so callers only need to import this package
type (
	Repository   = github.Repository
	WorkflowRun  = github.WorkflowRun
	WorkflowJob  = github.WorkflowJob
	Workflow     = github.Workflow
)

// Client wraps the GitHub client with rate limiting and caching
type Client struct {
	*github.Client
	limiter *rate.Limiter
	cache   httpcache.Cache
	orgName string
}

// Config holds GitHub client configuration
type Config struct {
	Token           string
	Organization    string
	BaseURL         string // For GitHub Enterprise
	UploadURL       string // For GitHub Enterprise
	RequestsPerHour int
	CacheTTL        time.Duration
}

// NewClient creates a new GitHub API client with rate limiting and caching
func NewClient(config Config) (*Client, error) {
	// Create HTTP client with caching
	transport := httpcache.NewMemoryCacheTransport()

	httpClient := &http.Client{
		Transport: transport,
		Timeout:   30 * time.Second,
	}

	// Create GitHub client
	var ghClient *github.Client
	if config.BaseURL != "" {
		var err error
		ghClient, err = github.NewEnterpriseClient(config.BaseURL, config.UploadURL, httpClient)
		if err != nil {
			return nil, fmt.Errorf("failed to create GitHub Enterprise client: %w", err)
		}
	} else {
		ghClient = github.NewClient(httpClient)
	}

	// Set authentication
	if config.Token != "" {
		ghClient = ghClient.WithAuthToken(config.Token)
	}

	// Calculate rate limit (requests per second)
	// GitHub allows 5000 requests per hour for authenticated users
	// Default to 4000 requests per hour to be safe
	requestsPerHour := config.RequestsPerHour
	if requestsPerHour == 0 {
		requestsPerHour = 4000
	}
	requestsPerSecond := float64(requestsPerHour) / 3600.0

	limiter := rate.NewLimiter(rate.Limit(requestsPerSecond), 10) // Burst of 10 requests

	return &Client{
		Client:  ghClient,
		limiter: limiter,
		orgName: config.Organization,
	}, nil
}

// waitForRateLimit waits for rate limit availability
func (c *Client) waitForRateLimit(ctx context.Context) error {
	return c.limiter.Wait(ctx)
}

// ListRepositories lists all repositories in the organization
func (c *Client) ListRepositories(ctx context.Context) ([]*github.Repository, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	var allRepos []*github.Repository
	opts := &github.RepositoryListByOrgOptions{
		ListOptions: github.ListOptions{
			PerPage: 100, // Maximum per page
		},
	}

	for {
		repos, resp, err := c.Repositories.ListByOrg(ctx, c.orgName, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list repositories: %w", err)
		}

		allRepos = append(allRepos, repos...)

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage

		// Wait between pages to respect rate limits
		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, fmt.Errorf("rate limit wait failed: %w", err)
		}
	}

	return allRepos, nil
}

// ListWorkflowRuns lists workflow runs for a repository
func (c *Client) ListWorkflowRuns(ctx context.Context, owner, repo string, since time.Time) ([]*github.WorkflowRun, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	var allRuns []*github.WorkflowRun
	opts := &github.ListWorkflowRunsOptions{
		ListOptions: github.ListOptions{
			PerPage: 100, // Maximum per page
		},
		Created: ">=" + since.Format(time.RFC3339),
	}

	for {
		runs, resp, err := c.Actions.ListRepositoryWorkflowRuns(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list workflow runs for %s/%s: %w", owner, repo, err)
		}

		allRuns = append(allRuns, runs.WorkflowRuns...)

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage

		// Wait between pages to respect rate limits
		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, fmt.Errorf("rate limit wait failed: %w", err)
		}
	}

	return allRuns, nil
}

// ListWorkflowRunJobs lists jobs for a specific workflow run
func (c *Client) ListWorkflowRunJobs(ctx context.Context, owner, repo string, runID int64) ([]*github.WorkflowJob, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	var allJobs []*github.WorkflowJob
	opts := &github.ListWorkflowJobsOptions{
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}

	for {
		jobs, resp, err := c.Actions.ListWorkflowJobs(ctx, owner, repo, runID, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list jobs for run %d: %w", runID, err)
		}

		allJobs = append(allJobs, jobs.Jobs...)

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage

		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, fmt.Errorf("rate limit wait failed: %w", err)
		}
	}

	return allJobs, nil
}

// ListWorkflows lists workflows for a repository
func (c *Client) ListWorkflows(ctx context.Context, owner, repo string) ([]*github.Workflow, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	var allWorkflows []*github.Workflow
	opts := &github.ListOptions{
		PerPage: 100,
	}

	for {
		workflows, resp, err := c.Actions.ListWorkflows(ctx, owner, repo, opts)
		if err != nil {
			return nil, fmt.Errorf("failed to list workflows for %s/%s: %w", owner, repo, err)
		}

		allWorkflows = append(allWorkflows, workflows.Workflows...)

		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage

		// Wait between pages
		if err := c.waitForRateLimit(ctx); err != nil {
			return nil, fmt.Errorf("rate limit wait failed: %w", err)
		}
	}

	return allWorkflows, nil
}

// GetRateLimit returns the current rate limit status
func (c *Client) GetRateLimit(ctx context.Context) (*github.RateLimits, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	rateLimit, _, err := c.RateLimits(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get rate limits: %w", err)
	}

	return rateLimit, nil
}

// GetOrganization returns organization details
func (c *Client) GetOrganization(ctx context.Context) (*github.Organization, error) {
	if err := c.waitForRateLimit(ctx); err != nil {
		return nil, fmt.Errorf("rate limit wait failed: %w", err)
	}

	org, _, err := c.Organizations.Get(ctx, c.orgName)
	if err != nil {
		return nil, fmt.Errorf("failed to get organization %s: %w", c.orgName, err)
	}

	return org, nil
}

// ConvertToWorkflowRun converts GitHub API workflow run to our model
func ConvertToWorkflowRun(ghRun *github.WorkflowRun, failureReason, failureStep string) *models.WorkflowRun {
	if ghRun == nil {
		return nil
	}

	run := &models.WorkflowRun{
		RunID:         ghRun.GetID(),
		RepositoryID:  ghRun.GetRepository().GetID(),
		Repository:    ghRun.GetRepository().GetName(),
		Owner:         ghRun.GetRepository().GetOwner().GetLogin(),
		WorkflowID:    ghRun.GetWorkflowID(),
		WorkflowName:  ghRun.GetName(),
		HeadBranch:    ghRun.GetHeadBranch(),
		HeadSHA:       ghRun.GetHeadSHA(),
		RunNumber:     ghRun.GetRunNumber(),
		Event:         ghRun.GetEvent(),
		Status:        ghRun.GetStatus(),
		Conclusion:    ghRun.GetConclusion(),
		CreatedAt:     ghRun.GetCreatedAt().Time,
		UpdatedAt:     ghRun.GetUpdatedAt().Time,
		RunStartedAt:  ghRun.GetRunStartedAt().Time,
		RunAttempt:    ghRun.GetRunAttempt(),
		HTMLURL:       ghRun.GetHTMLURL(),
		JobsURL:       ghRun.GetJobsURL(),
		LogsURL:       ghRun.GetLogsURL(),
		FailureReason: failureReason,
		FailureStep:   failureStep,
		CollectedAt:   time.Now(),
	}

	// Calculate duration if completed
	if ghRun.GetStatus() == "completed" && !ghRun.GetRunStartedAt().IsZero() && !ghRun.GetUpdatedAt().IsZero() {
		run.RunDuration = int64(ghRun.GetUpdatedAt().Time.Sub(ghRun.GetRunStartedAt().Time).Seconds())
	}

	return run
}

// ConvertToWorkflowJob converts GitHub API job to our model
func ConvertToWorkflowJob(ghJob *github.WorkflowJob, runID int64) *models.WorkflowJob {
	if ghJob == nil {
		return nil
	}

	job := &models.WorkflowJob{
		JobID:       ghJob.GetID(),
		RunID:       runID,
		Name:        ghJob.GetName(),
		Status:      ghJob.GetStatus(),
		Conclusion:  ghJob.GetConclusion(),
		StartedAt:   ghJob.GetStartedAt().Time,
		CompletedAt: ghJob.GetCompletedAt().Time,
		RunnerName:  ghJob.GetRunnerName(),
		RunnerGroup: ghJob.GetRunnerGroupName(), //nolint:staticcheck
		CollectedAt: time.Now(),
	}

	// Calculate duration if completed
	if ghJob.GetStatus() == "completed" && !ghJob.GetStartedAt().IsZero() && !ghJob.GetCompletedAt().IsZero() {
		job.JobDuration = int64(ghJob.GetCompletedAt().Time.Sub(ghJob.GetStartedAt().Time).Seconds())
	}

	// Serialize steps to JSON
	if steps := ghJob.Steps; len(steps) > 0 {
		stepInfo := make([]map[string]interface{}, len(steps))
		for i, step := range steps {
			stepInfo[i] = map[string]interface{}{
				"name":       step.GetName(),
				"status":     step.GetStatus(),
				"conclusion": step.GetConclusion(),
				"number":     step.GetNumber(),
			}
		}
		if data, err := json.Marshal(stepInfo); err == nil {
			job.Steps = string(data)
		}
	}

	return job
}

// ConvertToRepository converts GitHub API repository to our model
func ConvertToRepository(ghRepo *github.Repository) *models.Repository {
	if ghRepo == nil {
		return nil
	}

	return &models.Repository{
		RepositoryID:  ghRepo.GetID(),
		Name:          ghRepo.GetName(),
		FullName:      ghRepo.GetFullName(),
		Owner:         ghRepo.GetOwner().GetLogin(),
		Private:       ghRepo.GetPrivate(),
		Description:   ghRepo.GetDescription(),
		Language:      ghRepo.GetLanguage(),
		DefaultBranch: ghRepo.GetDefaultBranch(),
		CreatedAt:     ghRepo.GetCreatedAt().Time,
		UpdatedAt:     ghRepo.GetUpdatedAt().Time,
		PushedAt:      ghRepo.GetPushedAt().Time,
		Size:          int64(ghRepo.GetSize()),
		Stars:         ghRepo.GetStargazersCount(),
		Forks:         ghRepo.GetForksCount(),
		Archived:      ghRepo.GetArchived(),
		Disabled:      ghRepo.GetDisabled(),
		CollectedAt:   time.Now(),
	}
}

// ConvertToWorkflow converts GitHub API workflow to our model
func ConvertToWorkflow(ghWorkflow *github.Workflow, repositoryID int64, repository string) *models.Workflow {
	if ghWorkflow == nil {
		return nil
	}

	return &models.Workflow{
		WorkflowID:   ghWorkflow.GetID(),
		RepositoryID: repositoryID,
		Repository:   repository,
		Name:         ghWorkflow.GetName(),
		Path:         ghWorkflow.GetPath(),
		State:        ghWorkflow.GetState(),
		CreatedAt:    ghWorkflow.GetCreatedAt().Time,
		UpdatedAt:    ghWorkflow.GetUpdatedAt().Time,
		CollectedAt:  time.Now(),
	}
}
