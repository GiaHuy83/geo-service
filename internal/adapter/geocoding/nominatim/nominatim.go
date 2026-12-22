package nominatim

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"geo-service/internal/domain"
)

// Adapter implements domain.GeocodingProvider using OpenStreetMap Nominatim
// with a required User-Agent header and polite 1 req/sec rate limiting.
type Adapter struct {
	baseURL    string
	userAgent  string
	httpClient *http.Client

	mu       sync.Mutex
	lastCall time.Time
}

func NewAdapter(baseURL, userAgent string, httpClient *http.Client) *Adapter {
	if baseURL == "" {
		baseURL = "https://nominatim.openstreetmap.org"
	}
	if userAgent == "" {
		userAgent = "CorePlatform-GeoService/1.0"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 6 * time.Second}
	}
	return &Adapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		userAgent:  userAgent,
		httpClient: httpClient,
	}
}

func (a *Adapter) Name() string { return "nominatim" }

func (a *Adapter) waitRateLimit(ctx context.Context) error {
	a.mu.Lock()
	elapsed := time.Since(a.lastCall)
	wait := time.Second - elapsed
	if wait > 0 {
		a.mu.Unlock()
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return ctx.Err()
		case <-t.C:
		}
		a.mu.Lock()
	}
	a.lastCall = time.Now()
	a.mu.Unlock()
	return nil
}

func (a *Adapter) Geocode(ctx context.Context, address string) (*domain.GeocodeResult, error) {
	address = strings.TrimSpace(address)
	if address == "" {
		return nil, fmt.Errorf("%w: address is required", domain.ErrInvalidInput)
	}
	if err := a.waitRateLimit(ctx); err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/search?format=json&limit=1&q=%s", a.baseURL, url.QueryEscape(address))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", a.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: nominatim geocode failed: %v", domain.ErrUpstreamFailure, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: nominatim HTTP %d", domain.ErrUpstreamFailure, resp.StatusCode)
	}

	var items []struct {
		Lat         string `json:"lat"`
		Lon         string `json:"lon"`
		DisplayName string `json:"display_name"`
	}
	if err := json.Unmarshal(body, &items); err != nil {
		return nil, fmt.Errorf("%w: nominatim decode error: %v", domain.ErrUpstreamFailure, err)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: %q", domain.ErrGeocodeNotFound, address)
	}

	lat, err1 := strconv.ParseFloat(items[0].Lat, 64)
	lng, err2 := strconv.ParseFloat(items[0].Lon, 64)
	if err1 != nil || err2 != nil {
		return nil, fmt.Errorf("%w: invalid coordinates from nominatim", domain.ErrUpstreamFailure)
	}

	return &domain.GeocodeResult{
		Lat:              lat,
		Lng:              lng,
		FormattedAddress: items[0].DisplayName,
		Provider:         a.Name(),
	}, nil
}

func (a *Adapter) ReverseGeocode(ctx context.Context, lat, lng float64) (*domain.ReverseGeocodeResult, error) {
	if err := (domain.Coordinates{Lat: lat, Lng: lng}).Validate(); err != nil {
		return nil, err
	}
	if err := a.waitRateLimit(ctx); err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/reverse?format=json&lat=%.6f&lon=%.6f", a.baseURL, lat, lng)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", a.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: nominatim reverse failed: %v", domain.ErrUpstreamFailure, err)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: nominatim HTTP %d", domain.ErrUpstreamFailure, resp.StatusCode)
	}

	var parsed struct {
		DisplayName string `json:"display_name"`
		Error       string `json:"error"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: nominatim reverse decode error: %v", domain.ErrUpstreamFailure, err)
	}
	if parsed.Error != "" || parsed.DisplayName == "" {
		return nil, domain.ErrGeocodeNotFound
	}

	return &domain.ReverseGeocodeResult{
		Lat:              lat,
		Lng:              lng,
		FormattedAddress: parsed.DisplayName,
		Provider:         a.Name(),
	}, nil
}
