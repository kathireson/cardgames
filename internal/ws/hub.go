package ws

import (
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"cardgames/internal/auth"
	"cardgames/internal/game"
	"cardgames/internal/room"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     func(r *http.Request) bool { return true },
}

type Client struct {
	Username string
	conn     *websocket.Conn
	hub      *Hub
	send     chan []byte
}

type Hub struct {
	mu       sync.RWMutex
	clients  map[string]*Client
	roomMgr  *room.Manager
	registry *game.Registry
	jwtMgr   *auth.JWTManager
}

type Message struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload,omitempty"`
}

type IncomingMessage struct {
	Type    string                 `json:"type"`
	Payload map[string]interface{} `json:"payload,omitempty"`
}

func NewHub(roomMgr *room.Manager, registry *game.Registry, jwtMgr *auth.JWTManager) *Hub {
	return &Hub{
		clients:  make(map[string]*Client),
		roomMgr:  roomMgr,
		registry: registry,
		jwtMgr:   jwtMgr,
	}
}

func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie("token")
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	username, err := h.jwtMgr.ValidateToken(cookie.Value)
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("ERROR ws upgrade: %v", err)
		return
	}

	client := &Client{Username: username, conn: conn, hub: h, send: make(chan []byte, 256)}

	h.mu.Lock()
	if old, ok := h.clients[username]; ok {
		old.conn.Close()
	}
	h.clients[username] = client
	h.mu.Unlock()

	log.Printf("WS connected: %s", username)

	// Session recovery
	if roomID, ok := h.roomMgr.GetPlayerRoom(username); ok {
		h.sendRoomState(username, roomID)
	}

	go client.writePump()
	go client.readPump()
}

func (h *Hub) sendRoomState(username, roomID string) {
	rm, ok := h.roomMgr.GetRoom(roomID)
	if !ok {
		return
	}
	if rm.Status == "waiting" {
		h.sendToUser(username, Message{Type: "room_update", Payload: map[string]interface{}{
			"room_id": rm.ID, "players": rm.Players, "phase": rm.Status, "game_type": rm.GameType,
		}})
		return
	}
	if rm.Status == "playing" && rm.GameState != nil {
		engine, err := h.registry.Get(rm.GameType)
		if err != nil {
			return
		}
		h.sendToUser(username, Message{Type: "game_state", Payload: engine.PlayerView(rm.GameState, username)})
	}
}

func (h *Hub) BroadcastRoomUpdate(rm *room.Room) {
	msg := Message{Type: "room_update", Payload: map[string]interface{}{
		"room_id": rm.ID, "players": rm.Players, "phase": rm.Status, "game_type": rm.GameType,
	}}
	for _, p := range rm.Players {
		h.sendToUser(p, msg)
	}
}

func (h *Hub) BroadcastGameState(rm *room.Room) {
	if rm.GameState == nil {
		return
	}
	engine, err := h.registry.Get(rm.GameType)
	if err != nil {
		return
	}
	for _, p := range rm.Players {
		h.sendToUser(p, Message{Type: "game_state", Payload: engine.PlayerView(rm.GameState, p)})
	}
}

func (h *Hub) BroadcastEvent(rm *room.Room, event game.Event) {
	msg := Message{Type: event.Type, Payload: event.Payload}
	if event.Target != "" {
		h.sendToUser(event.Target, msg)
		return
	}
	for _, p := range rm.Players {
		h.sendToUser(p, msg)
	}
}

func (h *Hub) SendError(username, errMsg string) {
	h.sendToUser(username, Message{Type: "error", Payload: map[string]string{"message": errMsg}})
}

func (h *Hub) sendToUser(username string, msg Message) {
	h.mu.RLock()
	client, ok := h.clients[username]
	h.mu.RUnlock()
	if !ok {
		return
	}
	data, err := json.Marshal(msg)
	if err != nil {
		return
	}
	select {
	case client.send <- data:
	default:
		log.Printf("WARN: dropping message for %s", username)
	}
}

