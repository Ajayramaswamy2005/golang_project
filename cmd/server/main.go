package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ajayr/distributed-url-shortener/internal/cache"
	"github.com/ajayr/distributed-url-shortener/internal/config"
	"github.com/ajayr/distributed-url-shortener/internal/db"
	"github.com/ajayr/distributed-url-shortener/internal/handler"
	"github.com/ajayr/distributed-url-shortener/internal/keygen"
	"github.com/ajayr/distributed-url-shortener/internal/middleware"
	"github.com/ajayr/distributed-url-shortener/internal/repository"
	"github.com/ajayr/distributed-url-shortener/internal/service"
	"github.com/ajayr/distributed-url-shortener/web"
)

func main() {
	log.Println("Initializing Distributed URL Shortener (v2026.1)...")

	// 1. Load configuration from env / .env file
	cfg := config.LoadConfig()

	// 2. Connect to PostgreSQL & run automatic migrations
	pgClient, err := db.NewPostgresClient(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("FATAL: PostgreSQL connection failed: %v", err)
	}
	defer func() {
		log.Println("Closing PostgreSQL connection pool...")
		_ = pgClient.Close()
	}()

	// 3. Connect to Redis Cache
	redisClient, err := cache.NewRedisClient(cfg.RedisHost, cfg.RedisPort, cfg.RedisPassword, cfg.RedisDB)
	if err != nil {
		log.Fatalf("FATAL: Redis connection failed: %v", err)
	}
	defer func() {
		log.Println("Closing Redis client...")
		_ = redisClient.Close()
	}()

	// 4. Initialize Snowflake ID generator (Distributed unique keys)
	snowflake, err := keygen.NewSnowflake(cfg.NodeID)
	if err != nil {
		log.Fatalf("FATAL: Failed to init Snowflake generator: %v", err)
	}
	log.Printf("Snowflake key generator configured for Node ID: %d", cfg.NodeID)

	// 5. Initialize repositories & services
	repo := repository.NewPostgresURLRepository(pgClient.DB)
	svc := service.NewURLService(repo, redisClient, snowflake)
	defer func() {
		log.Println("Shutting down analytics worker & flushing remaining events...")
		svc.Close()
	}()

	// 6. Set up HTTP Handler (injecting service and embedded UI assets)
	h := handler.NewHandler(svc, web.Assets)

	// 7. Compose middleware pipeline: Logger -> RateLimiter -> Router
	var appHandler http.Handler = h
	appHandler = middleware.RateLimiter(redisClient, 100, 1*time.Minute)(appHandler)
	appHandler = middleware.Logger(appHandler)

	mux := http.NewServeMux()
	mux.Handle("/", appHandler)

	// 8. Configure HTTP Server
	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	// Run Server in background goroutine
	go func() {
		log.Printf("HTTP Gateway started on port %s", cfg.Port)
		log.Printf("Dashboard available at: %s", cfg.BaseURL)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("FATAL: Server crashed: %v", err)
		}
	}()

	// 9. Graceful Shutdown Handler (intercept SIGINT / SIGTERM)
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("Interrupt signal received. Initiating graceful shutdown...")
	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelShutdown()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("ERROR: Forceful server termination: %v", err)
	}

	log.Println("Distributed URL Shortener stopped successfully.")
}
