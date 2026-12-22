package osrm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"geo-service/internal/domain"
)

// Adapter implements domain.RoutingProvider using OSRM HTTP API.
// Strictly converts API `{lat, lng}` into OSRM's required `longitude,latitude` order.
type Adapter struct {
	baseURL    string
	apiKey     string
	httpClient *http.Client
}

func NewAdapter(baseURL, apiKey string, timeout time.Duration, httpClient *http.Client) *Adapter {
	if baseURL == "" {
		baseURL = "https://router.project-osrm.org"
	}
	if timeout <= 0 {
		timeout = 3 * time.Second
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: timeout}
	}
	return &Adapter{
		baseURL:    strings.TrimRight(baseURL, "/"),
		apiKey:     strings.TrimSpace(apiKey),
		httpClient: httpClient,
	}
}

func (a *Adapter) Name() string { return "osrm" }

// BuildRouteURL builds the canonical OSRM /route/v1 URL using strict `lng,lat;lng,lat` order.
func (a *Adapter) BuildRouteURL(origin, dest domain.Coordinates, profile domain.RoutingProfile, includeGeometry bool) string {
	overview := "false"
	if includeGeometry {
		overview = "full"
	}
	return fmt.Sprintf("%s/route/v1/%s/%s;%s?overview=%s&geometries=polyline",
		a.baseURL, mapProfile(profile), origin.FormatOSRM(), dest.FormatOSRM(), overview)
}

func (a *Adapter) GetRoute(ctx context.Context, origin, destination domain.Coordinates, profile domain.RoutingProfile, includeGeometry bool) (*domain.RouteResult, error) {
	endpoint := a.BuildRouteURL(origin, destination, profile, includeGeometry)
	body, err := a.doGET(ctx, endpoint)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Code   string `json:"code"`
		Routes []struct {
			Distance float64 `json:"distance"`
			Duration float64 `json:"duration"`
			Geometry string  `json:"geometry"`
		} `json:"routes"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: osrm decode error: %v", domain.ErrUpstreamFailure, err)
	}
	if !strings.EqualFold(parsed.Code, "Ok") || len(parsed.Routes) == 0 {
		return nil, fmt.Errorf("%w: osrm route failed (code=%s)", domain.ErrUpstreamFailure, parsed.Code)
	}

	r := parsed.Routes[0]
	return &domain.RouteResult{
		DistanceMeters:   r.Distance,
		DurationSeconds:  r.Duration,
		GeometryPolyline: r.Geometry,
		EngineUsed:       a.Name(),
	}, nil
}

func (a *Adapter) GetDistanceMatrix(ctx context.Context, origins, destinations []domain.Coordinates, profile domain.RoutingProfile) (*domain.MatrixResult, error) {
	all := make([]string, 0, len(origins)+len(destinations))
	srcIdx := make([]string, len(origins))
	dstIdx := make([]string, len(destinations))

	for i, o := range origins {
		all = append(all, o.FormatOSRM())
		srcIdx[i] = strconv.Itoa(i)
	}
	for j, d := range destinations {
		all = append(all, d.FormatOSRM())
		dstIdx[j] = strconv.Itoa(len(origins) + j)
	}

	endpoint := fmt.Sprintf("%s/table/v1/%s/%s?sources=%s&destinations=%s&annotations=distance,duration",
		a.baseURL, mapProfile(profile), strings.Join(all, ";"), strings.Join(srcIdx, ";"), strings.Join(dstIdx, ";"))

	body, err := a.doGET(ctx, endpoint)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Code      string      `json:"code"`
		Distances [][]float64 `json:"distances"`
		Durations [][]float64 `json:"durations"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("%w: osrm table decode error: %v", domain.ErrUpstreamFailure, err)
	}
	if !strings.EqualFold(parsed.Code, "Ok") {
		return nil, fmt.Errorf("%w: osrm table failed (code=%s)", domain.ErrUpstreamFailure, parsed.Code)
	}

	return &domain.MatrixResult{
		DistancesMeters:    parsed.Distances,
		DurationsSeconds:   parsed.Durations,
		NearestOriginIndex: findNearestOrigin(parsed.Distances),
		EngineUsed:         a.Name(),
	}, nil
}

func (a *Adapter) CheckHealth(ctx context.Context) error {
	// Lightweight nearest query for Ho Chi Minh City (106.7009, 10.7769)
	endpoint := fmt.Sprintf("%s/nearest/v1/driving/106.700900,10.776900", a.baseURL)
	_, err := a.doGET(ctx, endpoint)
	return err
}

func (a *Adapter) doGET(ctx context.Context, endpoint string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if a.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+a.apiKey)
		req.Header.Set("X-API-Key", a.apiKey)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: osrm request error: %v", domain.ErrUpstreamFailure, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: osrm read error: %v", domain.ErrUpstreamFailure, err)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("%w: osrm HTTP %d: %s", domain.ErrUpstreamFailure, resp.StatusCode, string(body))
	}
	return body, nil
}

func mapProfile(p domain.RoutingProfile) string {
	switch p {
	case domain.ProfileBike:
		return "bike"
	case domain.ProfileFoot:
		return "foot"
	default:
		return "driving"
	}
}

func findNearestOrigin(distances [][]float64) int {
	if len(distances) == 0 || len(distances[0]) == 0 {
		return -1
	}
	bestIdx := 0
	bestDist := distances[0][0]
	for i := 1; i < len(distances); i++ {
		if len(distances[i]) > 0 && distances[i][0] < bestDist {
			bestDist = distances[i][0]
			bestIdx = i
		}
	}
	return bestIdx
}
