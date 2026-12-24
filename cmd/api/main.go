package main

import (
	"context"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/DavidJackso/document-service/internal/cache"
	"github.com/DavidJackso/document-service/internal/config"
	"github.com/DavidJackso/document-service/internal/handler"
	"github.com/DavidJackso/document-service/internal/repository"
	"github.com/DavidJackso/document-service/internal/service"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}
	db, err := repository.Open(cfg.Database)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	api := handler.New(service.NewAuth(db, cfg.Admin), service.NewDocuments(db), cache.New(64<<20))
	srv := http.Server{Addr: cfg.Address, Handler: api, ReadTimeout: 60 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	select {
	case err := <-done:
		log.Fatal(err)
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(timeout); err != nil {
			log.Print(err)
		}
	}
}
