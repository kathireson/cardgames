package room

import (
	"time"

	"cardgames/internal/game"
	"cardgames/internal/leaderboard"
)

// Room represents a game room.
type Room struct {
	ID              string                `json:"id"`
	GameType        string                `json:"game_type"`
	Status          string                `json:"status"` // "waiting" | "playing" | "ended"
	Players         []string              `json:"players"`
	CreatedAt       time.Time             `json:"created_at"`
	LastActivity    time.Time             `json:"last_activity"`
	GameState       game.GameState        `json:"-"` // serialized separately
	GameEngine      game.GameEngine       `json:"-"` // holds the engine for this game type
	LeaderboardStore *leaderboard.Store `json:"-"` // holds the leaderboard store for this game type
}

// RoomInfo is the public view of a room (for listing).
type RoomInfo struct {
	ID        string   `json:"id"`
	GameType  string   `json:"game_type"`
	Status    string   `json:"status"`
	Players   []string `json:"players"`
	MaxPlayers int     `json:"max_players"`
}
