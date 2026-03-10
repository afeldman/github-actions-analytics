package api

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/afeldman/github-actions-analytics/internal/storage"
	"github.com/gin-gonic/gin"
)

// Server holds the API server state
type Server struct {
	storage storage.Storage
	router  *gin.Engine
}

// NewServer creates a new API server
func NewServer(store storage.Storage, debug bool) *Server {
	if !debug {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(gin.Logger())

	s := &Server{
		storage: store,
		router:  router,
	}
	s.registerRoutes()
	return s
}

// Run starts the HTTP server
func (s *Server) Run(addr string) error {
	return s.router.Run(addr)
}

// Handler returns the underlying http.Handler (for embedding in another mux)
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) registerRoutes() {
	s.router.GET("/health", s.handleHealth)

	v1 := s.router.Group("/api/v1")
	{
		v1.GET("/repositories", s.handleListRepositories)
		v1.GET("/repositories/:name/runs", s.handleListRepositoryRuns)
		v1.GET("/repositories/:name/workflows", s.handleListRepositoryWorkflows)
		v1.GET("/runs", s.handleListRuns)
		v1.GET("/runs/:run_id", s.handleGetRun)
		v1.GET("/runs/:run_id/jobs", s.handleListRunJobs)
		v1.GET("/stats/daily", s.handleListDailyStats)
		v1.GET("/stats/overview", s.handleOverviewStats)
		v1.GET("/failures", s.handleListFailures)
	}
}

// ── helpers ──────────────────────────────────────────────────────────────────

func (s *Server) handleHealth(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func parseIntQuery(c *gin.Context, key string, def int) int {
	v := c.Query(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return def
	}
	return n
}

func parseTimeQuery(c *gin.Context, key string) time.Time {
	v := c.Query(key)
	if v == "" {
		return time.Time{}
	}
	t, err := time.Parse("2006-01-02", v)
	if err != nil {
		t, err = time.Parse(time.RFC3339, v)
		if err != nil {
			return time.Time{}
		}
	}
	return t
}

// ── handlers ─────────────────────────────────────────────────────────────────

func (s *Server) handleListRepositories(c *gin.Context) {
	limit := parseIntQuery(c, "limit", 50)
	offset := parseIntQuery(c, "offset", 0)

	repos, err := s.storage.ListRepositories(c.Request.Context(), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	total, _ := s.storage.CountRepositories(c.Request.Context())
	c.JSON(http.StatusOK, gin.H{
		"data":   repos,
		"total":  total,
		"limit":  limit,
		"offset": offset,
	})
}

func (s *Server) handleListRepositoryRuns(c *gin.Context) {
	name := c.Param("name")
	filter := storage.WorkflowRunFilter{
		Repository: name,
		Limit:      parseIntQuery(c, "limit", 50),
		Offset:     parseIntQuery(c, "offset", 0),
		Conclusion: c.Query("conclusion"),
		Branch:     c.Query("branch"),
		Event:      c.Query("event"),
		FromDate:   parseTimeQuery(c, "from"),
		ToDate:     parseTimeQuery(c, "to"),
		OrderBy:    "created_at",
		OrderDesc:  true,
	}

	runs, err := s.storage.ListWorkflowRuns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	total, _ := s.storage.CountWorkflowRuns(c.Request.Context(), filter)
	c.JSON(http.StatusOK, gin.H{
		"data":   runs,
		"total":  total,
		"limit":  filter.Limit,
		"offset": filter.Offset,
	})
}

func (s *Server) handleListRepositoryWorkflows(c *gin.Context) {
	name := c.Param("name")
	limit := parseIntQuery(c, "limit", 50)
	offset := parseIntQuery(c, "offset", 0)

	workflows, err := s.storage.ListWorkflows(c.Request.Context(), name, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": workflows, "limit": limit, "offset": offset})
}

func (s *Server) handleListRuns(c *gin.Context) {
	filter := storage.WorkflowRunFilter{
		Repository:   c.Query("repository"),
		WorkflowName: c.Query("workflow"),
		Status:       c.Query("status"),
		Conclusion:   c.Query("conclusion"),
		Branch:       c.Query("branch"),
		Event:        c.Query("event"),
		FromDate:     parseTimeQuery(c, "from"),
		ToDate:       parseTimeQuery(c, "to"),
		Limit:        parseIntQuery(c, "limit", 50),
		Offset:       parseIntQuery(c, "offset", 0),
		OrderBy:      "created_at",
		OrderDesc:    true,
	}

	runs, err := s.storage.ListWorkflowRuns(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	total, _ := s.storage.CountWorkflowRuns(c.Request.Context(), filter)
	c.JSON(http.StatusOK, gin.H{
		"data":   runs,
		"total":  total,
		"limit":  filter.Limit,
		"offset": filter.Offset,
	})
}

func (s *Server) handleGetRun(c *gin.Context) {
	runIDStr := c.Param("run_id")
	runID, err := strconv.ParseInt(runIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run_id"})
		return
	}

	repoIDStr := c.Query("repository_id")
	repoID, _ := strconv.ParseInt(repoIDStr, 10, 64)

	run, err := s.storage.GetWorkflowRun(c.Request.Context(), runID, repoID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("run %d not found", runID)})
		return
	}
	c.JSON(http.StatusOK, run)
}

func (s *Server) handleListRunJobs(c *gin.Context) {
	runIDStr := c.Param("run_id")
	runID, err := strconv.ParseInt(runIDStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid run_id"})
		return
	}

	jobs, err := s.storage.ListWorkflowJobs(c.Request.Context(), runID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": jobs})
}

func (s *Server) handleListDailyStats(c *gin.Context) {
	filter := storage.DailyStatsFilter{
		FromDate:     parseTimeQuery(c, "from"),
		ToDate:       parseTimeQuery(c, "to"),
		Scope:        c.Query("scope"),
		Repository:   c.Query("repository"),
		WorkflowName: c.Query("workflow"),
		Limit:        parseIntQuery(c, "limit", 90),
		Offset:       parseIntQuery(c, "offset", 0),
	}

	stats, err := s.storage.ListDailyStats(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": stats, "limit": filter.Limit, "offset": filter.Offset})
}

func (s *Server) handleOverviewStats(c *gin.Context) {
	// Return global daily stats for the last 30 days as overview
	filter := storage.DailyStatsFilter{
		Scope:    "global",
		FromDate: time.Now().AddDate(0, 0, -30),
		Limit:    30,
	}

	stats, err := s.storage.ListDailyStats(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": stats})
}

func (s *Server) handleListFailures(c *gin.Context) {
	filter := storage.FailureReasonFilter{
		Repository:   c.Query("repository"),
		WorkflowName: c.Query("workflow"),
		Reason:       c.Query("reason"),
		FromDate:     parseTimeQuery(c, "from"),
		ToDate:       parseTimeQuery(c, "to"),
		Limit:        parseIntQuery(c, "limit", 50),
		Offset:       parseIntQuery(c, "offset", 0),
	}

	reasons, err := s.storage.GetFailureReasons(c.Request.Context(), filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": reasons, "limit": filter.Limit, "offset": filter.Offset})
}
