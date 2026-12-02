package api

import (
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestProblemEventChineseLabels(t *testing.T) {
	for _, tt := range []struct{ kind, detail, want string }{
		{"update", "pending → in_progress；优先级 low → medium；备注 medium 不改", "待研判 → 处理中；优先级 低 → 中；备注 medium 不改"},
		{"update", "resolved → ignored；优先级 high → low；不错", "已解决 → 忽略；优先级 高 → 低；不错"},
		{"update", "resolved → resolved；优先级 medium → high", "已解决 → 已解决；优先级 中 → 高"},
		{"update", "已解决 → 已解决；优先级 中 → 中；不错", "已解决 → 已解决；优先级 中 → 中；不错"},
		{"merge", "合并问题 #12：登录问题；原状态：in_progress，原负责人：#3，原备注：pending。原卡片及其处理记录已保留", "合并问题 #12：登录问题；原状态：处理中，原负责人：#3，原备注：pending。原卡片及其处理记录已保留"},
		{"dismiss", "用户原文 pending → resolved；优先级 medium → medium", "用户原文 pending → resolved；优先级 medium → medium"},
	} {
		t.Run(tt.detail, func(t *testing.T) {
			event := data.ProblemEvent{Kind: tt.kind, Detail: tt.detail}
			if got := problemEventDetail(event); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if event.Detail != tt.detail {
				t.Fatal("historical event mutated")
			}
		})
	}
}
