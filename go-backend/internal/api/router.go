package api

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/alerts"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/tasks"
)

type Server struct {
	DB                  *gorm.DB
	AuthEnabled         bool
	AccessToken         string
	HTTPClient          *http.Client
	RealtimeHandler     http.Handler
	DisconnectUser      func(uint64)
	RedisPing           func(context.Context) error
	CORSOrigins         []string
	Credentials         analysis.Credentials
	Queue               tasks.Enqueuer
	WorkflowQueue       tasks.WorkflowEnqueuer
	WorkflowReferences  bool
	WikiQueue           tasks.WikiEnqueuer
	WikiLocalEmbeddings bool
	FeedQueue           tasks.FeedEnqueuer
	ImportQueue         tasks.ImportEnqueuer
	Events              analysis.EventPublisher
	FeedRedis           *redis.Client
	StatsRedis          *redis.Client
	Alerts              *alerts.Engine
	Simulator           *Simulator
	RateLimitPerMin     int
}

type datasetListRow struct {
	ID              string     `json:"id"`
	Name            string     `json:"name"`
	Platform        string     `json:"platform"`
	Type            string     `json:"type"`
	ScenarioID      string     `json:"scenarioId"`
	FeedURL         string     `json:"feedUrl"`
	FeedIntervalMin int        `json:"feedIntervalMin"`
	FeedRunning     bool       `json:"feedRunning"`
	FeedLastAt      *time.Time `json:"feedLastAt"`
	FeedLastCount   int        `json:"feedLastCount"`
	FeedLastError   string     `json:"feedLastError"`
	CommentCount    int64      `json:"commentCount"`
	AnalyzedCount   int64      `json:"analyzedCount"`
	CreatedAt       time.Time  `json:"createdAt"`
	Permissions     []string   `json:"permissions"`
}

