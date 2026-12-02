package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

const (
	permView     = "view"
	permEdit     = "edit_comments"
	permProblems = "manage_problems"
	permImport   = "append_import"
	permAnalysis = "run_analysis"
	permAlerts   = "manage_alerts"
	permReports  = "generate_reports"
)

var allPermissions = []string{permView, permEdit, permProblems, permImport, permAnalysis, permAlerts, permReports}

func (s Server) hasPermission(c *gin.Context, datasetID, permission string) bool {
	if !s.AuthEnabled {
		return true
	}
	user, ok := currentUser(c)
	if !ok {
		return false
	}
	if user.Role == "admin" {
		return true
	}
	id, err := strconv.ParseUint(datasetID, 10, 64)
	if err != nil || id == 0 {
		return false
	}
	datasetID = strconv.FormatUint(id, 10)
	var count int64
	if permission != permView {
		if s.DB.WithContext(c).Model(&data.DatasetPermission{}).Where("userId = ? AND datasetId = ? AND permission = ?", user.ID, datasetID, permView).Count(&count).Error != nil || count == 0 {
			return false
		}
	}
	err = s.DB.WithContext(c).Model(&data.DatasetPermission{}).Where("userId = ? AND datasetId = ? AND permission = ?", user.ID, datasetID, permission).Count(&count).Error
	return err == nil && count > 0
}

func (s Server) permissionDenied(c *gin.Context, datasetID, permission string) bool {
	if s.hasPermission(c, datasetID, permission) {
		return false
	}
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "没有此评论集的操作权限"})
	return true
}

func (s Server) authorizeDatasetRoute(c *gin.Context) {
	if !s.AuthEnabled {
		return
	}
	path, method := c.FullPath(), c.Request.Method
	if path == "/api/datasets" || path == "/api/datasets/import-batches" {
		if method != http.MethodGet {
			s.requireAdmin(c)
		}
		return
	}
	if strings.HasPrefix(path, "/api/datasets/:id") {
		permission := permView
		switch {
		case method == http.MethodDelete && path == "/api/datasets/:id":
			s.requireAdmin(c)
			return
		case strings.Contains(path, "/import-batches"), strings.Contains(path, "/import-jobs"), strings.Contains(path, "/feed/"):
			permission = permImport
		case strings.Contains(path, "/simulate/"):
			permission = permView
		case strings.Contains(path, "/analysis") && method != http.MethodGet:
			permission = permAnalysis
		case strings.Contains(path, "/problem-reports") && method != http.MethodGet, strings.Contains(path, "/reports") && method != http.MethodGet:
			permission = permReports
		case strings.Contains(path, "/problems") && method != http.MethodGet, strings.Contains(path, "/classification-labels") && method != http.MethodGet, strings.Contains(path, "/classification-runs") && method != http.MethodGet:
			permission = permProblems
		case strings.Contains(path, "/comments") && method != http.MethodGet:
			permission = permEdit
		}
		s.permissionDenied(c, c.Param("id"), permission)
		return
	}
	// Indirect resources are resolved before the handler performs any read or mutation.
	if strings.HasPrefix(path, "/api/import-jobs/:jobId") {
		jobID, parseErr := strconv.ParseUint(c.Param("jobId"), 10, 64)
		if parseErr != nil || jobID == 0 {
			c.AbortWithStatusJSON(400, gin.H{"error": "任务 ID 不合法"})
			return
		}
		var job data.ImportJob
		if s.DB.WithContext(c).Select("datasetId").First(&job, jobID).Error != nil {
			c.AbortWithStatusJSON(404, gin.H{"error": "任务不存在"})
			return
		}
		s.permissionDenied(c, job.DatasetID, permImport)
		return
	}
	if path == "/api/alerts/:id/context" || path == "/api/alerts/:id/ack" || strings.HasPrefix(path, "/api/alerts/rules/:id") {
		resourceID, parseErr := strconv.ParseUint(c.Param("id"), 10, 64)
		if parseErr != nil || resourceID == 0 {
			c.AbortWithStatusJSON(400, gin.H{"error": "ID 不合法"})
			return
		}
		var datasetID string
		var err error
		if strings.HasPrefix(path, "/api/alerts/rules/") {
			var row data.AlertRule
			err = s.DB.WithContext(c).Select("datasetId").First(&row, resourceID).Error
			datasetID = row.DatasetID
		} else {
			var row data.Alert
			err = s.DB.WithContext(c).Select("datasetId").First(&row, resourceID).Error
			datasetID = row.DatasetID
		}
		if err != nil {
			c.AbortWithStatusJSON(404, gin.H{"error": "告警不存在"})
			return
		}
		permission := permView
		if method != http.MethodGet {
			permission = permAlerts
		}
		s.permissionDenied(c, datasetID, permission)
		return
	}
	if (path == "/api/alerts" || path == "/api/alerts/rules") && c.Query("datasetId") != "" {
		permission := permView
		if method != http.MethodGet {
			permission = permAlerts
		}
		s.permissionDenied(c, c.Query("datasetId"), permission)
	}
}

