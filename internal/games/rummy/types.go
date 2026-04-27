package rummy

import "cardgames/internal/game"

// Player represents a rummy player's state.
type Player struct {
	Username  string      `json:"username"`
	Hand      []game.Card `json:"hand"`
	Score     int         `json:"score"`
	Connected bool        `json:"connected"`
}

// State holds the complete rummy game state.
type State struct {
	Players       []*Player     `json:"players"`
	Deck          []game.Card   `json:"deck"`
	DiscardPile   []game.Card   `json:"discard_pile"`
	CurrentTurn   int           `json:"current_turn"`
	Phase         string        `json:"phase"` // "playing" | "ended"
	DrawnThisTurn bool          `json:"drawn_this_turn"`
	Melds         [][]game.Card `json:"melds"`
	Log           []LogEntry    `json:"log"`
}

// LogEntry is a game log message.
type LogEntry struct {
	Msg string `json:"msg"`
	Ts  int64  `json:"ts"`
}

// PlayerView is what a specific player sees (their own hand, others' hand sizes).
type PlayerView struct {
	Phase         string           `json:"phase"`
	Players       []PlayerInfo     `json:"players"`
	YourHand      []game.Card      `json:"yourHand"`
	DiscardTop    *game.Card       `json:"discardTop"`
	DeckSize      int              `json:"deckSize"`
	CurrentTurn   int              `json:"currentTurn"`
	CurrentPlayer string           `json:"currentPlayer"`
	DrawnThisTurn bool             `json:"drawnThisTurn"`
	Melds         [][]game.Card    `json:"melds"`
	Log           []LogEntry       `json:"log"`
	YourIndex     int              `json:"yourIndex"`
}

// PlayerInfo is the public view of a player.
type PlayerInfo struct {
	Username  string `json:"username"`
	HandSize  int    `json:"handSize"`
	Score     int    `json:"score"`
	Connected bool   `json:"connected"`
	IsYou     bool   `json:"isYou"`
}

// RoundOverPayload is sent when a round ends.
type RoundOverPayload struct {
	Winner string      `json:"winner"`
	Scores []ScoreInfo `json:"scores"`
}

// ScoreInfo holds end-of-round score info for a player.
type ScoreInfo struct {
	Name   string      `json:"name"`
	Points int         `json:"points"`
	Hand   []game.Card `json:"hand"`
}
