package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"insightscope/go-backend/internal/ai"
	"insightscope/go-backend/internal/analysis"
	"insightscope/go-backend/internal/data"
)

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}
type chatInput struct {
	Evaluation  *evaluationRequest `json:"evaluation"`
	DatasetID   string             `json:"datasetId"`
	BaseURL     string             `json:"baseUrl"`
	APIKey      string             `json:"apiKey"`
	Model       string             `json:"model"`
	Messages    []chatMessage      `json:"messages"`
	Temperature *float64           `json:"temperature"`
}

func (s Server) streamAI(c *gin.Context) {
	s.streamAIWithPermission(c, permReports)
}

func (s Server) streamProblemAI(c *gin.Context) {
	s.streamAIWithPermission(c, permProblems)
}

func (s Server) streamAIWithPermission(c *gin.Context, permission string) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 10<<20)
	var input chatInput
	if c.ShouldBindJSON(&input) != nil || len(strings.TrimSpace(input.BaseURL)) > 2048 || len(strings.TrimSpace(input.APIKey)) > 1024 || len(strings.TrimSpace(input.Model)) > 128 || len(input.Messages) < 1 || len(input.Messages) > 50 {
		c.JSON(400, gin.H{"error": "参数校验失败"})
		return
	}
	if s.AuthEnabled {
		id, err := strconv.ParseUint(input.DatasetID, 10, 64)
		if err != nil || id == 0 {
			c.JSON(400, gin.H{"error": "必须指定评论集"})
			return
		}
		if s.permissionDenied(c, input.DatasetID, permission) {
			return
		}
		var dataset data.Dataset
		if s.DB.WithContext(c).Select("id").First(&dataset, id).Error != nil {
			c.JSON(404, gin.H{"error": "评论集不存在"})
			return
		}
	}
	input.APIKey = strings.Join(strings.Fields(input.APIKey), "")
	if s.WorkflowQueue != nil && permission == permProblems {
		datasetNumber, parseErr := strconv.ParseUint(input.DatasetID, 10, 64)
		if parseErr != nil || datasetNumber == 0 {
			c.JSON(400, gin.H{"error": "评论集 ID 不合法"})
			return
		}
		job, err := activeWorkflow(s.DB.WithContext(c), strconv.FormatUint(datasetNumber, 10))
		if err != nil {
			c.JSON(500, gin.H{"error": "自动任务状态检查失败"})
			return
		}
		if job.ID != 0 {
			c.JSON(409, gin.H{"error": errWorkflowConflict.Error(), "taskUrl": "/analysis?dataset=" + input.DatasetID})
			return
		}
	}
	input.Model = strings.TrimSpace(input.Model)
	if input.APIKey == "" || input.Model == "" {
		c.JSON(400, gin.H{"error": "参数校验失败"})
		return
	}
	for _, message := range input.Messages {
		if message.Role != "system" && message.Role != "user" && message.Role != "assistant" {
			c.JSON(400, gin.H{"error": "参数校验失败"})
			return
		}
	}
	temperature := 0.7
	if input.Temperature != nil {
		if *input.Temperature < 0 || *input.Temperature > 2 {
			c.JSON(400, gin.H{"error": "参数校验失败"})
			return
		}
		temperature = *input.Temperature
	}
	base, err := ai.PublicBaseURL(input.BaseURL)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	var capture *evaluationCapture
	if input.Evaluation != nil {
		if permission != permProblems {
			evaluationError(c, errEvaluationInput)
			return
		}
		capture, err = s.prepareEvaluationStream(c, &input, analysis.AIConfig{BaseURL: base, Model: input.Model, Temperature: temperature})
		if err != nil {
			evaluationError(c, err)
			return
		}
	}
	var captured bytes.Buffer
	complete := false
	if capture != nil {
		defer func() {
			if err := s.finishEvaluationStream(c.Request.Context(), capture, captured.Bytes(), complete); err != nil && strings.HasPrefix(c.Writer.Header().Get("Content-Type"), "text/event-stream") {
				_, _ = c.Writer.Write([]byte("\ndata: {\"evaluationError\":\"评估原始判断保存失败，请重试\"}\n\n"))
				c.Writer.Flush()
			}
		}()
	}
	upstreamBody, _ := json.Marshal(gin.H{"model": input.Model, "messages": input.Messages, "stream": true, "temperature": temperature, "max_tokens": 2000})
	req, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, base+"/chat/completions", bytes.NewReader(upstreamBody))
	if err != nil {
		c.JSON(400, gin.H{"error": "baseUrl格式无效"})
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+input.APIKey)
	client := s.HTTPClient
	if client == nil {
		client = ai.NewPublicClient()
	}
	res, err := client.Do(req)
	if err != nil {
		c.JSON(502, gin.H{"error": "无法连接 AI 服务，请检查 Base URL"})
		return
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		content, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
		contentType := res.Header.Get("Content-Type")
		if contentType == "" {
			contentType = "application/json"
		}
		c.Data(res.StatusCode, contentType, content)
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(200)
	c.Writer.Flush()
	buf := make([]byte, 4096)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if capture != nil && captured.Len()+n <= 2<<20 {
				_, _ = captured.Write(buf[:n])
			} else if capture != nil {
				complete = false
				return
			}
			if _, writeErr := c.Writer.Write(buf[:n]); writeErr != nil {
				return
			}
			c.Writer.Flush()
		}
		if err != nil {
			complete = err == io.EOF
			return
		}
	}
}
