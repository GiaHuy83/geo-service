package cache

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"geo-service/internal/domain"
)

// RouteCacheKey rounds coordinates to 4 decimal places (~11m precision) to maximize
// Redis cache hit rates and conserve Upstash request quota.
// Format: `{prefix}route:{profile}:{lat1},{lng1}:{lat2},{lng2}:g{0|1}`
func RouteCacheKey(prefix string, profile domain.RoutingProfile, origin, dest domain.Coordinates, includeGeom bool) string {
	g := 0
	if includeGeom {
		g = 1
	}
	return fmt.Sprintf("%sroute:%s:%.4f,%.4f:%.4f,%.4f:g%d",
		ensurePrefix(prefix), profile, origin.Lat, origin.Lng, dest.Lat, dest.Lng, g)
}

// GeocodeCacheKey normalizes the address and applies the mandatory `geo:` prefix.
func GeocodeCacheKey(prefix, address string) string {
	norm := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(address)), " "))
	return fmt.Sprintf("%sgeocode:%s", ensurePrefix(prefix), norm)
}

// ReverseGeocodeCacheKey rounds coordinates to 4 decimal places (~11m precision).
func ReverseGeocodeCacheKey(prefix string, lat, lng float64) string {
	return fmt.Sprintf("%sreverse:%.4f,%.4f", ensurePrefix(prefix), lat, lng)
}

func ensurePrefix(prefix string) string {
	if strings.TrimSpace(prefix) == "" {
		return "geo:"
	}
	return prefix
}

// --- 1. In-Memory TTL Cache (fallback for local dev/tests) ---

type memEntry struct {
	val       string
	expiresAt time.Time
}

type MemoryCache struct {
	mu    sync.RWMutex
	items map[string]memEntry
}

func NewMemoryCache() *MemoryCache {
	return &MemoryCache{items: make(map[string]memEntry)}
}

func (m *MemoryCache) Get(_ context.Context, key string) (string, bool) {
	m.mu.RLock()
	e, ok := m.items[key]
	m.mu.RUnlock()
	if !ok || time.Now().After(e.expiresAt) {
		return "", false
	}
	return e.val, true
}

func (m *MemoryCache) Set(_ context.Context, key, value string, ttl time.Duration) {
	m.mu.Lock()
	m.items[key] = memEntry{val: value, expiresAt: time.Now().Add(ttl)}
	m.mu.Unlock()
}

// --- 2. Upstash Redis REST Cache (zero external deps, HTTPS TLS) ---

type UpstashRestCache struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewUpstashRestCache(baseURL, token string, httpClient *http.Client) *UpstashRestCache {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 2 * time.Second}
	}
	return &UpstashRestCache{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: httpClient,
	}
}

func (u *UpstashRestCache) Get(ctx context.Context, key string) (string, bool) {
	reqBody, _ := json.Marshal([]string{"GET", key})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.baseURL, bytes.NewReader(reqBody))
	if err != nil {
		return "", false
	}
	req.Header.Set("Authorization", "Bearer "+u.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var parsed struct {
		Result *string `json:"result"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&parsed); err != nil || parsed.Result == nil {
		return "", false
	}
	return *parsed.Result, true
}

func (u *UpstashRestCache) Set(ctx context.Context, key, value string, ttl time.Duration) {
	secs := int64(ttl.Seconds())
	if secs <= 0 {
		secs = 60
	}
	reqBody, _ := json.Marshal([]any{"SET", key, value, "EX", secs})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.baseURL, bytes.NewReader(reqBody))
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "Bearer "+u.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := u.httpClient.Do(req)
	if err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
}

// --- 3. Upstash Redis TLS (rediss://) Lightweight Pure-Go RESP Client ---

type RedisTLSCache struct {
	addr     string
	username string
	password string
	useTLS   bool
}

func NewRedisTLSCache(rawURL string) (*RedisTLSCache, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	pass, _ := u.User.Password()
	return &RedisTLSCache{
		addr:     u.Host,
		username: u.User.Username(),
		password: pass,
		useTLS:   strings.EqualFold(u.Scheme, "rediss"),
	}, nil
}

func (r *RedisTLSCache) dial(ctx context.Context) (net.Conn, error) {
	d := &net.Dialer{Timeout: 2 * time.Second}
	if r.useTLS {
		host, _, _ := net.SplitHostPort(r.addr)
		return tls.DialWithDialer(d, "tcp", r.addr, &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12})
	}
	return d.DialContext(ctx, "tcp", r.addr)
}

func (r *RedisTLSCache) Get(ctx context.Context, key string) (string, bool) {
	conn, err := r.dial(ctx)
	if err != nil {
		return "", false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	if r.password != "" {
		if r.username != "" {
			writeRESP(rw, "AUTH", r.username, r.password)
		} else {
			writeRESP(rw, "AUTH", r.password)
		}
		if _, err := readRESPLine(rw); err != nil {
			return "", false
		}
	}
	writeRESP(rw, "GET", key)
	val, ok := readRESPBulk(rw)
	return val, ok
}

func (r *RedisTLSCache) Set(ctx context.Context, key, value string, ttl time.Duration) {
	conn, err := r.dial(ctx)
	if err != nil {
		return
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))

	rw := bufio.NewReadWriter(bufio.NewReader(conn), bufio.NewWriter(conn))
	if r.password != "" {
		if r.username != "" {
			writeRESP(rw, "AUTH", r.username, r.password)
		} else {
			writeRESP(rw, "AUTH", r.password)
		}
		_, _ = readRESPLine(rw)
	}
	secs := strconv.FormatInt(int64(ttl.Seconds()), 10)
	writeRESP(rw, "SET", key, value, "EX", secs)
	_, _ = readRESPLine(rw)
}

func writeRESP(rw *bufio.ReadWriter, args ...string) {
	_, _ = fmt.Fprintf(rw, "*%d\r\n", len(args))
	for _, a := range args {
		_, _ = fmt.Fprintf(rw, "$%d\r\n%s\r\n", len(a), a)
	}
	_ = rw.Flush()
}

func readRESPLine(rw *bufio.ReadWriter) (string, error) {
	line, err := rw.ReadString('\n')
	return strings.TrimRight(line, "\r\n"), err
}

func readRESPBulk(rw *bufio.ReadWriter) (string, bool) {
	line, err := readRESPLine(rw)
	if err != nil || !strings.HasPrefix(line, "$") {
		return "", false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(line, "$"))
	if err != nil || n < 0 {
		return "", false
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(rw, buf); err != nil {
		return "", false
	}
	return string(buf[:n]), true
}
