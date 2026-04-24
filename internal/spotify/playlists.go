package spotify

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
)

// ── private playlist (Spotify Web API) ──────────────────────────────────────

// itemContent captures the minimal fields we need from TrackObject or EpisodeObject.
// Ref: TrackObject.uri, TrackObject.type (spec lines 6448, 6443)
type itemContent struct {
	URI  string `json:"uri"`
	Type string `json:"type"`
}

// playlistTrackObject is one entry in a playlist items page.
// The spec defines `item` as the current field (PlaylistTrackObject.item) and
// `track` as deprecated. We decode both so we work regardless of which the
// API currently returns.
// Ref: PlaylistTrackObject (spec lines 4906-4942)
type playlistTrackObject struct {
	Item  *itemContent `json:"item"`
	Track *itemContent `json:"track"` // deprecated per spec
}

func (p *playlistTrackObject) content() *itemContent {
	if p.Item != nil {
		return p.Item
	}
	return p.Track
}

type pagingPlaylistTrackObject struct {
	Items  []playlistTrackObject `json:"items"`
	Limit  int                   `json:"limit"`
	Offset int                   `json:"offset"`
	Next   *string               `json:"next"`
	Total  int                   `json:"total"`
}

// privatePlaylistTrackURIs fetches all track URIs via the authenticated
// Spotify Web API, paginating automatically. Episode entries are skipped.
//
// Endpoint: GET /playlists/{playlist_id}/items
// Required scope: playlist-read-private
func (c *Client) privatePlaylistTrackURIs(ctx context.Context, playlistID string) ([]string, error) {
	const limit = 100
	var uris []string
	offset := 0

	for {
		var p pagingPlaylistTrackObject
		path := fmt.Sprintf("/playlists/%s/items?limit=%d&offset=%d", playlistID, limit, offset)
		if err := c.get(ctx, path, &p, false); err != nil {
			return nil, fmt.Errorf("privatePlaylistTrackURIs(playlist=%s, offset=%d): %w", playlistID, offset, err)
		}

		for _, entry := range p.Items {
			ct := entry.content()
			if ct == nil || ct.Type != "track" || ct.URI == "" {
				continue
			}
			uris = append(uris, ct.URI)
		}

		if p.Next == nil || len(p.Items) < limit {
			break
		}
		offset += limit
	}
	return uris, nil
}

// ── public playlist (open.spotify.com HTML → XML tokeniser) ─────────────────

// metaElement maps to a single HTML <meta> element parsed as XML.
// The encoding/xml decoder is configured in non-strict / HTML-compatible mode
// so that it tolerates HTML5 documents (DOCTYPE, void elements, HTML entities).
//
// Both the name and property attributes are captured because Spotify uses
// name="music:*" for music metadata and property="og:*" for Open Graph tags.
//
// Example source elements:
//
//	<meta name="music:song"     content="https://open.spotify.com/track/5SHtU2P8fASB2tjdOh1jMc"/>
//	<meta property="og:title"   content="Chill Morning Playlist"/>
type metaElement struct {
	XMLName  xml.Name `xml:"meta"`
	Name     string   `xml:"name,attr"`
	Property string   `xml:"property,attr"`
	Content  string   `xml:"content,attr"`
}

type PlaylistPage struct {
	Meta []metaElement `xml:"head>meta"`
}

// trackURIs converts each TrackURL to a spotify:track:<id> URI, skipping
// any entries that do not match the expected open.spotify.com/track/ prefix.
func (p *PlaylistPage) trackURIs() []string {
	const prefix = "https://open.spotify.com/track/"
	var uris []string
	for _, u := range p.Meta {
		if u.Name == "music:song" && strings.HasPrefix(u.Content, prefix) {
			uris = append(uris, "spotify:track:"+strings.TrimPrefix(u.Content, prefix))
		}
	}
	return uris
}

// publicPlaylistTrackURIs fetches the open.spotify.com playlist page and
// extracts track URIs by scanning the HTML for
//
//	<meta name="music:song" content="https://open.spotify.com/track/{id}"/>
//
// elements.  It uses encoding/xml as an HTML-tolerant tokeniser — no external
// dependency required:
//
//	dec.Strict = false           → ignore non-XML constructs (DOCTYPE, etc.)
//	dec.AutoClose = HTMLAutoClose → auto-close void elements (<meta>, <link>…)
//	dec.Entity   = HTMLEntity    → recognise all HTML named entities
func (c *Client) publicPlaylistTrackURIs(ctx context.Context, playlistID string) ([]string, error) {
	var page PlaylistPage
	err := c.get(ctx, "/playlist/"+playlistID, &page, true) // viaWeb=true → parse as HTML
	if err != nil {
		return nil, fmt.Errorf("PublicPlaylistTrackURIs(playlist=%s): %w", playlistID, err)
	}

	return page.trackURIs(), nil
}

// ── public entry point ───────────────────────────────────────────────────────

// PlaylistTrackURIs returns all track URIs for the given playlist.
// When private is true the Spotify Web API is used (requires authentication).
// When private is false the open.spotify.com HTML page is scraped instead.
func (c *Client) PlaylistTrackURIs(ctx context.Context, playlistID string, private bool) ([]string, error) {
	if private {
		return c.privatePlaylistTrackURIs(ctx, playlistID)
	}
	return c.publicPlaylistTrackURIs(ctx, playlistID)
}

// ── replace ──────────────────────────────────────────────────────────────────

// ReplacePlaylistItems replaces every item in a playlist with the given URIs.
// The Spotify API accepts up to 100 URIs per request.
//
// Endpoint: PUT /playlists/{playlist_id}/items  (body: {"uris": [...]})
// Required scopes: playlist-modify-public, playlist-modify-private
func (c *Client) ReplacePlaylistItems(ctx context.Context, playlistID string, uris []string) error {
	if len(uris) > 100 {
		return fmt.Errorf("ReplacePlaylistItems: spec limit is 100 URIs per request, got %d", len(uris))
	}
	if err := c.put(ctx, "/playlists/"+playlistID+"/items", map[string]any{"uris": uris}); err != nil {
		return fmt.Errorf("ReplacePlaylistItems(playlist=%s): %w", playlistID, err)
	}
	return nil
}
