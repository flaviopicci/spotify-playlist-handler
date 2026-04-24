package spotify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// tokenURL is the Spotify token endpoint.
	// Ref: https://accounts.spotify.com/api/token (spec securitySchemes.oauth_2_0.flows.authorizationCode.tokenUrl)
	tokenURL = "https://accounts.spotify.com/api/token"

	// authEndpoint is the Spotify authorization endpoint.
	// Ref: https://accounts.spotify.com/authorize (spec securitySchemes.oauth_2_0.flows.authorizationCode.authorizationUrl)
	authEndpoint = "https://accounts.spotify.com/authorize"

	// requiredScopes are the OAuth 2.0 scopes this app needs:
	//   user-read-playback-position – GET /shows/{id}/episodes
	//   playlist-read-private       – GET /playlists/{id}/items
	//   playlist-modify-public      – PUT /playlists/{id}/items (public playlists)
	//   playlist-modify-private     – PUT /playlists/{id}/items (private playlists)
	requiredScopes = "user-read-playback-position playlist-read-private playlist-modify-public playlist-modify-private user-top-read"
)

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token,omitempty"`
	Scope        string `json:"scope"`
}

// Auth manages Spotify OAuth 2.0 tokens using the Authorization Code flow.
// It is safe for concurrent use.
type Auth struct {
	clientID     string
	clientSecret string

	mu           sync.Mutex
	refreshToken string
	accessToken  string
	expiresAt    time.Time

	httpClient     *http.Client
	onTokenRotated func(newToken string)
}

// NewAuth creates an Auth. refreshToken may be empty when the app starts for
// the first time; navigate to /api/v1/auth/login to complete the flow.
//
// onTokenRotated is called (in a goroutine) whenever Spotify issues a new
// refresh token. The caller should persist the new value so the next restart
// does not require re-authorisation.
func NewAuth(clientID, clientSecret, refreshToken string, onTokenRotated func(string)) *Auth {
	return &Auth{
		clientID:       clientID,
		clientSecret:   clientSecret,
		refreshToken:   refreshToken,
		httpClient:     &http.Client{Timeout: 15 * time.Second},
		onTokenRotated: onTokenRotated,
	}
}

// HasRefreshToken reports whether a refresh token is stored.
func (a *Auth) HasRefreshToken() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.refreshToken != ""
}

// AccessToken returns a valid Bearer access token, refreshing it when it is
// absent or within 30 seconds of expiry.
func (a *Auth) AccessToken(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.accessToken != "" && time.Now().Before(a.expiresAt.Add(-30*time.Second)) {
		return a.accessToken, nil
	}
	if a.refreshToken == "" {
		return "", fmt.Errorf("no refresh token available – complete the OAuth flow at /api/v1/auth/login")
	}
	return a.doRefresh(ctx)
}

// doRefresh exchanges the stored refresh token for a new access token.
// Caller must hold a.mu.
func (a *Auth) doRefresh(ctx context.Context) (string, error) {
	tr, err := a.postToken(ctx, url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {a.refreshToken},
	})
	if err != nil {
		return "", fmt.Errorf("refreshing access token: %w", err)
	}

	a.accessToken = tr.AccessToken
	a.expiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)

	if tr.RefreshToken != "" && tr.RefreshToken != a.refreshToken {
		a.refreshToken = tr.RefreshToken
		if a.onTokenRotated != nil {
			newToken := tr.RefreshToken
			go a.onTokenRotated(newToken)
		}
	}
	return a.accessToken, nil
}

// ExchangeCode exchanges an authorization code (received at the callback URL)
// for tokens. It stores the resulting access and refresh tokens and returns
// the refresh token so the caller can persist it.
func (a *Auth) ExchangeCode(ctx context.Context, code, redirectURI string) (string, error) {
	tr, err := a.postToken(ctx, url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {code},
		"redirect_uri": {redirectURI},
	})
	if err != nil {
		return "", fmt.Errorf("exchanging authorization code: %w", err)
	}

	a.mu.Lock()
	defer a.mu.Unlock()

	a.accessToken = tr.AccessToken
	a.expiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)
	a.refreshToken = tr.RefreshToken

	if a.onTokenRotated != nil {
		go a.onTokenRotated(a.refreshToken)
	}

	return a.refreshToken, nil
}

// AuthURL builds the Spotify authorization URL. Redirect the user's browser
// here to start the OAuth flow.
func (a *Auth) AuthURL(redirectURI, state string) string {
	return authEndpoint + "?" + url.Values{
		"client_id":     {a.clientID},
		"response_type": {"code"},
		"redirect_uri":  {redirectURI},
		"scope":         {requiredScopes},
		"state":         {state},
	}.Encode()
}

func (a *Auth) postToken(ctx context.Context, data url.Values) (*tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(data.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(a.clientID, a.clientSecret)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("token endpoint returned HTTP %d", resp.StatusCode)
	}

	var tr tokenResponse
	if err := json.NewDecoder(resp.Body).Decode(&tr); err != nil {
		return nil, err
	}
	return &tr, nil
}

// getClientAccessToken requests a fresh access token using the Client Credentials grant.
// Replicates:
//
//	curl -X POST https://accounts.spotify.com/api/token \
//	     -H "Content-Type: application/x-www-form-urlencoded" \
//	     -d "grant_type=client_credentials&client_id=<id>&client_secret=<secret>"
func (a *Auth) getClientAccessToken(ctx context.Context) (string, error) {
	if a.accessToken != "" && time.Now().Before(a.expiresAt.Add(-30*time.Second)) {
		// Return
		return a.accessToken, nil
	}

	tr, err := a.postToken(ctx, url.Values{
		"grant_type": {"client_credentials"},
	})
	if err != nil {
		return "", fmt.Errorf("fetching client access token: %w", err)
	}

	a.accessToken = tr.AccessToken
	a.expiresAt = time.Now().Add(time.Duration(tr.ExpiresIn) * time.Second)

	return a.accessToken, nil
}
