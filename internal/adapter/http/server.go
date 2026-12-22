package httpserver

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"geo-service/internal/domain"
	"geo-service/internal/service"
)

type Server struct {
	svc     *service.GeoService
	apiKeys []string
	logger  *slog.Logger
	mux     *http.ServeMux
}

func New(svc *service.GeoService, apiKeys []string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		svc:     svc,
		apiKeys: apiKeys,
		logger:  logger,
		mux:     http.NewServeMux(),
	}

	s.mux.HandleFunc("GET /health", s.handleHealth)
	s.mux.Handle("POST /api/v1/geo/route", s.requireAPIKey(http.HandlerFunc(s.handleRoute)))
	s.mux.Handle("POST /api/v1/geo/matrix", s.requireAPIKey(http.HandlerFunc(s.handleMatrix)))
	s.mux.Handle("POST /api/v1/geo/shipping-fee", s.requireAPIKey(http.HandlerFunc(s.handleShippingFee)))
	s.mux.Handle("GET /api/v1/geo/geocode", s.requireAPIKey(http.HandlerFunc(s.handleGeocode)))
	s.mux.Handle("GET /api/v1/geo/reverse", s.requireAPIKey(http.HandlerFunc(s.handleReverse)))

	return s
}

func (s *Server) MountMCP(handler http.Handler) {
	if handler != nil {
		s.mux.Handle("/mcp", handler)
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

func (s *Server) requireAPIKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		provided := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if provided == "" || !s.validKey(provided) {
			writeError(w, http.StatusUnauthorized, "unauthorized", "missing or invalid X-API-Key")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validKey(provided string) bool {
	pb := []byte(provided)
	for _, k := range s.apiKeys {
		if subtle.ConstantTimeCompare(pb, []byte(k)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	osrmStatus := "reachable"
	if err := s.svc.CheckOSRMHealth(r.Context()); err != nil {
		osrmStatus = "degraded (haversine fallback active): " + err.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"osrm":   osrmStatus,
	})
}

func (s *Server) handleRoute(w http.ResponseWriter, r *http.Request) {
	var req domain.RouteRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := s.svc.GetRoute(r.Context(), req)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMatrix(w http.ResponseWriter, r *http.Request) {
	var req domain.MatrixRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := s.svc.GetDistanceMatrix(r.Context(), req)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleShippingFee(w http.ResponseWriter, r *http.Request) {
	var req domain.ShippingFeeRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := s.svc.CalculateShippingFee(r.Context(), req)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGeocode(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	res, err := s.svc.Geocode(r.Context(), q)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleReverse(w http.ResponseWriter, r *http.Request) {
	lat, err1 := strconv.ParseFloat(r.URL.Query().Get("lat"), 64)
	lng, err2 := strconv.ParseFloat(r.URL.Query().Get("lng"), 64)
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, "invalid_coordinate", "valid numeric lat and lng query parameters are required")
		return
	}
	res, err := s.svc.ReverseGeocode(r.Context(), lat, lng)
	if err != nil {
		s.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidCoordinate), errors.Is(err, domain.ErrInvalidInput),
		errors.Is(err, domain.ErrMatrixLimitExceeded), errors.Is(err, domain.ErrDistanceExceeded),
		errors.Is(err, domain.ErrRuleNotFound):
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.Is(err, domain.ErrGeocodeNotFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, domain.ErrUpstreamFailure):
		writeError(w, http.StatusBadGateway, "upstream_error", err.Error())
	default:
		s.logger.Error("unhandled error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func decodeJSON(r *http.Request, dst any) error {
	b, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]string{"code": code, "message": msg}})
}
