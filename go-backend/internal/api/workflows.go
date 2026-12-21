package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/tasks"
)

var workflowActiveStatuses = []string{"pending", "running", "paused"}
var errWorkflowConflict = errors.New("正在自动处理中，请查看自动任务")

const fullWorkflowSource = "automation_full"

// Store this warning with independent reports so later readers know the snapshot was incomplete.
func (s Server) workflowReportNotice(db *gorm.DB, datasetID string) (string, error) {
	if s.WorkflowQueue == nil {
		return "", nil
	}
	job, err := activeWorkflow(db, datasetID)
	if err != nil {
		return "", err
	}
	if job.ID == 0 {
		return "", nil
	}
	return fmt.Sprintf("> 自动任务 #%d 尚未结束，本报告为生成时的阶段性快照，可能缺少尚未完成的分析或归类结果。\n\n", job.ID), nil
}

func activeWorkflow(db *gorm.DB, datasetID string) (data.WorkflowJob, error) {
	var job data.WorkflowJob
	err := db.Where("datasetId = ? AND status IN ?", datasetID, workflowActiveStatuses).Order("id DESC").Limit(1).Find(&job).Error
	return job, err
}

func (s Server) workflowPermission(c *gin.Context, datasetID string) bool {
	for _, permission := range []string{permView, permAnalysis, permProblems, permReports} {
		if s.permissionDenied(c, datasetID, permission) {
			return false
		}
	}
	return true
}

// Admission uses a connection-scoped lock to serialize task creation with manual writes.
// Existing handlers can keep their own transactions without sharing a transaction across requests.
func (s Server) guardWorkflowMutations(c *gin.Context) {
	if s.WorkflowQueue == nil || c.Request.Method == http.MethodGet {
		return
	}
	path, id := c.FullPath(), c.Param("id")
	// Computing a preview does not write anything and can take a model round trip.
	if path == problemClusterPreviewRoute {
		return
	}
	if id == "" || !strings.HasPrefix(path, "/api/datasets/:id") {
		return
	}
	number, err := strconv.ParseUint(id, 10, 64)
	if err != nil || number == 0 {
		c.AbortWithStatusJSON(400, gin.H{"error": "评论集 ID 不合法"})
		return
	}
	id = strconv.FormatUint(number, 10)
	workflow := strings.Contains(path, "/workflows")
	conflicting := strings.Contains(path, "/problems") || strings.Contains(path, "/analysis") || c.Request.Method == http.MethodDelete && path == "/api/datasets/:id" || c.Request.Method == http.MethodPatch && strings.Contains(path, "/comments")
	if !workflow && !conflicting {
		return
	}
	err = s.DB.WithContext(c.Request.Context()).Connection(func(conn *gorm.DB) error {
		conn = conn.Session(&gorm.Session{NewDB: true})
		var locked int
		key := "insight:workflow:admit:" + id
		if err := conn.Raw("SELECT GET_LOCK(?, 5)", key).Scan(&locked).Error; err != nil {
			return err
		}
		if locked != 1 {
			return errWorkflowConflict
		}
		defer conn.WithContext(context.Background()).Exec("SELECT RELEASE_LOCK(?)", key)
		if !workflow {
			job, err := activeWorkflow(conn, id)
			if err != nil {
				return err
			}
			if job.ID != 0 {
				return errWorkflowConflict
			}
		}
		c.Next()
		return nil
	})
	if err != nil {
		status, message := 500, "自动任务状态检查失败"
		if errors.Is(err, errWorkflowConflict) {
			status, message = 409, errWorkflowConflict.Error()
		}
		c.AbortWithStatusJSON(status, gin.H{"error": message, "taskUrl": "/analysis?dataset=" + id})
	}
}

