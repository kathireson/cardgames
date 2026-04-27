# Card Games Platform — Architecture Document

## 1. Overview

A self-hosted, multi-game online card game platform running on a homelab Linux VM (Proxmox). A single **Go binary** serves as the backend — handling authentication, game room management, real-time game state via WebSockets, and serving per-game Single Page Applications. Persistence uses an embedded file-based database (no external DB process).

**Scale target:** ≤ 30 concurrent players.

---

## 2. High-Level Architecture

```mermaid
graph TD
    subgraph Browser["Browser (per player)"]
        HP["Home Page SPA"]
        GS["Game SPA (e.g. Rummy)"]
    end

    subgraph GoServer["Go Server (single binary)"]
        Router["HTTP Router (chi / std mux)"]
        AuthMW["Auth Middleware (JWT)"]
        WSHub["WebSocket Hub"]
        RoomMgr["Room Manager"]
        GameEngines["Game Engines (pluggable)"]
        Cleanup["Idle Cleanup Goroutine"]
        Stats["Stats / Admin Handler"]
    end

    subgraph Storage["Embedded Storage"]
        BoltDB["bbolt (BoltDB)"]
    end

    HP -- "REST (login/signup/rooms)" --> Router
    GS -- "WebSocket" --> WSHub
    Router --> AuthMW --> RoomMgr
    WSHub --> RoomMgr --> GameEngines
    RoomMgr --> BoltDB
    GameEngines --> BoltDB
    Cleanup --> BoltDB
    Stats --> BoltDB
```

### Request Flow

1. **Unauthenticated** → User visits `/` → Home Page SPA is served.
2. **Auth** → User signs up / logs in via REST → receives a JWT (stored in `httpOnly` cookie).
3. **Game selection** → User picks a game type → browser navigates to `/games/rummy/` (or similar) → game-specific SPA is served.
4. **Room lifecycle** → User creates or joins a room via REST → gets a room ID.
5. **Gameplay** → SPA opens a WebSocket to `/ws?token=<jwt>` → all game actions flow over the WebSocket → server pushes state diffs back.
6. **Recovery** → On page refresh the SPA re-opens the WebSocket; server detects the same user (via JWT `sub` claim) and reattaches them to their active room, sending the full current game state.

---

## 3. Directory Layout

```
cardgames/
├── cmd/
│   └── server/
│       └── main.go              # Entry point, wires everything
├── internal/
│   ├── auth/
│   │   ├── handler.go           # POST /api/auth/signup, /api/auth/login
│   │   ├── jwt.go               # Token creation / validation
│   │   ├── middleware.go         # JWT auth middleware
│   │   └── store.go             # User CRUD (bbolt)
│   ├── room/
│   │   ├── manager.go           # Create / join / leave / list rooms
│   │   ├── room.go              # Room struct & lifecycle
│   │   └── store.go             # Room persistence (bbolt)
│   ├── game/
│   │   ├── engine.go            # GameEngine interface
│   │   ├── registry.go          # Register / lookup game types
│   │   └── types.go             # Shared types (Card, Deck, etc.)
│   ├── games/
│   │   ├── rummy/
│   │   │   ├── engine.go        # Rummy-specific logic (ported from server.js)
│   │   │   └── types.go         # Rummy-specific types
│   │   └── bluff/               # (future game — same pattern)
│   │       ├── engine.go
│   │       └── types.go
│   ├── ws/
│   │   ├── hub.go               # WebSocket hub (connection registry)
│   │   ├── client.go            # Per-connection reader/writer
│   │   └── handler.go           # Upgrade endpoint: GET /ws
│   ├── stats/
│   │   ├── handler.go           # GET /api/stats (admin)
│   │   └── store.go             # Completed/aborted game records
│   ├── leaderboard/
│   │   ├── handler.go           # GET /api/leaderboard/:gameType
│   │   └── store.go             # Per-game-type win/point tallies
│   ├── cleanup/
│   │   └── cleanup.go           # Background goroutine: idle room reaper
│   └── config/
│       └── config.go            # Typed config (from YAML / env)
├── web/
│   ├── home/
│   │   └── index.html           # Home Page SPA (game selector + auth)
│   └── games/
│       ├── rummy/
│       │   └── index.html       # Rummy SPA (existing, adapted)
│       └── bluff/
│           └── index.html       # (future)
├── data/                        # Runtime data directory (gitignored)
│   └── cardgames.db             # bbolt database file
├── config.yaml                  # Server configuration
├── go.mod
├── go.sum
├── Makefile
└── cardgames.service            # systemd unit file
```

