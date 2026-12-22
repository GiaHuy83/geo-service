package service_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"geo-service/internal/adapter/cache"
	"geo-service/internal/adapter/routing/haversine"
	"geo-service/internal/adapter/routing/osrm"
	"geo-service/internal/domain"
	"geo-service/internal/service"
	"geo-service/internal/shipping"
)

func TestGeoService_HaversineFallbackOnOSRMTimeout(t *testing.T) {
	// Simulate slow OSRM server exceeding 50ms timeout
	slowOSRM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer slowOSRM.Close()

	primary := osrm.NewAdapter(slowOSRM.URL, "", 50*time.Millisecond, nil)
	fallback := haversine.NewAdapter(1.3)
	svc := service.NewGeoService(primary, fallback, nil, cache.NewMemoryCache(), shipping.NewDefaultCalculator(), "geo:", 50*time.Millisecond, time.Hour, time.Hour, nil)

	origin := domain.Coordinates{Lat: 10.7725, Lng: 106.6980}
	dest := domain.Coordinates{Lat: 10.7949, Lng: 106.7218}

	res, err := svc.GetRoute(context.Background(), domain.RouteRequest{
		Origin:      origin,
		Destination: dest,
		Profile:     domain.ProfileDriving,
	})
	if err != nil {
		t.Fatalf("expected Haversine fallback to succeed, got err: %v", err)
	}
	if !res.FallbackTriggered || res.EngineUsed != "haversine_fallback" {
		t.Fatalf("expected haversine_fallback with fallback_triggered=true, got %+v", res)
	}
	if res.DistanceMeters <= 0 || res.DurationSeconds <= 0 {
		t.Fatalf("expected positive fallback distance & duration, got %+v", res)
	}
}

func TestGeoService_RejectsInvalidCoordinates(t *testing.T) {
	svc := service.NewGeoService(nil, haversine.NewAdapter(1.3), nil, cache.NewMemoryCache(), shipping.NewDefaultCalculator(), "geo:", time.Second, time.Hour, time.Hour, nil)

	_, err := svc.GetRoute(context.Background(), domain.RouteRequest{
		Origin:      domain.Coordinates{Lat: 95.0, Lng: 106.7}, // invalid lat > 90
		Destination: domain.Coordinates{Lat: 10.7, Lng: 106.7},
	})
	if !errors.Is(err, domain.ErrInvalidCoordinate) {
		t.Fatalf("expected ErrInvalidCoordinate, got %v", err)
	}
}
