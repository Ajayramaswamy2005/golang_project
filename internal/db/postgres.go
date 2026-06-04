package db

import (
	"database/sql"
	"log"
	"time"

	_ "github.com/lib/pq"
)

const schema = `
CREATE TABLE IF NOT EXISTS urls (
    id BIGINT PRIMARY KEY,
    short_code VARCHAR(15) UNIQUE NOT NULL,
    long_url TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP WITH TIME ZONE
);
CREATE INDEX IF NOT EXISTS idx_urls_short_code ON urls(short_code);

CREATE TABLE IF NOT EXISTS clicks (
    id BIGSERIAL PRIMARY KEY,
    url_id BIGINT REFERENCES urls(id) ON DELETE CASCADE NOT NULL,
    clicked_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL,
    ip_address VARCHAR(45),
    user_agent TEXT,
    referrer TEXT
);
CREATE INDEX IF NOT EXISTS idx_clicks_url_id ON clicks(url_id);
CREATE INDEX IF NOT EXISTS idx_clicks_clicked_at ON clicks(clicked_at);
CREATE INDEX IF NOT EXISTS idx_clicks_url_id_clicked_at ON clicks(url_id, clicked_at DESC);
`

// PostgresClient wraps the SQL database pool.
type PostgresClient struct {
	DB *sql.DB
}

// NewPostgresClient establishes a connection to PostgreSQL and initializes the schema.
func NewPostgresClient(connStr string) (*PostgresClient, error) {
	db, err := sql.Open("postgres", connStr)
	if err != nil {
		return nil, err
	}

	// Optimize connection pooling for a high-concurrency microservice
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(25)
	db.SetConnMaxLifetime(5 * time.Minute)

	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}

	client := &PostgresClient{DB: db}

	// Automatically apply migrations on startup to reduce setup friction
	if err := client.runMigrations(); err != nil {
		db.Close()
		return nil, err
	}

	return client, nil
}

// runMigrations executes the SQL DDL schema commands.
func (p *PostgresClient) runMigrations() error {
	_, err := p.DB.Exec(schema)
	if err != nil {
		log.Printf("Failed to run schema migrations: %v", err)
		return err
	}
	log.Println("PostgreSQL schema migration completed successfully.")
	return nil
}

// Close closes the database connection.
func (p *PostgresClient) Close() error {
	return p.DB.Close()
}
