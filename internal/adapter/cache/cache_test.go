package cache_test

import (
	"testing"

	"geo-service/internal/adapter/cache"
	"geo-service/internal/domain"
)

func TestCacheKey_CoordinateRoundingTo4Decimals(t *testing.T) {
	// Two points within ~1 meter of each other must produce the EXACT same 4-decimal cache key!
	o1 := domain.Coordinates{Lat: 10.772512, Lng: 106.698014}
	o2 := domain.Coordinates{Lat: 10.772549, Lng: 106.698041}
	d := domain.Coordinates{Lat: 10.794911, Lng: 106.721822}

	k1 := cache.RouteCacheKey("geo:", domain.ProfileDriving, o1, d, false)
	k2 := cache.RouteCacheKey("geo:", domain.ProfileDriving, o2, d, false)

	if k1 != k2 {
		t.Fatalf("expected identical rounded cache keys, got %q vs %q", k1, k2)
	}
	want := "geo:route:driving:10.7725,106.6980:10.7949,106.7218:g0"
	if k1 != want {
		t.Fatalf("cache key = %q, want %q", k1, want)
	}
}
