package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"spotify-playlist-handler/internal/config"
)

type builder interface {
	Rebuild(ctx context.Context) error
}

type auth interface {
	AuthURL(redirectURI, state string) string
	ExchangeCode(ctx context.Context, code, redirectURI string) (string, error)
	HasRefreshToken() bool
}

const callbackPath = "/spotify/api/v1/auth/callback"

// Server holds the HTTP mux and its dependencies.
type Server struct {
	mux     *http.ServeMux
	auth    auth
	builder builder
	cfg     *config.Config
	log     *slog.Logger
}

// New creates a Server and registers all routes.
func New(a auth, b builder, cfg *config.Config, log *slog.Logger) *Server {
	s := &Server{
		mux:     http.NewServeMux(),
		auth:    a,
		builder: b,
		cfg:     cfg,
		log:     log,
	}
	s.routes()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mux.ServeHTTP(w, r)
}

func (s *Server) routes() {
	// Primary endpoint: manual rebuild trigger.
	s.mux.HandleFunc("GET /spotify/api/v1/playlist:rebuild", s.handleRebuild)

	// One-time OAuth 2.0 setup endpoints to obtain a refresh token.
	s.mux.HandleFunc("GET /spotify/api/v1/auth/login", s.handleAuthLogin)
	s.mux.HandleFunc("GET /spotify/api/v1/auth/callback", s.handleAuthCallback)
}

// handleRebuild triggers an immediate playlist rebuild.
//
// GET /api/v1/playlist:rebuild
// Returns 200 {"status":"ok"} on success or 500 {"error":"..."} on failure.
func (s *Server) handleRebuild(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	if err := s.builder.Rebuild(ctx); err != nil {
		s.log.Error("manual rebuild failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleAuthLogin redirects the browser to Spotify's authorization page.
// Visit this endpoint once to obtain a refresh token.
//
// GET /api/v1/auth/login
func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, s.auth.AuthURL(s.cfg.PublicBaseURL+callbackPath, randomState()), http.StatusFound)
}

// handleAuthCallback handles the redirect from Spotify after the user grants
// permission. On success it responds with the refresh token and a reminder to
// persist it in the config.
//
// GET /api/v1/auth/callback
func (s *Server) handleAuthCallback(w http.ResponseWriter, r *http.Request) {
	if errParam := r.URL.Query().Get("error"); errParam != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": errParam})
		return
	}

	code := r.URL.Query().Get("code")
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing code parameter"})
		return
	}

	refreshToken, err := s.auth.ExchangeCode(r.Context(), code, s.cfg.PublicBaseURL+callbackPath)
	if err != nil {
		s.log.Error("OAuth code exchange failed", "error", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	s.log.Info("OAuth flow complete – persist the refresh token", "refresh_token", refreshToken)
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "authorized",
		"refresh_token": refreshToken,
		"hint":          "Save this refresh_token in config.yaml (refresh_token field) or as the SPOTIFY_REFRESH_TOKEN environment variable.",
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func randomState() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
