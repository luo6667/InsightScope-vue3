package api

import (
	"errors"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"insightscope/go-backend/internal/data"
)

func (s Server) deleteDataset(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不合法"})
		return
	}
	missing := false
	var stagedPaths []string
	err = s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		var dataset data.Dataset
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&dataset, id).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				missing = true
			}
			return err
		}
		datasetID := strconv.FormatUint(dataset.ID, 10)
		replayIDs := tx.Model(&data.ReplaySession{}).Select("id").Where("datasetId = ?", datasetID)
		if err := tx.Where("sessionId IN (?)", replayIDs).Delete(&data.ReplayItem{}).Error; err != nil {
			return err
		}
		if err := tx.Where("datasetId = ?", datasetID).Delete(&data.ReplaySession{}).Error; err != nil {
			return err
		}
		evaluationIDs := tx.Model(&data.EvaluationRun{}).Select("id").Where("datasetId = ?", datasetID)
		if err := tx.Where("runId IN (?)", evaluationIDs).Delete(&data.EvaluationPrediction{}).Error; err != nil {
			return err
		}
		if err := tx.Where("datasetId = ?", datasetID).Delete(&data.EvaluationRun{}).Error; err != nil {
			return err
		}
		if s.WorkflowQueue != nil {
			jobs := tx.Model(&data.WorkflowJob{}).Select("id").Where("datasetId = ?", datasetID)
			if err := tx.Where("jobId IN (?)", jobs).Delete(&data.WorkflowItem{}).Error; err != nil {
				return err
			}
			if err := tx.Where("datasetId = ?", datasetID).Delete(&data.WorkflowJob{}).Error; err != nil {
				return err
			}
		}
		if s.AuthEnabled {
			var pendingPaths []string
			if err := tx.Model(&data.ImportPreview{}).Where("datasetId = ?", datasetID).Pluck("filePath", &pendingPaths).Error; err != nil {
				return err
			}
			stagedPaths = append(stagedPaths, pendingPaths...)
			if err := tx.Where("datasetId = ?", datasetID).Delete(&data.ImportPreview{}).Error; err != nil {
				return err
			}
			if err := tx.Where("datasetId = ?", datasetID).Delete(&data.DatasetPermission{}).Error; err != nil {
				return err
			}
		}
		var activeImports int64
		if err := tx.Model(&data.ImportJob{}).Where("datasetId = ? AND status IN ?", datasetID, []string{"pending", "running", "cancel_requested"}).Count(&activeImports).Error; err != nil {
			return err
		}
		if activeImports > 0 {
			return errors.New("请先取消进行中的导入任务")
		}
		previewIDs := tx.Model(&data.ImportJob{}).Select("previewId").Where("datasetId = ?", datasetID)
		if err := tx.Model(&data.ImportPreview{}).Where("id IN (?)", previewIDs).Pluck("filePath", &stagedPaths).Error; err != nil {
			return err
		}
		if err := tx.Where("id IN (?)", previewIDs).Delete(&data.ImportPreview{}).Error; err != nil {
			return err
		}
		if err := tx.Where("datasetId = ?", datasetID).Delete(&data.ImportJob{}).Error; err != nil {
			return err
		}
		if err := tx.Where("datasetId = ?", datasetID).Delete(&data.ClassificationLabel{}).Error; err != nil {
			return err
		}
		var repository data.GitHubRepository
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("datasetId = ?", datasetID).First(&repository).Error; err == nil {
			issueIDs := tx.Model(&data.GitHubIssue{}).Select("id").Where("repositoryId = ?", repository.ID)
			if err := tx.Where("issueId IN (?)", issueIDs).Delete(&data.GitHubIssueComment{}).Error; err != nil {
				return err
			}
			if err := tx.Where("issueId IN (?)", issueIDs).Delete(&data.TriageEvent{}).Error; err != nil {
				return err
			}
			if err := tx.Where("repositoryId = ?", repository.ID).Delete(&data.GitHubIssue{}).Error; err != nil {
				return err
			}
			if err := tx.Where("repositoryId = ?", repository.ID).Delete(&data.FeedbackReport{}).Error; err != nil {
				return err
			}
			if err := tx.Delete(&repository).Error; err != nil {
				return err
			}
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		jobIDs := tx.Model(&data.AnalysisJob{}).Select("id").Where("datasetId = ?", datasetID)
		if err := tx.Where("jobId IN (?)", jobIDs).Delete(&data.AnalysisJobSecret{}).Error; err != nil {
			return err
		}
		problemIDs := tx.Model(&data.ProblemCard{}).Select("id").Where("datasetId = ?", datasetID)
		alertIDs := tx.Model(&data.Alert{}).Select("id").Where("datasetId = ?", datasetID)
		commentIDs := tx.Model(&data.Comment{}).Select("id").Where("datasetId = ?", datasetID)
		if err := tx.Where("alertId IN (?)", alertIDs).Delete(&data.AlertEvidence{}).Error; err != nil {
			return err
		}
		if err := tx.Where("problemId IN (?)", problemIDs).Delete(&data.ProblemEvent{}).Error; err != nil {
			return err
		}
		if err := tx.Where("problemId IN (?)", problemIDs).Delete(&data.ProblemCommentLink{}).Error; err != nil {
			return err
		}
		if err := tx.Where("commentId IN (?)", commentIDs).Delete(&data.ProblemCommentLink{}).Error; err != nil {
			return err
		}
		for _, model := range []any{&data.CommentOrigin{}, &data.ImportBatch{}, &data.ProblemReport{}, &data.ProblemCard{}} {
			if err := tx.Where("datasetId = ?", datasetID).Delete(model).Error; err != nil {
				return err
			}
		}
		for _, model := range []any{&data.Comment{}, &data.AnalysisJob{}, &data.Alert{}, &data.AlertRule{}} {
			if err := tx.Where("datasetId = ?", datasetID).Delete(model).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("datasetId = ?", datasetID).Delete(&data.DatasetReport{}).Error; err != nil {
			return err
		}
		if s.StatsRedis != nil {
			if err := tx.Exec("DELETE FROM dataset_versions WHERE datasetId = ?", datasetID).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&dataset).Error
	})
	if missing {
		c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
		return
	}
	if err != nil {
		if err.Error() == "请先取消进行中的导入任务" {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	for _, path := range stagedPaths {
		_ = os.Remove(path)
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
