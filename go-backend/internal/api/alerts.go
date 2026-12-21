package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

func alertDatasetID(c *gin.Context) (string, bool) {
	id := c.Query("datasetId")
	if id == "" {
		return "", true
	}
	if len(id) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "数据集 ID 不合法"})
		return "", false
	}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "数据集 ID 不合法"})
		return "", false
	}
	return id, true
}

func (s Server) listRules(c *gin.Context) {
	id, ok := alertDatasetID(c)
	if !ok {
		return
	}
	query := s.DB.WithContext(c.Request.Context()).Model(&data.AlertRule{})
	if id != "" {
		query = query.Where("datasetId = ?", id)
	}
	query = s.scopedDatasetQuery(c, query)
	var rules []data.AlertRule
	if err := query.Find(&rules).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(rules))
	for _, r := range rules {
		items = append(items, gin.H{"id": strconv.FormatUint(r.ID, 10), "datasetId": r.DatasetID,
			"type": r.Type, "threshold": r.Threshold, "keyword": r.Keyword,
			"windowMin": r.WindowMin, "enabled": r.Enabled})
	}
	c.JSON(http.StatusOK, gin.H{"rules": items})
}

func (s Server) listAlerts(c *gin.Context) {
	id, ok := alertDatasetID(c)
	if !ok {
		return
	}
	limit, ok := alertPageInt(c, "limit", 100, 1, 500)
	if !ok {
		return
	}
	skip, ok := alertPageInt(c, "skip", 0, 0, 1000000)
	if !ok {
		return
	}
	query := s.DB.WithContext(c.Request.Context()).Model(&data.Alert{})
	if id != "" {
		query = query.Where("datasetId = ?", id)
	}
	query = s.scopedDatasetQuery(c, query)
	var unacknowledged int64
	if err := query.Session(&gorm.Session{}).Where("acknowledged = ?", false).Count(&unacknowledged).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	var alerts []data.Alert
	if err := query.Order("triggeredAt DESC").Offset(skip).Limit(limit).Find(&alerts).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(alerts))
	for _, a := range alerts {
		items = append(items, gin.H{"id": strconv.FormatUint(a.ID, 10), "datasetId": a.DatasetID,
			"type": a.Type, "severity": a.Severity, "message": a.Message, "value": a.Value,
			"triggeredAt": a.TriggeredAt.Format(time.RFC3339Nano), "acknowledged": a.Acknowledged})
	}
	c.JSON(http.StatusOK, gin.H{"alerts": items, "unacknowledgedCount": unacknowledged})
}

func (s Server) getAlertContext(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "告警 ID 不合法"})
		return
	}
	var alert data.Alert
	if err := s.DB.WithContext(c).First(&alert, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "告警不存在"})
		return
	}
	var comments []data.Comment
	if err := s.DB.WithContext(c).Joins("JOIN alert_evidence ae ON ae.commentId = comments.id").Where("ae.alertId = ?", id).Order("comments.timestamp DESC").Find(&comments).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	sampled := false
	if len(comments) == 0 {
		sampled = true
		query := s.DB.WithContext(c).Where("datasetId = ? AND timestamp <= ?", alert.DatasetID, alert.TriggeredAt)
		if alert.Type == "negativity" {
			query = query.Where("sentiment = ?", "neg")
		}
		if err := query.Order("timestamp DESC").Limit(5).Find(&comments).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
	}
	items := make([]gin.H, 0, len(comments))
	for _, row := range comments {
		var link data.ProblemCommentLink
		_ = s.DB.WithContext(c).Where("commentId = ?", row.ID).Limit(1).Find(&link).Error
		items = append(items, gin.H{"id": strconv.FormatUint(row.ID, 10), "content": row.Content, "timestamp": row.Timestamp, "sentiment": row.Sentiment, "problemId": strconv.FormatUint(link.ProblemID, 10)})
	}
	c.JSON(200, gin.H{"alertId": strconv.FormatUint(alert.ID, 10), "datasetId": alert.DatasetID, "message": alert.Message, "sampled": sampled, "comments": items})
}

func alertPageInt(c *gin.Context, name string, fallback, min, max int) (int, bool) {
	return pageInt(c, name, fallback, min, max)
}
