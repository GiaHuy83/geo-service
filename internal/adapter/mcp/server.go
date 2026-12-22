package mcp

import (
	"bufio"
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const protocolVersion = "2024-11-05"

type Config struct {
	BaseURL   string
	APIKey    string
	APIKeys   []string
	GuidePath string
}

type Server struct {
	cfg        Config
	httpClient *http.Client
}

func NewServer(cfg Config, httpClient *http.Client) *Server {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.BaseURL == "" {
		cfg.BaseURL = "http://127.0.0.1:8084"
	}
	if cfg.GuidePath == "" {
		cfg.GuidePath = "AI_GUIDE.md"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &Server{cfg: cfg, httpClient: httpClient}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func NewInProcessClient(handler http.Handler) *http.Client {
	return &http.Client{Transport: inProcessRT{handler: handler}}
}

type inProcessRT struct{ handler http.Handler }

func (rt inProcessRT) RoundTrip(req *http.Request) (*http.Response, error) {
	rec := &memRW{header: make(http.Header), code: http.StatusOK}
	r2 := req.Clone(req.Context())
	r2.RequestURI = req.URL.RequestURI()
	rt.handler.ServeHTTP(rec, r2)
	return &http.Response{StatusCode: rec.code, Header: rec.header, Body: io.NopCloser(bytes.NewReader(rec.body.Bytes())), Request: req}, nil
}

type memRW struct {
	header http.Header
	body   bytes.Buffer
	code   int
}

func (w *memRW) Header() http.Header         { return w.header }
func (w *memRW) WriteHeader(c int)           { w.code = c }
func (w *memRW) Write(b []byte) (int, error) { return w.body.Write(b) }

func (s *Server) validToken(provided string) bool {
	if provided == "" {
		return false
	}
	keys := s.cfg.APIKeys
	if len(keys) == 0 && s.cfg.APIKey != "" {
		keys = []string{s.cfg.APIKey}
	}
	for _, k := range keys {
		if subtle.ConstantTimeCompare([]byte(provided), []byte(k)) == 1 {
			return true
		}
	}
	return false
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimSpace(r.Header.Get("X-API-Key"))
	if tok == "" {
		if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer ") {
			tok = strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		}
	}
	if !s.validToken(tok) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
		return
	}
	if r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "geo-service-mcp", "protocolVersion": protocolVersion, "endpoint": s.cfg.BaseURL + "/mcp"})
		return
	}
	var req rpcRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if len(req.ID) == 0 || string(req.ID) == "null" {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.HandleRequest(r.Context(), req))
}

func (s *Server) ServeStdio(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		var req rpcRequest
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil || len(req.ID) == 0 {
			continue
		}
		if err := enc.Encode(s.HandleRequest(ctx, req)); err != nil {
			return err
		}
	}
	return sc.Err()
}

func (s *Server) HandleRequest(ctx context.Context, req rpcRequest) rpcResponse {
	switch req.Method {
	case "initialize":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "geo-service-mcp", "version": "1.0.0"}}}
	case "tools/list":
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"tools": []map[string]any{
			{"name": "check_health", "description": "Check Geo Service & OSRM reachability.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
			{"name": "get_route", "description": "Calculate road distance, duration, and polyline via OSRM (with automatic Haversine fallback).", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"origin": map[string]any{"type": "object"}, "destination": map[string]any{"type": "object"}, "profile": map[string]any{"type": "string"}, "include_geometry": map[string]any{"type": "boolean"}}, "required": []string{"origin", "destination"}}},
			{"name": "calculate_shipping_fee", "description": "Estimate tiered shipping fee from coordinates or raw addresses.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"origin": map[string]any{"type": "object"}, "destination": map[string]any{"type": "object"}, "weight_kg": map[string]any{"type": "number"}, "rule_id": map[string]any{"type": "string"}}, "required": []string{"origin", "destination"}}},
			{"name": "geocode_address", "description": "Convert an address string to {lat, lng} via Nominatim.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"q": map[string]any{"type": "string"}}, "required": []string{"q"}}},
			{"name": "get_integration_guide", "description": "Read AI_GUIDE.md for Geo Service.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
		}}}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		var text string
		var isErr bool
		switch p.Name {
		case "check_health":
			text, isErr = s.callAPI(ctx, http.MethodGet, "/health", nil)
		case "get_route":
			var a map[string]any
			_ = json.Unmarshal(p.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/geo/route", a)
		case "calculate_shipping_fee":
			var a map[string]any
			_ = json.Unmarshal(p.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodPost, "/api/v1/geo/shipping-fee", a)
		case "geocode_address":
			var a struct{ Q string `json:"q"` }
			_ = json.Unmarshal(p.Arguments, &a)
			text, isErr = s.callAPI(ctx, http.MethodGet, fmt.Sprintf("/api/v1/geo/geocode?q=%s", url.QueryEscape(a.Q)), nil)
		case "get_integration_guide":
			b, err := os.ReadFile(s.cfg.GuidePath)
			if err != nil {
				text, isErr = err.Error(), true
			} else {
				text = string(b)
			}
		default:
			return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32602, Message: "unknown tool"}}
		}
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}}
	default:
		return rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: -32601, Message: "method not found"}}
	}
}

func (s *Server) callAPI(ctx context.Context, method, path string, body any) (string, bool) {
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.cfg.BaseURL+path, r)
	if err != nil {
		return err.Error(), true
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	key := s.cfg.APIKey
	if key == "" && len(s.cfg.APIKeys) > 0 {
		key = s.cfg.APIKeys[0]
	}
	req.Header.Set("X-API-Key", key)
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err.Error(), true
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return string(b), resp.StatusCode >= 400
}
