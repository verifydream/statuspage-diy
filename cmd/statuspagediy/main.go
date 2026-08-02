package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"statuspagediy/internal/alert"
	"statuspagediy/internal/config"
	"statuspagediy/internal/monitor"
	"statuspagediy/internal/render"
	"statuspagediy/internal/store"
)

func main() {
	cfgPath := flag.String("config", "config.yaml", "path to config.yaml")
	dbPath := flag.String("db", "data/statuspage.db", "path to SQLite database")
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	db, err := store.Open(*dbPath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()

	sender := alert.New(alert.Telegram{Token: cfg.Telegram.Token, ChatID: cfg.Telegram.ChatID}, cfg.Webhooks)
	eng := monitor.New(cfg, db, sender)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := eng.Start(ctx); err != nil {
		log.Fatalf("monitor: %v", err)
	}
	log.Printf("monitoring %d endpoints", len(cfg.Monitors))

	// render cycle
	go func() {
		t := time.NewTicker(time.Duration(cfg.RefreshSec) * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		endpoints, err := db.ListEndpoints()
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		html, err := render.Render(cfg.Title, endpoints, db)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, html)
	})
	mux.HandleFunc("/api/checks", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"status":"ok"}`)
	})

	srv := &http.Server{Addr: *addr, Handler: mux}
	go func() {
		log.Printf("listening on %s", *addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	cancel()
	log.Println("shutting down...")
}
