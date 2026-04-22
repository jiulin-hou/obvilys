package api

import (
	"embed"
	"io/fs"
	"net/http"

	"github.com/jeffding/obvilys/config"
	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/ratelimit"
	"github.com/jeffding/obvilys/internal/storage"
	"github.com/jeffding/obvilys/internal/token"
)

type Server struct {
	cfg           *config.Config
	db            *db.Store
	storage       storage.Storage
	mux           *http.ServeMux
	tokens        *token.Store
	limiter       *ratelimit.Limiter
	uploadLimiter *ratelimit.Limiter
}

func NewServer(cfg *config.Config, database *db.Store, store storage.Storage, webFS embed.FS) *Server {
	s := &Server{
		cfg:     cfg,
		db:      database,
		storage: store,
		mux:     http.NewServeMux(),
		tokens:  token.NewStore(),
		limiter:       ratelimit.New(10.0/60.0, 10),    // 10 req/min, burst 10
		uploadLimiter: ratelimit.New(10.0/60.0, 5),     // 10 req/min, burst 5
	}

	// API routes
	s.mux.HandleFunc("POST /api/upload", s.handleUpload)
	s.mux.HandleFunc("GET /api/file/{id}", s.handleGetMeta)
	s.mux.HandleFunc("POST /api/file/{id}/auth", s.handleAuth)
	s.mux.HandleFunc("GET /api/file/{id}/download", s.handleDownload)

	// Admin routes — only active when a token is configured
	if cfg.Admin.Token != "" {
		admin := requireAdmin(cfg.Admin.Token)
		s.mux.HandleFunc("GET /api/admin/files", admin(s.handleListFiles))
		s.mux.HandleFunc("DELETE /api/admin/files/{id}", admin(s.handleDeleteFile))
	}

	// Frontend — serve from embedded FS
	webSub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(webSub))

	s.mux.HandleFunc("GET /d/{id}", func(w http.ResponseWriter, r *http.Request) {
		// Serve index.html for download page (SPA-style)
		r.URL.Path = "/download.html"
		fileServer.ServeHTTP(w, r)
	})
	s.mux.Handle("GET /", fileServer)

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
