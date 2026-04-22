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

	cp := *configPath
	if cp == "" {
		if _, err := os.Stat("obvilys.toml"); err == nil {
			cp = "obvilys.toml"
		}
	}

	cfg, err := config.Load(cp)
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

	if cfg.Server.TLS.Enabled || cfg.Server.TLS.AutoCert {
		certFile := cfg.Server.TLS.CertFile
		keyFile := cfg.Server.TLS.KeyFile
		if certFile == "" {
			certFile = "./data/cert.pem"
		}
		if keyFile == "" {
			keyFile = "./data/key.pem"
		}
		if cfg.Server.TLS.AutoCert {
			if err := tlscert.EnsureSelfSigned(certFile, keyFile); err != nil {
				log.Fatalf("failed to generate self-signed cert: %v", err)
			}
			log.Printf("Using auto-generated self-signed certificate")
		}
		log.Printf("Obvilys starting on %s (HTTPS)", addr)
		log.Fatal(http.ListenAndServeTLS(addr, certFile, keyFile, srv))
	} else {
		log.Printf("Obvilys starting on %s", addr)
		log.Fatal(http.ListenAndServe(addr, srv))
	}
}
