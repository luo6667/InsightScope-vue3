package api

import (
	"fmt"
	"regexp"

	"insightscope/go-backend/internal/data"
)

func problemStatusLabel(value string) string {
	if label, ok := map[string]string{"pending": "待研判", "in_progress": "处理中", "resolved": "已解决", "ignored": "忽略"}[value]; ok {
		return label
	}
	return value
}

func problemPriorityLabel(value string) string {
	if label, ok := map[string]string{"low": "低", "medium": "中", "high": "高"}[value]; ok {
		return label
	}
	return value
}

var legacyProblemUpdate = regexp.MustCompile(`^(pending|in_progress|resolved|ignored) → (pending|in_progress|resolved|ignored)；优先级 (low|medium|high) → (low|medium|high)`)
var legacyProblemMerge = regexp.MustCompile(`^(合并问题 #[0-9]+：[\s\S]*?；原状态：)(pending|in_progress|resolved|ignored)(，原负责人：)`)

// Translate only generated metadata at read time; never rewrite historical rows
// or replace English words inside the operator's note.
func problemEventDetail(event data.ProblemEvent) string {
	if event.Kind == "update" {
		if match := legacyProblemUpdate.FindStringSubmatch(event.Detail); match != nil {
			return fmt.Sprintf("%s → %s；优先级 %s → %s", problemStatusLabel(match[1]), problemStatusLabel(match[2]), problemPriorityLabel(match[3]), problemPriorityLabel(match[4])) + event.Detail[len(match[0]):]
		}
	}
	if event.Kind == "merge" {
		if match := legacyProblemMerge.FindStringSubmatch(event.Detail); match != nil {
			return match[1] + problemStatusLabel(match[2]) + match[3] + event.Detail[len(match[0]):]
		}
	}
	return event.Detail
}
