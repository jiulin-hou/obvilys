package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"

	"github.com/jeffding/obvilys/config"
)

func main() {
	configPath := flag.String("config", "", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	log.Printf("Obvilys starting on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
