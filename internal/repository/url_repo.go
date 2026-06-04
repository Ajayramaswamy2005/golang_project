package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/ajayr/distributed-url-shortener/internal/models"
)

// URLRepository defines the interface for database operations.
type URLRepository interface {
	CreateURL(ctx context.Context, url *models.URL) error
	GetURLByShortCode(ctx context.Context, shortCode string) (*models.URL, error)
	GetURLByID(ctx context.Context, id int64) (*models.URL, error)
	InsertClickBatch(ctx context.Context, clicks []models.Click) error
	GetClickStats(ctx context.Context, shortCode string) (*models.ClickStats, error)
}

// PostgresURLRepository implements URLRepository using PostgreSQL.
type PostgresURLRepository struct {
	db *sql.DB
}

// NewPostgresURLRepository creates a new PostgreSQL URL repository.
func NewPostgresURLRepository(db *sql.DB) *PostgresURLRepository {
	return &PostgresURLRepository{db: db}
}

// CreateURL inserts a new URL record into the database.
func (r *PostgresURLRepository) CreateURL(ctx context.Context, url *models.URL) error {
	query := `
		INSERT INTO urls (id, short_code, long_url, created_at, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (short_code) DO NOTHING
	`
	res, err := r.db.ExecContext(ctx, query, url.ID, url.ShortCode, url.LongURL, url.CreatedAt, url.ExpiresAt)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("short code already exists")
	}
	return nil
}

