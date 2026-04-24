package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/robfig/cron/v3"

	"spotify-playlist-handler/internal/builder"
	"spotify-playlist-handler/internal/config"
	"spotify-playlist-handler/internal/server"
	"spotify-playlist-handler/internal/spotify"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	cfg, err := config.Load()
	if err != nil {
		log.Error("loading config", "error", err)
		os.Exit(1)
	}
	if err := cfg.Validate(); err != nil {
		log.Error("invalid config", "error", err)
		os.Exit(1)
	}

	refreshToken, err := os.ReadFile(cfg.RefreshTokenPath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Error("reading refresh token", "error", err)
			os.Exit(1)
		}
	}

	auth := spotify.NewAuth(
		cfg.ClientID,
		cfg.ClientSecret,
		strings.TrimSpace(string(refreshToken)),
		func(newToken string) {
			log.Info("Spotify issued a new refresh token – saving to file", "path", cfg.RefreshTokenPath)
			if err := os.WriteFile(cfg.RefreshTokenPath, []byte(newToken), 0600); err != nil {
				log.Error("writing refresh token", "error", err)
			}
		},
	)

	if !auth.HasRefreshToken() {
		log.Warn("no refresh_token configured – visit /api/v1/auth/login to authorize the app")
	}

	spotifyClient := spotify.NewClient(auth)
	playlistBuilder := builder.New(spotifyClient, cfg, log)

	// Scheduler runs in the local timezone as required.
	scheduler := cron.New(cron.WithLocation(time.Local))
	_, err = scheduler.AddFunc(cfg.Schedule, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := playlistBuilder.Rebuild(ctx); err != nil {
			log.Error("scheduled rebuild failed", "error", err)
		}
	})
	if err != nil {
		log.Error("invalid cron schedule", "schedule", cfg.Schedule, "error", err)
		os.Exit(1)
	}
	scheduler.Start()
	defer scheduler.Stop()
	log.Info("scheduler started", "schedule", cfg.Schedule, "timezone", time.Local.String())

	srv := server.New(auth, playlistBuilder, cfg, log)
	httpServer := &http.Server{
		Addr:         fmt.Sprintf(":%s", cfg.Port),
		Handler:      srv,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 3 * time.Minute, // rebuild can take a while
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Info("HTTP server listening", "addr", httpServer.Addr)
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("HTTP server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Error("graceful shutdown failed", "error", err)
	}
}
