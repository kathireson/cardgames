package room

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"cardgames/internal/game"
	"cardgames/internal/leaderboard"
)

// Manager handles room lifecycle — creation, joining, leaving, and game actions.
type Manager struct {
	mu       sync.RWMutex
	rooms    map[string]*Room
	// playerRoom maps username -> roomID for quick lookups (session recovery)
	playerRoom map[string]string
	store      *Store
	registry   *game.Registry
}

// NewManager creates a new room manager.
func NewManager(store *Store, registry *game.Registry) *Manager {
	return &Manager{
		rooms:      make(map[string]*Room),
		playerRoom: make(map[string]string),
		store:      store,
		registry:   registry,
	}
}

// generateRoomID creates a random 5-character uppercase room code.
func generateRoomID() string {
	b := make([]byte, 3)
	rand.Read(b)
	return strings.ToUpper(hex.EncodeToString(b))[:5]
}

// CreateRoom creates a new room for the given game type.
func (m *Manager) CreateRoom(gameType, creator string) (*Room, error) {
	_, err := m.registry.Get(gameType)
	if err != nil {
		return nil, err
	}

	// Check if player is already in a room
	m.mu.RLock()
	if existingRoom, ok := m.playerRoom[creator]; ok {
		m.mu.RUnlock()
		return nil, fmt.Errorf("already in room %s", existingRoom)
	}
	m.mu.RUnlock()

	roomID := generateRoomID()

	room := &Room{
		ID:           roomID,
		GameType:     gameType,
		Status:       "waiting",
		Players:      []string{creator},
		CreatedAt:    time.Now().UTC(),
		LastActivity: time.Now().UTC(),
	}

	// Get engine and leaderboard store before saving
	engine, err := m.registry.Get(gameType)
	if err == nil {
		room.GameEngine = engine
		// Create a store instance for this game type (reuse the same DB)
		room.LeaderboardStore = leaderboard.NewStore(m.store.DB())
	}

	m.mu.Lock()
	m.rooms[roomID] = room
	m.playerRoom[creator] = roomID
	m.mu.Unlock()

	// Persist
	if err := m.store.Save(room, nil); err != nil {
		log.Printf("WARN: failed to persist room %s: %v", roomID, err)
	}

	return room, nil
}

// JoinRoom adds a player to an existing room.
func (m *Manager) JoinRoom(roomID, username string) (*Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	// Check if player is already in a room
	if existingRoom, ok := m.playerRoom[username]; ok {
		if existingRoom == roomID {
			// Already in this room (reconnecting)
			return m.rooms[roomID], nil
		}
		return nil, fmt.Errorf("already in room %s", existingRoom)
	}

	room, ok := m.rooms[roomID]
	if !ok {
		return nil, fmt.Errorf("room not found: %s", roomID)
	}

	if room.Status != "waiting" {
		// Allow reconnection if player was in this room
		for _, p := range room.Players {
			if p == username {
				m.playerRoom[username] = roomID
				return room, nil
			}
		}
		return nil, fmt.Errorf("game already in progress")
	}

	engine, err := m.registry.Get(room.GameType)
	if err != nil {
		return nil, err
	}
	if len(room.Players) >= engine.MaxPlayers() {
		return nil, fmt.Errorf("room is full")
	}

	room.Players = append(room.Players, username)
	room.LastActivity = time.Now().UTC()
	m.playerRoom[username] = roomID

	// Set engine and leaderboard store for this room
	room.GameEngine = engine
	room.LeaderboardStore = leaderboard.NewStore(m.store.DB())

	if err := m.store.Save(room, nil); err != nil {
		log.Printf("WARN: failed to persist room %s: %v", roomID, err)
	}

	return room, nil
}

// LeaveRoom removes a player from a room.
func (m *Manager) LeaveRoom(username string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	roomID, ok := m.playerRoom[username]
	if !ok {
		return
	}

	room, ok := m.rooms[roomID]
	if !ok {
		delete(m.playerRoom, username)
		return
	}

	// Remove player from list
	for i, p := range room.Players {
		if p == username {
			room.Players = append(room.Players[:i], room.Players[i+1:]...)
			break
		}
	}
	delete(m.playerRoom, username)

	// Delete room if empty
	if len(room.Players) == 0 {
		delete(m.rooms, roomID)
		m.store.Delete(roomID)
	}
}

// GetRoom returns a room by ID.
func (m *Manager) GetRoom(roomID string) (*Room, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	room, ok := m.rooms[roomID]
	return room, ok
}

// GetPlayerRoom returns the room ID a player is currently in.
func (m *Manager) GetPlayerRoom(username string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	roomID, ok := m.playerRoom[username]
	return roomID, ok
}

