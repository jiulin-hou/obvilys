package api

import (
	"embed"
	"io/fs"
	"net/http"

	"github.com/jeffding/obvilys/config"
	"github.com/jeffding/obvilys/internal/chat"
	"github.com/jeffding/obvilys/internal/db"
	"github.com/jeffding/obvilys/internal/ratelimit"
	"github.com/jeffding/obvilys/internal/storage"
	"github.com/jeffding/obvilys/internal/token"
)

type Server struct {
	cfg           *config.Config
	db            *db.Store
	storage       storage.Storage
	hub           *chat.Hub
	mux           *http.ServeMux
	tokens        *token.Store
	limiter       *ratelimit.Limiter
	uploadLimiter *ratelimit.Limiter
}

func NewServer(cfg *config.Config, database *db.Store, store storage.Storage, hub *chat.Hub, webFS embed.FS) *Server {
	s := &Server{
		cfg:     cfg,
		db:      database,
		storage: store,
		hub:     hub,
		mux:     http.NewServeMux(),
		tokens:  token.NewStore(),
		limiter:       ratelimit.New(10.0/60.0, 10),    // 10 req/min, burst 10
		uploadLimiter: ratelimit.New(10.0/60.0, 5),     // 10 req/min, burst 5
	}

	// File sharing API routes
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

	// Chat API routes
	s.mux.HandleFunc("POST /api/chat/create", s.handleChatCreate)
	s.mux.HandleFunc("GET /api/room/join/{code}", s.handleChatCodeLookup)
	s.mux.HandleFunc("GET /api/chat/{id}/info", s.handleChatInfo)
	s.mux.HandleFunc("GET /ws/chat/{id}", s.handleChatWS)
	s.mux.HandleFunc("POST /api/chat/{id}/upload", s.handleChatUpload)
	s.mux.HandleFunc("GET /api/chat/{id}/file/{fid}", s.handleChatFileDownload)

	// Frontend — serve from embedded FS
	webSub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(webSub))

	s.mux.HandleFunc("GET /d/{id}", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/download.html"
		fileServer.ServeHTTP(w, r)
	})
	s.mux.HandleFunc("GET /c/{id}", func(w http.ResponseWriter, r *http.Request) {
		r.URL.Path = "/chat.html"
		fileServer.ServeHTTP(w, r)
	})
	s.mux.Handle("GET /", fileServer)

	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}
