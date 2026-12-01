package api

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/hibiken/asynq"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/data"
	"insightscope/go-backend/internal/tasks"
)

const importMaxRows = 50000
const importMaxBytes = 64 << 20

var errImportPreviewUsed = errors.New("这个预检结果已确认导入")
var errImportDatasetID = errors.New("数据集 ID 不合法")
var errImportDatasetType = errors.New("只能向导入数据集追加 CSV")
var errImportNotRetryable = errors.New("只有失败或已取消的任务可以重试")
var errImportFileGone = errors.New("暂存文件已清理，无法重试")

var importFields = []string{"content", "author", "platform", "sentiment", "sourceId", "sourceUrl", "timestamp"}

type mappedImportRow struct {
	Number int
	Value  importComment
	Err    error
}

func importStagingDir() string {
	value := os.Getenv("IMPORT_STAGING_DIR")
	if value == "" {
		value = filepath.Join(".local", "imports")
	}
	absolute, err := filepath.Abs(value)
	if err != nil {
		return value
	}
	return absolute
}

func parseMappedImport(path string, mapping map[string]string, visit func(mappedImportRow) error) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.FieldsPerRecord = -1
	headers, err := reader.Read()
	if err != nil {
		return nil, err
	}
	if len(headers) == 0 {
		return nil, errors.New("CSV 缺少表头")
	}
	headers[0] = strings.TrimPrefix(headers[0], "\ufeff")
	indexes := make(map[string]int)
	used := make(map[int]bool)
	for _, field := range importFields {
		name := mapping[field]
		if name == "" {
			continue
		}
		index := -1
		for i, header := range headers {
			if header == name {
				index = i
				break
			}
		}
		if index < 0 || used[index] {
			return headers, fmt.Errorf("字段 %s 对应的列不存在或重复使用", field)
		}
		indexes[field] = index
		used[index] = true
	}
	if _, ok := indexes["content"]; !ok {
		return headers, errors.New("必须映射评论内容列")
	}
	for number := 1; ; number++ {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return headers, fmt.Errorf("CSV 第 %d 行格式错误：%w", number+1, err)
		}
		if number > importMaxRows {
			return headers, fmt.Errorf("每批最多 %d 行", importMaxRows)
		}
		get := func(field string) string {
			index, ok := indexes[field]
			if !ok || index >= len(cells) {
				return ""
			}
			return strings.TrimSpace(cells[index])
		}
		content, author, platform, sentiment := get("content"), get("author"), get("platform"), get("sentiment")
		row := importComment{Content: &content, Author: &author, Platform: &platform, SourceID: get("sourceId"), SourceURL: get("sourceUrl")}
		if raw := get("timestamp"); raw != "" {
			row.Timestamp, _ = json.Marshal(raw)
		}
		var rowErr error
		if content == "" {
			rowErr = errors.New("评论内容为空")
		}
		if !utf8.ValidString(content) {
			rowErr = errors.New("评论不是有效 UTF-8 文本")
		}
		if sentiment != "" {
			switch strings.ToLower(sentiment) {
			case "pos", "positive", "正面", "好评":
				sentiment = "pos"
			case "neg", "negative", "负面", "差评":
				sentiment = "neg"
			case "neu", "neutral", "中性", "中评":
				sentiment = "neu"
			default:
				rowErr = errors.New("情感值无法识别")
			}
			row.Sentiment = &sentiment
		}
		if rowErr == nil {
			rowErr = validateImportComment(row)
		}
		if rowErr == nil {
			rowErr = validateSourceURL(row.SourceURL)
		}
		if rowErr == nil {
			_, rowErr = importTimestamp(row.Timestamp, time.Now().UTC())
		}
		if err := visit(mappedImportRow{Number: number + 1, Value: row, Err: rowErr}); err != nil {
			return headers, err
		}
	}
	return headers, nil
}

func previewJSON(row data.ImportPreview) gin.H {
	var errorsList []string
	_ = json.Unmarshal([]byte(row.ErrorsJSON), &errorsList)
	return gin.H{"id": row.ID, "fileName": row.FileName, "totalCount": row.TotalCount, "validCount": row.ValidCount,
		"invalidCount": row.InvalidCount, "errors": errorsList, "expiresAt": row.ExpiresAt}
}

