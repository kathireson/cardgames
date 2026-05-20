package ace

import "cardgames/internal/game"

// Player represents an ACE player's state.
type Player struct {
	Username       string      `json:"username"`
	Hand           []game.Card `json:"hand"`
	AceAssignments []string    `json:"ace_assignments"` // Accumulates assigned ACEs: "♠", "♦", "♣", "♥"
	Connected      bool        `json:"connected"`
}

// DiscardEntry represents a single discard in the current trick.
type DiscardEntry struct {
	Player string    `json:"player"`
	Card   game.Card `json:"card"`
}

// State holds the complete ACE game state.
type State struct {
	Players     []*Player      `json:"players"`
	CurrentTurn int            `json:"current_turn"` // index in Players
	CurrentSuit string         `json:"current_suit"` // suit of the first card discarded in the current trick
	Discards    []DiscardEntry `json:"discards"`     // cards played in the current trick
	Log         []LogEntry     `json:"log"`
	Phase       string         `json:"phase"`  // "playing" | "match_ended" | "ended"
	Loser       string         `json:"loser"`  // name of the player who lost the last match or tournament
	AssignedAce string         `json:"assigned_ace,omitempty"` // Ace assigned in the last completed match
}

// LogEntry is a game log message.
type LogEntry struct {
	Msg string `json:"msg"`
	Ts  int64  `json:"ts"`
}

// PlayerView is what a specific player sees (their own hand, others' hand sizes, etc.).
type PlayerView struct {
	Players       []PlayerInfo   `json:"players"`
	YourHand      []game.Card    `json:"yourHand"`
	CurrentTurn   int            `json:"currentTurn"`
	CurrentPlayer string         `json:"currentPlayer"`
	CurrentSuit   string         `json:"currentSuit"`
	Discards      []DiscardEntry `json:"discards"`
	Log           []LogEntry     `json:"log"`
	Phase         string         `json:"phase"`
	Loser         string         `json:"loser"`
	AssignedAce   string         `json:"assignedAce,omitempty"`
	YourIndex     int            `json:"yourIndex"`
}

// PlayerInfo is the public view of a player.
type PlayerInfo struct {
	Username       string   `json:"username"`
	HandSize       int      `json:"handSize"`
	AceAssignments []string `json:"aceAssignments"`
	Connected      bool     `json:"connected"`
	IsYou          bool     `json:"isYou"`
}

// MatchOverPayload is sent when a match ends.
type MatchOverPayload struct {
	Loser          string      `json:"loser"`
	AssignedAce    string      `json:"assigned_ace"`
	AceAssignments []string    `json:"ace_assignments"`
	Scores         []ScoreInfo `json:"scores"`
}

// ScoreInfo holds end-of-match score info.
type ScoreInfo struct {
	Name   string `json:"name"`
	Points int    `json:"points"` // count of assigned ACEs
}
