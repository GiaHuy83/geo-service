package domain

import (
	"context"
	"time"
)

// RoutingProvider is the Hexagonal Port implemented by OsrmAdapter and HaversineFallbackAdapter.
type RoutingProvider interface {
	Name() string
	GetRoute(ctx context.Context, origin, destination Coordinates, profile RoutingProfile, includeGeometry bool) (*RouteResult, error)
	GetDistanceMatrix(ctx context.Context, origins, destinations []Coordinates, profile RoutingProfile) (*MatrixResult, error)
	CheckHealth(ctx context.Context) error
}

// GeocodingProvider is the Hexagonal Port implemented by NominatimAdapter (and future Goong/Photon adapters).
type GeocodingProvider interface {
	Name() string
	Geocode(ctx context.Context, address string) (*GeocodeResult, error)
	ReverseGeocode(ctx context.Context, lat, lng float64) (*ReverseGeocodeResult, error)
}

// Cache abstracts Upstash Redis (TLS/REST) and in-memory TTL caching.
type Cache interface {
	Get(ctx context.Context, key string) (string, bool)
	Set(ctx context.Context, key string, value string, ttl time.Duration)
}
