package middleware

import (
	"log"
	"net/http"
	"time"
)

// responseWriter is a custom HTTP ResponseWriter wrapper to capture status code and bytes written.
type responseWriter struct {
	http.ResponseWriter
	status       int
	bytesWritten int
}

func (rw *responseWriter) WriteHeader(code int) {
	rw.status = code
	rw.ResponseWriter.WriteHeader(code)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	n, err := rw.ResponseWriter.Write(b)
	rw.bytesWritten += n
	return n, err
}

// Logger returns a middleware that logs standard HTTP request details.
func Logger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		rw := &responseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
		}
		
		next.ServeHTTP(rw, r)
		
		duration := time.Since(start)
		log.Printf(
			"[%s] %s -> %d (%s) - %d bytes",
			r.Method,
			r.URL.Path,
			rw.status,
			duration,
			rw.bytesWritten,
		)
	})
}