func (s Server) createImportPreview(c *gin.Context) {
	// Bound the multipart body before PostForm parses it.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, importMaxBytes+(1<<20))
	target := strings.TrimSpace(c.PostForm("datasetId"))
	if s.AuthEnabled {
		if target == "" {
			s.requireAdmin(c)
			if c.IsAborted() {
				return
			}
		} else if s.permissionDenied(c, target, permImport) {
			return
		}
	}
	s.cleanupExpiredImportPreviews(c.Request.Context())
	// Multipart boundaries and the mapping field add bytes beyond the CSV file itself.
	fileHeader, err := c.FormFile("file")
	if err != nil || fileHeader.Size <= 0 || fileHeader.Size > importMaxBytes {
		c.JSON(400, gin.H{"error": "请选择不超过 64 MB 的 CSV 文件"})
		return
	}
	var mapping map[string]string
	if err := json.Unmarshal([]byte(c.PostForm("mapping")), &mapping); err != nil {
		c.JSON(400, gin.H{"error": "字段映射不合法"})
		return
	}
	directory := importStagingDir()
	if err := os.MkdirAll(directory, 0700); err != nil {
		c.JSON(500, gin.H{"error": "无法准备导入目录"})
		return
	}
	staged, err := os.CreateTemp(directory, "preview-*.csv")
	if err != nil {
		c.JSON(500, gin.H{"error": "无法保存上传文件"})
		return
	}
	path := staged.Name()
	defer func() { _ = staged.Close() }()
	source, err := fileHeader.Open()
	if err != nil {
		_ = os.Remove(path)
		c.JSON(400, gin.H{"error": "无法读取上传文件"})
		return
	}
	_, copyErr := io.Copy(staged, source)
	_ = source.Close()
	_ = staged.Close()
	if copyErr != nil {
		_ = os.Remove(path)
		c.JSON(500, gin.H{"error": "上传文件保存失败"})
		return
	}
	var idBytes [32]byte
	if _, err := rand.Read(idBytes[:]); err != nil {
		_ = os.Remove(path)
		c.JSON(500, gin.H{"error": "预检失败"})
		return
	}
	preview := data.ImportPreview{ID: base64.RawURLEncoding.EncodeToString(idBytes[:]), FileName: filepath.Base(fileHeader.Filename), FilePath: path,
		DatasetID: target, MappingJSON: c.PostForm("mapping"), ErrorsJSON: "[]", ExpiresAt: time.Now().UTC().Add(24 * time.Hour)}
	if user, ok := currentUser(c); ok {
		preview.CreatedBy = user.ID
	}
	if len([]rune(preview.FileName)) > 255 {
		_ = os.Remove(path)
		c.JSON(400, gin.H{"error": "文件名过长"})
		return
	}
	issues := make([]string, 0, 20)
	samples := make([]gin.H, 0, 5)
	headers, err := parseMappedImport(path, mapping, func(row mappedImportRow) error {
		preview.TotalCount++
		if row.Err != nil {
			preview.InvalidCount++
			if len(issues) < 20 {
				issues = append(issues, fmt.Sprintf("第 %d 行：%s", row.Number, row.Err))
			}
		} else {
			preview.ValidCount++
			if len(samples) < 5 {
				samples = append(samples, gin.H{"row": row.Number, "content": *row.Value.Content, "author": *row.Value.Author})
			}
		}
		return nil
	})
	if err != nil || preview.ValidCount == 0 {
		_ = os.Remove(path)
		message := "CSV 没有可导入的有效行"
		if err != nil {
			message = err.Error()
		}
		c.JSON(400, gin.H{"error": message})
		return
	}
	encoded, _ := json.Marshal(issues)
	preview.ErrorsJSON = string(encoded)
	if err := s.DB.WithContext(c).Create(&preview).Error; err != nil {
		_ = os.Remove(path)
		c.JSON(500, gin.H{"error": "保存预检结果失败"})
		return
	}
	response := previewJSON(preview)
	response["headers"] = headers
	response["samples"] = samples
	c.JSON(201, gin.H{"preview": response})
}

