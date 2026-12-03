package github

import "sort"

// assembleEntries 合并各来源条目，过滤无正文的 Review，并按 At 稳定升序排列。
// 同一时刻的条目保持输入顺序；时间相等用 Equal 判断，避免时区表示差异（TC-08）。
func assembleEntries(comments, inline, reviews []Entry) []Entry {
	entries := make([]Entry, 0, len(comments)+len(inline)+len(reviews))
	entries = append(entries, comments...)
	entries = append(entries, inline...)
	for _, review := range reviews {
		if review.Body == "" {
			continue
		}
		entries = append(entries, review)
	}

	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].At.Equal(entries[j].At) {
			return false
		}
		return entries[i].At.Before(entries[j].At)
	})
	return entries
}
