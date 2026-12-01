package api

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
)

type importBatchRequest struct {
	Name     string          `json:"name"`
	Platform string          `json:"platform"`
	FileName string          `json:"fileName"`
	Comments []importComment `json:"comments"`
}

func batchJSON(row data.ImportBatch) gin.H {
	var errors []string
	_ = json.Unmarshal([]byte(row.ErrorsJSON), &errors)
	if errors == nil {
		errors = []string{}
	}
	return gin.H{"id": strconv.FormatUint(row.ID, 10), "datasetId": row.DatasetID, "fileName": row.FileName,
		"totalCount": row.TotalCount, "addedCount": row.AddedCount, "skippedCount": row.SkippedCount,
		"failedCount": row.FailedCount, "errors": errors, "createdAt": row.CreatedAt}
}

func importIdentity(row data.Comment) string {
	if row.SourceID != "" {
		return "id:" + strings.TrimSpace(row.SourceID)
	}
	return "content:" + strings.TrimSpace(row.Content) + "|author:" + strings.TrimSpace(row.Author) + "|platform:" + strings.TrimSpace(row.Platform)
}

func importHash(row data.Comment) string {
	sum := sha256.Sum256([]byte(importIdentity(row)))
	return hex.EncodeToString(sum[:])
}

func validateSourceURL(raw string) error {
	if raw == "" {
		return nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" || parsed.User != nil {
		return errors.New("来源链接必须是无凭据的 http/https 地址")
	}
	return nil
}

func (s Server) createImportProject(c *gin.Context) {
	var body importBatchRequest
	if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Name) == "" || len([]rune(body.Name)) > 100 || len([]rune(body.Platform)) > 64 || len(body.Comments) == 0 || len(body.Comments) > 5000 {
		c.JSON(400, gin.H{"error": "项目名称或导入内容不合法"})
		return
	}
	var dataset data.Dataset
	var batch data.ImportBatch
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		dataset = data.Dataset{Name: strings.TrimSpace(body.Name), Platform: strings.TrimSpace(body.Platform), Type: "imported"}
		if dataset.Platform == "" {
			dataset.Platform = "导入来源"
		}
		if err := tx.Create(&dataset).Error; err != nil {
			return err
		}
		var err error
		batch, err = appendImportBatch(tx, strconv.FormatUint(dataset.ID, 10), dataset.Platform, body)
		return err
	})
	if err != nil {
		c.JSON(500, gin.H{"error": "导入失败：" + err.Error()})
		return
	}
	created, linked, organizeErr := autoOrganizeProblems(s.DB.WithContext(c.Request.Context()), strconv.FormatUint(dataset.ID, 10))
	c.JSON(201, gin.H{"datasetId": strconv.FormatUint(dataset.ID, 10), "batch": batchJSON(batch), "organized": gin.H{"created": created, "linked": linked}, "organizeError": errorMessage(organizeErr)})
}

func (s Server) appendImportBatch(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var body importBatchRequest
	if c.ShouldBindJSON(&body) != nil || len(body.Comments) == 0 || len(body.Comments) > 5000 {
		c.JSON(400, gin.H{"error": "评论数量须为 1–5000 条"})
		return
	}
	var batch data.ImportBatch
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var dataset data.Dataset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dataset, id).Error; err != nil {
			return err
		}
		if dataset.Type != "imported" {
			return errors.New("只有导入数据集可以追加评论")
		}
		var err error
		batch, err = appendImportBatch(tx, strconv.FormatUint(id, 10), dataset.Platform, body)
		return err
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(404, gin.H{"error": "数据集不存在"})
		return
	}
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	created, linked, organizeErr := autoOrganizeProblems(s.DB.WithContext(c.Request.Context()), strconv.FormatUint(id, 10))
	c.JSON(200, gin.H{"datasetId": strconv.FormatUint(id, 10), "batch": batchJSON(batch), "organized": gin.H{"created": created, "linked": linked}, "organizeError": errorMessage(organizeErr)})
}

func errorMessage(err error) string {
	if err != nil {
		return "自动整理暂未完成，可在问题卡片页重试"
	}
	return ""
}

func appendImportBatch(tx *gorm.DB, datasetID, platform string, body importBatchRequest) (data.ImportBatch, error) {
	if len([]rune(body.FileName)) > 255 {
		return data.ImportBatch{}, errors.New("文件名过长")
	}
	batch := data.ImportBatch{DatasetID: datasetID, FileName: strings.TrimSpace(body.FileName), TotalCount: len(body.Comments), ErrorsJSON: "[]"}
	if err := tx.Create(&batch).Error; err != nil {
		return batch, err
	}
	seen := map[string]bool{}
	issues := []string{}
	for index, raw := range body.Comments {
		if err := validateImportComment(raw); err != nil {
			batch.FailedCount++
			issues = append(issues, fmt.Sprintf("第 %d 行：%s", index+1, err))
			continue
		}
		if err := validateSourceURL(strings.TrimSpace(raw.SourceURL)); err != nil {
			batch.FailedCount++
			issues = append(issues, fmt.Sprintf("第 %d 行：%s", index+1, err))
			continue
		}
		ts, err := importTimestamp(raw.Timestamp, time.Now().UTC())
		if err != nil {
			batch.FailedCount++
			issues = append(issues, fmt.Sprintf("第 %d 行：%s", index+1, err))
			continue
		}
		comment := normalizedImport(raw, datasetID, platform, ts)
		hash := importHash(comment)
		if seen[hash] {
			batch.SkippedCount++
			continue
		}
		seen[hash] = true
		var existing int64
		if err := tx.Model(&data.CommentOrigin{}).Where("datasetId = ? AND dedupHash = ?", datasetID, hash).Count(&existing).Error; err != nil {
			return batch, err
		}
		if existing > 0 {
			batch.SkippedCount++
			continue
		}
		if err := tx.Create(&comment).Error; err != nil {
			return batch, err
		}
		origin := data.CommentOrigin{CommentID: comment.ID, DatasetID: datasetID, DedupHash: hash, BatchID: batch.ID, SourceID: comment.SourceID, SourceURL: strings.TrimSpace(raw.SourceURL)}
		if err := tx.Create(&origin).Error; err != nil {
			return batch, err
		}
		batch.AddedCount++
	}
	encoded, _ := json.Marshal(issues)
	batch.ErrorsJSON = string(encoded)
	if err := tx.Model(&batch).Updates(map[string]any{"addedCount": batch.AddedCount, "skippedCount": batch.SkippedCount, "failedCount": batch.FailedCount, "errorsJson": batch.ErrorsJSON}).Error; err != nil {
		return batch, err
	}
	if batch.AddedCount > 0 {
		if err := data.BumpDataVersion(tx, datasetID); err != nil {
			return batch, err
		}
	}
	return batch, nil
}

func (s Server) listImportBatches(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var rows []data.ImportBatch
	if err := s.DB.WithContext(c).Where("datasetId = ?", strconv.FormatUint(id, 10)).Order("createdAt DESC").Limit(50).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		items = append(items, batchJSON(row))
	}
	c.JSON(http.StatusOK, gin.H{"batches": items})
}
