package osrm_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"geo-service/internal/adapter/routing/osrm"
	"geo-service/internal/domain"
)

func TestOSRM_LatLngToLngLatConversionAndAPIKey(t *testing.T) {
	var capturedPath string
	var capturedAuth string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedAuth = r.Header.Get("Authorization")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": "Ok",
			"routes": []map[string]any{
				{"distance": 4250.5, "duration": 612.0, "geometry": "encoded_poly"},
			},
		})
	}))
	defer srv.Close()

	adapter := osrm.NewAdapter(srv.URL, "test-osrm-key", 2*time.Second, srv.Client())
	// Ho Chi Minh City (Ben Thanh Market -> Landmark 81) in standard {lat, lng}
	origin := domain.Coordinates{Lat: 10.772500, Lng: 106.698000}
	dest := domain.Coordinates{Lat: 10.794900, Lng: 106.721800}

	res, err := adapter.GetRoute(context.Background(), origin, dest, domain.ProfileDriving, true)
	if err != nil {
		t.Fatalf("GetRoute failed: %v", err)
	}

	// CRITICAL: Verify OSRM received longitude,latitude order!
	wantCoords := "106.698000,10.772500;106.721800,10.794900"
	if !strings.Contains(capturedPath, wantCoords) {
		t.Fatalf("OSRM URL path = %q, must contain lng,lat %q", capturedPath, wantCoords)
	}
	if capturedAuth != "Bearer test-osrm-key" {
		t.Fatalf("expected Bearer auth header, got %q", capturedAuth)
	}
	if res.DistanceMeters != 4250.5 || res.GeometryPolyline != "encoded_poly" {
		t.Fatalf("unexpected route result: %+v", res)
	}
}
