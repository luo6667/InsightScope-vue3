package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

var reportSourceKey = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,100}$`)

func datasetReportJSON(row data.DatasetReport) gin.H {
	var metrics any
	_ = json.Unmarshal([]byte(row.Metrics), &metrics)
	return gin.H{"id": strconv.FormatUint(row.ID, 10), "datasetId": row.DatasetID, "datasetName": row.DatasetName,
		"content": row.Content, "metrics": metrics, "createdAt": row.CreatedAt}
}

func (s Server) listDatasetReports(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var rows []data.DatasetReport
	if err := s.DB.WithContext(c.Request.Context()).Where("datasetId = ?", strconv.FormatUint(id, 10)).
		Order("createdAt DESC").Limit(100).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		items = append(items, datasetReportJSON(row))
	}
	c.JSON(200, gin.H{"reports": items})
}

func (s Server) createDatasetReport(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var body struct {
		SourceKey   string          `json:"sourceKey"`
		DatasetName string          `json:"datasetName"`
		Content     string          `json:"content"`
		Metrics     json.RawMessage `json:"metrics"`
		CreatedAt   string          `json:"createdAt"`
	}
	if c.ShouldBindJSON(&body) != nil || !reportSourceKey.MatchString(body.SourceKey) || strings.HasPrefix(body.SourceKey, "workflow:") || strings.TrimSpace(body.Content) == "" ||
		len([]rune(body.Content)) > 200000 || len([]rune(body.DatasetName)) > 255 || (len(body.Metrics) > 0 && !json.Valid(body.Metrics)) {
		c.JSON(400, gin.H{"error": "报告内容或来源标识不合法"})
		return
	}
	var ds data.Dataset
	if err := s.DB.WithContext(c.Request.Context()).First(&ds, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "数据集不存在"})
		return
	}
	name := strings.TrimSpace(body.DatasetName)
	if name == "" {
		name = ds.Name
	}
	metrics := "null"
	if len(body.Metrics) > 0 {
		metrics = string(body.Metrics)
	}
	createdAt := time.Now().UTC()
	if body.CreatedAt != "" {
		parsed, err := time.Parse(time.RFC3339Nano, body.CreatedAt)
		if err != nil {
			c.JSON(400, gin.H{"error": "报告时间不合法"})
			return
		}
		createdAt = parsed.UTC()
	}
	row := data.DatasetReport{DatasetID: strconv.FormatUint(id, 10), SourceKey: body.SourceKey, DatasetName: name, Content: body.Content, Metrics: metrics, CreatedAt: createdAt}
	notice, err := s.workflowReportNotice(s.DB.WithContext(c.Request.Context()), row.DatasetID)
	if err != nil {
		c.JSON(500, gin.H{"error": "查询自动任务状态失败，请重试保存报告"})
		return
	}
	row.Content = notice + row.Content
	if err := s.DB.WithContext(c.Request.Context()).Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "datasetId"}, {Name: "sourceKey"}}, DoNothing: true}).Create(&row).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	if err := s.DB.WithContext(c.Request.Context()).Where("datasetId = ? AND sourceKey = ?", row.DatasetID, row.SourceKey).First(&row).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"report": datasetReportJSON(row)})
}

func (s Server) deleteDatasetReport(c *gin.Context) {
	s.deleteReport(c, &data.DatasetReport{})
}

func (s Server) deleteProblemReport(c *gin.Context) {
	s.deleteReport(c, &data.ProblemReport{})
}

func (s Server) deleteReport(c *gin.Context, report any) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	reportID, err := strconv.ParseUint(c.Param("reportId"), 10, 64)
	if err != nil || reportID == 0 {
		c.JSON(400, gin.H{"error": "报告 ID 不合法"})
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	err = s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		result := tx.Where("id = ? AND datasetId = ?", reportID, datasetID).Delete(report)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		if _, weekly := report.(*data.DatasetReport); weekly {
			return tx.Model(&data.WorkflowJob{}).Where("datasetId = ? AND reportId = ?", datasetID, reportID).Update("reportId", nil).Error
		}
		return nil
	})
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "报告不存在"})
	case err != nil:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "服务器内部错误"})
	default:
		c.JSON(200, gin.H{"ok": true})
	}
}