func (s Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(securityHeaders())
	r.Use(corsOrigins(s.CORSOrigins))
	r.Use(s.writeLimit())
	if s.RealtimeHandler != nil {
		r.Any("/socket.io/*path", gin.WrapH(s.RealtimeHandler))
	}
	r.GET("/healthz", func(c *gin.Context) {
		db, err := s.DB.DB()
		if err != nil || db.PingContext(c.Request.Context()) != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"ok": false, "db": "down"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"ok": true, "db": "up"})
	})
	r.GET("/readyz", s.readiness)
	r.GET("/api/auth/status", s.sessionStatus)
	if s.AuthEnabled {
		r.POST("/api/auth/login", s.login)
	}
	api := r.Group("/api", s.requireSession)
	if s.AuthEnabled {
		api.GET("/auth/me", s.me)
		api.POST("/auth/logout", s.logout)
		api.GET("/users", s.listUsers)
		admins := api.Group("/users", s.requireAdmin)
		admins.POST("", s.createUser)
		admins.PATCH("/:userId", s.changeUser)
		admins.DELETE("/:userId", s.deleteUser)
		admins.GET("/:userId/dataset-permissions", s.memberGrants)
		admins.PUT("/:userId/dataset-permissions", s.memberGrants)
	}
	api.Use(s.authorizeDatasetRoute)
	api.Use(s.guardWorkflowMutations)
	s.registerWiki(api)
	api.GET("/datasets/:id/workflows/current", s.currentWorkflow)
	api.POST("/datasets/:id/workflows", s.createWorkflow)
	api.POST("/datasets/:id/workflows/:workflowId/:action", s.controlWorkflow)
	api.GET("/datasets/:id/workflows/:workflowId/items", s.workflowItems)
	api.GET("/datasets", s.listDatasets)
	api.GET("/scenarios", listScenarios)
	api.POST("/datasets", s.createDataset)
	api.POST("/datasets/import-batches", s.createImportProject)
	api.POST("/import-previews", s.createImportPreview)
	api.POST("/import-jobs", s.createImportJob)
	api.GET("/import-jobs/:jobId", s.getImportJob)
	api.POST("/import-jobs/:jobId/cancel", s.cancelImportJob)
	api.POST("/import-jobs/:jobId/retry", s.retryImportJob)
	api.GET("/datasets/:id", s.getDataset)
	api.POST("/datasets/:id/import-batches", s.appendImportBatch)
	api.GET("/datasets/:id/import-batches", s.listImportBatches)
	api.GET("/datasets/:id/import-jobs", s.listImportJobs)
	api.GET("/datasets/:id/problems", s.listProblems)
	api.POST("/datasets/:id/problems", s.createProblem)
	api.POST("/datasets/:id/problems/praise", s.ensurePraise)
	api.POST("/datasets/:id/problems/merge", s.mergeProblems)
	api.POST("/datasets/:id/problems/suggestions/confirm", s.confirmProblemSuggestions)
	api.POST(problemClusterPreviewRoute, s.previewProblemClusters)
	api.POST("/datasets/:id/problems/semantic-clusters/confirm", s.confirmProblemCluster)
	api.GET("/datasets/:id/problems/unassigned", s.listUnassignedComments)
	api.POST("/datasets/:id/classification-labels/sample", s.sampleClassification)
	api.GET("/datasets/:id/classification-labels", s.listClassificationLabels)
	api.PATCH("/datasets/:id/classification-labels/:labelId", s.reviewClassificationLabel)
	api.GET("/datasets/:id/classification-quality", s.classificationQuality)
	api.POST("/datasets/:id/classification-comparison", s.compareWorkflowClassification)
	api.GET("/datasets/:id/classification-comparison/wiki", s.listComparisonWiki)
	api.GET("/datasets/:id/classification-runs", s.listEvaluationRuns)
	api.POST("/datasets/:id/classification-runs", s.createAssistEvaluation)
	api.GET("/datasets/:id/classification-runs/:runId", s.getEvaluation)
	api.POST("/datasets/:id/classification-runs/:runId/close", s.closeAssistEvaluation)
	api.POST("/datasets/:id/classification-runs/:runId/sample", s.sampleEvaluation)
	api.PATCH("/datasets/:id/classification-runs/:runId/predictions/:predictionId", s.reviewEvaluation)
	api.GET("/datasets/:id/problems/:problemId", s.getProblem)
	api.GET("/datasets/:id/problems/:problemId/reviews", s.listCardReviews)
	api.PATCH("/datasets/:id/problems/:problemId/reviews/:commentId", s.saveCardReview)
	api.GET("/datasets/:id/problems/:problemId/comparison", s.problemComparison)
	api.PATCH("/datasets/:id/problems/:problemId", s.updateProblem)
	api.DELETE("/datasets/:id/problems/:problemId", s.requireAdmin, s.deleteProblem)
	api.POST("/datasets/:id/problems/:problemId/recurrence/dismiss", s.dismissRecurrence)
	api.POST("/datasets/:id/problems/:problemId/comments", s.assignProblemComment)
	api.POST("/datasets/:id/problems/:problemId/comments/batch", s.batchProblemComments)
	api.DELETE("/datasets/:id/problems/:problemId/comments/:commentId", s.unassignProblemComment)
	api.GET("/datasets/:id/problem-reports", s.listProblemReports)
	api.POST("/datasets/:id/problem-reports", s.createProblemReport)
	api.DELETE("/datasets/:id/problem-reports/:reportId", s.requireAdmin, s.deleteProblemReport)
	api.DELETE("/datasets/:id", s.deleteDataset)
	api.GET("/datasets/:id/comments", s.listComments)
	api.GET("/datasets/:id/comments/:cid", s.getComment)
	api.PATCH("/datasets/:id/comments/:cid", s.updateComment)
	api.GET("/datasets/:id/export", s.exportComments)
	api.GET("/datasets/:id/stats", s.getStats)
	api.GET("/datasets/:id/reports", s.listDatasetReports)
	api.POST("/datasets/:id/reports", s.createDatasetReport)
	api.DELETE("/datasets/:id/reports/:reportId", s.requireAdmin, s.deleteDatasetReport)
	api.GET("/datasets/:id/analysis", s.getAnalysisJob)
	api.POST("/datasets/:id/analysis", s.createAnalysisJob)
	api.POST("/datasets/:id/analysis/pause", s.pauseAnalysis)
	api.POST("/datasets/:id/analysis/resume", s.resumeAnalysis)
	api.POST("/datasets/:id/analysis/cancel", s.cancelAnalysis)
	api.POST("/datasets/:id/analysis/reset", s.resetAnalysis)
	api.POST("/datasets/:id/feed/start", s.startFeed)
	api.POST("/datasets/:id/feed/stop", s.stopFeed)
	api.POST("/datasets/:id/feed/pull", s.pullFeed)
	api.POST("/datasets/:id/simulate/start", s.startSimulation)
	api.GET("/datasets/:id/simulate", s.getSimulation)
	api.POST("/datasets/:id/simulate/pause", s.pauseSimulation)
	api.POST("/datasets/:id/simulate/resume", s.resumeSimulation)
	api.POST("/datasets/:id/simulate/replay", s.replaySimulation)
	api.POST("/datasets/:id/simulate/dismiss", s.dismissSimulationAlert)
	api.POST("/datasets/:id/simulate/stop", s.stopSimulation)
	api.POST("/datasets/:id/simulate/speed", s.changeSimulationSpeed)
	api.GET("/alerts/rules", s.listRules)
	api.POST("/alerts/rules", s.createRule)
	api.PATCH("/alerts/rules/:id", s.updateRule)
	api.DELETE("/alerts/rules/:id", s.deleteRule)
	api.GET("/alerts", s.listAlerts)
	api.GET("/alerts/:id/context", s.getAlertContext)
	api.PATCH("/alerts/:id/ack", s.ackAlert)
	api.POST("/ai", s.streamAI)
	api.POST("/problem-ai", s.streamProblemAI)
	r.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api") {
			s.requireSession(c)
			if c.IsAborted() {
				return
			}
			c.JSON(http.StatusNotFound, gin.H{"error": "接口不存在"})
			return
		}
		c.Status(http.StatusNotFound)
	})
	return r
}

