# Geo, Routing & Shipping Fee Service (`geo-service`)

Standalone, stateless Go 1.22 microservice (zero external dependencies, < 32MB RAM) powered by **OSRM**, automatic **Haversine Fallback**, **Nominatim Geocoding**, tiered **Shipping Fee Calculation**, and **Upstash Redis** caching (`geo:` prefix, 4-decimal coordinate rounding).

## Run Locally & Test
```bash
cp .env.example .env
go test -v ./...
go run ./cmd/server
```

## Self-Hosted OSRM (Vietnam Map)
See `docker-compose.osrm.yml` for one-command preprocessing & running a local OSRM container with Geofabrik's `vietnam-latest.osm.pbf`.
