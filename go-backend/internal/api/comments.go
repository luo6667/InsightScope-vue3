package api

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/data"
)

func commentPageInt(c *gin.Context, name string, fallback int) (int, bool) {
	if c.Query(name) == "" {
		return fallback, true
	}
	value, err := strconv.Atoi(c.Query(name))
	max := 100
	if name == "page" {
		max = 1_000_000
	}
	if err != nil || value < 1 || value > max {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数校验失败"})
		return 0, false
	}
	return value, true
}

func escapeLike(value string) string {
	return strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(value)
}

func commentSourceURLs(db *gorm.DB, comments []data.Comment) (map[uint64]string, error) {
	links := make(map[uint64]string, len(comments))
	if len(comments) == 0 {
		return links, nil
	}
	ids := make([]uint64, 0, len(comments))
	for _, comment := range comments {
		ids = append(ids, comment.ID)
	}
	var origins []data.CommentOrigin
	if err := db.Where("commentId IN ?", ids).Find(&origins).Error; err != nil {
		return nil, err
	}
	for _, origin := range origins {
		links[origin.CommentID] = origin.SourceURL
	}
	return links, nil
}

func (s Server) listComments(c *gin.Context) {
	if c.Query("problemId") != "" {
		c.Header("Cache-Control", "no-store")
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || len(c.Param("id")) > 64 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID 不合法"})
		return
	}
	page, ok := commentPageInt(c, "page", 1)
	if !ok {
		return
	}
	limit, ok := commentPageInt(c, "limit", 20)
	if !ok {
		return
	}
	query, ok := commentFilter(c, s.DB, id)
	if !ok {
		return
	}

	var dataset data.Dataset
	if err := s.DB.WithContext(c.Request.Context()).Select("id").First(&dataset, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "数据集不存在"})
		} else {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		}
		return
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	var comments []data.Comment
	if err := query.Order("timestamp DESC, id DESC").Offset((page - 1) * limit).Limit(limit).Find(&comments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "服务器内部错误"})
		return
	}
	links, err := commentSourceURLs(s.DB.WithContext(c), comments)
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	rows := make([]gin.H, 0, len(comments))
	for _, row := range comments {
		topics, keywords := row.Topics, row.Keywords
		if topics == nil {
			topics = []string{}
		}
		if keywords == nil {
			keywords = []string{}
		}
		rows = append(rows, gin.H{"id": strconv.FormatUint(row.ID, 10), "content": row.Content,
			"author": row.Author, "platform": row.Platform, "timestamp": row.Timestamp, "sourceUrl": links[row.ID],
			"sentiment": row.Sentiment, "sentimentScore": row.SentimentScore,
			"sentimentDimensions": row.SentimentDimensions,
			"topics":              topics, "keywords": keywords, "analyzed": row.Analyzed})
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "page": page, "limit": limit, "comments": rows})
}

func (s Server) getComment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(400, gin.H{"error": "数据集 ID 不合法"})
		return
	}
	commentID, err := strconv.ParseUint(c.Param("cid"), 10, 64)
	if err != nil || commentID == 0 {
		c.JSON(400, gin.H{"error": "评论 ID 不合法"})
		return
	}
	var row data.Comment
	if err := s.DB.WithContext(c).Where("id = ? AND datasetId = ?", commentID, strconv.FormatUint(id, 10)).First(&row).Error; err != nil {
		c.JSON(404, gin.H{"error": "评论不存在"})
		return
	}
	links, err := commentSourceURLs(s.DB.WithContext(c), []data.Comment{row})
	if err != nil {
		c.JSON(500, gin.H{"error": "服务器内部错误"})
		return
	}
	c.JSON(200, gin.H{"comment": gin.H{"id": strconv.FormatUint(row.ID, 10), "content": row.Content,
		"author": row.Author, "platform": row.Platform, "timestamp": row.Timestamp, "sourceUrl": links[row.ID],
		"sentiment": row.Sentiment, "sentimentScore": row.SentimentScore, "sentimentDimensions": row.SentimentDimensions,
		"topics": row.Topics, "keywords": row.Keywords, "analyzed": row.Analyzed}})
}
