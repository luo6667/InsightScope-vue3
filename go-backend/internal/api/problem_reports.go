package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

func problemReportJSON(row data.ProblemReport) gin.H {
	var metrics any
	var refs any
	_ = json.Unmarshal([]byte(row.Metrics), &metrics)
	_ = json.Unmarshal([]byte(row.ReferencesJSON), &refs)
	return gin.H{"id": strconv.FormatUint(row.ID, 10), "datasetId": row.DatasetID, "content": row.Content,
		"metrics": metrics, "references": refs, "createdAt": row.CreatedAt}
}

func (s Server) listProblemReports(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var rows []data.ProblemReport
	if err := s.DB.WithContext(c).Where("datasetId = ?", strconv.FormatUint(id, 10)).Order("createdAt DESC").Limit(50).Find(&rows).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, row := range rows {
		items = append(items, problemReportJSON(row))
	}
	c.JSON(200, gin.H{"reports": items})
}

func (s Server) createProblemReport(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	datasetID := strconv.FormatUint(id, 10)
	var dataset data.Dataset
	if err := s.DB.WithContext(c).First(&dataset, id).Error; err != nil {
		c.JSON(404, gin.H{"error": "数据集不存在"})
		return
	}
	var cards []data.ProblemCard
	if err := s.DB.WithContext(c).Where("datasetId = ? AND mergedInto IS NULL AND kind = ?", datasetID, "problem").Order("FIELD(priority, 'high', 'medium', 'low'), updatedAt DESC").Find(&cards).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	var users []data.User
	if err := s.DB.WithContext(c).Select("id", "displayName").Find(&users).Error; err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	userNames := make(map[uint64]string, len(users))
	for _, user := range users {
		userNames[user.ID] = user.DisplayName
	}
	metrics := gin.H{"problems": len(cards), "pending": 0, "inProgress": 0, "resolved": 0, "ignored": 0, "comments": 0}
	lines := []string{fmt.Sprintf("# %s 用户反馈处理报告", dataset.Name), "", fmt.Sprintf("生成时间：%s", time.Now().UTC().Format(time.RFC3339)), "", "## 问题与处理进度", ""}
	refs := make([]gin.H, 0)
	referencedCards := make([]uint64, 0, len(cards))
	for _, card := range cards {
		if err := validateProblemRecurrence(s.DB.WithContext(c), &card); err != nil {
			c.JSON(500, gin.H{"error": "新增反馈提醒查询失败"})
			return
		}
		var count int64
		if err := s.DB.WithContext(c).Model(&data.ProblemCommentLink{}).Where("problemId = ?", card.ID).Count(&count).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
		metrics["comments"] = metrics["comments"].(int) + int(count)
		switch card.Status {
		case "pending":
			metrics["pending"] = metrics["pending"].(int) + 1
		case "in_progress":
			metrics["inProgress"] = metrics["inProgress"].(int) + 1
		case "resolved":
			metrics["resolved"] = metrics["resolved"].(int) + 1
		case "ignored":
			metrics["ignored"] = metrics["ignored"].(int) + 1
		}
		lines = append(lines, fmt.Sprintf("### %s（%d 条；%s / %s）", card.Title, count, problemStatusLabel(card.Status), problemPriorityLabel(card.Priority)))
		if card.AssigneeID != nil {
			name := userNames[*card.AssigneeID]
			if name == "" {
				name = "历史成员"
			}
			lines = append(lines, "负责人："+name)
		}
		if card.DueAt != nil {
			lines = append(lines, "截止时间："+card.DueAt.Format(time.RFC3339))
		}
		if card.Note != "" {
			lines = append(lines, "处理记录："+card.Note)
		}
		var events []data.ProblemEvent
		if err := s.DB.WithContext(c).Where("problemId = ?", card.ID).Order("createdAt DESC, id DESC").Limit(10).Find(&events).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
		if len(events) > 0 {
			lines = append(lines, "最近处理历史：")
			for _, event := range events {
				actor := "历史操作"
				if event.ActorID != nil {
					actor = userNames[*event.ActorID]
					if actor == "" {
						actor = "历史成员"
					}
				}
				lines = append(lines, fmt.Sprintf("- %s · %s · %s", event.CreatedAt.Format(time.RFC3339), actor, strings.ReplaceAll(problemEventDetail(event), "\n", " ")))
			}
		}
		if card.EffectiveAt != nil && card.Status == "resolved" {
			lines = append(lines, "实际生效时间："+card.EffectiveAt.Format(time.RFC3339))
			lines = append(lines, "已解决为人工处理状态，不代表已验证修复效果。")
		}
		if card.RecurrenceAt != nil && card.RecurrenceCommentID != nil {
			lines = append(lines, fmt.Sprintf("待核查提醒：修复后出现新增同类负面反馈，评论 #%d；由人工确认是否重新处理。", *card.RecurrenceCommentID))
		}
		var comments []data.Comment
		if err := s.DB.WithContext(c).Select("comments.*").Joins("JOIN problem_comment_links pcl ON pcl.commentId = comments.id").Joins("LEFT JOIN comment_origins co ON co.commentId = comments.id").Where("pcl.problemId = ?", card.ID).Order("(co.sourceUrl <> '') DESC, comments.timestamp DESC").Limit(3).Find(&comments).Error; err != nil {
			c.JSON(500, gin.H{"error": "服务器内部错误"})
			return
		}
		for _, comment := range comments {
			var origin data.CommentOrigin
			_ = s.DB.WithContext(c).Where("commentId = ?", comment.ID).Limit(1).Find(&origin).Error
			snippet := strings.ReplaceAll(truncateFeed(comment.Content, 120), "\n", " ")
			line := fmt.Sprintf("- 评论 #%d：%s", comment.ID, snippet)
			if origin.SourceURL != "" {
				line += fmt.Sprintf(" [原文](%s)", origin.SourceURL)
			}
			lines = append(lines, line)
			refs = append(refs, gin.H{"problemId": strconv.FormatUint(card.ID, 10), "commentId": strconv.FormatUint(comment.ID, 10), "content": snippet, "sourceUrl": origin.SourceURL})
		}
		if len(comments) > 0 {
			referencedCards = append(referencedCards, card.ID)
		}
		lines = append(lines, "")
	}
	if len(refs) == 0 {
		lines = append(lines, "暂无已归类评论。")
	}
	lines = append(lines, "## 指标快照", fmt.Sprintf("- 问题卡片：%d；已归类评论：%d", len(cards), metrics["comments"]), fmt.Sprintf("- 待研判：%d；处理中：%d；已解决：%d；忽略：%d", metrics["pending"], metrics["inProgress"], metrics["resolved"], metrics["ignored"]), "", "报告保存生成时的指标与评论引用；后续调整不会改写此快照。")
	metricsJSON, _ := json.Marshal(metrics)
	refsJSON, _ := json.Marshal(refs)
	row := data.ProblemReport{DatasetID: datasetID, Content: strings.Join(lines, "\n"), Metrics: string(metricsJSON), ReferencesJSON: string(refsJSON)}
	notice, err := s.workflowReportNotice(s.DB.WithContext(c.Request.Context()), datasetID)
	if err != nil {
		c.JSON(500, gin.H{"error": "查询自动任务状态失败，请重试生成报告"})
		return
	}
	row.Content = notice + row.Content
	err = s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, datasetID); err != nil {
			return err
		}
		if len(referencedCards) > 0 {
			var count int64
			if err := tx.Model(&data.ProblemCard{}).Where("datasetId = ? AND id IN ?", datasetID, referencedCards).Count(&count).Error; err != nil {
				return err
			}
			if count != int64(len(referencedCards)) {
				return gorm.ErrRecordNotFound
			}
		}
		return tx.Create(&row).Error
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(409, gin.H{"error": "报告关联的问题卡片已变更，请重新生成"})
		return
	}
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(201, gin.H{"report": problemReportJSON(row)})
}
