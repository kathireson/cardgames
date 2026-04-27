package game

// GameEngine is the interface that all card games must implement.
type GameEngine interface {
	// Metadata
	Type() string
	MinPlayers() int
	MaxPlayers() int
	RankingStrategy() string // "least_penalty" | "most_wins" | "most_points"

	// Lifecycle
	InitGame(players []string) (GameState, error)

	// HandleAction processes a player action and returns the new state plus events.
	HandleAction(state GameState, player string, action Action) (GameState, []Event, error)

	// Serialization for persistence
	MarshalState(state GameState) ([]byte, error)
	UnmarshalState(data []byte) (GameState, error)

	// PlayerView returns a player-specific view of the game state (hides others' hands).
	PlayerView(state GameState, player string) interface{}
}

// GameState is an opaque game state — each engine defines its own struct.
type GameState interface{}

// Action represents a player action received via WebSocket.
type Action struct {
	Type    string                 `json:"type"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

// Event represents a server-to-client event to broadcast.
type Event struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload,omitempty"`
	// Target is empty for broadcast, or a username for targeted delivery.
	Target string `json:"-"`
}
