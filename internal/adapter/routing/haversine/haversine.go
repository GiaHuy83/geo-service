package haversine

import (
	"context"
	"math"

	"geo-service/internal/domain"
)

const earthRadiusMeters = 6371000.0

// Adapter implements domain.RoutingProvider using Great-Circle Haversine distance
// multiplied by a configurable road tortuosity factor (default 1.3).
// Automatically used when OSRM times out or returns 5xx so checkout never breaks.
type Adapter struct {
	tortuosity float64
}

func NewAdapter(tortuosity float64) *Adapter {
	if tortuosity <= 0 {
		tortuosity = 1.3
	}
	return &Adapter{tortuosity: tortuosity}
}

func (a *Adapter) Name() string { return "haversine_fallback" }

func (a *Adapter) CheckHealth(_ context.Context) error { return nil }

func (a *Adapter) GetRoute(_ context.Context, origin, destination domain.Coordinates, profile domain.RoutingProfile, _ bool) (*domain.RouteResult, error) {
	straight := DistanceMeters(origin, destination)
	roadMeters := straight * a.tortuosity
	speedMps := estimatedSpeedMps(profile)
	durationSec := roadMeters / speedMps

	return &domain.RouteResult{
		DistanceMeters:    math.Round(roadMeters*10) / 10,
		DurationSeconds:   math.Round(durationSec*10) / 10,
		EngineUsed:        a.Name(),
		FallbackTriggered: true,
	}, nil
}

func (a *Adapter) GetDistanceMatrix(_ context.Context, origins, destinations []domain.Coordinates, profile domain.RoutingProfile) (*domain.MatrixResult, error) {
	speedMps := estimatedSpeedMps(profile)
	dists := make([][]float64, len(origins))
	durs := make([][]float64, len(origins))

	bestIdx := -1
	bestDist := math.MaxFloat64

	for i, o := range origins {
		dists[i] = make([]float64, len(destinations))
		durs[i] = make([]float64, len(destinations))
		for j, d := range destinations {
			road := DistanceMeters(o, d) * a.tortuosity
			dists[i][j] = math.Round(road*10) / 10
			durs[i][j] = math.Round((road/speedMps)*10) / 10
			if j == 0 && road < bestDist {
				bestDist = road
				bestIdx = i
			}
		}
	}

	return &domain.MatrixResult{
		DistancesMeters:    dists,
		DurationsSeconds:   durs,
		NearestOriginIndex: bestIdx,
		EngineUsed:         a.Name(),
		FallbackTriggered:  true,
	}, nil
}

// DistanceMeters computes the Great-Circle distance between two WGS84 points in meters.
func DistanceMeters(a, b domain.Coordinates) float64 {
	lat1 := a.Lat * math.Pi / 180.0
	lat2 := b.Lat * math.Pi / 180.0
	dLat := (b.Lat - a.Lat) * math.Pi / 180.0
	dLng := (b.Lng - a.Lng) * math.Pi / 180.0

	sinLat := math.Sin(dLat / 2)
	sinLng := math.Sin(dLng / 2)
	h := sinLat*sinLat + math.Cos(lat1)*math.Cos(lat2)*sinLng*sinLng
	c := 2 * math.Atan2(math.Sqrt(h), math.Sqrt(1-h))
	return earthRadiusMeters * c
}

func estimatedSpeedMps(p domain.RoutingProfile) float64 {
	switch p {
	case domain.ProfileBike:
		return 18.0 * 1000.0 / 3600.0 // 18 km/h
	case domain.ProfileFoot:
		return 5.0 * 1000.0 / 3600.0 // 5 km/h
	default:
		return 35.0 * 1000.0 / 3600.0 // 35 km/h urban driving average
	}
}
