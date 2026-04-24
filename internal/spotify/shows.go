package spotify

import (
	"context"
	"fmt"
)

type episode struct {
	Description  string `json:"description"`
	DurationMs   int    `json:"duration_ms"`
	URI          string `json:"uri"`
	ExternalURLs struct {
		Spotify string `json:"spotify"`
	} `json:"external_urls"`
}

// episodePaging is the response shape for GET /shows/{id}/episodes.
// Ref: PagingSimplifiedEpisodeObject → items[].EpisodeBase.uri
type episodePaging struct {
	Items []episode `json:"items"`
	Total int       `json:"total"`
}

// LatestEpisodeURI returns the Spotify URI of the most recent episode for the
// given show ID.
//
// Endpoint: GET /shows/{id}/episodes?limit=1&offset=0
// Required scope: user-read-playback-position
func (c *Client) LatestEpisodeURI(ctx context.Context, showID string) (string, error) {
	var p episodePaging
	episodesPath := fmt.Sprintf("/shows/%s/episodes?limit=1&offset=0", showID)
	if err := c.get(ctx, episodesPath, &p, false); err != nil {
		return "", fmt.Errorf("LatestEpisodeURI(show=%s): %w", showID, err)
	}
	if len(p.Items) == 0 {
		return "", fmt.Errorf("show %s has no episodes", showID)
	}
	uri := p.Items[0].URI
	if uri == "" {
		return "", fmt.Errorf("show %s episode has no Spotify URL", showID)
	}
	return uri, nil
}
