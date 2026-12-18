package wiki

import (
	"strings"
	"testing"

	"insightscope/go-backend/internal/data"
)

func TestSlugBase(t *testing.T) {
	for title, want := range map[string]string{
		"  Android / Login! ": "android-login", "登录闪退": "deng-lu-shan-tui", "": "card-7",
	} {
		if got := SlugBase(title, 7); got != want {
			t.Fatalf("slug(%q) = %q, want %q", title, got, want)
		}
	}
}

func TestRenderWikiUsesFixedSectionsAndEscapesContent(t *testing.T) {
	got := Render(data.WikiFields{Title: "结账失败", Symptoms: "支付页报错\n## 伪造章节\n<script>"})
	if strings.Count(got, "\n## ") != 6 || !strings.Contains(got, "# 结账失败\n") ||
		!strings.Contains(got, "\\#\\# 伪造章节") || !strings.Contains(got, "\\<script\\>") ||
		!strings.Contains(got, "## 根因\n\n待补充") {
		t.Fatalf("unexpected markdown:\n%s", got)
	}
}

func TestWikiRejectsInvalidStatusTransition(t *testing.T) {
	page := data.WikiPage{Status: Draft}
	if err := ChangeStatus(nil, &page, Archived, nil); err != ErrState {
		t.Fatalf("draft archive = %v", err)
	}
	if err := ChangeStatus(nil, &page, Published, nil); err != ErrFields {
		t.Fatalf("empty title publish = %v", err)
	}
}