func workflowJSON(db *gorm.DB, job data.WorkflowJob) (gin.H, error) {
	type counts struct {
		AnalysisDone int `gorm:"column:analysisDone"`
		Processed    int `gorm:"column:processed"`
		Failed       int `gorm:"column:failed"`
		Unassigned   int `gorm:"column:unassigned"`
		Assigned     int `gorm:"column:assigned"`
	}
	var row counts
	err := db.Model(&data.WorkflowItem{}).Select("COALESCE(SUM(analysisStatus <> 'pending'),0) AS analysisDone, COALESCE(SUM(status <> 'pending'),0) AS processed, COALESCE(SUM(status = 'failed'),0) AS failed, COALESCE(SUM(status IN ('unassigned','skipped')),0) AS unassigned, COALESCE(SUM(status = 'done'),0) AS assigned").Where("jobId = ?", job.ID).Scan(&row).Error
	if err != nil {
		return nil, err
	}
	return gin.H{"id": fmt.Sprint(job.ID), "datasetId": job.DatasetID, "status": job.Status, "stage": job.Stage, "total": job.Total, "analysisDone": row.AnalysisDone, "processed": row.Processed, "failed": row.Failed, "unassigned": row.Unassigned, "assigned": row.Assigned, "error": job.ErrorMessage, "reportId": job.ReportID, "attempt": job.Attempt, "createdAt": job.CreatedAt, "updatedAt": job.UpdatedAt}, nil
}

func (s Server) currentWorkflow(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var job data.WorkflowJob
	if err := s.DB.WithContext(c).Where("datasetId = ?", fmt.Sprint(id)).Order("CASE WHEN status IN ('pending','running','paused') THEN 0 ELSE 1 END, id DESC").Limit(1).Find(&job).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询自动任务失败"})
		return
	}
	if job.ID == 0 {
		c.JSON(200, gin.H{"job": nil})
		return
	}
	result, err := workflowJSON(s.DB.WithContext(c), job)
	if err != nil {
		c.JSON(500, gin.H{"error": "查询任务进度失败"})
		return
	}
	c.JSON(200, gin.H{"job": result})
}

func workflowConfig(c *gin.Context) (analysis.AIConfig, bool) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16384)
	var cfg analysis.AIConfig
	if c.ShouldBindJSON(&cfg) != nil {
		c.JSON(400, gin.H{"error": "请提供模型配置"})
		return cfg, false
	}
	cfg.APIKey, cfg.Model = strings.TrimSpace(cfg.APIKey), strings.TrimSpace(cfg.Model)
	base, err := ai.PublicBaseURL(strings.TrimSpace(cfg.BaseURL))
	if err != nil || cfg.APIKey == "" || len(cfg.APIKey) > 1024 || cfg.Model == "" || len(cfg.Model) > 128 || cfg.Temperature < 0 || cfg.Temperature > 2 {
		c.JSON(400, gin.H{"error": "模型配置不合法，请检查设置"})
		return cfg, false
	}
	cfg.BaseURL = base
	return cfg, true
}

