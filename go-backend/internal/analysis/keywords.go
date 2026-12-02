package analysis

import (
	"sort"
	"strings"
)

type KeywordCount struct {
	Word  string `json:"word"`
	Count int    `json:"count"`
}

// CountKeywords aggregates saved analysis results, counting each keyword once per comment.
func CountKeywords(keywordSets [][]string, limit int) []KeywordCount {
	result := make([]KeywordCount, 0)
	if limit <= 0 {
		return result
	}
	freq := make(map[string]int)
	for _, keywords := range keywordSets {
		seen := make(map[string]bool)
		for _, word := range keywords {
			word = strings.TrimSpace(word)
			if word != "" && !seen[word] {
				freq[word]++
				seen[word] = true
			}
		}
	}
	for word, count := range freq {
		result = append(result, KeywordCount{Word: word, Count: count})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count == result[j].Count {
			return result[i].Word < result[j].Word
		}
		return result[i].Count > result[j].Count
	})
	if len(result) > limit {
		result = result[:limit]
	}
	return result
}