---

## 4. Technology Choices

| Concern | Choice | Rationale |
|---|---|---|
| **Language** | Go 1.26 | User requirement; excellent for concurrent WebSocket handling |
| **HTTP Router** | `net/http` (std) + `chi` | Lightweight, middleware-friendly, no framework overhead |
| **WebSocket** | `gorilla/websocket` (or `nhooyr.io/websocket`) | Battle-tested Go WebSocket library |
| **Persistence** | `go.etcd.io/bbolt` (BoltDB) | Embedded, file-based, single-file DB, zero config, fast for ≤30 users |
| **Auth** | `golang.org/x/crypto/bcrypt` + hand-rolled JWT (`golang-jwt/jwt/v5`) | Simple, no OAuth needed; bcrypt for passwords, JWT for sessions |
| **Config** | `gopkg.in/yaml.v3` | Human-readable, editable config file |
| **Frontend** | Vanilla HTML/CSS/JS SPAs | Already proven by existing rummy SPA; no build step needed |
| **Deployment** | systemd service | User requirement; homelab Linux VM |

---

## 5. Configuration

### 5.1 `config.yaml` (committed to GitHub — NO secrets)

```yaml
server:
  host: "0.0.0.0"
  port: 8443                 # HTTPS port
  read_timeout: 15s
  write_timeout: 15s

tls:
  cert_file: "/opt/cardgames/certs/fullchain.pem"
  key_file: "/opt/cardgames/certs/privkey.pem"

auth:
  # jwt_secret loaded from env var CARDGAMES_JWT_SECRET
  token_expiry: 24h
  bcrypt_cost: 12

admin:
  usernames:                 # Users with admin dashboard access
    - "admin"
    - "myadmin"

database:
  path: "./data/cardgames.db"

rooms:
  idle_timeout: 30m          # Delete room if no activity for this duration
  cleanup_interval: 5m       # How often the reaper runs
  max_rooms: 50              # Hard cap

games:
  rummy:
    min_players: 2
    max_players: 6
    cards_per_hand: 7
    leaderboard_ranking: "least_penalty"   # rank by fewest penalty points
  # Future example:
  # bluff:
  #   min_players: 3
  #   max_players: 8
  #   leaderboard_ranking: "most_wins"     # rank by win count
```

### 5.2 Environment Variables (secrets — set in systemd unit)

| Variable | Required | Description |
|---|---|---|
| `CARDGAMES_JWT_SECRET` | **Yes** | JWT signing secret (random string, ≥32 chars) |

The config loader checks for `CARDGAMES_JWT_SECRET` at startup and **refuses to start** if it's missing.

```go
func LoadConfig(path string) (*Config, error) {
    // ... load YAML ...
    cfg.Auth.JWTSecret = os.Getenv("CARDGAMES_JWT_SECRET")
    if cfg.Auth.JWTSecret == "" {
        return nil, fmt.Errorf("CARDGAMES_JWT_SECRET env var is required")
    }
    return cfg, nil
}
```

---

## 6. Data Models & Storage (bbolt buckets)

bbolt is a key-value store organized into **buckets**. Each bucket is like a table.

### 6.1 Users Bucket — `users`

**Key:** `username` (string)
**Value:** JSON

```json
{
  "username": "alice",
  "password_hash": "$2a$12$...",
  "created_at": "2026-04-26T10:00:00Z"
}
```

> [!NOTE]
> No personal info collected — only username + bcrypt-hashed password.

### 6.2 Rooms Bucket — `rooms`

**Key:** `room_id` (string, e.g. `"ABCDE"`)
**Value:** JSON

```json
{
  "id": "ABCDE",
  "game_type": "rummy",
  "status": "playing",
  "players": ["alice", "bob", "carol"],
  "created_at": "2026-04-26T10:05:00Z",
  "last_activity": "2026-04-26T10:12:00Z",
  "game_state": { ... }
}
```

