package builder

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"

	"spotify-playlist-handler/internal/config"
)

// spotifyClient is the subset of the Spotify API the builder uses.
type spotifyClient interface {
	LatestEpisodeURI(ctx context.Context, showID string) (string, error)
	PlaylistTrackURIs(ctx context.Context, playlistID string, private bool) ([]string, error)
	ReplacePlaylistItems(ctx context.Context, playlistID string, uris []string) error
}

// Builder rebuilds the target playlist. The layout repeats for every podcast
// in source_podcasts:
//
//	[episode N] [2 random tracks] [episode N+1] [2 random tracks] …
type Builder struct {
	client spotifyClient
	cfg    *config.Config
	log    *slog.Logger
}

// New creates a Builder.
func New(client spotifyClient, cfg *config.Config, log *slog.Logger) *Builder {
	return &Builder{client: client, cfg: cfg, log: log}
}

// Rebuild fetches the latest episode for each configured podcast, picks 2
// random tracks per podcast from the source playlists pool, then replaces the
// target playlist's contents with the interleaved result.
func (b *Builder) Rebuild(ctx context.Context) error {
	b.log.Info("rebuild started", "target_playlist", b.cfg.TargetPlaylist,
		"podcasts", len(b.cfg.SourcePodcasts))

	// Fetch all episode URIs up front so a single podcast failure aborts early.
	episodes := make([]string, len(b.cfg.SourcePodcasts))
	for i, showID := range b.cfg.SourcePodcasts {
		uri, err := b.client.LatestEpisodeURI(ctx, showID)
		if err != nil {
			return fmt.Errorf("podcast[%d] (show=%s): %w", i, showID, err)
		}
		b.log.Debug("fetched episode", "index", i, "show", showID, "uri", uri)
		episodes[i] = uri
	}

	pool, err := b.collectTracks(ctx)
	if err != nil {
		return err
	}

	// Need 2 tracks per podcast + one track before + 8 tracks after
	needed := 2*len(b.cfg.SourcePodcasts) + 9
	if len(pool) < needed {
		return fmt.Errorf("source playlists contain only %d unique tracks, need at least %d (2 per podcast)",
			len(pool), needed)
	}

	rand.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })

	// Interleave: track, episode, track, track, episode, track, track, …
	uris := make([]string, 0, len(episodes)+needed)
	uris = append(uris, pool[0])
	for i, ep := range episodes {
		uris = append(uris, ep, pool[i*2+1], pool[i*2+2])
	}
	uris = append(uris, pool[2*len(b.cfg.SourcePodcasts)+1:2*len(b.cfg.SourcePodcasts)+9]...)

	b.log.Info("replacing playlist items", "count", len(uris))
	if err := b.client.ReplacePlaylistItems(ctx, b.cfg.TargetPlaylist, uris); err != nil {
		return fmt.Errorf("replacing playlist items: %w", err)
	}

	b.log.Info("rebuild complete", "total_items", len(uris))
	return nil
}

// collectTracks aggregates all unique track URIs from the configured source
// playlists. Duplicates across playlists are removed.
func (b *Builder) collectTracks(ctx context.Context) ([]string, error) {
	seen := make(map[string]struct{})
	var tracks []string

	for _, src := range b.cfg.SourcePlaylists {
		uris, err := b.client.PlaylistTrackURIs(ctx, src.ID, src.Private)
		if err != nil {
			return nil, fmt.Errorf("collecting tracks from playlist %s: %w", src.ID, err)
		}
		for _, uri := range uris {
			if _, dup := seen[uri]; !dup {
				seen[uri] = struct{}{}
				tracks = append(tracks, uri)
			}
		}
		b.log.Debug("tracks loaded", "playlist", src.ID, "private", src.Private,
			"playlist_count", len(uris), "pool_size", len(tracks))
	}

	return tracks, nil
}