func (s Server) cleanupExpiredImportPreviews(ctx context.Context) {
	_ = cleanupOldImportFiles(ctx, s.DB)
	var previews []data.ImportPreview
	if err := s.DB.WithContext(ctx).Where("expiresAt < ? AND id NOT IN (SELECT previewId FROM import_jobs)", time.Now().UTC()).Limit(100).Find(&previews).Error; err != nil {
		return
	}
	for _, preview := range previews {
		result := s.DB.WithContext(ctx).Where("id = ? AND id NOT IN (SELECT previewId FROM import_jobs)", preview.ID).Delete(&data.ImportPreview{})
		if result.Error == nil && result.RowsAffected > 0 {
			_ = os.Remove(preview.FilePath)
		}
	}
}

func cleanupOldImportFiles(ctx context.Context, db *gorm.DB) error {
	var jobs []data.ImportJob
	cutoff := time.Now().UTC().Add(-7 * 24 * time.Hour)
	if err := db.WithContext(ctx).Where("status IN ? AND updatedAt < ?", []string{"succeeded", "failed", "cancelled"}, cutoff).Limit(100).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		var path string
		err := db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var current data.ImportJob
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, job.ID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			if current.UpdatedAt.After(cutoff) || (current.Status != "succeeded" && current.Status != "failed" && current.Status != "cancelled") {
				return nil
			}
			var preview data.ImportPreview
			if err := tx.First(&preview, "id = ?", current.PreviewID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return nil
				}
				return err
			}
			if preview.FilePath == "" {
				return nil
			}
			path = preview.FilePath
			return tx.Model(&preview).Update("filePath", "").Error
		})
		if err != nil {
			return err
		}
		if path != "" {
			_ = os.Remove(path)
		}
	}
	return nil
}

func importJobJSON(job data.ImportJob) gin.H {
	return gin.H{"id": strconv.FormatUint(job.ID, 10), "datasetId": job.DatasetID, "status": job.Status,
		"totalCount": job.TotalCount, "processedCount": job.ProcessedCount, "addedCount": job.AddedCount,
		"skippedCount": job.SkippedCount, "failedCount": job.FailedCount, "errorMessage": job.ErrorMessage,
		"createdAt": job.CreatedAt, "updatedAt": job.UpdatedAt}
}

