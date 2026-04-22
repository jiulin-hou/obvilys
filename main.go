package main

import (
	"context"
	"embed"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"time"

	"github.com/jeffding/obvilys/config"
	"github.com/jeffding/obvilys/internal/api"
	"github.com/jeffding/obvilys/internal/chat"
	"github.com/jeffding/obvilys/internal/cleanup"
	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/storage"
	"github.com/jeffding/obvilys/internal/tlscert"
)

//go:embed web/*
var webFS embed.FS

func main() {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	// Init database
	os.MkdirAll("./data", 0750)
	database, err := db.New("./data/obvilys.db")
	if err != nil {
		log.Fatalf("failed to open database: %v", err)
	}
	defer database.Close()

	// Init storage
	store := storage.NewLocal(cfg.Storage.Path)

	// Context for graceful shutdown
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Start cleanup goroutine
	cleanup.Start(ctx, cfg.CleanupInterval(), database, store)

	// Init chat hub
	chatHub := chat.NewHub(store)
	chatHub.StartSweep(ctx, 60*time.Second)

	// Init server
	srv := api.NewServer(cfg, database, store, chatHub, webFS)

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)

	// Auto-generate self-signed TLS cert for secure context (Web Crypto API requires HTTPS)
	certFile := "./data/cert.pem"
	keyFile := "./data/key.pem"
	if err := tlscert.EnsureSelfSigned(certFile, keyFile); err != nil {
		log.Fatalf("failed to generate TLS cert: %v", err)
	}

	httpSrv := &http.Server{
		Addr:    addr,
		Handler: srv,
	}

	// Graceful shutdown
	go func() {
		<-ctx.Done()
		log.Println("Obvilys shutting down...")
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		httpSrv.Shutdown(shutdownCtx)
	}()

	log.Printf("Obvilys starting on https://%s", addr)
	if err := httpSrv.ListenAndServeTLS(certFile, keyFile); err != http.ErrServerClosed {
		log.Fatalf("server error: %v", err)
	}
}
