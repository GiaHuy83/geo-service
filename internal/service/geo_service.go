package service

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"geo-service/internal/adapter/cache"
	"geo-service/internal/domain"
	"geo-service/internal/shipping"
)

const MaxMatrixDimension = 25

// GeoService orchestrates OSRM routing with automatic Haversine fallback,
// Nominatim geocoding, 4-decimal Upstash Redis caching, and tiered shipping fee calculation.
type GeoService struct {
	primaryRouting  domain.RoutingProvider
	fallbackRouting domain.RoutingProvider
	geocoder        domain.GeocodingProvider
	cache           domain.Cache
	calculator      *shipping.Calculator
	cachePrefix     string
	osrmTimeout     time.Duration
	routeTTL        time.Duration
	geocodeTTL      time.Duration
	logger          *slog.Logger
}

func NewGeoService(
	primaryRouting domain.RoutingProvider,
	fallbackRouting domain.RoutingProvider,
	geocoder domain.GeocodingProvider,
	c domain.Cache,
	calc *shipping.Calculator,
	cachePrefix string,
	osrmTimeout, routeTTL, geocodeTTL time.Duration,
	logger *slog.Logger,
) *GeoService {
	if c == nil {
		c = cache.NewMemoryCache()
	}
	if calc == nil {
		calc = shipping.NewDefaultCalculator()
	}
	if cachePrefix == "" {
		cachePrefix = "geo:"
	}
	if osrmTimeout <= 0 {
		osrmTimeout = 3 * time.Second
	}
	if routeTTL <= 0 {
		routeTTL = 24 * time.Hour
	}
	if geocodeTTL <= 0 {
		geocodeTTL = 7 * 24 * time.Hour
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &GeoService{
		primaryRouting:  primaryRouting,
		fallbackRouting: fallbackRouting,
		geocoder:        geocoder,
		cache:           c,
		calculator:      calc,
		cachePrefix:     cachePrefix,
		osrmTimeout:     osrmTimeout,
		routeTTL:        routeTTL,
		geocodeTTL:      geocodeTTL,
		logger:          logger,
	}
}

func (s *GeoService) CheckOSRMHealth(ctx context.Context) error {
	if s.primaryRouting == nil {
		return fmt.Errorf("primary routing provider not configured")
	}
	tCtx, cancel := context.WithTimeout(ctx, s.osrmTimeout)
	defer cancel()
	return s.primaryRouting.CheckHealth(tCtx)
}

func (s *GeoService) GetRoute(ctx context.Context, req domain.RouteRequest) (*domain.RouteResult, error) {
	if err := req.Origin.Validate(); err != nil {
		return nil, err
	}
	if err := req.Destination.Validate(); err != nil {
		return nil, err
	}
	profile := normalizeProfile(req.Profile)
	if !profile.IsValid() {
		return nil, fmt.Errorf("%w: unsupported profile %q (use driving, bike, or foot)", domain.ErrInvalidInput, req.Profile)
	}

	// 1. Check 4-decimal rounded cache key (`geo:route:...`)
	cacheKey := cache.RouteCacheKey(s.cachePrefix, profile, req.Origin, req.Destination, req.IncludeGeometry)
	if raw, ok := s.cache.Get(ctx, cacheKey); ok {
		var cached domain.RouteResult
		if err := json.Unmarshal([]byte(raw), &cached); err == nil {
			cached.CacheHit = true
			return &cached, nil
		}
	}

	// 2. Call primary OSRM with strict timeout (>3s triggers fallback)
	if s.primaryRouting != nil {
		tCtx, cancel := context.WithTimeout(ctx, s.osrmTimeout)
		res, err := s.primaryRouting.GetRoute(tCtx, req.Origin, req.Destination, profile, req.IncludeGeometry)
		cancel()
		if err == nil {
			if b, err := json.Marshal(res); err == nil {
				s.cache.Set(ctx, cacheKey, string(b), s.routeTTL)
			}
			return res, nil
		}
		s.logger.Warn("OSRM GetRoute failed or timed out; triggering Haversine fallback", "err", err)
	}

	// 3. Automatic Haversine fallback (never cached so OSRM recovers automatically)
	return s.fallbackRouting.GetRoute(ctx, req.Origin, req.Destination, profile, req.IncludeGeometry)
}

func (s *GeoService) GetDistanceMatrix(ctx context.Context, req domain.MatrixRequest) (*domain.MatrixResult, error) {
	if len(req.Origins) == 0 || len(req.Destinations) == 0 {
		return nil, fmt.Errorf("%w: origins and destinations must be non-empty", domain.ErrInvalidInput)
	}
	if len(req.Origins) > MaxMatrixDimension || len(req.Destinations) > MaxMatrixDimension {
		return nil, domain.ErrMatrixLimitExceeded
	}
	for _, o := range req.Origins {
		if err := o.Validate(); err != nil {
			return nil, err
		}
	}
	for _, d := range req.Destinations {
		if err := d.Validate(); err != nil {
			return nil, err
		}
	}
	profile := normalizeProfile(req.Profile)
	if !profile.IsValid() {
		return nil, fmt.Errorf("%w: unsupported profile %q", domain.ErrInvalidInput, req.Profile)
	}

	if s.primaryRouting != nil {
		tCtx, cancel := context.WithTimeout(ctx, s.osrmTimeout)
		res, err := s.primaryRouting.GetDistanceMatrix(tCtx, req.Origins, req.Destinations, profile)
		cancel()
		if err == nil {
			return res, nil
		}
		s.logger.Warn("OSRM GetDistanceMatrix failed or timed out; triggering Haversine fallback", "err", err)
	}

	return s.fallbackRouting.GetDistanceMatrix(ctx, req.Origins, req.Destinations, profile)
}

func (s *GeoService) Geocode(ctx context.Context, address string) (*domain.GeocodeResult, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, fmt.Errorf("%w: query parameter 'q' is required", domain.ErrInvalidInput)
	}

	cacheKey := cache.GeocodeCacheKey(s.cachePrefix, address)
	if raw, ok := s.cache.Get(ctx, cacheKey); ok {
		var cached domain.GeocodeResult
		if err := json.Unmarshal([]byte(raw), &cached); err == nil {
			cached.CacheHit = true
			return &cached, nil
		}
	}

	res, err := s.geocoder.Geocode(ctx, address)
	if err != nil {
		return nil, err
	}
	if b, err := json.Marshal(res); err == nil {
		s.cache.Set(ctx, cacheKey, string(b), s.geocodeTTL)
	}
	return res, nil
}

