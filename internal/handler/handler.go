package handler

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/ajayr/distributed-url-shortener/internal/models"
	"github.com/ajayr/distributed-url-shortener/internal/service"
)

type Handler struct {
	svc    *service.URLService
	assets embed.FS
}

func NewHandler(svc *service.URLService, assets embed.FS) *Handler {
	return &Handler{
		svc:    svc,
		assets: assets,
	}
}

// ServeHTTP acts as our custom router, ensuring cross-version compatibility without external routers.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path

	// Log incoming requests inside server handlers if logger middleware is not used
	// (we have middleware logger, but tracking routing is good)

	// API endpoints
	if r.Method == http.MethodPost && path == "/api/v1/shorten" {
		h.Shorten(w, r)
		return
	}

	if r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/analytics/") {
		h.Analytics(w, r)
		return
	}

	// Embedded Static UI Assets
	if r.Method == http.MethodGet && (strings.HasPrefix(path, "/static/") || path == "/favicon.ico") {
		h.ServeStatic(w, r)
		return
	}

	if r.Method == http.MethodGet && (path == "/" || path == "/index.html") {
		h.ServeHome(w, r)
		return
	}

	// Short Code Redirect
	if r.Method == http.MethodGet && len(path) > 1 {
		h.Resolve(w, r)
		return
	}

	http.NotFound(w, r)
}

type ShortenRequest struct {
	LongURL          string `json:"long_url"`
	CustomAlias      string `json:"custom_alias"`
	ExpiresInMinutes int    `json:"expires_in_minutes"`
}