func (s Server) createWorkflow(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	datasetID := fmt.Sprint(id)
	if !s.workflowPermission(c, datasetID) {
		return
	}
	if s.WorkflowQueue == nil || s.Credentials.AEAD == nil {
		c.JSON(503, gin.H{"error": "自动任务服务暂不可用"})
		return
	}
	cfg, ok := workflowConfig(c)
	if !ok {
		return
	}
	scope := c.Query("scope")
	if scope != "" && scope != "all" {
		c.JSON(400, gin.H{"error": "分析范围不合法"})
		return
	}
	full := scope == "all"
	source := "automation"
	if full {
		source = fullWorkflowSource
	}
	var job data.WorkflowJob
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var dataset data.Dataset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dataset, id).Error; err != nil {
			return err
		}
		active, err := activeWorkflow(tx, datasetID)
		if err != nil {
			return err
		}
		if active.ID != 0 {
			return errWorkflowConflict
		}
		var count int64
		if err := tx.Model(&data.AnalysisJob{}).Where("datasetId = ? AND status IN ?", datasetID, []string{"pending", "running", "paused"}).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return errors.New("独立分析任务尚未结束，请先停止或完成它")
		}
		job = data.WorkflowJob{DatasetID: datasetID, ActorID: problemActor(c), Status: "pending", Stage: "analysis", Attempt: 1}
		if err := tx.Create(&job).Error; err != nil {
			return err
		}
		if err := tx.Exec(`
			INSERT INTO workflow_items (jobId, commentId, content, analysisStatus, status, kind, reason, errorMessage, updatedAt)
			SELECT ?, c.id, c.content, IF(NOT ? AND c.analyzed, 'done', 'pending'), 'pending', '', '', '', UTC_TIMESTAMP(3)
			FROM comments c
			WHERE c.datasetId = ? AND (? OR NOT EXISTS (SELECT 1 FROM problem_comment_links l WHERE l.commentId = c.id))
		`, job.ID, full, datasetID, full).Error; err != nil {
			return err
		}
		if err := tx.Model(&data.WorkflowItem{}).Where("jobId = ?", job.ID).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			if full {
				return errors.New("数据集没有可分析的评论")
			}
			return errors.New("没有未归类评论，无需启动自动任务")
		}
		var evaluationItems []data.WorkflowItem
		if err := tx.Where("jobId = ?", job.ID).Find(&evaluationItems).Error; err != nil {
			return err
		}
		evaluation, err := createEvaluationRun(tx, datasetID, source, job.ActorID, &job.ID, cfg, evaluationItems)
		if err != nil {
			return err
		}
		job.EvaluationRunID = &evaluation.ID
		nonce, ciphertext, err := s.Credentials.Encrypt(job.ID, cfg)
		if err != nil {
			return err
		}
		return tx.Model(&job).Updates(map[string]any{"total": count, "nonce": nonce, "ciphertext": ciphertext, "evaluationRunId": evaluation.ID}).Error
	})
	if err != nil {
		c.JSON(409, gin.H{"error": safeWorkflowCreateError(err)})
		return
	}
	// MySQL is the source of truth: scheduler recovery retries enqueue failures.
	_ = s.WorkflowQueue.EnqueueWorkflow(c.Request.Context(), job.ID)
	c.JSON(http.StatusAccepted, gin.H{"id": fmt.Sprint(job.ID)})
}

func safeWorkflowCreateError(err error) string {
	for _, message := range []string{errWorkflowConflict.Error(), "独立分析任务尚未结束，请先停止或完成它", "没有未归类评论，无需启动自动任务", "数据集没有可分析的评论"} {
		if err.Error() == message {
			return message
		}
	}
	return "创建自动任务失败，请检查数据库迁移或服务日志"
}