// ListRooms returns all rooms, optionally filtered by game type.
func (m *Manager) ListRooms(gameType string) []RoomInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var infos []RoomInfo
	for _, room := range m.rooms {
		if gameType != "" && room.GameType != gameType {
			continue
		}

		maxPlayers := 0
		engine, err := m.registry.Get(room.GameType)
		if err == nil {
			maxPlayers = engine.MaxPlayers()
		}

		infos = append(infos, RoomInfo{
			ID:         room.ID,
			GameType:   room.GameType,
			Status:     room.Status,
			Players:    room.Players,
			MaxPlayers: maxPlayers,
		})
	}
	return infos
}

// ListAllRooms returns all rooms (for admin/cleanup).
func (m *Manager) ListAllRooms() []*Room {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rooms := make([]*Room, 0, len(m.rooms))
	for _, room := range m.rooms {
		rooms = append(rooms, room)
	}
	return rooms
}

// StartGame initializes the game in a room.
func (m *Manager) StartGame(roomID, username string) (*Room, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	room, ok := m.rooms[roomID]
	if !ok {
		return nil, fmt.Errorf("room not found")
	}

	// Verify player is in the room
	inRoom := false
	for _, p := range room.Players {
		if p == username {
			inRoom = true
			break
		}
	}
	if !inRoom {
		return nil, fmt.Errorf("not in this room")
	}

	if room.Status != "waiting" {
		return nil, fmt.Errorf("game already started")
	}

	engine, err := m.registry.Get(room.GameType)
	if err != nil {
		return nil, err
	}

	if len(room.Players) < engine.MinPlayers() {
		return nil, fmt.Errorf("need at least %d players", engine.MinPlayers())
	}

	state, err := engine.InitGame(room.Players)
	if err != nil {
		return nil, fmt.Errorf("initializing game: %w", err)
	}

	room.GameState = state
	room.Status = "playing"
	room.LastActivity = time.Now().UTC()

	// Persist game state
	stateBytes, err := engine.MarshalState(state)
	if err != nil {
		log.Printf("WARN: failed to marshal game state: %v", err)
	}
	if err := m.store.Save(room, stateBytes); err != nil {
		log.Printf("WARN: failed to persist room %s: %v", roomID, err)
	}

	return room, nil
}

// HandleAction processes a game action for a player.
func (m *Manager) HandleAction(roomID, username string, action game.Action) (*Room, []game.Event, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	room, ok := m.rooms[roomID]
	if !ok {
		return nil, nil, fmt.Errorf("room not found")
	}

	if room.Status != "playing" {
		return nil, nil, fmt.Errorf("game is not in progress")
	}

	engine, err := m.registry.Get(room.GameType)
	if err != nil {
		return nil, nil, err
	}

	newState, events, err := engine.HandleAction(room.GameState, username, action)
	if err != nil {
		return nil, nil, err
	}

	// Update leaderboard based on events
	for _, event := range events {
		if event.Type == "round_over" || event.Type == "game_ended_single_player" {
			payloadBytes, _ := json.Marshal(event.Payload)
			var payloadData struct {
				Winner string `json:"winner"`
				Scores []struct {
					Name   string `json:"name"`
					Points int    `json:"points"`
				} `json:"scores"`
			}
			if err := json.Unmarshal(payloadBytes, &payloadData); err == nil {
				for _, s := range payloadData.Scores {
					won := (s.Name == payloadData.Winner)
					var penalty, score int
					if !won {
						penalty = s.Points
					} else {
						score = s.Points
					}
					// Record stats in the leaderboard store
					_ = room.LeaderboardStore.UpdateEntry(room.GameType, s.Name, won, penalty, score)
				}
			}
		}
	}

	room.GameState = newState
	room.LastActivity = time.Now().UTC()

	// Persist updated state
	stateBytes, marshalErr := engine.MarshalState(newState)
	if marshalErr != nil {
		log.Printf("WARN: failed to marshal game state: %v", marshalErr)
	}
	if err := m.store.Save(room, stateBytes); err != nil {
		log.Printf("WARN: failed to persist room %s: %v", roomID, err)
	}

	return room, events, nil
}

// EndRoom marks a room as ended and cleans up.
func (m *Manager) EndRoom(roomID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	room, ok := m.rooms[roomID]
	if !ok {
		return
	}

	room.Status = "ended"

	// Remove player mappings
	for _, p := range room.Players {
		delete(m.playerRoom, p)
	}

	delete(m.rooms, roomID)
	m.store.Delete(roomID)
}

// DeleteRoom removes a room (for cleanup).
func (m *Manager) DeleteRoom(roomID string) {
	m.EndRoom(roomID)
}

// TouchRoom updates the last activity timestamp.
func (m *Manager) TouchRoom(roomID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if room, ok := m.rooms[roomID]; ok {
		room.LastActivity = time.Now().UTC()
	}
}

// OnlinePlayerCount returns the number of players currently in rooms.
func (m *Manager) OnlinePlayerCount() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.playerRoom)
}
