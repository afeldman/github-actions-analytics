package collector

import (
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Metrics tracks collector performance and statistics
type Metrics struct {
	// Collection metrics
	collectionsTotal prometheus.Counter
	collectionDuration prometheus.Histogram
	collectionErrors prometheus.CounterVec

	// Repository metrics
	repositoriesCollected prometheus.Counter
	repositoriesProcessed prometheus.Counter
	repositoryErrors prometheus.Counter

	// Workflow run metrics
	workflowRunsCollected prometheus.Counter
	workflowRunsProcessed prometheus.Counter
	workflowRunErrors prometheus.Counter

	// Job metrics
	workflowJobsCollected prometheus.Counter
	workflowJobsProcessed prometheus.Counter
	workflowJobErrors prometheus.Counter

	// Data metrics
	dataCleanedUp prometheus.Counter

	// Performance metrics
	processingTime prometheus.HistogramVec

	mu sync.Mutex
}

// NewMetrics creates a new metrics collector
func NewMetrics() *Metrics {
	return &Metrics{
		collectionsTotal: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_collections_total",
			Help: "Total number of collection cycles",
		}),

		collectionDuration: promauto.NewHistogram(prometheus.HistogramOpts{
			Name:    "github_actions_collection_duration_seconds",
			Help:    "Duration of collection cycles in seconds",
			Buckets: prometheus.DefBuckets,
		}),

		collectionErrors: *promauto.NewCounterVec(prometheus.CounterOpts{
			Name: "github_actions_collection_errors_total",
			Help: "Total number of collection errors by type",
		}, []string{"type"}),

		repositoriesCollected: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_repositories_collected_total",
			Help: "Total number of repositories collected",
		}),

		repositoriesProcessed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_repositories_processed_total",
			Help: "Total number of repositories processed",
		}),

		repositoryErrors: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_repository_errors_total",
			Help: "Total number of repository processing errors",
		}),

		workflowRunsCollected: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_runs_collected_total",
			Help: "Total number of workflow runs collected",
		}),

		workflowRunsProcessed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_runs_processed_total",
			Help: "Total number of workflow runs processed",
		}),

		workflowRunErrors: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_run_errors_total",
			Help: "Total number of workflow run processing errors",
		}),

		workflowJobsCollected: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_jobs_collected_total",
			Help: "Total number of workflow jobs collected",
		}),

		workflowJobsProcessed: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_jobs_processed_total",
			Help: "Total number of workflow jobs processed",
		}),

		workflowJobErrors: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_workflow_job_errors_total",
			Help: "Total number of workflow job processing errors",
		}),

		dataCleanedUp: promauto.NewCounter(prometheus.CounterOpts{
			Name: "github_actions_data_cleaned_up_total",
			Help: "Total number of data records cleaned up",
		}),

		processingTime: *promauto.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "github_actions_processing_time_seconds",
			Help:    "Processing time for different operations",
			Buckets: prometheus.DefBuckets,
		}, []string{"operation"}),
	}
}

// CollectionStarted records the start of a collection cycle
func (m *Metrics) CollectionStarted() {
	m.collectionsTotal.Inc()
}

// CollectionCompleted records the completion of a collection cycle
func (m *Metrics) CollectionCompleted(duration time.Duration) {
	m.collectionDuration.Observe(duration.Seconds())
}

// CollectionFailed records a collection failure
func (m *Metrics) CollectionFailed(collectionType string) {
	m.collectionErrors.WithLabelValues(collectionType).Inc()
}

// RepositoriesCollected records the number of repositories collected
func (m *Metrics) RepositoriesCollected(count int) {
	m.repositoriesCollected.Add(float64(count))
}

// RepositoryProcessed records a repository being processed
func (m *Metrics) RepositoryProcessed() {
	m.repositoriesProcessed.Inc()
}

// RepositoryError records a repository processing error
func (m *Metrics) RepositoryError() {
	m.repositoryErrors.Inc()
}

// WorkflowRunsCollected records the number of workflow runs collected
func (m *Metrics) WorkflowRunsCollected(count int) {
	m.workflowRunsCollected.Add(float64(count))
}

// WorkflowRunProcessed records a workflow run being processed
func (m *Metrics) WorkflowRunProcessed() {
	m.workflowRunsProcessed.Inc()
}

// WorkflowRunError records a workflow run processing error
func (m *Metrics) WorkflowRunError() {
	m.workflowRunErrors.Inc()
}

// WorkflowJobsCollected records the number of workflow jobs collected
func (m *Metrics) WorkflowJobsCollected(count int) {
	m.workflowJobsCollected.Add(float64(count))
}

// WorkflowJobProcessed records a workflow job being processed
func (m *Metrics) WorkflowJobProcessed() {
	m.workflowJobsProcessed.Inc()
}

// WorkflowJobError records a workflow job processing error
func (m *Metrics) WorkflowJobError() {
	m.workflowJobErrors.Inc()
}

// DataCleanedUp records data cleanup
func (m *Metrics) DataCleanedUp(count int64) {
	m.dataCleanedUp.Add(float64(count))
}

// RecordProcessingTime records processing time for an operation
func (m *Metrics) RecordProcessingTime(operation string, duration time.Duration) {
	m.processingTime.WithLabelValues(operation).Observe(duration.Seconds())
}

// GetPrometheusCollectors returns all Prometheus collectors
func (m *Metrics) GetPrometheusCollectors() []prometheus.Collector {
	return []prometheus.Collector{
		m.collectionsTotal,
		m.collectionDuration,
		m.collectionErrors,
		m.repositoriesCollected,
		m.repositoriesProcessed,
		m.repositoryErrors,
		m.workflowRunsCollected,
		m.workflowRunsProcessed,
		m.workflowRunErrors,
		m.workflowJobsCollected,
		m.workflowJobsProcessed,
		m.workflowJobErrors,
		m.dataCleanedUp,
		m.processingTime,
	}
}
