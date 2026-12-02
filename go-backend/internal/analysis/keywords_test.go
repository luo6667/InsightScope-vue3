package analysis

import "testing"

func TestCountKeywordsUsesSavedResultsOncePerComment(t *testing.T) {
	got := CountKeywords([][]string{{" 屏幕漏光 ", "屏幕漏光", "续航", ""}, {"屏幕漏光", "外观设计"}}, 20)
	if len(got) != 3 || got[0].Word != "屏幕漏光" || got[0].Count != 2 || got[1].Word != "外观设计" || got[1].Count != 1 || got[2].Word != "续航" {
		t.Fatalf("keywords=%+v", got)
	}
	limited := CountKeywords([][]string{{"b", "a"}, {"b"}}, 1)
	if len(limited) != 1 || limited[0].Word != "b" || limited[0].Count != 2 {
		t.Fatalf("limited=%+v", limited)
	}
}

func TestCountKeywordsEmptyIsArray(t *testing.T) {
	for _, limit := range []int{-1, 0, 20} {
		if got := CountKeywords(nil, limit); got == nil || len(got) != 0 {
			t.Fatalf("keywords=%+v", got)
		}
	}
}