func (s Server) scopedDatasetQuery(c *gin.Context, query *gorm.DB) *gorm.DB {
	if !s.AuthEnabled {
		return query
	}
	user, ok := currentUser(c)
	if !ok || user.Role == "admin" {
		return query
	}
	return query.Where("CAST(datasetId AS UNSIGNED) IN (SELECT CAST(datasetId AS UNSIGNED) FROM dataset_permissions WHERE userId = ? AND permission = ?)", user.ID, permView)
}

type datasetGrant struct {
	DatasetID   string   `json:"datasetId"`
	Permissions []string `json:"permissions"`
}

func (s Server) memberGrants(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("userId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "账号 ID 不合法"})
		return
	}
	var user data.User
	if s.DB.WithContext(c).First(&user, id).Error != nil {
		c.JSON(404, gin.H{"error": "账号不存在"})
		return
	}
	if user.Role != "member" {
		c.JSON(400, gin.H{"error": "管理员默认拥有全部权限"})
		return
	}
	if c.Request.Method == http.MethodGet {
		var rows []data.DatasetPermission
		if s.DB.WithContext(c).Where("userId = ?", id).Find(&rows).Error != nil {
			c.JSON(500, gin.H{"error": "读取权限失败"})
			return
		}
		grants := make(map[string][]string)
		for _, row := range rows {
			grants[row.DatasetID] = append(grants[row.DatasetID], row.Permission)
		}
		c.JSON(200, gin.H{"grants": grants})
		return
	}
	var input struct {
		Grants []datasetGrant `json:"grants"`
	}
	if c.ShouldBindJSON(&input) != nil || input.Grants == nil {
		c.JSON(400, gin.H{"error": "权限配置不合法"})
		return
	}
	valid := make(map[string]bool)
	for _, p := range allPermissions {
		valid[p] = true
	}
	seenDatasets := make(map[string]bool)
	rows := make([]data.DatasetPermission, 0)
	for _, grant := range input.Grants {
		datasetID, parseErr := strconv.ParseUint(grant.DatasetID, 10, 64)
		canonicalID := strconv.FormatUint(datasetID, 10)
		if parseErr != nil || datasetID == 0 || seenDatasets[canonicalID] {
			c.JSON(400, gin.H{"error": "评论集 ID 重复或不合法"})
			return
		}
		seenDatasets[canonicalID] = true
		var dataset data.Dataset
		if s.DB.WithContext(c).First(&dataset, datasetID).Error != nil || dataset.Type == "github" {
			c.JSON(400, gin.H{"error": "评论集不存在"})
			return
		}
		seen := make(map[string]bool)
		for _, p := range grant.Permissions {
			if !valid[p] || seen[p] {
				c.JSON(400, gin.H{"error": "权限值重复或不合法"})
				return
			}
			seen[p] = true
			rows = append(rows, data.DatasetPermission{UserID: id, DatasetID: canonicalID, Permission: p})
		}
		if len(seen) > 0 && !seen[permView] {
			c.JSON(400, gin.H{"error": "操作权限必须同时授权查看"})
			return
		}
	}
	err = s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var locked data.User
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&locked, id).Error; err != nil {
			return err
		}
		if err := tx.Where("userId = ?", id).Delete(&data.DatasetPermission{}).Error; err != nil {
			return err
		}
		if len(rows) > 0 {
			return tx.Create(&rows).Error
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "账号不存在或已删除"})
			return
		}
		c.JSON(500, gin.H{"error": "保存权限失败"})
		return
	}
	if s.DisconnectUser != nil {
		s.DisconnectUser(id)
	}
	c.Status(204)
}
