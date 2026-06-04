package cache

import (
	"context"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisClient wraps the go-redis client.
type RedisClient struct {
	Client *redis.Client
}

// NewRedisClient initializes and tests a Redis client connection.
func NewRedisClient(host, port, password string, db int) (*RedisClient, error) {
	rdb := redis.NewClient(&redis.Options{
		Addr:     fmt.Sprintf("%s:%s", host, port),
		Password: password,
		DB:       db,
		// Performance settings
		PoolSize:     10,
		MinIdleConns: 5,
	})

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	return &RedisClient{Client: rdb}, nil
}

// GetURL retrieves a long URL from Redis cache.
func (r *RedisClient) GetURL(ctx context.Context, shortCode string) (string, error) {
	key := fmt.Sprintf("url:%s", shortCode)
	return r.Client.Get(ctx, key).Result()
}

// SetURL stores a short-to-long URL mapping in Redis cache.
func (r *RedisClient) SetURL(ctx context.Context, shortCode string, longURL string, ttl time.Duration) error {
	key := fmt.Sprintf("url:%s", shortCode)
	return r.Client.Set(ctx, key, longURL, ttl).Err()
}

// Close gracefully terminates the Redis client connection.
func (r *RedisClient) Close() error {
	return r.Client.Close()
}
