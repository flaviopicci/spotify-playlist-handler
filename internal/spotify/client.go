package spotify

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"time"
)

const baseApiURL = "https://api.spotify.com/v1"
const baseWebURL = "https://open.spotify.com"

// Client is an authenticated Spotify Web API HTTP client.
type Client struct {
	auth       *Auth
	httpClient *http.Client
}

// NewClient creates a Client backed by the given Auth.
func NewClient(auth *Auth) *Client {
	return &Client{
		auth:       auth,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *Client) get(ctx context.Context, path string, result any, viaWeb bool) error {
	token, err := c.auth.AccessToken(ctx)
	if err != nil {
		return err
	}

	baseURL := baseApiURL
	if viaWeb {
		baseURL = baseWebURL
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: HTTP %d", path, resp.StatusCode)
	}

	if viaWeb {
		// The web page is HTML, not JSON.  The caller will parse it with an HTML parser.
		dec := xml.NewDecoder(resp.Body)
		dec.Strict = false
		dec.AutoClose = xml.HTMLAutoClose
		dec.Entity = xml.HTMLEntity
		return dec.Decode(result) // decode the <head> and its <meta> elements into p.Head.Meta
	}

	return json.NewDecoder(resp.Body).Decode(result)
}

func (c *Client) put(ctx context.Context, path string, body any) error {
	token, err := c.auth.AccessToken(ctx)
	if err != nil {
		return err
	}

	b, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPut, baseApiURL+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("PUT %s: HTTP %d", path, resp.StatusCode)
	}
	return nil
}
