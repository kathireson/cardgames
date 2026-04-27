package leaderboard

import (
	"encoding/json"
	"net/http"

	"cardgames/internal/game"
)

// Handler provides leaderboard HTTP endpoints.
type Handler struct {
	store    *Store
	registry *game.Registry
}

// NewHandler creates a new leaderboard handler.
func NewHandler(store *Store, registry *game.Registry) *Handler {
	return &Handler{store: store, registry: registry}
}

// GetLeaderboard handles GET /api/leaderboard/{gameType}
func (h *Handler) GetLeaderboard(w http.ResponseWriter, r *http.Request) {
	gameType := r.PathValue("gameType")
	if gameType == "" {
		http.Error(w, `{"error":"gameType is required"}`, http.StatusBadRequest)
		return
	}

	engine, err := h.registry.Get(gameType)
	if err != nil {
		http.Error(w, `{"error":"unknown game type"}`, http.StatusNotFound)
		return
	}

	entries, err := h.store.GetTopN(gameType, engine.RankingStrategy(), 50)
	if err != nil {
		http.Error(w, `{"error":"internal server error"}`, http.StatusInternalServerError)
		return
	}

	if entries == nil {
		entries = []Entry{}
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"game_type":        gameType,
		"ranking_strategy": engine.RankingStrategy(),
		"entries":          entries,
	})
}
