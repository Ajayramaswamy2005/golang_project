package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

// Config holds all configuration parameters for the application.
type Config struct {
	Port          string
	DatabaseURL   string
	RedisHost     string
	RedisPort     string
	RedisPassword string
	RedisDB       int
	NodeID        int64
	BaseURL       string
}

// LoadConfig loads configuration from environment variables and optionally a .env file.
func LoadConfig() *Config {
	// Attempt to load .env file; ignore error if it doesn't exist
	_ = godotenv.Load()

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/url_shortener?sslmode=disable"
	}

	redisHost := os.Getenv("REDIS_HOST")
	if redisHost == "" {
		redisHost = "localhost"
	}

	redisPort := os.Getenv("REDIS_PORT")
	if redisPort == "" {
		redisPort = "6379"
	}

	redisPass := os.Getenv("REDIS_PASSWORD")

	redisDBStr := os.Getenv("REDIS_DB")
	redisDB := 0
	if redisDBStr != "" {
		if db, err := strconv.Atoi(redisDBStr); err == nil {
			redisDB = db
		}
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	nodeIDStr := os.Getenv("NODE_ID")
	var nodeID int64 = 1
	if nodeIDStr != "" {
		if n, err := strconv.ParseInt(nodeIDStr, 10, 64); err == nil {
			nodeID = n
		}
	}

	baseURL := os.Getenv("BASE_URL")
	if baseURL == "" {
		baseURL = "http://localhost:8080/"
	}

	return &Config{
		Port:          port,
		DatabaseURL:   dbURL,
		RedisHost:     redisHost,
		RedisPort:     redisPort,
		RedisPassword: redisPass,
		RedisDB:       redisDB,
		NodeID:        nodeID,
		BaseURL:       baseURL,
	}
}
