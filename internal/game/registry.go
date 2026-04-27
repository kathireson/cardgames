package game

import (
	"fmt"
	"sync"
)

// Registry holds all registered game engines.
type Registry struct {
	mu      sync.RWMutex
	engines map[string]GameEngine
}

// NewRegistry creates a new empty game registry.
func NewRegistry() *Registry {
	return &Registry{
		engines: make(map[string]GameEngine),
	}
}

// Register adds a game engine to the registry.
func (r *Registry) Register(engine GameEngine) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.engines[engine.Type()] = engine
}

// Get retrieves a game engine by type name.
func (r *Registry) Get(gameType string) (GameEngine, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	engine, ok := r.engines[gameType]
	if !ok {
		return nil, fmt.Errorf("unknown game type: %s", gameType)
	}
	return engine, nil
}

// List returns all registered game type names.
func (r *Registry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]string, 0, len(r.engines))
	for t := range r.engines {
		types = append(types, t)
	}
	return types
}

// GameInfo returns metadata for all registered games.
type GameInfo struct {
	Type       string `json:"type"`
	MinPlayers int    `json:"min_players"`
	MaxPlayers int    `json:"max_players"`
}

func (r *Registry) ListInfo() []GameInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	info := make([]GameInfo, 0, len(r.engines))
	for _, e := range r.engines {
		info = append(info, GameInfo{
			Type:       e.Type(),
			MinPlayers: e.MinPlayers(),
			MaxPlayers: e.MaxPlayers(),
		})
	}
	return info
}
