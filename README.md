# Distributed URL Shortener 2026

A high-performance, distributed URL shortening service built in **Golang**, with **Redis** caching, **PostgreSQL** database persistence, and a modern glassmorphic dashboard embedded directly into the binary.

---

## 🏗 Architecture & Key Features

### 1. Distributed ID Generation (Snowflake + Base62)
To allow horizontal scaling across multiple nodes/machines without any central coordinator (like a auto-incrementing database ID or ZooKeeper coordinator):
- **Snowflake Algorithm**: Generates 64-bit unique numbers composed of:
  - **41 bits**: Timestamp in milliseconds (relative to custom epoch `2026-01-01`).
  - **10 bits**: Node/Machine ID (supports up to 1024 unique instances).
  - **12 bits**: Sequence counter (supports up to 4096 IDs per millisecond per instance).
- **Base62 Encoding**: Encodes the generated 64-bit ID into a alphanumeric short code (`0-9`, `a-z`, `A-Z`), producing extremely short, clean, and URL-safe keys (e.g., `8aX9zT3`).

### 2. Microsecond Redirection Latency (Redis Cache-Aside)
- Redirection lookup checks Redis cache first.
- **Cache Format**: Stores values as `ID:LongURL` (e.g. `14798363784:https://google.com`). This stores the database ID alongside the long URL in cache, allowing the redirection path to obtain the URL's integer ID for analytics logging without hitting PostgreSQL.
- **TTL Eviction**: Set to match custom link expirations.

### 3. High Throughput Analytics (Asynchronous Batching)
- Traditional URL shorteners insert a click record into the database during redirection, causing DB write locks and slowing down redirection speeds.
- This codebase runs an **in-memory buffered channel queue** in Go.
- Clicks are enqueued and redirected instantly to the user (sub-millisecond handler processing).
- A background worker drains the queue and batch-inserts the clicks into PostgreSQL in bulk chunks (every 100 clicks or 5 seconds) to optimize database write operations.

### 4. Redis Rate Limiting
- The gateway uses a Redis-backed fixed-window rate limiting middleware grouped by client IP to block brute-force or malicious API requests.
- **Fail-Open Strategy**: If Redis is unreachable, rate limits are bypassed gracefully to maintain service availability.

---

## 📁 Directory Structure
```
distributed-url-shortener/
├── cmd/
│   └── server/
│       └── main.go             # Application entry point & graceful shutdown
├── internal/
│   ├── config/
│   │   └── config.go           # Configuration Loader from env / .env
│   ├── models/
│   │   └── url.go              # Shared Go structs (URL, Click, Analytics)
│   ├── keygen/
│   │   ├── snowflake.go        # Custom Snowflake ID generator
│   │   └── base62.go           # Base62 encoder/decoder
│   ├── db/
│   │   └── postgres.go         # PostgreSQL database pool & auto-migrations
│   ├── cache/
│   │   └── redis.go            # Redis connection client
│   ├── repository/
│   │   └── url_repo.go         # SQL repositories for DB operations
│   ├── service/
│   │   └── url_service.go      # Core coordination service & async queue
│   ├── middleware/
│   │   ├── rate_limiter.go     # Redis rate limiting middleware
│   │   └── logger.go           # HTTP logging middleware
│   └── handler/
│       └── handler.go          # HTTP REST endpoints & routing multiplexer
├── web/
│   ├── index.html              # Glassmorphism HTML dashboard
│   ├── embed.go                # embed.FS assets definition
│   └── static/
│       ├── css/
│       │   └── style.css       # Premium stylesheet
│       └── js/
│           └── app.js          # AJAX application driver
├── migrations/
│   └── 000001_init_schema.sql  # Raw SQL migrations template
├── go.mod                      # Module file
├── .env                        # Local configurations env
└── .env.example                # Sample configurations template
```

---

## ⚡ Setup & Execution

### 1. Configuration
Create a `.env` file from the example:
```bash
cp .env.example .env
```
Provide connection strings to your **PostgreSQL** and **Redis** instances.

### 2. Run Locally
Initialize dependencies and start the gateway:
```bash
# Fetch required packages
go mod tidy

# Start the Go server
go run cmd/server/main.go
```
The server will automatically apply database migrations upon booting.

---

## 🌐 REST API Endpoints

### 1. Create a Short URL
- **Endpoint**: `POST /api/v1/shorten`
- **Request**:
```json
{
  "long_url": "https://google.com",
  "custom_alias": "search",
  "expires_in_minutes": 1440
}
```
- **Response** (`201 Created`):
```json
{
  "short_url": "http://localhost:8080/search",
  "short_code": "search",
  "expires_at": "2026-06-05T14:43:32Z"
}
```

### 2. Fetch Link Analytics
- **Endpoint**: `GET /api/v1/analytics/{short_code}`
- **Response** (`200 OK`):
```json
{
  "total_clicks": 340,
  "clicks_over_time": [
    { "label": "2026-06-03", "value": 120 },
    { "label": "2026-06-04", "value": 220 }
  ],
  "top_browsers": [
    { "name": "Chrome", "count": 200 },
    { "name": "Firefox", "count": 100 },
    { "name": "Safari", "count": 40 }
  ],
  "top_referrers": [
    { "name": "Direct", "count": 280 },
    { "name": "https://github.com", "count": 60 }
  ],
  "recent_clicks": [
    {
      "id": 1,
      "url_id": 178923984,
      "clicked_at": "2026-06-04T13:00:00Z",
      "ip_address": "192.168.1.1",
      "user_agent": "Mozilla/5.0...",
      "referrer": "https://github.com"
    }
  ]
}
```
