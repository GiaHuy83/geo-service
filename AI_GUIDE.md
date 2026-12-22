# Geo, Routing & Shipping Fee Service — AI Integration Guide

Stateless Go 1.22 microservice powered by **OSRM**, **Haversine Fallback**, **Nominatim Geocoding**, and **Upstash Redis** (`geo:` prefix, 4-decimal coordinate rounding).

## REST API (Auth: `X-API-Key`)
- `POST /api/v1/geo/route` — `{ origin: {lat, lng}, destination: {lat, lng}, profile: "driving"|"bike"|"foot", include_geometry: true }`
- `POST /api/v1/geo/matrix` — `{ origins: [...], destinations: [...], profile }` (max 25×25, returns `nearest_origin_index`)
- `POST /api/v1/geo/shipping-fee` — `{ origin, destination, weight_kg, rule_id }` (accepts `{lat, lng}` or `address`, rules: `standard` | `express` | `bulky`)
- `GET /api/v1/geo/geocode?q=...` — Address → `{lat, lng}` (cached 7d)
- `GET /api/v1/geo/reverse?lat=...&lng=...` — `{lat, lng}` → Formatted address (cached 7d)
- `GET /health` — Service & OSRM reachability