func (s Server) createImportJob(c *gin.Context) {
	var body struct{ PreviewID, DatasetID, Name, Platform string }
	if c.ShouldBindJSON(&body) != nil || body.PreviewID == "" || len(body.PreviewID) > 64 || len([]rune(body.Platform)) > 64 || (body.DatasetID == "" && (strings.TrimSpace(body.Name) == "" || len([]rune(body.Name)) > 100)) {
		c.JSON(400, gin.H{"error": "导入目标不合法"})
		return
	}
	if s.AuthEnabled {
		if body.DatasetID == "" {
			s.requireAdmin(c)
			if c.IsAborted() {
				return
			}
		} else if s.permissionDenied(c, body.DatasetID, permImport) {
			return
		}
	}
	var preview data.ImportPreview
	if err := s.DB.WithContext(c).Where("id = ? AND expiresAt > ?", body.PreviewID, time.Now().UTC()).First(&preview).Error; err != nil {
		c.JSON(404, gin.H{"error": "预检结果不存在或已过期"})
		return
	}
	if s.AuthEnabled {
		user, _ := currentUser(c)
		legacyAdminPreview := user.Role == "admin" && preview.CreatedBy == 0 && preview.DatasetID == ""
		if (!legacyAdminPreview && preview.DatasetID != body.DatasetID) || (user.Role != "admin" && preview.CreatedBy != user.ID) {
			c.JSON(403, gin.H{"error": "预检结果与账号或目标评论集不匹配"})
			return
		}
	}
	var dataset data.Dataset
	var job data.ImportJob
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var exists int64
		if err := tx.Model(&data.ImportJob{}).Where("previewId = ?", preview.ID).Count(&exists).Error; err != nil {
			return err
		}
		if exists > 0 {
			return errImportPreviewUsed
		}
		if body.DatasetID == "" {
			dataset = data.Dataset{Name: strings.TrimSpace(body.Name), Platform: strings.TrimSpace(body.Platform), Type: "imported"}
			if dataset.Platform == "" {
				dataset.Platform = "导入来源"
			}
			if err := tx.Create(&dataset).Error; err != nil {
				return err
			}
		} else {
			id, err := strconv.ParseUint(body.DatasetID, 10, 64)
			if err != nil || id == 0 {
				return errImportDatasetID
			}
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dataset, id).Error; err != nil {
				return err
			}
			if dataset.Type != "imported" {
				return errImportDatasetType
			}
		}
		datasetID := strconv.FormatUint(dataset.ID, 10)
		batch := data.ImportBatch{DatasetID: datasetID, FileName: preview.FileName, TotalCount: preview.TotalCount, ErrorsJSON: "[]"}
		if err := tx.Create(&batch).Error; err != nil {
			return err
		}
		job = data.ImportJob{PreviewID: preview.ID, DatasetID: datasetID, BatchID: batch.ID, Status: "pending", TotalCount: preview.TotalCount}
		return tx.Create(&job).Error
	})
	if err != nil {
		if errors.Is(err, errImportPreviewUsed) || errors.Is(err, errImportDatasetID) || errors.Is(err, errImportDatasetType) {
			c.JSON(400, gin.H{"error": err.Error()})
		} else if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "数据集不存在"})
		} else {
			c.JSON(500, gin.H{"error": "创建导入任务失败"})
		}
		return
	}
	if s.ImportQueue == nil || s.ImportQueue.EnqueueImport(c.Request.Context(), job.ID) != nil {
		_ = s.DB.Model(&job).Update("status", "failed").Error
		job.Status = "failed"
		job.ErrorMessage = "导入队列不可用，可稍后重试"
		_ = s.DB.Model(&job).Update("errorMessage", job.ErrorMessage).Error
		c.JSON(202, gin.H{"job": importJobJSON(job)})
		return
	}
	c.JSON(202, gin.H{"job": importJobJSON(job)})
}

func (s Server) importJobByParam(c *gin.Context) (data.ImportJob, bool) {
	id, err := strconv.ParseUint(c.Param("jobId"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "任务 ID 不合法"})
		return data.ImportJob{}, false
	}
	var job data.ImportJob
	if err := s.DB.WithContext(c).First(&job, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "任务不存在"})
		return data.ImportJob{}, false
	}
	return job, true
}

func (s Server) getImportJob(c *gin.Context) {
	job, ok := s.importJobByParam(c)
	if !ok {
		return
	}
	c.JSON(200, gin.H{"job": importJobJSON(job)})
}

func (s Server) listImportJobs(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var jobs []data.ImportJob
	if err := s.DB.WithContext(c).Where("datasetId = ?", strconv.FormatUint(id, 10)).Order("createdAt DESC").Limit(20).Find(&jobs).Error; err != nil {
		c.JSON(500, gin.H{"error": "查询导入任务失败"})
		return
	}
	items := make([]gin.H, 0, len(jobs))
	for _, job := range jobs {
		items = append(items, importJobJSON(job))
	}
	c.JSON(200, gin.H{"jobs": items})
}

func (s Server) cancelImportJob(c *gin.Context) {
	job, ok := s.importJobByParam(c)
	if !ok {
		return
	}
	if job.Status != "pending" && job.Status != "running" {
		c.JSON(409, gin.H{"error": "任务当前不能取消"})
		return
	}
	status := "cancel_requested"
	if job.Status == "pending" {
		status = "cancelled"
	}
	result := s.DB.WithContext(c).Model(&job).Where("status = ?", job.Status).Update("status", status)
	if result.Error != nil {
		c.JSON(500, gin.H{"error": "取消失败"})
		return
	}
	if result.RowsAffected == 0 {
		c.JSON(409, gin.H{"error": "任务状态已变化，请刷新后重试"})
		return
	}
	c.JSON(202, gin.H{"status": status})
}

