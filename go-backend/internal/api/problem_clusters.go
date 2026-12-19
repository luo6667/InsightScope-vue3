package api

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

const (
	problemClusterPreviewRoute       = "/datasets/:id/problems/semantic-clusters/preview"
	problemClusterLimit              = 100
	problemClusterSimilarity         = 0.73
	textEmbeddingV4ClusterSimilarity = 0.68
)

var errProblemClusterStale = errors.New("部分评论已归类或不再符合条件，请重新聚类")

type clusterComment struct {
	ID      uint64 `json:"id,string"`
	Content string `json:"content"`
}

type problemCluster struct {
	Title    string           `json:"title"`
	Comments []clusterComment `json:"comments"`
}

func clusterCandidates(db *gorm.DB, datasetID string) *gorm.DB {
	return db.Model(&data.Comment{}).
		Where("datasetId = ? AND analyzed = ? AND sentiment = 'neg' AND TRIM(content) <> ''", datasetID, true).
		Where("NOT EXISTS (SELECT 1 FROM problem_comment_links WHERE commentId = comments.id)")
}

func (s Server) previewProblemClusters(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var input struct {
		Config analysis.AIConfig `json:"config"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "语义聚类参数不合法"})
		return
	}
	if !s.configureEmbeddings(c, &input.Config) {
		return
	}
	db := s.DB.WithContext(c.Request.Context())
	var dataset data.Dataset
	if err := db.Select("id").First(&dataset, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(404, gin.H{"error": "数据集不存在"})
		} else {
			_ = c.Error(err)
			c.JSON(500, gin.H{"error": "读取数据集失败"})
		}
		return
	}
	var rows []clusterComment
	if err := clusterCandidates(db, strconv.FormatUint(id, 10)).Select("id", "content").
		Order("timestamp DESC, id DESC").Limit(problemClusterLimit + 1).Find(&rows).Error; err != nil {
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "读取待聚类评论失败"})
		return
	}
	limited := len(rows) > problemClusterLimit
	texts := make([]string, 0, min(len(rows), problemClusterLimit))
	comments := make([]clusterComment, 0, cap(texts))
	for _, row := range rows[:min(len(rows), problemClusterLimit)] {
		row.Content = wikiSnippet(row.Content, 500)
		if row.Content != "" {
			comments = append(comments, row)
			texts = append(texts, row.Content)
		}
	}
	clusters := []problemCluster{}
	if len(comments) >= 2 {
		vectors, err := s.wikiEmbeddings(c.Request.Context(), input.Config, texts)
		if err != nil {
			s.embeddingUnavailable(c)
			return
		}
		threshold := problemClusterSimilarity
		if !s.WikiLocalEmbeddings && input.Config.Model == textEmbeddingV4Model {
			threshold = textEmbeddingV4ClusterSimilarity
		}
		for _, group := range groupSimilarComments(vectors, threshold) {
			cluster := problemCluster{Title: wikiSnippet(strings.Join(strings.Fields(texts[group[0]]), " "), 80)}
			for _, index := range group {
				cluster.Comments = append(cluster.Comments, comments[index])
			}
			clusters = append(clusters, cluster)
		}
	}
	c.Header("Cache-Control", "no-store")
	c.JSON(200, gin.H{"clusters": clusters, "scanned": len(comments), "limited": limited})
}

// Complete-link clustering requires every pair in a group to meet the threshold.
// Merge the closest groups first to keep a borderline comment from chaining issues together.
func groupSimilarComments(vectors [][]float64, threshold float64) [][]int {
	groups := make([][]int, len(vectors))
	similarity := make([][]float64, len(vectors))
	for i, vector := range vectors {
		groups[i] = []int{i}
		similarity[i] = make([]float64, i)
		for j := range i {
			for k, value := range vector {
				similarity[i][j] += value * vectors[j][k]
			}
		}
	}
	for {
		left, right, best := -1, -1, threshold
		for i, group := range groups {
			if group == nil {
				continue
			}
			for j, score := range similarity[i] {
				if groups[j] != nil && score >= threshold && (left == -1 || score > best) {
					left, right, best = j, i, score
				}
			}
		}
		if left == -1 {
			break
		}
		groups[left] = append(groups[left], groups[right]...)
		groups[right] = nil
		for i, group := range groups {
			if i == left || group == nil {
				continue
			}
			a, b := max(left, i), min(left, i)
			similarity[a][b] = min(similarity[a][b], similarity[max(right, i)][min(right, i)])
		}
	}
	result := make([][]int, 0)
	for _, group := range groups {
		if len(group) >= 2 {
			slices.Sort(group)
			result = append(result, group)
		}
	}
	return result
}

func (s Server) confirmProblemCluster(c *gin.Context) {
	id, ok := feedID(c)
	if !ok {
		return
	}
	var input struct {
		Title      string   `json:"title"`
		CommentIDs []string `json:"commentIds"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "语义工单参数不合法"})
		return
	}
	title := strings.TrimSpace(input.Title)
	if title == "" || utf8.RuneCountInString(title) > 200 || len(input.CommentIDs) < 2 || len(input.CommentIDs) > problemClusterLimit {
		c.JSON(400, gin.H{"error": "请输入工单标题并选择 2 至 100 条评论"})
		return
	}
	ids := make([]uint64, 0, len(input.CommentIDs))
	seen := make(map[uint64]bool, len(input.CommentIDs))
	for _, raw := range input.CommentIDs {
		commentID, err := strconv.ParseUint(raw, 10, 64)
		if err != nil || commentID == 0 || seen[commentID] {
			c.JSON(400, gin.H{"error": "评论 ID 重复或不合法"})
			return
		}
		seen[commentID] = true
		ids = append(ids, commentID)
	}
	datasetID := strconv.FormatUint(id, 10)
	actor := problemActor(c)
	var cardID uint64
	err := s.DB.WithContext(c.Request.Context()).Transaction(func(tx *gorm.DB) error {
		if err := lockProblemDataset(tx, datasetID); err != nil {
			return err
		}
		var eligible []uint64
		if err := clusterCandidates(tx, datasetID).Where("id IN ?", ids).
			Clauses(clause.Locking{Strength: "UPDATE"}).Pluck("id", &eligible).Error; err != nil {
			return err
		}
		if len(eligible) != len(ids) {
			return errProblemClusterStale
		}
		createdTitles := map[string]uint64{}
		item := suggestionConfirmation{Reason: "语义聚类后人工确认"}
		for _, commentID := range ids {
			if err := linkSuggestion(tx, datasetID, commentID, 0, title, item, createdTitles, actor, "semantic_cluster", &cardID); err != nil {
				return err
			}
			createdTitles[title] = cardID
		}
		return nil
	})
	switch {
	case err == nil:
		c.JSON(200, gin.H{"problemId": strconv.FormatUint(cardID, 10)})
	case errors.Is(err, errProblemClusterStale), errors.Is(err, errProblemCommentAssigned):
		c.JSON(409, gin.H{"error": errProblemClusterStale.Error()})
	case errors.Is(err, errProblemTypeLimit):
		c.JSON(409, gin.H{"error": err.Error()})
	case errors.Is(err, gorm.ErrRecordNotFound):
		c.JSON(404, gin.H{"error": "数据集或评论不存在"})
	default:
		_ = c.Error(err)
		c.JSON(500, gin.H{"error": "工单写入失败，请重试"})
	}
}