func (s Server) controlWorkflow(c *gin.Context) {
	dataset, ok := feedID(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("workflowId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "任务 ID 不合法"})
		return
	}
	if !s.workflowPermission(c, fmt.Sprint(dataset)) {
		return
	}
	action := c.Param("action")
	var cfg analysis.AIConfig
	if action == "retry" {
		if s.Credentials.AEAD == nil || s.WorkflowQueue == nil {
			c.JSON(503, gin.H{"error": "自动任务服务暂不可用"})
			return
		}
		var valid bool
		cfg, valid = workflowConfig(c)
		if !valid {
			return
		}
	}
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var job data.WorkflowJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND datasetId = ?", id, fmt.Sprint(dataset)).First(&job).Error; err != nil {
			return err
		}
		updates := map[string]any{}
		switch action {
		case "pause":
			if job.Status != "running" && job.Status != "pending" {
				return errors.New("任务当前不可暂停")
			}
			updates["status"] = "paused"
		case "resume":
			if job.Status != "paused" {
				return errors.New("任务当前不可恢复")
			}
			updates["status"] = "pending"
		case "stop":
			if job.Status != "pending" && job.Status != "running" && job.Status != "paused" {
				return errors.New("任务当前不可停止")
			}
			updates["status"] = "stopped"
			updates["nonce"] = nil
			updates["ciphertext"] = nil
		case "retry":
			if job.Status != "failed" && job.Status != "partial" && job.Status != "stopped" {
				return errors.New("任务当前不可重试")
			}
			active, err := activeWorkflow(tx, job.DatasetID)
			if err != nil {
				return err
			}
			if active.ID != 0 {
				return errWorkflowConflict
			}
			var count int64
			if err := tx.Model(&data.AnalysisJob{}).Where("datasetId = ? AND status IN ?", job.DatasetID, []string{"pending", "running", "paused"}).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return errWorkflowConflict
			}
			if err := tx.Model(&data.WorkflowItem{}).Where("jobId = ? AND status = ?", id, "failed").Updates(map[string]any{"status": "pending", "errorMessage": ""}).Error; err != nil {
				return err
			}
			if err := tx.Model(&data.WorkflowItem{}).Where("jobId = ? AND analysisStatus = ?", id, "failed").Update("analysisStatus", "pending").Error; err != nil {
				return err
			}
			nonce, ciphertext, err := s.Credentials.Encrypt(id, cfg)
			if err != nil {
				return err
			}
			var evaluation data.EvaluationRun
			if job.EvaluationRunID != nil {
				if err := tx.First(&evaluation, *job.EvaluationRunID).Error; err != nil {
					return err
				}
			}
			if evaluation.ID == 0 || evaluation.ConfigHash != evaluationHash(cfg) {
				source := "automation"
				if evaluation.ID != 0 {
					source = evaluation.Source
					if err := tx.Model(&evaluation).Update("status", job.Status).Error; err != nil {
						return err
					}
				}
				var items []data.WorkflowItem
				if err := tx.Where("jobId = ? AND status = ?", job.ID, "pending").Find(&items).Error; err != nil {
					return err
				}
				var err error
				evaluation, err = createEvaluationRun(tx, job.DatasetID, source, problemActor(c), &job.ID, cfg, items)
				if err != nil {
					return err
				}
			}
			updates = map[string]any{"status": "pending", "stage": "analysis", "errorMessage": "", "nonce": nonce, "ciphertext": ciphertext, "reportId": nil, "attempt": job.Attempt + 1, "actorId": problemActor(c)}
			updates["evaluationRunId"] = evaluation.ID
		default:
			return errors.New("不支持此任务操作")
		}
		return tx.Model(&job).Updates(updates).Error
	})
	if err != nil {
		c.JSON(409, gin.H{"error": "任务操作失败，请刷新确认状态与权限"})
		return
	}
	if action == "resume" || action == "retry" {
		if s.WorkflowQueue != nil {
			_ = s.WorkflowQueue.EnqueueWorkflow(c.Request.Context(), id)
		}
	}
	c.JSON(200, gin.H{"ok": true})
}

func (s Server) workflowItems(c *gin.Context) {
	dataset, ok := feedID(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("workflowId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "任务 ID 不合法"})
		return
	}
	var job data.WorkflowJob
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", id, fmt.Sprint(dataset)).First(&job).Error; err != nil {
		c.JSON(404, gin.H{"error": "任务不存在"})
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	var rows []data.WorkflowItem
	if err := s.DB.WithContext(c).Where("jobId = ?", id).Order("commentId").Offset((page - 1) * 20).Limit(20).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询任务结果失败"})
		return
	}
	c.JSON(200, gin.H{"items": rows, "total": job.Total, "page": page})
}

func RecoverWorkflows(ctx context.Context, db *gorm.DB, queue tasks.WorkflowEnqueuer) error {
	if queue == nil {
		return nil
	}
	var jobs []data.WorkflowJob
	if err := db.WithContext(ctx).Select("id").Where("status IN ?", []string{"pending", "running"}).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		if err := queue.EnqueueWorkflow(ctx, job.ID); err != nil {
			return err
		}
	}
	return nil
}
