package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kexi/coding-plan-exporter/internal/config"
	"github.com/kexi/coding-plan-exporter/internal/httpserver"
	"github.com/kexi/coding-plan-exporter/internal/metrics"
	"github.com/kexi/coding-plan-exporter/internal/poller"
)

func main() {
	configPath := flag.String("config", "config.json", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	metrics.SetConfigValid(true)
	metrics.SetBuildInfo("dev", "unknown", time.Now().Format(time.RFC3339))

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	p := poller.Start(ctx, cfg)

	server := httpserver.New(httpserver.Config{
		ListenAddress: cfg.ListenAddress,
		Username:      cfg.MetricsBasicAuth.Username,
		Password:      cfg.MetricsBasicAuth.Password,
	}, p)

	go func() {
		log.Printf("starting HTTP server on %s", cfg.ListenAddress)
		if err := server.Start(); err != nil {
			log.Fatalf("HTTP server error: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()

	if err := server.Stop(shutdownCtx); err != nil {
		log.Fatalf("server shutdown error: %v", err)
	}

	p.Stop()

	log.Println("exporter stopped")
}
