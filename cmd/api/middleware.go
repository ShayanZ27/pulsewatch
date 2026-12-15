package main
import (
	"log"
	"net/http"
	"time"
)

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		log.Printf("[LOG] --> Started %s %s", r.Method, r.URL.Path)
		next.ServeHTTP(w, r)
		log.Printf("[LOG] <-- Finished %s %s in %v", r.Method, r.URL.Path, time.Since(start))
	})
}