func (s Server) retryImportJob(c *gin.Context) {
	job, ok := s.importJobByParam(c)
	if !ok {
		return
	}
	err := s.DB.WithContext(c).Transaction(func(tx *gorm.DB) error {
		var current data.ImportJob
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, job.ID).Error; err != nil {
			return err
		}
		if current.Status != "failed" && current.Status != "cancelled" {
			return errImportNotRetryable
		}
		var preview data.ImportPreview
		if err := tx.First(&preview, "id = ?", current.PreviewID).Error; err != nil || preview.FilePath == "" {
			return errImportFileGone
		}
		if _, err := os.Stat(preview.FilePath); err != nil {
			return errImportFileGone
		}
		return tx.Model(&current).Updates(map[string]any{"status": "pending", "errorMessage": ""}).Error
	})
	if err != nil {
		if errors.Is(err, errImportNotRetryable) || errors.Is(err, errImportFileGone) {
			c.JSON(409, gin.H{"error": err.Error()})
		} else {
			c.JSON(500, gin.H{"error": "重试任务失败"})
		}
		return
	}
	if s.ImportQueue == nil || s.ImportQueue.EnqueueImport(c.Request.Context(), job.ID) != nil {
		_ = s.DB.Model(&job).Update("status", "failed").Error
		c.JSON(503, gin.H{"error": "队列不可用，可稍后再次重试"})
		return
	}
	c.JSON(202, gin.H{"ok": true})
}

func (s Server) HandleImport(ctx context.Context, task *asynq.Task) error {
	var payload tasks.ImportPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		return err
	}
	var job data.ImportJob
	if err := s.DB.WithContext(ctx).First(&job, payload.JobID).Error; err != nil {
		return err
	}
	if job.Status != "pending" {
		return nil
	}
	result := s.DB.WithContext(ctx).Model(&job).Where("status = ?", "pending").Update("status", "running")
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return nil
	}
	var preview data.ImportPreview
	if err := s.DB.WithContext(ctx).First(&preview, "id = ?", job.PreviewID).Error; err != nil {
		s.failImport(job.ID, err)
		return nil
	}
	var mapping map[string]string
	if err := json.Unmarshal([]byte(preview.MappingJSON), &mapping); err != nil {
		s.failImport(job.ID, err)
		return nil
	}
	rows := make([]mappedImportRow, 0, 250)
	flush := func() error {
		if len(rows) == 0 {
			return nil
		}
		var cancelled bool
		err := s.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			var current data.ImportJob
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&current, job.ID).Error; err != nil {
				return err
			}
			if current.Status == "cancel_requested" {
				cancelled = true
				return nil
			}
			if current.Status != "running" {
				return errors.New("导入任务状态已变化")
			}
			var batch data.ImportBatch
			if err := tx.First(&batch, current.BatchID).Error; err != nil {
				return err
			}
			var dataset data.Dataset
			if err := tx.First(&dataset, "id = ?", current.DatasetID).Error; err != nil {
				return err
			}
			var issues []string
			_ = json.Unmarshal([]byte(batch.ErrorsJSON), &issues)
			seen := make(map[string]bool)
			added := 0
			for _, row := range rows {
				current.ProcessedCount++
				if row.Err != nil {
					current.FailedCount++
					if len(issues) < 20 {
						issues = append(issues, fmt.Sprintf("第 %d 行：%s", row.Number, row.Err))
					}
					continue
				}
				timestamp, err := importTimestamp(row.Value.Timestamp, time.Now().UTC())
				if err != nil {
					current.FailedCount++
					continue
				}
				comment := normalizedImport(row.Value, current.DatasetID, dataset.Platform, timestamp)
				hash := importHash(comment)
				if seen[hash] {
					current.SkippedCount++
					continue
				}
				seen[hash] = true
				var exists int64
				if err := tx.Model(&data.CommentOrigin{}).Where("datasetId = ? AND dedupHash = ?", current.DatasetID, hash).Count(&exists).Error; err != nil {
					return err
				}
				if exists > 0 {
					current.SkippedCount++
					continue
				}
				if err := tx.Create(&comment).Error; err != nil {
					return err
				}
				origin := data.CommentOrigin{CommentID: comment.ID, DatasetID: current.DatasetID, BatchID: current.BatchID, DedupHash: hash, SourceID: comment.SourceID, SourceURL: row.Value.SourceURL}
				if err := tx.Create(&origin).Error; err != nil {
					return err
				}
				current.AddedCount++
				added++
			}
			encoded, _ := json.Marshal(issues)
			if err := tx.Model(&batch).Updates(map[string]any{"addedCount": current.AddedCount, "skippedCount": current.SkippedCount, "failedCount": current.FailedCount, "errorsJson": string(encoded)}).Error; err != nil {
				return err
			}
			if err := tx.Model(&current).Updates(map[string]any{"processedCount": current.ProcessedCount, "addedCount": current.AddedCount, "skippedCount": current.SkippedCount, "failedCount": current.FailedCount}).Error; err != nil {
				return err
			}
			if added > 0 {
				return data.BumpDataVersion(tx, current.DatasetID)
			}
			return nil
		})
		rows = rows[:0]
		if err != nil {
			return err
		}
		if cancelled {
			_ = s.DB.WithContext(ctx).Model(&data.ImportJob{}).Where("id = ?", job.ID).Update("status", "cancelled").Error
			return errors.New("cancelled")
		}
		return nil
	}
	_, err := parseMappedImport(preview.FilePath, mapping, func(row mappedImportRow) error {
		if row.Number-1 <= job.ProcessedCount {
			return nil
		}
		rows = append(rows, row)
		if len(rows) >= 250 {
			return flush()
		}
		return nil
	})
	if err == nil {
		err = flush()
	}
	if err != nil {
		if err.Error() != "cancelled" {
			s.failImport(job.ID, err)
		}
		return nil
	}
	var final data.ImportJob
	if err := s.DB.WithContext(ctx).First(&final, job.ID).Error; err != nil {
		s.failImport(job.ID, err)
		return nil
	}
	if final.Status == "cancel_requested" {
		_ = s.DB.WithContext(ctx).Model(&final).Update("status", "cancelled").Error
		return nil
	}
	_, _, organizeErr := autoOrganizeProblems(s.DB.WithContext(ctx), job.DatasetID)
	update := map[string]any{"status": "succeeded"}
	if organizeErr != nil {
		update["errorMessage"] = "自动整理未完成，可在问题处理页重试"
	}
	updated := s.DB.WithContext(ctx).Model(&data.ImportJob{}).Where("id = ? AND status = ?", job.ID, "running").Updates(update)
	if updated.Error != nil {
		s.failImport(job.ID, updated.Error)
		return nil
	}
	if updated.RowsAffected == 0 {
		_ = s.DB.WithContext(ctx).Model(&data.ImportJob{}).Where("id = ? AND status = ?", job.ID, "cancel_requested").Update("status", "cancelled").Error
		return nil
	}
	_ = os.Remove(preview.FilePath)
	return nil
}

