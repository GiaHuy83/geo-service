package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port      string
	AppURL    string
	LogLevel  string
	LogFormat string
	APIKeys   []string

	OSRMBaseURL         string
	OSRMAPIKey          string
	OSRMTimeout         time.Duration
	HaversineTortuosity float64

	NominatimBaseURL   string
	NominatimUserAgent string

	UpstashRedisURL       string
	UpstashRedisRestURL   string
	UpstashRedisRestToken string
	RedisKeyPrefix        string
	RouteCacheTTL         time.Duration
	GeocodeCacheTTL       time.Duration
}

func Load() (*Config, error) {
	cfg := &Config{
		Port:                  getEnv("PORT", "8084"),
		AppURL:                strings.TrimRight(getEnv("APP_URL", "http://localhost:8084"), "/"),
		LogLevel:              getEnv("LOG_LEVEL", "info"),
		LogFormat:             getEnv("LOG_FORMAT", "json"),
		APIKeys:               splitCSV(os.Getenv("API_KEYS")),
		OSRMBaseURL:           strings.TrimRight(getEnv("OSRM_BASE_URL", "https://router.project-osrm.org"), "/"),
		OSRMAPIKey:            strings.TrimSpace(os.Getenv("OSRM_API_KEY")),
		OSRMTimeout:           time.Duration(getEnvInt("OSRM_TIMEOUT_MS", 3000)) * time.Millisecond,
		HaversineTortuosity:   getEnvFloat("HAVERSINE_TORTUOSITY", 1.3),
		NominatimBaseURL:      strings.TrimRight(getEnv("NOMINATIM_BASE_URL", "https://nominatim.openstreetmap.org"), "/"),
		NominatimUserAgent:    getEnv("NOMINATIM_USER_AGENT", "CorePlatform-GeoService/1.0"),
		UpstashRedisURL:       strings.TrimSpace(os.Getenv("UPSTASH_REDIS_URL")),
		UpstashRedisRestURL:   strings.TrimRight(strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_URL")), "/"),
		UpstashRedisRestToken: strings.TrimSpace(os.Getenv("UPSTASH_REDIS_REST_TOKEN")),
		RedisKeyPrefix:        getEnv("REDIS_KEY_PREFIX", "geo:"),
		RouteCacheTTL:         time.Duration(getEnvInt("ROUTE_CACHE_TTL_HOURS", 24)) * time.Hour,
		GeocodeCacheTTL:       time.Duration(getEnvInt("GEOCODE_CACHE_TTL_DAYS", 7)) * 24 * time.Hour,
	}

	if len(cfg.APIKeys) == 0 {
		return nil, fmt.Errorf("API_KEYS must be set")
	}
	if cfg.HaversineTortuosity <= 0 {
		cfg.HaversineTortuosity = 1.3
	}
	return cfg, nil
}

func getEnv(k, def string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return def
}

func getEnvInt(k string, def int) int {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getEnvFloat(k string, def float64) float64 {
	v := strings.TrimSpace(os.Getenv(k))
	if v == "" {
		return def
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return def
	}
	return f
}

func splitCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	var out []string
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
