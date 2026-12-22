# Stage 1: Build static Go binary (zero external deps, ultra-low RAM < 32MB)
FROM golang:1.22-alpine AS builder
WORKDIR /src
COPY go.mod ./
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/geo-service ./cmd/server

# Stage 2: Minimal stateless runtime image
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=builder /out/geo-service /app/geo-service
COPY AI_GUIDE.md /app/AI_GUIDE.md
COPY MCP_GUIDE.md /app/MCP_GUIDE.md

ENV PORT=8084
EXPOSE 8084
ENTRYPOINT ["/app/geo-service"]