func (s Server) failImport(jobID uint64, err error) {
	_ = err
	_ = s.DB.Model(&data.ImportJob{}).Where("id = ?", jobID).Updates(map[string]any{"status": "failed", "errorMessage": "导入处理失败，请检查文件或服务日志后重试"}).Error
}

func RecoverImportJobs(ctx context.Context, db *gorm.DB, queue tasks.ImportEnqueuer, workerRestart bool) error {
	if !workerRestart {
		if err := cleanupOldImportFiles(ctx, db); err != nil {
			return err
		}
	}
	var jobs []data.ImportJob
	stale := time.Now().UTC().Add(-5 * time.Minute)
	if workerRestart {
		stale = time.Now().UTC().Add(time.Second)
	}
	if err := db.WithContext(ctx).Where("status = ? OR (status IN ? AND updatedAt < ?)", "pending", []string{"running", "cancel_requested"}, stale).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		if job.Status == "cancel_requested" {
			if err := db.WithContext(ctx).Model(&job).Update("status", "cancelled").Error; err != nil {
				return err
			}
			continue
		}
		if job.Status == "running" {
			if err := db.WithContext(ctx).Model(&job).Where("status = ?", "running").Update("status", "pending").Error; err != nil {
				return err
			}
		}
		if err := queue.EnqueueImport(ctx, job.ID); err != nil {
			return err
		}
	}
	return nil
}