`game_state` is an opaque JSON blob — its schema is owned by each game engine.

### 6.3 Game History Bucket — `game_history`

**Key:** `room_id + "-" + timestamp` (composite)
**Value:** JSON

```json
{
  "room_id": "ABCDE",
  "game_type": "rummy",
  "status": "completed",
  "players": ["alice", "bob"],
  "winner": "alice",
  "scores": { "alice": 0, "bob": 35 },
  "started_at": "2026-04-26T10:05:00Z",
  "ended_at": "2026-04-26T10:20:00Z"
}
```

### 6.4 Leaderboard Bucket — `leaderboard:<game_type>`

**Key:** `username`
**Value:** JSON

```json
{
  "username": "alice",
  "wins": 12,
  "losses": 3,
  "total_penalty_points": 35,
  "total_score_points": 420,
  "games_played": 15
}
```

One bucket per game type (e.g. `leaderboard:rummy`, `leaderboard:bluff`).

**Ranking strategies** (configured per game in `config.yaml` → `leaderboard_ranking`):

| Strategy | Sorting | Example Game |
|---|---|---|
| `least_penalty` | Ascending by `total_penalty_points` | Rummy (fewest penalty points = best) |
| `most_wins` | Descending by `wins` | Bluff (most wins = best) |
| `most_points` | Descending by `total_score_points` | Points-based games (highest score = best) |

The `GameEngine` interface includes a `RankingStrategy() string` method so each game declares how its leaderboard is sorted. The leaderboard handler uses this to determine sort order.

---

## 7. API Design

### 7.1 REST Endpoints

| Method | Path | Auth | Description |
|---|---|---|---|
| `POST` | `/api/auth/signup` | No | Create account `{username, password}` |
| `POST` | `/api/auth/login` | No | Login → returns JWT in httpOnly cookie |
| `POST` | `/api/auth/logout` | Yes | Clears cookie |
| `GET` | `/api/auth/me` | Yes | Returns current user info |
| `GET` | `/api/rooms?gameType=rummy` | Yes | List open rooms for a game type |
| `POST` | `/api/rooms` | Yes | Create room `{gameType}` → returns `{roomId}` |
| `POST` | `/api/rooms/:id/join` | Yes | Join existing room |
| `GET` | `/api/leaderboard/:gameType` | Yes | Top N players for a game type |
| `GET` | `/api/stats` | Yes (admin) | Admin stats: active rooms, users, etc. |
| `GET` | `/api/games` | No | List available game types + metadata |

### 7.2 Static File Serving

| Path | Serves |
|---|---|
| `/` | `web/home/index.html` (home page SPA) |
| `/games/rummy/*` | `web/games/rummy/` (rummy SPA + assets) |
| `/games/bluff/*` | `web/games/bluff/` (future) |

### 7.3 WebSocket Protocol

**Endpoint:** `GET /ws` (upgraded to WebSocket)

Authentication is validated from the JWT cookie during the HTTP upgrade handshake.

All messages are JSON with a `type` field:

#### Client → Server

```json
{ "type": "start_game" }
{ "type": "draw_deck" }
{ "type": "draw_discard" }
{ "type": "discard", "payload": { "card_id": "5♠" } }
{ "type": "lay_meld", "payload": { "card_ids": ["5♠","5♥","5♦"] } }
{ "type": "declare", "payload": { "discard_card_id": "K♣" } }
{ "type": "new_round" }
```

#### Server → Client

```json
{ "type": "game_state", "payload": { ... } }
{ "type": "room_update", "payload": { "players": [...], "phase": "waiting" } }
{ "type": "round_over", "payload": { "winner": "alice", "scores": [...] } }
{ "type": "error", "payload": { "message": "Not your turn" } }
{ "type": "player_disconnected", "payload": { "username": "bob" } }
{ "type": "player_reconnected", "payload": { "username": "bob" } }
```

---

## 8. Core Subsystem Design

### 8.1 Game Engine Interface

Every card game implements this interface:

```go
type GameEngine interface {
    // Metadata
    Type() string              // e.g. "rummy"
    MinPlayers() int
    MaxPlayers() int
    RankingStrategy() string   // "least_penalty" | "most_wins" | "most_points"

    // Lifecycle
    InitGame(players []string) (GameState, error)
    
    // Actions — returns new state + events to broadcast
    HandleAction(state GameState, player string, action Action) (GameState, []Event, error)
    
    // Serialization (for persistence)
    MarshalState(state GameState) ([]byte, error)
    UnmarshalState(data []byte) (GameState, error)
    
    // Player-specific view (hides other players' hands)
    PlayerView(state GameState, player string) interface{}
}
```

This makes adding new games straightforward — implement the interface, register it, and drop in an SPA.

### 8.2 WebSocket Hub

```mermaid
graph LR
    C1["Client 1 (alice)"] --> Hub
    C2["Client 2 (bob)"] --> Hub
    C3["Client 3 (carol)"] --> Hub
    Hub --> RM["Room Manager"]
    RM --> E["Game Engine"]
    E --> Hub
    Hub --> C1
    Hub --> C2
    Hub --> C3
```

- The **Hub** maintains a `map[username]*Client` of active WebSocket connections.
- When a message arrives, the Hub looks up the player's room, routes the action to the Room Manager.
- The Room Manager calls the appropriate Game Engine, gets back new state + events, and the Hub broadcasts player-specific views to each connected client.

### 8.3 Room Manager

```go
type Room struct {
    ID           string
    GameType     string
    Status       string          // "waiting" | "playing" | "ended"
    Players      []string        // usernames
    GameState    game.GameState  // opaque to the room manager
    CreatedAt    time.Time
    LastActivity time.Time
    mu           sync.RWMutex
}
```

**Lifecycle:**

```mermaid
stateDiagram-v2
    [*] --> Waiting : Room created
    Waiting --> Waiting : Players join / leave
    Waiting --> Playing : Any player starts (if enough players)
    Playing --> Playing : Turns / actions
    Playing --> Ended : Game concludes (winner declared)
    Playing --> Ended : All players leave (aborted)
    Ended --> [*] : History recorded, room deleted
    Waiting --> [*] : Idle timeout
    Playing --> [*] : Idle timeout
```

### 8.4 Session Recovery (Page Refresh)

1. JWT is stored in an `httpOnly` cookie → survives refresh.
2. On WebSocket connect, server identifies user via JWT.
3. Server checks if user is currently in a room (in-memory map `username → roomID`).
4. If yes → immediately sends full `game_state` to the reconnecting client.
5. If the game was in progress, the player resumes exactly where they left off.

> [!IMPORTANT]
> Game state is persisted to bbolt on every state change. Even if the **server** restarts, rooms can be reloaded from the database on startup.

### 8.5 Idle Cleanup

A background goroutine runs every `cleanup_interval`:

```go
func (c *Cleaner) Run(ctx context.Context) {
    ticker := time.NewTicker(c.interval)
    for {
        select {
        case <-ticker.C:
            c.reapIdleRooms()
        case <-ctx.Done():
            return
        }
    }
}

func (c *Cleaner) reapIdleRooms() {
    now := time.Now()
    for _, room := range c.roomManager.ListRooms() {
        if now.Sub(room.LastActivity) > c.idleTimeout {
            // Record as aborted if was playing
            if room.Status == "playing" {
                c.stats.RecordAborted(room)
            }
            c.roomManager.DeleteRoom(room.ID)
        }
    }
}
```

### 8.6 Authentication Flow

```mermaid
sequenceDiagram
    actor User
    participant SPA as Home SPA
    participant Server as Go Server
    participant DB as bbolt

    User->>SPA: Enter username + password
    SPA->>Server: POST /api/auth/signup
    Server->>DB: Store {username, bcrypt(password)}
    Server-->>SPA: 201 Created

    SPA->>Server: POST /api/auth/login
    Server->>DB: Lookup user, verify bcrypt
    Server-->>SPA: 200 + Set-Cookie: token=JWT (httpOnly, SameSite=Strict)

    SPA->>Server: GET /api/rooms (Cookie sent automatically)
    Server->>Server: Validate JWT from cookie
    Server-->>SPA: 200 [room list]
```

### 8.7 Leaderboard