// GetURLByShortCode retrieves a URL by its short code.
func (r *PostgresURLRepository) GetURLByShortCode(ctx context.Context, shortCode string) (*models.URL, error) {
	query := `
		SELECT id, short_code, long_url, created_at, expires_at
		FROM urls
		WHERE short_code = $1
	`
	row := r.db.QueryRowContext(ctx, query, shortCode)
	var url models.URL
	err := row.Scan(&url.ID, &url.ShortCode, &url.LongURL, &url.CreatedAt, &url.ExpiresAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &url, nil
}

// GetURLByID retrieves a URL by its integer ID.
func (r *PostgresURLRepository) GetURLByID(ctx context.Context, id int64) (*models.URL, error) {
	query := `
		SELECT id, short_code, long_url, created_at, expires_at
		FROM urls
		WHERE id = $1
	`
	row := r.db.QueryRowContext(ctx, query, id)
	var url models.URL
	err := row.Scan(&url.ID, &url.ShortCode, &url.LongURL, &url.CreatedAt, &url.ExpiresAt)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &url, nil
}

// InsertClickBatch performs a bulk insert of click analytics logs.
// This is designed for high performance, utilizing a multi-row insert.
func (r *PostgresURLRepository) InsertClickBatch(ctx context.Context, clicks []models.Click) error {
	if len(clicks) == 0 {
		return nil
	}

	// Prepare multi-row statement
	query := "INSERT INTO clicks (url_id, clicked_at, ip_address, user_agent, referrer) VALUES "
	values := make([]interface{}, 0, len(clicks)*5)
	
	for i, click := range clicks {
		offset := i * 5
		query += fmt.Sprintf("($%d, $%d, $%d, $%d, $%d),", offset+1, offset+2, offset+3, offset+4, offset+5)
		values = append(values, click.URLID, click.ClickedAt, click.IPAddress, click.UserAgent, click.Referrer)
	}
	
	// Remove trailing comma
	query = query[:len(query)-1]

	_, err := r.db.ExecContext(ctx, query, values...)
	return err
}

// GetClickStats compiles aggregated analytics dashboard reports for a given short code.
func (r *PostgresURLRepository) GetClickStats(ctx context.Context, shortCode string) (*models.ClickStats, error) {
	// First, fetch the URL to get the ID
	url, err := r.GetURLByShortCode(ctx, shortCode)
	if err != nil {
		return nil, err
	}
	if url == nil {
		return nil, nil
	}

	stats := &models.ClickStats{
		ClicksOverTime: make([]models.TimeSeriesPoint, 0),
		TopBrowsers:    make([]models.CategoryStats, 0),
		TopReferrers:   make([]models.CategoryStats, 0),
		RecentClicks:   make([]models.Click, 0),
	}

	// 1. Total Clicks Count
	err = r.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM clicks WHERE url_id = $1", url.ID).Scan(&stats.TotalClicks)
	if err != nil {
		return nil, err
	}

	// 2. Clicks Over Time (grouped by day, last 7 days)
	timeSeriesQuery := `
		SELECT TO_CHAR(clicked_at, 'YYYY-MM-DD') AS day, COUNT(*)
		FROM clicks
		WHERE url_id = $1 AND clicked_at > NOW() - INTERVAL '7 days'
		GROUP BY day
		ORDER BY day ASC
	`
	rows, err := r.db.QueryContext(ctx, timeSeriesQuery, url.ID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var pt models.TimeSeriesPoint
		if err := rows.Scan(&pt.Label, &pt.Value); err == nil {
			stats.ClicksOverTime = append(stats.ClicksOverTime, pt)
		}
	}

	// 3. Top Browsers (coarse parsing done at storage/query stage)
	// We'll extract a basic signature via database mapping or standard parsing.
	// For database simplicity, we will query raw UserAgent counts and simplify them in the service/repository layer.
	// Here, we can query raw agents, but to make it scalable, we group by a CASE statement:
	browserQuery := `
		SELECT 
			CASE 
				WHEN user_agent LIKE '%Firefox%' THEN 'Firefox'
				WHEN user_agent LIKE '%Chrome%' AND user_agent NOT LIKE '%Edg%' THEN 'Chrome'
				WHEN user_agent LIKE '%Safari%' AND user_agent NOT LIKE '%Chrome%' THEN 'Safari'
				WHEN user_agent LIKE '%Edg%' THEN 'Edge'
				WHEN user_agent LIKE '%PostmanRuntime%' THEN 'Postman'
				ELSE 'Other'
			END AS browser,
			COUNT(*) as count
		FROM clicks
		WHERE url_id = $1
		GROUP BY browser
		ORDER BY count DESC
		LIMIT 5
	`
	rowsBr, err := r.db.QueryContext(ctx, browserQuery, url.ID)
	if err != nil {
		return nil, err
	}
	defer rowsBr.Close()
	for rowsBr.Next() {
		var cat models.CategoryStats
		if err := rowsBr.Scan(&cat.Name, &cat.Count); err == nil {
			stats.TopBrowsers = append(stats.TopBrowsers, cat)
		}
	}

	// 4. Top Referrers
	referrerQuery := `
		SELECT 
			CASE 
				WHEN referrer = '' OR referrer IS NULL THEN 'Direct'
				ELSE referrer
			END as ref,
			COUNT(*) as count
		FROM clicks
		WHERE url_id = $1
		GROUP BY ref
		ORDER BY count DESC
		LIMIT 5
	`
	rowsRef, err := r.db.QueryContext(ctx, referrerQuery, url.ID)
	if err != nil {
		return nil, err
	}
	defer rowsRef.Close()
	for rowsRef.Next() {
		var cat models.CategoryStats
		if err := rowsRef.Scan(&cat.Name, &cat.Count); err == nil {
			stats.TopReferrers = append(stats.TopReferrers, cat)
		}
	}

	// 5. Recent Clicks (last 10)
	recentQuery := `
		SELECT id, url_id, clicked_at, ip_address, user_agent, COALESCE(referrer, '')
		FROM clicks
		WHERE url_id = $1
		ORDER BY clicked_at DESC
		LIMIT 10
	`
	rowsRec, err := r.db.QueryContext(ctx, recentQuery, url.ID)
	if err != nil {
		return nil, err
	}
	defer rowsRec.Close()
	for rowsRec.Next() {
		var click models.Click
		err := rowsRec.Scan(&click.ID, &click.URLID, &click.ClickedAt, &click.IPAddress, &click.UserAgent, &click.Referrer)
		if err == nil {
			stats.RecentClicks = append(stats.RecentClicks, click)
		}
	}

	return stats, nil
}
