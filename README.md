# spotify-playlist-handler

A self-hosted Go service that rebuilds a Spotify playlist on a schedule by interleaving the latest episode from each of
your subscribed podcasts with a shuffled pool of tracks drawn from your source playlists.

**Playlist layout per run:**

```
[1 track] → [episode A, track, track] → [episode B, track, track] → … → [8 trailing tracks]
```

Runs daily at 06:00 by default (configurable cron). A manual rebuild endpoint is also available.

---

## Requirements

- Go 1.21+ (or Docker)
- A [Spotify Developer app](https://developer.spotify.com/dashboard) with the redirect URI registered

---

## Configuration

All settings can be provided via a YAML file (`configs/config.yaml` or `config.yaml`) or environment variables with the
`SPOTIFY_` prefix. Environment variables take precedence.

| Field                | Env var                      | Required | Default                 | Description                                          |
|----------------------|------------------------------|:--------:|-------------------------|------------------------------------------------------|
| `client_id`          | `SPOTIFY_CLIENT_ID`          |   yes    | —                       | Spotify app client ID                                |
| `client_secret`      | `SPOTIFY_CLIENT_SECRET`      |   yes    | —                       | Spotify app client secret                            |
| `target_playlist`    | `SPOTIFY_TARGET_PLAYLIST`    |   yes    | —                       | ID of the playlist to rebuild                        |
| `refresh_token_path` | `SPOTIFY_REFRESH_TOKEN_PATH` |   yes    | —                       | File path where the OAuth refresh token is persisted |
| `source_podcasts`    | `SPOTIFY_SOURCE_PODCASTS`    |   yes    | —                       | Space/comma-separated Spotify show IDs               |
| `source_playlists`   | `SPOTIFY_SOURCE_PLAYLISTS`   |   yes    | —                       | JSON array: `[{"id":"…","private":true}]`            |
| `port`               | `SPOTIFY_PORT`               |    no    | `8080`                  | HTTP server port                                     |
| `public_base_url`    | `SPOTIFY_PUBLIC_BASE_URL`    |    no    | `http://localhost:8080` | Base URL used for the OAuth redirect URI             |
| `schedule`           | `SPOTIFY_SCHEDULE`           |    no    | `0 6 * * *`             | 5-field cron expression (local timezone)             |

`source_playlists` entries have a `private` flag:

- `private: false` — scrape `open.spotify.com` (no auth needed, avoids API rate limits)
- `private: true` — use the authenticated Spotify Web API

**YAML example** (`configs/config.example.yaml`):

```yaml
port: "8080"
public_base_url: "http://127.0.0.1:8080"
schedule: "0 6 * * *"
client_id: "some-client-id"
client_secret: "some-client-secret"
refresh_token_path: "refresh_token.txt"
target_playlist: "playlist-id"
source_podcasts:
  - "source-podcast-id-1"
  - "source-podcast-id-2"
source_playlists:
  - id: "some-playlist-id-1"
    private: false
  - id: "some-playlist-id-2"
    private: true
```

---

## Running

### From source

```bash
cp configs/config.example.yaml configs/config.yaml
# edit configs/config.yaml

make build
./spotify-playlist-handler
```

### Docker Compose

```bash
cp example.env .env
# edit .env

make docker
make up
```

The Compose file mounts a volume at `/var/run/spotify` for refresh token persistence across restarts.

---

## OAuth setup (one time)

The service uses Spotify's Authorization Code flow. Before the first scheduled run you need to obtain a refresh token:

1. In your [Spotify Developer Dashboard](https://developer.spotify.com/dashboard), add the following redirect URI to
   your app:
   ```
   {public_base_url}/spotify/api/v1/auth/callback
   ```

2. Start the service, then open this URL in a browser:
   ```
   http://localhost:8080/spotify/api/v1/auth/login
   ```

3. Approve the Spotify consent screen. You will be redirected back and receive a JSON response containing a
   `refresh_token`.

4. Write the token to the path configured in `refresh_token_path`:
   ```bash
   echo "AQBl…" > refresh_token.txt
   ```

The service automatically rotates and persists new refresh tokens when Spotify issues them.

---

## HTTP endpoints

| Endpoint                               | Description                                    |
|----------------------------------------|------------------------------------------------|
| `GET /spotify/api/v1/auth/login`       | Redirect to Spotify authorisation (setup only) |
| `GET /spotify/api/v1/auth/callback`    | OAuth callback; returns the `refresh_token`    |
| `GET /spotify/api/v1/playlist:rebuild` | Trigger an immediate rebuild                   |

**Rebuild response:**

```json
{
  "status": "ok"
}
```

```json
{
  "error": "source playlists contain only 10 unique tracks, need at least 15"
}
```

---

## License

MIT
