package models

import "time"

// URL represents a shortened URL mapping.
type URL struct {
	ID        int64      `json:"id" db:"id"`
	ShortCode string     `json:"short_code" db:"short_code"`
	LongURL   string     `json:"long_url" db:"long_url"`
	CreatedAt time.Time  `json:"created_at" db:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty" db:"expires_at"`
}

// Click represents a single click event for analytics.
type Click struct {
	ID        int64     `json:"id" db:"id"`
	URLID     int64     `json:"url_id" db:"url_id"`
	ClickedAt time.Time `json:"clicked_at" db:"clicked_at"`
	IPAddress string    `json:"ip_address" db:"ip_address"`
	UserAgent string    `json:"user_agent" db:"user_agent"`
	Referrer  string    `json:"referrer" db:"referrer"`
}

// ClickStats represents aggregated statistics for a short URL.
type ClickStats struct {
	TotalClicks int64            `json:"total_clicks"`
	ClicksOverTime []TimeSeriesPoint `json:"clicks_over_time"`
	TopBrowsers    []CategoryStats   `json:"top_browsers"`
	TopReferrers   []CategoryStats   `json:"top_referrers"`
	RecentClicks   []Click           `json:"recent_clicks"`
}

// TimeSeriesPoint represents a data point for clicks over time.
type TimeSeriesPoint struct {
	Label string `json:"label"` // e.g. "2026-06-04" or "13:00"
	Value int64  `json:"value"`
}

// CategoryStats represents statistics for a category (e.g. browser, referrer).
type CategoryStats struct {
	Name  string `json:"name"`
	Count int64  `json:"count"`
}
