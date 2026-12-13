package feed_merge

import (
	"container/heap"
	"sort"
)
//
// Entry represents a timeline item with millisecond timestamp and blog ID.
type Entry struct {
	BlogID    uint64
	Timestamp int64
}

// Cursor represents a strict monotonic composite cursor (MaxTime, LastID) plus legacy Offset fallback.
type Cursor struct {
	MaxTime int64
	LastID  uint64
	Offset  int
}
// CursorFromLegacyOffset creates a Cursor from legacy (MaxTime, Offset) values, with LastID=0.
type heapNode struct {
	entry     Entry
	streamIdx int
	elemIdx   int
}

type maxHeap []heapNode

func (h maxHeap) Len() int { return len(h) }
func (h maxHeap) Less(i, j int) bool {
	if h[i].entry.Timestamp != h[j].entry.Timestamp {
		return h[i].entry.Timestamp > h[j].entry.Timestamp
	}
	return h[i].entry.BlogID > h[j].entry.BlogID
}
func (h maxHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }
func (h *maxHeap) Push(x any)   { *h = append(*h, x.(heapNode)) }
func (h *maxHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

// NormalizeStream sorts a single source stream by (Timestamp DESC, BlogID DESC)
// and filters out items strictly newer than or equal to the composite cursor when LastID > 0.
//中文注释：
// NormalizeStream 函数对单个源流进行排序，按照时间戳降序和博客ID降序排列，并在 LastID 大于 0 时过滤掉严格新于或等于复合游标的条目。
func NormalizeStream(items []Entry, cur Cursor) []Entry {
	filtered := make([]Entry, 0, len(items))
	for _, it := range items {
		if it.Timestamp > cur.MaxTime {
			continue
		}
		if cur.LastID > 0 && it.Timestamp == cur.MaxTime && it.BlogID >= cur.LastID {
			continue
		}
		filtered = append(filtered, it)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].Timestamp != filtered[j].Timestamp {
			return filtered[i].Timestamp > filtered[j].Timestamp
		}
		return filtered[i].BlogID > filtered[j].BlogID
	})
	return filtered
}

// MergeKStreams performs K-way priority-queue merge across inbox + followed influencer outboxes,
// deduplicating BlogIDs and returning up to limit entries along with the next composite cursor.
//中文注释：
// MergeKStreams 函数在收件箱和关注的影响力者的输出框之间执行 K 路优先级队列合并，
// 去重 BlogID，并返回最多 limit 个条目以及下一个复合游标。
func MergeKStreams(streams [][]Entry, cur Cursor, limit int) (merged []Entry, minTime int64, nextOffset int, lastID uint64) {
	if limit <= 0 {
		return nil, 0, 0, 0
	}

	normalized := make([][]Entry, 0, len(streams))
	h := &maxHeap{}
	for _, s := range streams {
		ns := NormalizeStream(s, cur)
		if len(ns) == 0 {
			continue
		}
		sIdx := len(normalized)
		normalized = append(normalized, ns)
		*h = append(*h, heapNode{
			entry:     ns[0],
			streamIdx: sIdx,
			elemIdx:   0,
		})
	}
	heap.Init(h)

	seen := make(map[uint64]struct{}, limit*2)
	skippedAtMax := 0
	needLegacySkip := cur.LastID == 0 && cur.Offset > 0

	for h.Len() > 0 && len(merged) < limit {
		top := heap.Pop(h).(heapNode)
		if nextIdx := top.elemIdx + 1; nextIdx < len(normalized[top.streamIdx]) {
			heap.Push(h, heapNode{
				entry:     normalized[top.streamIdx][nextIdx],
				streamIdx: top.streamIdx,
				elemIdx:   nextIdx,
			})
		}

		if _, dup := seen[top.entry.BlogID]; dup {
			continue
		}
		seen[top.entry.BlogID] = struct{}{}

		if needLegacySkip && top.entry.Timestamp == cur.MaxTime && skippedAtMax < cur.Offset {
			skippedAtMax++
			continue
		}

		merged = append(merged, top.entry)
		if top.entry.Timestamp == minTime {
			nextOffset++
		} else {
			minTime = top.entry.Timestamp
			nextOffset = 1
		}
		lastID = top.entry.BlogID
	}

	// If legacy offset skipped entries on the same minTime boundary, accumulate offset so legacy callers also advance safely
	//中文注释：
	// 如果在相同的 minTime 边界上跳过了遗留偏移量的条目，则累积偏移量，以便遗留调用者也能安全地前进
	if needLegacySkip && len(merged) > 0 && minTime == cur.MaxTime {
		nextOffset += skippedAtMax
	}

	return merged, minTime, nextOffset, lastID
}
