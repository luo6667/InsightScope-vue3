package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/wiki"
)

const wikiSemanticLimit = 100
const wikiLocalEmbeddingURL = "http://127.0.0.1:18765/v1"
const wikiLocalEmbeddingModel = "BAAI/bge-small-zh-v1.5"
const textEmbeddingV4Model = "text-embedding-v4"
const textEmbeddingV4BatchSize = 10
const textEmbeddingV4SearchThreshold = 0.56

var wikiLocalEmbeddingClient = &http.Client{
	Transport: &http.Transport{},
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func (s Server) wikiEmbeddingProvider(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	model := ""
	if s.WikiLocalEmbeddings {
		model = wikiLocalEmbeddingModel
	}
	c.JSON(200, gin.H{"localModel": model})
}

type wikiSemanticInput struct {
	Query  string            `json:"query"`
	Tag    string            `json:"tag"`
	Module string            `json:"module"`
	Config analysis.AIConfig `json:"config"`
}

type wikiSemanticMatch struct {
	ID       uint64  `json:"id,string"`
	Title    string  `json:"title"`
	Slug     string  `json:"slug"`
	Symptoms string  `json:"symptoms"`
	Score    float64 `gorm:"-" json:"score"`
}

func (s Server) bindWikiSemantic(c *gin.Context) (wikiSemanticInput, bool) {
	var input wikiSemanticInput
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	if c.ShouldBindJSON(&input) != nil {
		c.JSON(400, gin.H{"error": "语义匹配参数不合法"})
		return input, false
	}
	ok := s.configureEmbeddings(c, &input.Config)
	return input, ok
}

func (s Server) configureEmbeddings(c *gin.Context, cfg *analysis.AIConfig) bool {
	if s.WikiLocalEmbeddings {
		*cfg = analysis.AIConfig{BaseURL: wikiLocalEmbeddingURL, Model: wikiLocalEmbeddingModel}
		return true
	}
	base, err := ai.PublicBaseURL(cfg.BaseURL)
	cfg.APIKey, cfg.Model = strings.TrimSpace(cfg.APIKey), strings.TrimSpace(cfg.Model)
	if err != nil || cfg.APIKey == "" || len(cfg.APIKey) > 1024 || cfg.Model == "" || len(cfg.Model) > 128 {
		c.JSON(400, gin.H{"error": "请配置支持 Embeddings 接口的 AI 服务和向量模型"})
		return false
	}
	cfg.BaseURL = base
	return true
}

func (s Server) searchWikiSemantically(c *gin.Context) {
	input, ok := s.bindWikiSemantic(c)
	if !ok {
		return
	}
	query := strings.TrimSpace(input.Query)
	if query == "" || utf8.RuneCountInString(query) > 500 {
		c.JSON(400, gin.H{"error": "请输入 1 至 500 字的搜索内容"})
		return
	}
	base := s.wikiSemanticPages(c)
	if tag := strings.TrimSpace(input.Tag); tag != "" {
		base = base.Where("JSON_CONTAINS(w.tags, JSON_QUOTE(?))", tag)
	}
	if module := strings.TrimSpace(input.Module); module != "" {
		base = base.Where("w.module = ?", module)
	}
	threshold := 0.35
	if s.WikiLocalEmbeddings {
		threshold = 0.55
	} else if input.Config.Model == textEmbeddingV4Model {
		threshold = textEmbeddingV4SearchThreshold
	}
	s.respondWikiSemantic(c, base, input.Config, wikiSnippet(query, 500), threshold)
}

func (s Server) matchWikiRecurrence(c *gin.Context) {
	id, ok := wikiID(c, "id")
	if !ok {
		return
	}
	page, ok := s.managedWiki(c, id)
	if !ok {
		return
	}
	input, ok := s.bindWikiSemantic(c)
	if !ok {
		return
	}
	base := s.wikiSemanticPages(c).
		Where("p.datasetId = ? AND w.id <> ? AND p.kind = 'problem' AND p.status = 'resolved' AND p.mergedInto IS NULL", page.DatasetID, id).
		Where("EXISTS (SELECT 1 FROM problem_cards source WHERE source.id = ? AND (p.createdAt < source.createdAt OR (p.createdAt = source.createdAt AND p.id < source.id)))", page.ProblemCardID).
		Where("NOT EXISTS (SELECT 1 FROM wiki_links l WHERE l.from_page_id = ? AND l.to_page_id = w.id AND l.link_type = 'recurrence_of')", id)
	s.respondWikiSemantic(c, base, input.Config, wikiSemanticText(page.Title, page.Symptoms), 0.80)
}

func (s Server) wikiSemanticPages(c *gin.Context) *gorm.DB {
	return s.wikiVisible(c, s.wikiPages(c), true).Where("w.status = ?", wiki.Published).
		Select("w.id, w.title, w.slug, w.symptoms")
}

func wikiSemanticText(title, symptoms string) string {
	return wikiSnippet(title, 160) + "\n" + wikiSnippet(symptoms, 320)
}

func (s Server) respondWikiSemantic(c *gin.Context, base *gorm.DB, cfg analysis.AIConfig, text string, threshold float64) {
	rows := []wikiSemanticMatch{}
	if err := base.Order("w.updated_at DESC, w.id DESC").Limit(wikiSemanticLimit + 1).Find(&rows).Error; err != nil {
		wikiError(c, err)
		return
	}
	limited := len(rows) > wikiSemanticLimit
	if limited {
		rows = rows[:wikiSemanticLimit]
	}
	if len(rows) == 0 {
		c.JSON(200, gin.H{"matches": rows, "limited": limited})
		return
	}
	inputs := []string{text}
	for _, row := range rows {
		inputs = append(inputs, wikiSemanticText(row.Title, row.Symptoms))
	}
	vectors, err := s.wikiEmbeddings(c.Request.Context(), cfg, inputs)
	if err != nil {
		s.embeddingUnavailable(c)
		return
	}
	matches := rankWikiMatches(rows, vectors, threshold)
	c.JSON(200, gin.H{"matches": matches, "limited": limited})
}

func (s Server) embeddingUnavailable(c *gin.Context) {
	// Leave provider response bodies and credentials out of API errors.
	if s.WikiLocalEmbeddings {
		c.JSON(502, gin.H{"error": "本地向量服务不可用，请确认服务已启动"})
		return
	}
	c.JSON(502, gin.H{"error": "向量模型请求失败，请检查 AI 服务和向量模型配置"})
}

func (s Server) wikiEmbeddings(ctx context.Context, cfg analysis.AIConfig, inputs []string) ([][]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if len(inputs) == 0 {
		return nil, errors.New("embedding input is empty")
	}
	if s.WikiLocalEmbeddings || cfg.Model != textEmbeddingV4Model {
		return s.requestEmbeddings(ctx, cfg, inputs)
	}

	vectors := make([][]float64, 0, len(inputs))
	for start := 0; start < len(inputs); start += textEmbeddingV4BatchSize {
		end := min(start+textEmbeddingV4BatchSize, len(inputs))
		batch, err := s.requestEmbeddings(ctx, cfg, inputs[start:end])
		if err != nil {
			return nil, err
		}
		if len(vectors) > 0 && len(batch[0]) != len(vectors[0]) {
			return nil, errors.New("embedding dimension changed between batches")
		}
		vectors = append(vectors, batch...)
	}
	return vectors, nil
}

func (s Server) requestEmbeddings(ctx context.Context, cfg analysis.AIConfig, inputs []string) ([][]float64, error) {
	payload, err := json.Marshal(map[string]any{"model": cfg.Model, "input": inputs, "encoding_format": "float"})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.BaseURL+"/embeddings", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := s.HTTPClient
	if s.WikiLocalEmbeddings {
		client = wikiLocalEmbeddingClient
	} else {
		req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
		if client == nil {
			client = ai.NewPublicClient()
		}
	}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, errors.New("embedding provider returned an error")
	}
	var result struct {
		Data []struct {
			Index  *int      `json:"index"`
			Vector []float64 `json:"embedding"`
		} `json:"data"`
	}
	if json.NewDecoder(io.LimitReader(response.Body, 12<<20)).Decode(&result) != nil || len(result.Data) != len(inputs) {
		return nil, errors.New("invalid embedding response")
	}
	vectors := make([][]float64, len(inputs))
	dimension := len(result.Data[0].Vector)
	if dimension == 0 || dimension > 4096 {
		return nil, errors.New("invalid embedding dimension")
	}
	for _, item := range result.Data {
		if item.Index == nil || *item.Index < 0 || *item.Index >= len(inputs) || vectors[*item.Index] != nil || len(item.Vector) != dimension {
			return nil, errors.New("invalid embedding data")
		}
		var norm float64
		for _, value := range item.Vector {
			norm = math.Hypot(norm, value)
		}
		if norm == 0 || math.IsInf(norm, 0) || math.IsNaN(norm) {
			return nil, errors.New("invalid embedding magnitude")
		}
		for index := range item.Vector {
			item.Vector[index] /= norm
		}
		vectors[*item.Index] = item.Vector
	}
	return vectors, nil
}

func rankWikiMatches(rows []wikiSemanticMatch, vectors [][]float64, threshold float64) []wikiSemanticMatch {
	matches := make([]wikiSemanticMatch, 0, len(rows))
	for i, row := range rows {
		for j, value := range vectors[0] {
			row.Score += value * vectors[i+1][j]
		}
		if row.Score >= threshold {
			row.Score = min(row.Score, 1)
			matches = append(matches, row)
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].Score > matches[j].Score })
	return matches[:min(len(matches), 10)]
}
