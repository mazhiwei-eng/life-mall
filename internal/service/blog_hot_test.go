package service

import (
	"life-mall/internal/model"
	"testing"
	"time"
)

func TestComputeHotScoreDecayAndWeights(t *testing.T) {
	now := time.Now()
	recent := now.Add(-1 * time.Hour)
	older := now.Add(-24 * time.Hour)

	one := uint32(1)
	zero := uint32(0)

	likeBlog := &model.Blog{Liked: &one, Collected: &zero, Comments: &zero, CreateTime: &recent}
	collectBlog := &model.Blog{Liked: &zero, Collected: &one, Comments: &zero, CreateTime: &recent}
	oldCollectBlog := &model.Blog{Liked: &zero, Collected: &one, Comments: &zero, CreateTime: &older}

	sLike := computeHotScore(likeBlog, now)
	sCollect := computeHotScore(collectBlog, now)
	sOld := computeHotScore(oldCollectBlog, now)

	if !(sCollect > sLike) {
		t.Fatalf("expected collect weight (%f) > like weight (%f)", sCollect, sLike)
	}
	if !(sCollect > sOld) {
		t.Fatalf("expected recent blog (%f) > older blog (%f) due to time decay", sCollect, sOld)
	}
}
