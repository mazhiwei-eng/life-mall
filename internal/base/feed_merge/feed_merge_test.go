package feed_merge

import (
	"math"
	"testing"
)

func TestMergeKStreamsCompositeCursorAndDedup(t *testing.T) {
	inbox := []Entry{
		{BlogID: 10, Timestamp: 1000},
		{BlogID: 8, Timestamp: 900},
		{BlogID: 4, Timestamp: 800},
	}
	influencerA := []Entry{
		{BlogID: 12, Timestamp: 1000}, // same ms as BlogID 10, higher ID
		{BlogID: 10, Timestamp: 1000}, // duplicate across inbox & outbox
		{BlogID: 7, Timestamp: 900},
	}
	influencerB := []Entry{
		{BlogID: 15, Timestamp: 1100},
		{BlogID: 9, Timestamp: 900},
	}

	// Page 1: limit 3 -> expect [15@1100, 12@1000, 10@1000]
	page1, minTime1, offset1, lastID1 := MergeKStreams(
		[][]Entry{inbox, influencerA, influencerB},
		Cursor{MaxTime: math.MaxInt64},
		3,
	)
	if len(page1) != 3 {
		t.Fatalf("expected 3 items on page1, got %d", len(page1))
	}
	wantPage1 := []uint64{15, 12, 10}
	for i, want := range wantPage1 {
		if page1[i].BlogID != want {
			t.Fatalf("page1[%d] = %d, want %d", i, page1[i].BlogID, want)
		}
	}
	if minTime1 != 1000 || offset1 != 2 || lastID1 != 10 {
		t.Fatalf("unexpected cursor1: minTime=%d offset=%d lastID=%d", minTime1, offset1, lastID1)
	}

	// Simulate new post inserted at top (BlogID 99 @ 1200) before Page 2 request — composite cursor must prevent jitter!
	influencerBWithNew := append([]Entry{{BlogID: 99, Timestamp: 1200}}, influencerB...)

	// Page 2 with composite cursor (MaxTime=1000, LastID=10) -> expect [9@900, 8@900, 7@900]
	page2, minTime2, _, lastID2 := MergeKStreams(
		[][]Entry{inbox, influencerA, influencerBWithNew},
		Cursor{MaxTime: minTime1, LastID: lastID1},
		3,
	)
	wantPage2 := []uint64{9, 8, 7}
	if len(page2) != 3 {
		t.Fatalf("expected 3 items on page2, got %d", len(page2))
	}
	for i, want := range wantPage2 {
		if page2[i].BlogID != want {
			t.Fatalf("page2[%d] = %d, want %d", i, page2[i].BlogID, want)
		}
	}
	if minTime2 != 900 || lastID2 != 7 {
		t.Fatalf("unexpected cursor2: minTime=%d lastID=%d", minTime2, lastID2)
	}

	// Page 3 -> expect [4@800]
	page3, _, _, _ := MergeKStreams(
		[][]Entry{inbox, influencerA, influencerBWithNew},
		Cursor{MaxTime: minTime2, LastID: lastID2},
		3,
	)
	if len(page3) != 1 || page3[0].BlogID != 4 {
		t.Fatalf("expected [4] on page3, got %+v", page3)
	}
}
