package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

type identity struct{}

func User(r *http.Request) string { return r.Context().Value(identity{}).(string) }
func Authenticate(identify func(string) (string, bool), denied, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := identify(r.URL.Query().Get("token"))
		if !ok {
			denied.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), identity{}, user)))
	})
}

func Observe(next, failed http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		defer func() {
			if recover() != nil {
				slog.Error("request panicked", "route", r.Pattern)
				failed.ServeHTTP(w, r)
			}
			// Route patterns omit session tokens in both paths and query strings.
			slog.Info("request", "method", r.Method, "route", r.Pattern, "duration", time.Since(start))
		}()
		r.Body = http.MaxBytesReader(w, r.Body, 34<<20)
		next.ServeHTTP(w, r)
	})
}
