package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"geo-service/internal/adapter/cache"
	"geo-service/internal/adapter/geocoding/nominatim"
	httpserver "geo-service/internal/adapter/http"
	"geo-service/internal/adapter/mcp"
	"geo-service/internal/adapter/routing/haversine"
	"geo-service/internal/adapter/routing/osrm"
	"geo-service/internal/config"
	"geo-service/internal/domain"
	"geo-service/internal/service"
	"geo-service/internal/shipping"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config error", "err", err)
		os.Exit(1)
	}

	logger := newLogger(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	// 1. Initialize Cache (Upstash REST -> Upstash TLS rediss:// -> In-Memory fallback)
	var geoCache domain.Cache
	switch {
	case cfg.UpstashRedisRestURL != "" && cfg.UpstashRedisRestToken != "":
		geoCache = cache.NewUpstashRestCache(cfg.UpstashRedisRestURL, cfg.UpstashRedisRestToken, nil)
		logger.Info("using Upstash Redis REST cache", "prefix", cfg.RedisKeyPrefix)
	case cfg.UpstashRedisURL != "":
		rc, err := cache.NewRedisTLSCache(cfg.UpstashRedisURL)
		if err != nil {
			logger.Warn("invalid UPSTASH_REDIS_URL, falling back to in-memory cache", "err", err)
			geoCache = cache.NewMemoryCache()
		} else {
			geoCache = rc
			logger.Info("using Upstash Redis TLS cache", "prefix", cfg.RedisKeyPrefix)
		}
	default:
		geoCache = cache.NewMemoryCache()
		logger.Info("using in-memory TTL cache", "prefix", cfg.RedisKeyPrefix)
	}

	// 2. Wire OSRM Primary + Haversine Fallback + Nominatim Geocoder + Shipping Calculator
	osrmAdapter := osrm.NewAdapter(cfg.OSRMBaseURL, cfg.OSRMAPIKey, cfg.OSRMTimeout, nil)
	haversineAdapter := haversine.NewAdapter(cfg.HaversineTortuosity)
	nominatimAdapter := nominatim.NewAdapter(cfg.NominatimBaseURL, cfg.NominatimUserAgent, nil)
	calc := shipping.NewDefaultCalculator()

	geoSvc := service.NewGeoService(
		osrmAdapter,
		haversineAdapter,
		nominatimAdapter,
		geoCache,
		calc,
		cfg.RedisKeyPrefix,
		cfg.OSRMTimeout,
		cfg.RouteCacheTTL,
		cfg.GeocodeCacheTTL,
		logger,
	)

	apiServer := httpserver.New(geoSvc, cfg.APIKeys, logger)
	apiServer.MountMCP(mcp.NewServer(mcp.Config{
		BaseURL:   cfg.AppURL,
		APIKey:    cfg.APIKeys[0],
		APIKeys:   cfg.APIKeys,
		GuidePath: "AI_GUIDE.md",
	}, mcp.NewInProcessClient(apiServer)))

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           apiServer,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
	}

	go func() {
		logger.Info("geo-service listening", "addr", srv.Addr, "osrm_base_url", cfg.OSRMBaseURL, "mcp", cfg.AppURL+"/mcp")
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server error", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func newLogger(level, format string) *slog.Logger {
	var lvl slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lvl = slog.LevelDebug
	case "warn":
		lvl = slog.LevelWarn
	case "error":
		lvl = slog.LevelError
	default:
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if strings.EqualFold(format, "text") {
		return slog.New(slog.NewTextHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, opts))
}
