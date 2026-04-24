package config

import (
	"encoding/json"
	"errors"
	"strings"

	"github.com/spf13/viper"
)

// PlaylistSource identifies a Spotify playlist and how to fetch its tracks.
type PlaylistSource struct {
	ID      string `mapstructure:"id"`
	Private bool   `mapstructure:"private"`
}

// Config holds all application settings. Values are populated from config.yaml
// and/or environment variables prefixed with SPOTIFY_ (e.g. SPOTIFY_CLIENT_ID).
// Env vars take precedence over the file.
type Config struct {
	// Schedule is a standard 5-field crontab expression (runs in local timezone).
	Schedule string `mapstructure:"schedule"`

	// TargetPlaylist is the Spotify playlist ID that will be rebuilt on each run.
	TargetPlaylist string `mapstructure:"target_playlist"`

	// SourcePlaylists are the playlists whose tracks form the random pool.
	// Set private: true for playlists that require an authenticated API call;
	// set private: false (default) to scrape the public open.spotify.com page.
	SourcePlaylists []PlaylistSource `mapstructure:"source_playlists"`

	// SourcePodcasts are the Spotify show IDs to include. One episode per show
	// is inserted in order, with 2 random songs placed after each episode.
	SourcePodcasts []string `mapstructure:"source_podcasts"`

	// ClientID and ClientSecret are the Spotify OAuth 2.0 app credentials.
	ClientID     string `mapstructure:"client_id"`
	ClientSecret string `mapstructure:"client_secret"`

	// Refre
	RefreshTokenPath string `mapstructure:"refresh_token_path"`

	// PublicBaseURL + oauth callback path must match the value registered in the Spotify developer dashboard.
	PublicBaseURL string `mapstructure:"public_base_url"`

	// Port is the TCP port the HTTP server listens on.
	Port string `mapstructure:"port"`
}

// Load reads configuration from config.yaml (optional) and environment variables.
// Environment variables take precedence; they use the SPOTIFY_ prefix and
// underscores instead of dots (e.g. SPOTIFY_TARGET_PLAYLIST).
func Load() (*Config, error) {
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AddConfigPath("./configs")

	viper.SetEnvPrefix("SPOTIFY")
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.AutomaticEnv()

	viper.SetTypeByDefaultValue(true)
	// Register defaults and available options
	viper.SetDefault("public_base_url", "http://localhost:8080")
	viper.SetDefault("port", "8080")
	viper.SetDefault("refresh_token_path", "refresh_token.txt")
	viper.SetDefault("client_id", "")
	viper.SetDefault("client_secret", "")

	viper.SetDefault("schedule", "0 6 * * *")

	viper.SetDefault("target_playlist", "")
	viper.SetDefault("source_playlists", []PlaylistSource{})
	viper.SetDefault("source_podcasts", []string{})

	if err := viper.ReadInConfig(); err != nil {
		if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); !ok {
			return nil, err
		}
	}

	// Properly parse source playlists env var
	if sourcePlaylistsStr, ok := viper.Get("source_playlists").(string); ok {
		var sourcePlaylists []PlaylistSource
		if err := json.Unmarshal([]byte(sourcePlaylistsStr), &sourcePlaylists); err != nil {
			return nil, err
		}
		viper.Set("source_playlists", sourcePlaylists)
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Validate returns an error if any required field is missing.
func (c *Config) Validate() error {
	var errs []error
	if c.ClientID == "" {
		errs = append(errs, errors.New("client_id is required"))
	}
	if c.ClientSecret == "" {
		errs = append(errs, errors.New("client_secret is required"))
	}
	if c.RefreshTokenPath == "" {
		errs = append(errs, errors.New("refresh_token_path is required"))
	}
	if c.TargetPlaylist == "" {
		errs = append(errs, errors.New("target_playlist is required"))
	}
	if len(c.SourcePodcasts) == 0 {
		errs = append(errs, errors.New("source_podcasts must contain at least one show"))
	}
	if len(c.SourcePlaylists) == 0 {
		errs = append(errs, errors.New("source_playlists must contain at least one show"))
	}

	return errors.Join(errs...)
}
