package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"insightscope/go-backend/internal/analysis"
)

func TestWorkflowComparisonUsesOneHoldoutAndReportsBothArms(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s, mock := writeTestServer(t)
	mock.ExpectQuery("SELECT .*problem_cards.*datasetId").WithArgs("7").
		WillReturnRows(sqlmock.NewRows([]string{"id", "title", "kind"}).AddRow(1, "登录闪退", "problem"))
	reviews := func() *sqlmock.Rows {
		return sqlmock.NewRows([]string{"commentId", "content", "goldKind", "goldProblemId"}).
			AddRow(10, "登录闪退，无法继续", "problem", 1).
			AddRow(11, "登录后频繁闪退", "problem", 1).
			AddRow(12, "界面挺好看", "praise", nil).
			AddRow(13, "登录闪退，应用退出", "problem", 1).
			AddRow(14, "暂时没意见", "uncertain", nil)
	}
	expectReviews := func() {
		mock.ExpectQuery("SELECT .* FROM evaluation_predictions AS ep JOIN evaluation_runs er .*er.datasetId = .*").
			WithArgs("7", "valid", "problem", "praise", "uncertain", 1000).WillReturnRows(reviews())
	}
	expectReviews()
	mock.ExpectQuery("SELECT .* FROM wiki_pages AS w JOIN problem_cards p .*p.datasetId = .*").
		WithArgs("7", "problem", "published", 300).
		WillReturnRows(sqlmock.NewRows([]string{"problem_card_id", "title", "symptoms"}).AddRow(1, "登录闪退", "登录闪退"))
	expectReviews()

	calls := 0
	s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
		calls++
		var payload struct {
			Model    string `json:"model"`
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		var input struct {
			Comments []struct {
				ID string `json:"commentId"`
			} `json:"comments"`
			References []workflowReference `json:"references"`
		}
		if err := json.Unmarshal([]byte(payload.Messages[1].Content), &input); err != nil {
			t.Fatal(err)
		}
		if payload.Model != "test" || len(input.Comments) != 2 || input.Comments[0].ID != "10" || input.Comments[1].ID != "13" {
			t.Errorf("both arms should receive the configured model and the same holdout: %+v", input)
		}
		if calls == 1 && len(input.References) != 0 || calls == 2 && len(input.References) == 0 {
			t.Errorf("unexpected references for request %d: %+v", calls, input.References)
		}
		promptTokens := 60
		last := workflowSuggestion{CommentID: "13", Kind: "uncertain"}
		if calls == 2 {
			last.Kind, last.ProblemID = "problem", "1"
			promptTokens = 75
			for _, ref := range input.References {
				if strings.Contains(ref.Example, "无法继续") || strings.Contains(ref.Example, "应用退出") {
					t.Error("holdout leaked into reference examples")
				}
			}
		}
		predictions, _ := json.Marshal([]workflowSuggestion{{CommentID: "10", Kind: "problem", ProblemID: "1"}, last})
		body, _ := json.Marshal(map[string]any{
			"choices": []any{map[string]any{"message": map[string]string{"content": string(predictions)}}},
			"usage":   map[string]int{"prompt_tokens": promptTokens, "completion_tokens": 15, "total_tokens": promptTokens + 15},
		})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
	})}

	response := requestJSON(s, http.MethodPost, "/api/datasets/7/classification-comparison", workflowTestConfig)
	if response.Code != 200 || calls != 2 {
		t.Fatalf("status=%d requests=%d body=%s", response.Code, calls, response.Body)
	}
	var report *workflowComparison
	for _, line := range strings.Split(response.Body.String(), "\n") {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var event workflowComparisonEvent
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &event); err != nil {
			t.Fatal(err)
		}
		if event.Result != nil {
			report = event.Result
		}
	}
	if report == nil || report.SampleSize != 2 || report.Baseline.Correct != 1 || report.Enhanced.Correct != 2 ||
		report.Baseline.Usage.Total != 75 || report.Enhanced.Usage.Total != 90 {
		t.Fatalf("unexpected comparison: %+v, body=%s", report, response.Body)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWorkflowComparisonChecksAlternateSamplesBeforeCallingModel(t *testing.T) {
	for _, tt := range []struct {
		name, wikiTitle string
		wantCalls       int
	}{
		{"related Wiki in alternate sample", "登录闪退", 2},
		{"published Wiki without a match", "屏幕亮度", 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s, mock := writeTestServer(t)
			mock.ExpectQuery("SELECT .*problem_cards.*datasetId").WithArgs("7").
				WillReturnRows(sqlmock.NewRows([]string{"id", "title", "kind"}).AddRow(1, tt.wikiTitle, "problem"))
			expectReviews := func() {
				mock.ExpectQuery("SELECT .* FROM evaluation_predictions AS ep JOIN evaluation_runs er .*er.datasetId = .*").
					WithArgs("7", "valid", "problem", "praise", "uncertain", 1000).
					WillReturnRows(sqlmock.NewRows([]string{"commentId", "content", "goldKind", "goldProblemId"}).
						AddRow(10, "滑动卡住", "uncertain", nil).
						AddRow(11, "登录就闪退", "problem", 1).
						AddRow(12, "小票遗失", "uncertain", nil).
						AddRow(13, "退款太慢", "uncertain", nil).
						AddRow(14, "明天到货", "uncertain", nil))
			}
			expectReviews()
			mock.ExpectQuery("SELECT .* FROM wiki_pages AS w JOIN problem_cards p .*p.datasetId = .*").
				WithArgs("7", "problem", "published", 300).
				WillReturnRows(sqlmock.NewRows([]string{"problem_card_id", "title"}).AddRow(1, tt.wikiTitle))
			expectReviews()
			calls := 0
			s.HTTPClient = &http.Client{Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
				calls++
				var payload struct{ Messages []struct{ Content string } }
				if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
					return nil, err
				}
				input := payload.Messages[1].Content
				if !strings.Contains(input, `"commentId":"11"`) || !strings.Contains(input, `"commentId":"14"`) ||
					strings.Contains(input, `"commentId":"10"`) || (calls == 2) != strings.Contains(input, `"references"`) {
					t.Errorf("request %d did not use the expected alternate holdout: %s", calls, input)
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"choices":[{"message":{"content":"[]"}}]}`))}, nil
			})}
			cfg := analysis.AIConfig{BaseURL: "https://model.example/v1"}
			report, err := s.runWorkflowComparison(context.Background(), "7", 0, cfg, 20, func(_, _ int) {})
			if calls != tt.wantCalls {
				t.Fatalf("got %d model calls, want %d, err=%v", calls, tt.wantCalls, err)
			}
			if tt.wantCalls == 0 {
				if !errors.Is(err, errComparisonReferences) || !strings.Contains(err.Error(), "有 1 篇已发布问题 Wiki") {
					t.Fatalf("expected actionable diagnostic for an existing Wiki, got %v", err)
				}
			} else if err != nil || !report.AlternateSample || report.SampleSize != 2 || report.EnrichedBatches != 1 {
				t.Fatalf("unexpected comparison: %+v, %v", report, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