func (s *GeoService) ReverseGeocode(ctx context.Context, lat, lng float64) (*domain.ReverseGeocodeResult, error) {
	if err := (domain.Coordinates{Lat: lat, Lng: lng}).Validate(); err != nil {
		return nil, err
	}

	cacheKey := cache.ReverseGeocodeCacheKey(s.cachePrefix, lat, lng)
	if raw, ok := s.cache.Get(ctx, cacheKey); ok {
		var cached domain.ReverseGeocodeResult
		if err := json.Unmarshal([]byte(raw), &cached); err == nil {
			cached.CacheHit = true
			return &cached, nil
		}
	}

	res, err := s.geocoder.ReverseGeocode(ctx, lat, lng)
	if err != nil {
		return nil, err
	}
	if b, err := json.Marshal(res); err == nil {
		s.cache.Set(ctx, cacheKey, string(b), s.geocodeTTL)
	}
	return res, nil
}

func (s *GeoService) CalculateShippingFee(ctx context.Context, req domain.ShippingFeeRequest) (*domain.ShippingFeeResponse, error) {
	origin, err := s.resolveLocation(ctx, req.Origin, "origin")
	if err != nil {
		return nil, err
	}
	dest, err := s.resolveLocation(ctx, req.Destination, "destination")
	if err != nil {
		return nil, err
	}

	route, err := s.GetRoute(ctx, domain.RouteRequest{
		Origin:      origin,
		Destination: dest,
		Profile:     req.Profile,
	})
	if err != nil {
		return nil, err
	}

	distKm := math.Round((route.DistanceMeters/1000.0)*100) / 100
	durMin := math.Round((route.DurationSeconds/60.0)*10) / 10

	fee, ccy, breakdown, err := s.calculator.Calculate(req.RuleID, distKm, req.WeightKg)
	if err != nil {
		return nil, err
	}

	return &domain.ShippingFeeResponse{
		DistanceKm:        distKm,
		DurationMinutes:   durMin,
		FeeAmount:         fee,
		Currency:          ccy,
		Breakdown:         breakdown,
		EngineUsed:        route.EngineUsed,
		FallbackTriggered: route.FallbackTriggered,
	}, nil
}

func (s *GeoService) resolveLocation(ctx context.Context, loc domain.LocationInput, field string) (domain.Coordinates, error) {
	if loc.HasCoords() {
		c := domain.Coordinates{Lat: *loc.Lat, Lng: *loc.Lng}
		if err := c.Validate(); err != nil {
			return domain.Coordinates{}, err
		}
		return c, nil
	}
	if loc.HasAddress() {
		geo, err := s.Geocode(ctx, loc.Address)
		if err != nil {
			return domain.Coordinates{}, err
		}
		return domain.Coordinates{Lat: geo.Lat, Lng: geo.Lng}, nil
	}
	return domain.Coordinates{}, fmt.Errorf("%w: %s requires either {lat, lng} or address", domain.ErrInvalidInput, field)
}

func normalizeProfile(p domain.RoutingProfile) domain.RoutingProfile {
	norm := domain.RoutingProfile(strings.ToLower(strings.TrimSpace(string(p))))
	if norm == "" {
		return domain.ProfileDriving
	}
	return norm
}