func (s Server) requireToken(c *gin.Context) {
	if s.AccessToken == "" {
		return
	}
	header := c.GetHeader("Authorization")
	if !strings.HasPrefix(header, "Bearer ") || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))), []byte(s.AccessToken)) != 1 {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "未授权：需要访问口令（ACCESS_TOKEN）"})
	}
}

func (s Server) counts(ctx context.Context, id uint64) (int64, int64, error) {
	var total, analyzed int64
	if err := s.DB.WithContext(ctx).Model(&data.Comment{}).Where("datasetId = ?", id).Count(&total).Error; err != nil {
		return 0, 0, err
	}
	if err := s.DB.WithContext(ctx).Model(&data.Comment{}).Where("datasetId = ? AND analyzed = ?", id, true).Count(&analyzed).Error; err != nil {
		return 0, 0, err
	}
	return total, analyzed, nil
}

func (s Server) listDatasets(c *gin.Context) {
	var datasets []data.Dataset
	query := s.DB.WithContext(c.Request.Context()).Where("type <> ?", "github")
	if s.AuthEnabled {
		if user, ok := currentUser(c); ok && user.Role != "admin" {
			query = query.Where("id IN (SELECT CAST(datasetId AS UNSIGNED) FROM dataset_permissions WHERE userId = ? AND permission = ?)", user.ID, permView)
		}
	}
	if err := query.Order("createdAt DESC").Find(&datasets).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	rows := make([]datasetListRow, 0, len(datasets))
	for _, d := range datasets {
		permissions := allPermissions
		if s.AuthEnabled {
			if user, ok := currentUser(c); ok && user.Role != "admin" {
				permissions = []string{}
				var grants []data.DatasetPermission
				if err := s.DB.WithContext(c).Where("userId = ? AND datasetId = ?", user.ID, strconv.FormatUint(d.ID, 10)).Find(&grants).Error; err != nil {
					c.JSON(500, gin.H{"error": "读取权限失败"})
					return
				}
				for _, grant := range grants {
					permissions = append(permissions, grant.Permission)
				}
			}
		}
		total, analyzed, err := s.counts(c.Request.Context(), d.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
			return
		}
		rows = append(rows, datasetListRow{
			ID: strconv.FormatUint(d.ID, 10), Name: d.Name, Platform: d.Platform, Type: d.Type,
			ScenarioID: d.ScenarioID, FeedURL: d.FeedURL, FeedIntervalMin: d.FeedIntervalMin,
			FeedRunning: d.FeedRunning, FeedLastAt: d.FeedLastAt, FeedLastCount: d.FeedLastCount,
			FeedLastError: d.FeedLastError, CommentCount: total, AnalyzedCount: analyzed, CreatedAt: d.CreatedAt, Permissions: permissions,
		})
	}
	c.JSON(http.StatusOK, gin.H{"datasets": rows})
}

func (s Server) getDataset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不合法"})
		return
	}
	var d data.Dataset
	if err := s.DB.WithContext(c.Request.Context()).First(&d, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		}
		return
	}
	total, analyzed, err := s.counts(c.Request.Context(), d.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id": strconv.FormatUint(d.ID, 10), "name": d.Name, "platform": d.Platform,
		"type": d.Type, "scenarioId": d.ScenarioID, "commentCount": total,
		"analyzedCount": analyzed, "createdAt": d.CreatedAt,
	})
}
