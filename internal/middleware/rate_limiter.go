package middleware

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/ajayr/distributed-url-shortener/internal/cache"
)

// RateLimiter returns a middleware that limits requests by IP address using Redis.
// It fails open if Redis is unreachable to avoid breaking the application for users.
func RateLimiter(redisClient *cache.RedisClient, limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Obtain client IP address (taking proxy headers into consideration)
			ip := r.RemoteAddr
			if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
				ip = xff
			}

			ctx, cancel := context.WithTimeout(r.Context(), 1*time.Second)
			defer cancel()

			// Sliding/fixed window partition key based on IP and time window interval
			interval := int64(window.Seconds())
			if interval <= 0 {
				interval = 60
			}
			key := fmt.Sprintf("ratelimit:%s:%d", ip, time.Now().Unix()/interval)

			// Increment request counter in Redis
			count, err := redisClient.Client.Incr(ctx, key).Result()
			if err != nil {
				// Fail-open: log Redis error and allow request to pass
				next.ServeHTTP(w, r)
				return
			}

			// If it's a new key, set the expiry duration
			if count == 1 {
				_ = redisClient.Client.Expire(ctx, key, window).Err()
			}

			if count > int64(limit) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":"Too many requests. Please slow down."}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