- After each completed game, the game engine returns a result with winner + scores.
- The Room Manager updates the `leaderboard:<gameType>` bucket in bbolt.
- The leaderboard REST endpoint queries the engine's `RankingStrategy()` and sorts accordingly:
  - `least_penalty` → ascending by `total_penalty_points` (e.g. Rummy: lowest penalty = best)
  - `most_wins` → descending by `wins`
  - `most_points` → descending by `total_score_points`

### 8.8 Admin Stats

The `/api/stats` endpoint returns:

```json
{
  "active_rooms": 3,
  "rooms": [
    { "id": "ABCDE", "game_type": "rummy", "players": ["alice", "bob"], "status": "playing" },
    ...
  ],
  "total_registered_users": 12,
  "online_users": 5,
  "completed_games_today": 7,
  "total_completed_games": 142
}
```

> [!NOTE]
> Admin access is controlled by the `admin.usernames` list in `config.yaml`. The auth middleware checks if the JWT subject is in this list for admin-only endpoints.

---

## 9. Porting the Rummy Game

The existing `rummy-game/server.js` contains the complete Rummy game logic. It will be ported to Go as follows:

| Node.js (current) | Go (target) |
|---|---|
| `server.js` — all game logic | `internal/games/rummy/engine.go` — implements `GameEngine` |
| Socket.IO events | WebSocket JSON messages |
| In-memory `rooms` map | In-memory + bbolt persistence |
| `rummy-game/public/index.html` | `web/games/rummy/index.html` (adapted: replace `socket.io` with native `WebSocket`) |

Key changes to the SPA:
- Replace `const socket = io()` with `new WebSocket(...)`.
- Replace `socket.emit('event', data)` with `ws.send(JSON.stringify({type, payload}))`.
- Replace `socket.on('event', cb)` with message parsing in `ws.onmessage`.
- Add JWT cookie-based auth (auto-sent with WebSocket upgrade).

---

## 10. Deployment

### 10.1 TLS Setup

The Go server handles TLS directly — no reverse proxy needed. Let's Encrypt provides PEM files:

```
/opt/cardgames/certs/
├── fullchain.pem    # Certificate chain
└── privkey.pem      # Private key
```

**If you have a `.p12` / `.pfx` file**, convert to PEM:
```bash
# Extract certificate
openssl pkcs12 -in cert.p12 -clcerts -nokeys -out fullchain.pem
# Extract private key
openssl pkcs12 -in cert.p12 -nocerts -nodes -out privkey.pem
```

**If you have a `.jks` file**, convert via p12 first:
```bash
keytool -importkeystore -srckeystore cert.jks -destkeystore cert.p12 -deststoretype PKCS12
# Then convert p12 to PEM as above
```

Go server startup:
```go
func main() {
    // ... setup router ...
    log.Printf("Starting HTTPS server on %s:%d", cfg.Server.Host, cfg.Server.Port)
    err := http.ListenAndServeTLS(
        fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
        cfg.TLS.CertFile,
        cfg.TLS.KeyFile,
        router,
    )
    log.Fatal(err)
}
```

> [!TIP]
> For Let's Encrypt cert renewal, you can add a cron job or certbot timer. After renewal, restart the service: `sudo systemctl restart cardgames`.

### 10.2 systemd Service

```ini
# /etc/systemd/system/cardgames.service
[Unit]
Description=Card Games Server
After=network.target

[Service]
Type=simple
User=cardgames
Group=cardgames
WorkingDirectory=/opt/cardgames
ExecStart=/opt/cardgames/cardgames-server -config /opt/cardgames/config.yaml
Restart=on-failure
RestartSec=5
StandardOutput=journal
StandardError=journal

# Secrets — loaded as environment variables
Environment="CARDGAMES_JWT_SECRET=your-random-secret-here-min-32-chars"

# Security hardening
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/cardgames/data
ReadOnlyPaths=/opt/cardgames/certs

[Install]
WantedBy=multi-user.target
```

> [!IMPORTANT]
> The systemd unit file lives on the server only (not committed to GitHub). The `CARDGAMES_JWT_SECRET` environment variable is defined here, keeping secrets out of the repo.

### 10.3 Build & Deploy

```bash
# Build
GOOS=linux GOARCH=amd64 go build -o cardgames-server ./cmd/server/

# Deploy (from dev machine)
scp cardgames-server user@homelab:/opt/cardgames/
scp config.yaml user@homelab:/opt/cardgames/
scp -r web/ user@homelab:/opt/cardgames/

# On the server
sudo systemctl restart cardgames
sudo journalctl -u cardgames -f   # tail logs
```

