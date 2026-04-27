# Card Games Platform

A self-hosted, highly performant online multiplayer card game platform built in Go. Designed for homelab environments (e.g., Proxmox VMs) via `systemd`.

## Features
- **Pluggable Architecture**: Easily add new games by implementing the `game.GameEngine` interface.
- **Embedded Database**: Uses `bbolt` (BoltDB) for zero-dependency file-based persistence.
- **Native WebSockets**: Real-time gameplay with session recovery across browser refreshes.
- **Secure Authentication**: JWT-based auth via HttpOnly, Secure cookies. Passwords hashed via bcrypt.
- **Admin Dashboard**: Built-in stats and active room monitoring.
- **Leaderboards**: Game-specific leaderboards with configurable ranking strategies (e.g., Least Penalty, Most Wins).
- **Idle Cleanup**: Background goroutine automatically reaps abandoned rooms and records aborted games.

## Quick Start (Local Development)

1. **Install Go** (1.21+)
2. **Build the server**:
   ```bash
   make build
   ```
3. **Set your JWT Secret**:
   ```bash
   # Windows (PowerShell)
   $env:CARDGAMES_JWT_SECRET="your_super_secret_32_character_string"
   
   # Linux/macOS
   export CARDGAMES_JWT_SECRET="your_super_secret_32_character_string"
   ```
4. **Run**:
   ```bash
   ./cardgames-server
   ```
   The server will start on `http://localhost:8443` (TLS is disabled automatically if certs are missing in `config.yaml`).

## Deployment (Production)

This project includes a `Makefile` and `systemd` service file designed for seamless deployment on Linux.

1. Review `config.yaml` to configure your Let's Encrypt certificates path (`/opt/cardgames/certs/fullchain.pem`).
2. Update the `Environment=CARDGAMES_JWT_SECRET=...` line in `cardgames.service`.
3. Run the deployment target (requires root/sudo):
   ```bash
   sudo make deploy
   ```

## Included Games
- **Rummy**: Classic Rummy (2-6 players). Complete with deck drawing, discarding, melding (sets/runs), and declaring.

## Security Note
Secrets are intentionally kept out of `config.yaml` so the repository can be safely published to GitHub. Always pass `CARDGAMES_JWT_SECRET` via environment variables.