type ShortenResponse struct {
	ShortURL  string     `json:"short_url"`
	ShortCode string     `json:"short_code"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// Shorten handles URL creation requests.
func (h *Handler) Shorten(w http.ResponseWriter, r *http.Request) {
	var req ShortenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.writeError(w, http.StatusBadRequest, "Invalid request payload")
		return
	}

	var expiresAt *time.Time
	if req.ExpiresInMinutes > 0 {
		exp := time.Now().Add(time.Duration(req.ExpiresInMinutes) * time.Minute)
		expiresAt = &exp
	}

	url, err := h.svc.ShortenURL(r.Context(), req.LongURL, req.CustomAlias, expiresAt)
	if err != nil {
		if errors.Is(err, service.ErrInvalidAlias) || err.Error() == "short code already exists" {
			h.writeError(w, http.StatusConflict, err.Error())
			return
		}
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// Determine host dynamically from header to build absolute URL
	scheme := "http"
	if r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	baseURL := scheme + "://" + r.Host + "/"

	resp := ShortenResponse{
		ShortURL:  baseURL + url.ShortCode,
		ShortCode: url.ShortCode,
		ExpiresAt: url.ExpiresAt,
	}

	h.writeJSON(w, http.StatusCreated, resp)
}

// Resolve handles client redirection for shortened links.
func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	// Extract the short code (strip leading slash)
	shortCode := r.URL.Path[1:]

	// Guard against nested paths
	if strings.Contains(shortCode, "/") {
		http.NotFound(w, r)
		return
	}

	// Capture client metadata for analytics
	ip := r.RemoteAddr
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		ip = xff
	}
	ua := r.Header.Get("User-Agent")
	ref := r.Header.Get("Referer")

	longURL, err := h.svc.ResolveURL(r.Context(), shortCode, ip, ua, ref)
	if err != nil {
		if errors.Is(err, service.ErrURLNotFound) {
			h.serveCustomErrorPage(w, http.StatusNotFound, "Link Not Found", "The short link you followed does not exist in our system.")
			return
		}
		if errors.Is(err, service.ErrURLExpired) {
			h.serveCustomErrorPage(w, http.StatusGone, "Link Expired", "This short link has reached its expiration date and is no longer active.")
			return
		}
		h.serveCustomErrorPage(w, http.StatusInternalServerError, "Internal Error", "An unexpected error occurred. Please try again later.")
		return
	}

	// Perform 302 Found redirect
	http.Redirect(w, r, longURL, http.StatusFound)
}

// Analytics handles requests for statistics.
func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	// Path format is /api/v1/analytics/{code}
	shortCode := strings.TrimPrefix(r.URL.Path, "/api/v1/analytics/")
	if shortCode == "" {
		h.writeError(w, http.StatusBadRequest, "Short code missing")
		return
	}

	stats, err := h.svc.GetAnalytics(r.Context(), shortCode)
	if err != nil {
		if errors.Is(err, service.ErrURLNotFound) {
			h.writeError(w, http.StatusNotFound, "Analytics not found for short code")
			return
		}
		h.writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.writeJSON(w, http.StatusOK, stats)
}

// ServeHome serves the embedded HTML landing page.
func (h *Handler) ServeHome(w http.ResponseWriter, r *http.Request) {
	data, err := h.assets.ReadFile("web/index.html")
	if err != nil {
		log.Printf("Error reading embedded index.html: %v", err)
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

// ServeStatic serves embedded CSS, JS, and image assets.
func (h *Handler) ServeStatic(w http.ResponseWriter, r *http.Request) {
	// Let http.FileServer serve directly from embedded Assets.
	// Since assets are inside the "web" folder, we need to prefix the FileSystem path or strip properly.
	// In our embed setup, we will embed the "web" directory itself.
	// Therefore, r.URL.Path matches the embedded path (e.g. "/web/static/..."). But requests come in as "/static/...".
	// We can use http.FS(h.assets) but we need to route files properly.
	// To do this, we can wrap h.assets or use http.FS and strip prefix or let http.FileServer handle it.
	// Since Assets contains "web" folder, we can use fs.Sub or open files manually.
	// Let's open files manually or use http.FileServer with a custom file system.
	// A custom handler using h.assets.ReadFile is extremely simple and avoids all FileServer/prefix mismatch bugs!
	filePath := "web" + r.URL.Path
	data, err := h.assets.ReadFile(filePath)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	// Detect content type
	contentType := "text/plain"
	if strings.HasSuffix(filePath, ".css") {
		contentType = "text/css; charset=utf-8"
	} else if strings.HasSuffix(filePath, ".js") {
		contentType = "application/javascript; charset=utf-8"
	} else if strings.HasSuffix(filePath, ".png") {
		contentType = "image/png"
	} else if strings.HasSuffix(filePath, ".svg") {
		contentType = "image/svg+xml"
	} else if strings.HasSuffix(filePath, ".ico") {
		contentType = "image/x-icon"
	}

	w.Header().Set("Content-Type", contentType)
	_, _ = w.Write(data)
}

// Helper methods

func (h *Handler) writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func (h *Handler) writeError(w http.ResponseWriter, status int, message string) {
	h.writeJSON(w, status, map[string]string{"error": message})
}

// serveCustomErrorPage outputs a premium error web UI page instead of plain text.
func (h *Handler) serveCustomErrorPage(w http.ResponseWriter, status int, title, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	// Direct HTML response with modern, clean styling to match application vibes
	html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>%s | URL Shortener</title>
    <link href="https://fonts.googleapis.com/css2?family=Outfit:wght@300;400;600&display=swap" rel="stylesheet">
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body {
            font-family: 'Outfit', sans-serif;
            background: linear-gradient(135deg, #0f172a 0%%, #1e1b4b 100%%);
            color: #f8fafc;
            height: 100vh;
            display: flex;
            align-items: center;
            justify-content: center;
            overflow: hidden;
        }
        .container {
            text-align: center;
            max-width: 500px;
            padding: 2.5rem;
            background: rgba(30, 41, 59, 0.4);
            border: 1px solid rgba(255, 255, 255, 0.1);
            backdrop-filter: blur(16px);
            border-radius: 24px;
            box-shadow: 0 20px 40px rgba(0, 0, 0, 0.3);
        }
        .icon {
            font-size: 4rem;
            margin-bottom: 1.5rem;
            display: inline-block;
            background: linear-gradient(to right, #f43f5e, #ec4899);
            -webkit-background-clip: text;
            -webkit-text-fill-color: transparent;
        }
        h1 { font-size: 2.2rem; font-weight: 600; margin-bottom: 1rem; color: #f1f5f9; }
        p { font-size: 1.05rem; color: #94a3b8; line-height: 1.6; margin-bottom: 2rem; }
        a {
            display: inline-block;
            padding: 0.8rem 2rem;
            background: linear-gradient(135deg, #6366f1 0%%, #4f46e5 100%%);
            color: white;
            text-decoration: none;
            border-radius: 12px;
            font-weight: 600;
            transition: all 0.3s ease;
            box-shadow: 0 4px 12px rgba(99, 102, 241, 0.3);
        }
        a:hover {
            transform: translateY(-2px);
            box-shadow: 0 6px 20px rgba(99, 102, 241, 0.5);
        }
    </style>
</head>
<body>
    <div class="container">
        <div class="icon">⚠</div>
        <h1>%s</h1>
        <p>%s</p>
        <a href="/">Go to Dashboard</a>
    </div>
</body>
</html>`, title, title, message)

	_, _ = w.Write([]byte(html))
}
