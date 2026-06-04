package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ajayr/distributed-url-shortener/internal/cache"
	"github.com/ajayr/distributed-url-shortener/internal/keygen"
	"github.com/ajayr/distributed-url-shortener/internal/models"
	"github.com/ajayr/distributed-url-shortener/internal/repository"
	"github.com/redis/go-redis/v9"
)

var (
	ErrURLNotFound = errors.New("url not found")
	ErrURLExpired  = errors.New("url has expired")
	ErrInvalidAlias = errors.New("alias must be alphanumeric and between 3 to 15 characters")
	aliasRegex     = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,15}$`)
)

type URLService struct {
	repo      repository.URLRepository
	redis     *cache.RedisClient
	snowflake *keygen.Snowflake
	clickChan chan models.Click
}

// NewURLService creates a URLService and launches the background analytics flusher.
func NewURLService(repo repository.URLRepository, redis *cache.RedisClient, sf *keygen.Snowflake) *URLService {
	s := &URLService{
		repo:      repo,
		redis:     redis,
		snowflake: sf,
		clickChan: make(chan models.Click, 10000), // buffered to prevent blocking requests
	}

	// Spin up worker to batch write click analytics to database
	go s.startAnalyticsWorker()

	return s
}

// ShortenURL handles validation, unique ID/alias generation, DB save, and cache priming.
func (s *URLService) ShortenURL(ctx context.Context, longURL string, customAlias string, expiresAt *time.Time) (*models.URL, error) {
	longURL = strings.TrimSpace(longURL)
	if longURL == "" {
		return nil, errors.New("long URL cannot be empty")
	}

	var id int64
	var shortCode string

	if customAlias != "" {
		if !aliasRegex.MatchString(customAlias) {
			return nil, ErrInvalidAlias
		}
		shortCode = customAlias
		// For custom aliases, we generate a unique Snowflake ID for DB primary key
		id = s.snowflake.Generate()
	} else {
		// Auto-generate short code from a unique Snowflake ID
		id = s.snowflake.Generate()
		shortCode = keygen.Encode(id)
	}

	if expiresAt != nil && expiresAt.Before(time.Now()) {
		return nil, errors.New("expiration time must be in the future")
	}

	url := &models.URL{
		ID:        id,
		ShortCode: shortCode,
		LongURL:   longURL,
		CreatedAt: time.Now(),
		ExpiresAt: expiresAt,
	}

	// Persist to Postgres
	if err := s.repo.CreateURL(ctx, url); err != nil {
		return nil, err
	}

	// Cache-aside warm-up: Write to Redis immediately to speed up first lookup
	ttl := 24 * time.Hour
	if expiresAt != nil {
		ttl = time.Until(*expiresAt)
	}
	
	// Cache format: "id:longURL" to preserve the ID for async click logging
	cacheValue := fmt.Sprintf("%d:%s", url.ID, url.LongURL)
	_ = s.redis.SetURL(ctx, shortCode, cacheValue, ttl)

	return url, nil
}

// ResolveURL fetches the long URL using cache-aside pattern and schedules click tracking.
func (s *URLService) ResolveURL(ctx context.Context, shortCode string, ip, ua, ref string) (string, error) {
	var urlID int64
	var longURL string

	// 1. Try Redis Cache
	cachedVal, err := s.redis.GetURL(ctx, shortCode)
	if err == nil {
		// Cache hit! Split "id:longURL"
		parts := strings.SplitN(cachedVal, ":", 2)
		if len(parts) == 2 {
			parsedID, parseErr := strconv.ParseInt(parts[0], 10, 64)
			if parseErr == nil {
				urlID = parsedID
				longURL = parts[1]
				
				// Enqueue click tracking asynchronously (no DB latency)
				s.enqueueClick(urlID, ip, ua, ref)
				return longURL, nil
			}
		}
	} else if err != redis.Nil {
		log.Printf("Redis error during lookup: %v", err)
	}

	// 2. Cache Miss - Query Postgres
	dbURL, err := s.repo.GetURLByShortCode(ctx, shortCode)
	if err != nil {
		return "", err
	}
	if dbURL == nil {
		return "", ErrURLNotFound
	}

	// Check DB expiration
	if dbURL.ExpiresAt != nil && dbURL.ExpiresAt.Before(time.Now()) {
		return "", ErrURLExpired
	}

	urlID = dbURL.ID
	longURL = dbURL.LongURL

	// 3. Write Back to Cache
	ttl := 24 * time.Hour
	if dbURL.ExpiresAt != nil {
		ttl = time.Until(*dbURL.ExpiresAt)
	}
	cacheValue := fmt.Sprintf("%d:%s", urlID, longURL)
	_ = s.redis.SetURL(ctx, shortCode, cacheValue, ttl)

	// Enqueue click tracking asynchronously
	s.enqueueClick(urlID, ip, ua, ref)

	return longURL, nil
}

// GetAnalytics retrieves the analytics stats of a short code.
func (s *URLService) GetAnalytics(ctx context.Context, shortCode string) (*models.ClickStats, error) {
	stats, err := s.repo.GetClickStats(ctx, shortCode)
	if err != nil {
		return nil, err
	}
	if stats == nil {
		return nil, ErrURLNotFound
	}
	return stats, nil
}

// enqueueClick pushes a click log event into the buffer channel.
func (s *URLService) enqueueClick(urlID int64, ip, ua, ref string) {
	click := models.Click{
		URLID:     urlID,
		ClickedAt: time.Now(),
		IPAddress: ip,
		UserAgent: ua,
		Referrer:  ref,
	}

	select {
	case s.clickChan <- click:
		// Enqueued successfully
	default:
		log.Printf("Analytics click queue full, discarding click event for URL ID: %d", urlID)
	}
}

// startAnalyticsWorker processes the clicks in batches.
func (s *URLService) startAnalyticsWorker() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	const batchLimit = 100
	batch := make([]models.Click, 0, batchLimit)

	flush := func() {
		if len(batch) == 0 {
			return
		}
		// Create a separate background context so database saves are not cut off
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := s.repo.InsertClickBatch(ctx, batch); err != nil {
			log.Printf("Error inserting analytics batch: %v", err)
		}
		// Clear batch
		batch = batch[:0]
	}

	for {
		select {
		case click, ok := <-s.clickChan:
			if !ok {
				flush()
				return
			}
			batch = append(batch, click)
			if len(batch) >= batchLimit {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// Close gracefully flushes remaining clicks and shuts down the service.
func (s *URLService) Close() {
	close(s.clickChan)
}
