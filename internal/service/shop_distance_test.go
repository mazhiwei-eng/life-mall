package service

import (
	"math"
	"testing"
)

func TestHaversineDistanceMeters(t *testing.T) {
	// 杭州西湖附近两点的距离应约为 1111 米（同经度相差 0.01 纬度 ≈ 1111.95 米）
	distance := haversineDistanceMeters(120.149993, 30.334229, 120.149993, 30.344229)
	if math.Abs(distance-1111.95) > 5 {
		t.Fatalf("unexpected distance: %f", distance)
	}

	if same := haversineDistanceMeters(120.0, 30.0, 120.0, 30.0); same != 0 {
		t.Fatalf("same point distance should be 0, got %f", same)
	}

	// 经度方向距离
	dx := haversineDistanceMeters(120.0, 30.0, 120.01, 30.0)
	if dx <= 0 || dx > 2000 {
		t.Fatalf("unexpected longitude distance: %f", dx)
	}
}
