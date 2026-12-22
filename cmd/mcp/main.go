package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"geo-service/internal/adapter/mcp"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	srv := mcp.NewServer(mcp.Config{
		BaseURL:   os.Getenv("GEO_SERVICE_URL"),
		APIKey:    os.Getenv("GEO_API_KEY"),
		GuidePath: os.Getenv("GEO_GUIDE_PATH"),
	}, nil)

	log.SetOutput(os.Stderr)
	if err := srv.ServeStdio(ctx, os.Stdin, os.Stdout); err != nil && err != context.Canceled {
		log.Fatalf("geo-service mcp error: %v", err)
	}
}
