package api

import (
	"fmt"
	"regexp"

	"gorm.io/gorm"
	"insightscope/go-backend/internal/data"
)

const workflowEvidenceLimit = 20

type workflowCardCount struct {
	ProblemID uint64
	Count     int
}

func workflowEvidenceQuotas(counts []int, exception bool) []int {
	remaining := workflowEvidenceLimit
	if exception {
		remaining--
	}
	quotas := make([]int, len(counts))
	for i, count := range counts {
		if count > 0 && remaining > 0 {
			quotas[i] = 1
			remaining--
		}
	}
	for i, count := range counts {
		extra := min(count-quotas[i], remaining)
		quotas[i] += extra
		remaining -= extra
	}
	return quotas
}

func workflowReportEvidence(db *gorm.DB, jobID uint64, groups []workflowCardCount, exception bool) ([]data.WorkflowItem, error) {
	counts := make([]int, len(groups))
	for i, group := range groups {
		counts[i] = group.Count
	}
	examples := make([]data.WorkflowItem, 0, workflowEvidenceLimit)
	for i, quota := range workflowEvidenceQuotas(counts, exception) {
		if quota == 0 {
			continue
		}
		var rows []data.WorkflowItem
		if err := db.Where("jobId = ? AND status = 'done' AND problemId = ?", jobID, groups[i].ProblemID).
			Order("commentId").Limit(quota).Find(&rows).Error; err != nil {
			return nil, err
		}
		examples = append(examples, rows...)
	}
	if exception {
		var rows []data.WorkflowItem
		if err := db.Where("jobId = ? AND status IN ('failed', 'unassigned', 'skipped')", jobID).
			Order("CASE WHEN status = 'failed' THEN 0 ELSE 1 END, commentId").Limit(1).Find(&rows).Error; err != nil {
			return nil, err
		}
		examples = append(examples, rows...)
	}
	for i := range examples {
		examples[i].Content = truncateFeed(examples[i].Content, 400)
	}
	return examples, nil
}

var workflowCitation = regexp.MustCompile(`\[\[评论:([0-9]+)\]\]`)

func linkWorkflowCitations(summary, datasetID string, examples []data.WorkflowItem) string {
	links := make(map[string]string, len(examples))
	for _, item := range examples {
		id := fmt.Sprint(item.CommentID)
		links[id] = fmt.Sprintf("[评论 #%s](/comments?dataset=%s&comment=%s)", id, datasetID, id)
	}
	return workflowCitation.ReplaceAllStringFunc(summary, func(token string) string {
		if link, ok := links[workflowCitation.FindStringSubmatch(token)[1]]; ok {
			return link
		}
		return "（引用无法核实）"
	})
}
