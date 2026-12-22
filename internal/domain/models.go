package domain

import (
	"fmt"
	"math"
	"strings"
)

// RoutingProfile defines the mode of transport supported by OSRM.
type RoutingProfile string

const (
	ProfileDriving RoutingProfile = "driving"
	ProfileBike    RoutingProfile = "bike"
	ProfileFoot    RoutingProfile = "foot"
)

func (p RoutingProfile) IsValid() bool {
	switch p {
	case ProfileDriving, ProfileBike, ProfileFoot:
		return true
	default:
		return false
	}
}

// Coordinates represents a standard WGS84 point accepted from API clients as { lat, lng }.
type Coordinates struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

// Validate strictly enforces latitude (-90..90) and longitude (-180..180) bounds.
func (c Coordinates) Validate() error {
	if math.IsNaN(c.Lat) || math.IsInf(c.Lat, 0) || c.Lat < -90 || c.Lat > 90 {
		return fmt.Errorf("%w: latitude %v must be between -90 and 90", ErrInvalidCoordinate, c.Lat)
	}
	if math.IsNaN(c.Lng) || math.IsInf(c.Lng, 0) || c.Lng < -180 || c.Lng > 180 {
		return fmt.Errorf("%w: longitude %v must be between -180 and 180", ErrInvalidCoordinate, c.Lng)
	}
	return nil
}

// FormatOSRM returns the STRICT OSRM coordinate order: "longitude,latitude".
func (c Coordinates) FormatOSRM() string {
	return fmt.Sprintf("%.6f,%.6f", c.Lng, c.Lat)
}

// RouteRequest is the input for POST /api/v1/geo/route.
type RouteRequest struct {
	Origin          Coordinates    `json:"origin"`
	Destination     Coordinates    `json:"destination"`
	Profile         RoutingProfile `json:"profile,omitempty"`
	IncludeGeometry bool           `json:"include_geometry,omitempty"`
}

// RouteResult is returned by RoutingProvider.GetRoute and POST /api/v1/geo/route.
type RouteResult struct {
	DistanceMeters    float64 `json:"distance_meters"`
	DurationSeconds   float64 `json:"duration_seconds"`
	GeometryPolyline  string  `json:"geometry_polyline,omitempty"`
	EngineUsed        string  `json:"engine_used"`
	FallbackTriggered bool    `json:"fallback_triggered"`
	CacheHit          bool    `json:"cache_hit,omitempty"`
}

// MatrixRequest is the input for POST /api/v1/geo/matrix (capped at 25x25).
type MatrixRequest struct {
	Origins      []Coordinates  `json:"origins"`
	Destinations []Coordinates  `json:"destinations"`
	Profile      RoutingProfile `json:"profile,omitempty"`
}

// MatrixResult is returned by RoutingProvider.GetDistanceMatrix and POST /api/v1/geo/matrix.
type MatrixResult struct {
	DistancesMeters    [][]float64 `json:"distances_meters"`
	DurationsSeconds   [][]float64 `json:"durations_seconds"`
	NearestOriginIndex int         `json:"nearest_origin_index"`
	EngineUsed         string      `json:"engine_used"`
	FallbackTriggered  bool        `json:"fallback_triggered"`
}

// LocationInput accepts EITHER {lat, lng} coordinates OR a raw address string (auto-geocoded).
type LocationInput struct {
	Lat     *float64 `json:"lat,omitempty"`
	Lng     *float64 `json:"lng,omitempty"`
	Address string   `json:"address,omitempty"`
}

func (l LocationInput) HasCoords() bool {
	return l.Lat != nil && l.Lng != nil
}

func (l LocationInput) HasAddress() bool {
	return strings.TrimSpace(l.Address) != ""
}

// ShippingFeeRequest is the input for POST /api/v1/geo/shipping-fee.
type ShippingFeeRequest struct {
	Origin      LocationInput  `json:"origin"`
	Destination LocationInput  `json:"destination"`
	Profile     RoutingProfile `json:"profile,omitempty"`
	WeightKg    float64        `json:"weight_kg,omitempty"`
	RuleID      string         `json:"rule_id,omitempty"`
}

// ShippingFeeBreakdown itemizes the fee calculation.
type ShippingFeeBreakdown struct {
	RuleID          string  `json:"rule_id"`
	BaseKm          float64 `json:"base_km"`
	BaseFee         int64   `json:"base_fee"`
	ExtraKm         float64 `json:"extra_km"`
	ExtraKmFee      int64   `json:"extra_km_fee"`
	WeightKg        float64 `json:"weight_kg,omitempty"`
	WeightSurcharge int64   `json:"weight_surcharge,omitempty"`
}

// ShippingFeeResponse is returned by POST /api/v1/geo/shipping-fee.
type ShippingFeeResponse struct {
	DistanceKm        float64              `json:"distance_km"`
	DurationMinutes   float64              `json:"duration_minutes"`
	FeeAmount         int64                `json:"fee_amount"`
	Currency          string               `json:"currency"`
	Breakdown         ShippingFeeBreakdown `json:"breakdown"`
	EngineUsed        string               `json:"engine_used"`
	FallbackTriggered bool                 `json:"fallback_triggered"`
}

// GeocodeResult is returned by GET /api/v1/geo/geocode.
type GeocodeResult struct {
	Lat              float64 `json:"lat"`
	Lng              float64 `json:"lng"`
	FormattedAddress string  `json:"formatted_address"`
	Provider         string  `json:"provider"`
	CacheHit         bool    `json:"cache_hit,omitempty"`
}

// ReverseGeocodeResult is returned by GET /api/v1/geo/reverse.
type ReverseGeocodeResult struct {
	Lat              float64 `json:"lat"`
	Lng              float64 `json:"lng"`
	FormattedAddress string  `json:"formatted_address"`
	Provider         string  `json:"provider"`
	CacheHit         bool    `json:"cache_hit,omitempty"`
}