---

## 11. Adding a New Game (Developer Guide)

To add a new card game (e.g. "Bluff"):

1. **Create the engine:** `internal/games/bluff/engine.go` — implement `GameEngine` interface.
2. **Register it:** In `cmd/server/main.go`, call `registry.Register("bluff", bluff.NewEngine())`.
3. **Add the SPA:** Create `web/games/bluff/index.html` with the game UI.
4. **Add config:** Add `bluff` section under `games:` in `config.yaml`.
5. **That's it.** The router, room manager, WebSocket hub, leaderboard, and stats all work generically.

---

## 12. Security Considerations

| Area | Approach |
|---|---|
| **TLS** | Go server terminates TLS directly using Let's Encrypt PEM certs |
| **Passwords** | bcrypt with configurable cost (default 12) |
| **Sessions** | JWT in httpOnly, Secure, SameSite=Strict cookie — no XSS token theft |
| **Secrets** | JWT secret in env var (`CARDGAMES_JWT_SECRET`), never in config.yaml/repo |
| **WebSocket auth** | JWT validated during HTTP upgrade — no unauthenticated WS connections |
| **Input validation** | All game actions validated server-side by the game engine |
| **Rate limiting** | Optional: simple in-memory rate limiter for auth endpoints (prevent brute force) |
| **CORS** | Not needed — same origin (Go serves both API and SPAs) |
| **Data privacy** | Only username + hashed password stored. No PII collected. |
| **Admin access** | Admin usernames defined in `config.yaml` — checked by auth middleware |

---

## 13. Resolved Decisions

| Question | Decision |
|---|---|
| **Admin authentication** | Admin usernames listed in `config.yaml` under `admin.usernames` |
| **JWT secret management** | Loaded from `CARDGAMES_JWT_SECRET` env var (set in systemd unit). Never stored in config.yaml or committed to GitHub. |
| **Leaderboard ranking** | Per-game-type strategy: Rummy uses `least_penalty` (fewest penalty points = best). Other games can use `most_wins` or `most_points`. Configured per game in `config.yaml` and declared via `RankingStrategy()` on the engine interface. |
| **HTTPS / TLS** | Go server handles TLS directly using Let's Encrypt PEM cert files. No reverse proxy. Supports PEM input; PFX/JKS converted to PEM via OpenSSL/keytool. |

---

## 14. Implementation Phases

### Phase 1 — Foundation
- [ ] Project scaffolding (directory structure, go.mod, config)
- [ ] bbolt database initialization
- [ ] Auth system (signup, login, JWT, middleware)
- [ ] Home page SPA (game selector, login/signup UI)

### Phase 2 — Room Management
- [ ] Room CRUD (create, join, leave, list)
- [ ] WebSocket hub + client management
- [ ] Session recovery (reconnect to room on refresh)

### Phase 3 — Rummy Game
- [ ] Port Rummy engine from Node.js to Go (`GameEngine` interface)
- [ ] Adapt Rummy SPA (Socket.IO → native WebSocket)
- [ ] Game state persistence to bbolt
- [ ] End-to-end testing

### Phase 4 — Leaderboard, Stats, Cleanup
- [ ] Leaderboard system (per-game-type)
- [ ] Admin stats endpoint + dashboard in home SPA
- [ ] Idle room cleanup goroutine
- [ ] Game history recording

### Phase 5 — Polish & Deploy
- [ ] systemd service file
- [ ] Makefile for build/deploy
- [ ] Error handling, logging, graceful shutdown
- [ ] Security hardening (rate limiting, input validation)
- [ ] README documentation

---

## Verification Plan

### Automated Tests
- Unit tests for game engine logic (meld validation, turn management, scoring)
- Unit tests for auth (signup, login, JWT validation)
- Integration tests for WebSocket message flow
- `go test ./...` from project root

### Manual Verification
- Browser testing: open multiple tabs, play a full Rummy game
- Page refresh mid-game → verify state recovery
- Idle timeout → verify room cleanup
- Leaderboard updates after game completion
- Admin stats accuracy