func (h *Hub) RemoveClient(username string) {
	h.mu.Lock()
	delete(h.clients, username)
	h.mu.Unlock()
}

func (h *Hub) OnlineUsers() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	users := make([]string, 0, len(h.clients))
	for u := range h.clients {
		users = append(users, u)
	}
	return users
}

func (c *Client) readPump() {
	defer func() {
		c.hub.RemoveClient(c.Username)
		c.conn.Close()
		log.Printf("WS disconnected: %s", c.Username)
		if roomID, ok := c.hub.roomMgr.GetPlayerRoom(c.Username); ok {
			if rm, ok := c.hub.roomMgr.GetRoom(roomID); ok {
				c.hub.BroadcastEvent(rm, game.Event{
					Type: "player_disconnected", Payload: map[string]string{"username": c.Username},
				})
			}
		}
	}()
	c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
	c.conn.SetPongHandler(func(string) error {
		c.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		return nil
	})
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			if websocket.IsUnexpectedCloseError(err, websocket.CloseGoingAway, websocket.CloseNormalClosure) {
				log.Printf("WS read error for %s: %v", c.Username, err)
			}
			return
		}
		var msg IncomingMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			c.hub.SendError(c.Username, "invalid message format")
			continue
		}
		c.hub.handleMessage(c.Username, msg)
	}
}

func (c *Client) writePump() {
	ticker := time.NewTicker(30 * time.Second)
	defer func() { ticker.Stop(); c.conn.Close() }()
	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if !ok {
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
		}
	}
}

func (h *Hub) handleMessage(username string, msg IncomingMessage) {
	roomID, inRoom := h.roomMgr.GetPlayerRoom(username)

	switch msg.Type {
	case "create_room":
		gameType, _ := msg.Payload["game_type"].(string)
		if gameType == "" {
			h.SendError(username, "game_type is required")
			return
		}
		rm, err := h.roomMgr.CreateRoom(gameType, username)
		if err != nil {
			h.SendError(username, err.Error())
			return
		}
		h.BroadcastRoomUpdate(rm)

	case "join_room":
		rid, _ := msg.Payload["room_id"].(string)
		if rid == "" {
			h.SendError(username, "room_id is required")
			return
		}
		rm, err := h.roomMgr.JoinRoom(rid, username)
		if err != nil {
			h.SendError(username, err.Error())
			return
		}
		h.BroadcastRoomUpdate(rm)

	case "leave_room":
		if !inRoom {
			return
		}
		rm, _ := h.roomMgr.GetRoom(roomID)
		h.roomMgr.LeaveRoom(username)
		if rm != nil {
			h.BroadcastRoomUpdate(rm)
		}

	case "quit_game":
		if !inRoom {
			return
		}
		rm, ok := h.roomMgr.GetRoom(roomID)
		if !ok {
			return
		}
		// Broadcast quit event to all players before ending the room
		h.BroadcastEvent(rm, game.Event{
			Type: "game_quit",
			Payload: map[string]string{"username": username},
		})
		h.roomMgr.EndRoom(roomID)

	case "start_game":
		if !inRoom {
			h.SendError(username, "not in a room")
			return
		}
		rm, err := h.roomMgr.StartGame(roomID, username)
		if err != nil {
			h.SendError(username, err.Error())
			return
		}
		h.BroadcastGameState(rm)

	default:
		if !inRoom {
			h.SendError(username, "not in a room")
			return
		}
		action := game.Action{Type: msg.Type, Payload: msg.Payload}
		rm, events, err := h.roomMgr.HandleAction(roomID, username, action)
		if err != nil {
			h.SendError(username, err.Error())
			return
		}
		for _, event := range events {
			h.BroadcastEvent(rm, event)
		}
		h.BroadcastGameState(rm)
	}
}
