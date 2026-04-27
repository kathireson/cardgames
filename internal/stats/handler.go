package stats

import (
	"encoding/json"
	"net/http"
	"strconv"

	"cardgames/internal/auth"
	"cardgames/internal/room"
	"cardgames/internal/ws"
)

// Handler provides the admin stats endpoint.
type Handler struct {
	store     *Store
	roomMgr   *room.Manager
	hub       *ws.Hub
	authStore *auth.Store
}

// NewHandler creates a new stats handler.
func NewHandler(store *Store, roomMgr *room.Manager, hub *ws.Hub, authStore *auth.Store) *Handler {
	return &Handler{store: store, roomMgr: roomMgr, hub: hub, authStore: authStore}
}

// ListUsersResponse contains paginated user list data.
type ListUsersResponse struct {
	Users       []*auth.User `json:"users"`
	Total       int          `json:"total"`
	TotalPages  int          `json:"total_pages"`
	Offset      int          `json:"offset"`
	Limit       int          `json:"limit"`
	HasNext     bool         `json:"has_next"`
	HasPrev     bool         `json:"has_prev"`
}

// GetUserList handles GET /api/users with pagination parameters.
func (h *Handler) GetUserList(w http.ResponseWriter, r *http.Request) {
	// Get pagination parameters
	offset, _ := parseInt(r.URL.Query().Get("offset"), 0)
	limit, _ := parseInt(r.URL.Query().Get("limit"), 20)

	users, err := h.authStore.ListUsers(offset, limit)
	if err != nil {
		http.Error(w, `{"error":"failed to list users"}`, http.StatusInternalServerError)
		return
	}

	total, _ := h.authStore.CountUsers()
	totalPages, _ := h.authStore.TotalPages(limit)
	// If total is 0, set to 1 to avoid division by zero
	if total == 0 {
		totalPages = 1
	}

	hasNext := offset+limit < total
	hasPrev := offset > 0

	response := ListUsersResponse{
		Users:      users,
		Total:      total,
		TotalPages: totalPages,
		Offset:     offset,
		Limit:      limit,
		HasNext:    hasNext,
		HasPrev:    hasPrev,
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(response)
}

func parseInt(str string, defaultVal int) (int, error) {
	if str == "" {
		return defaultVal, nil
	}
	val, err := parseIntStr(str)
	return val, err
}

func parseIntStr(s string) (int, error) {
	val, err := strconv.Atoi(s)
	return val, err
}

// Stats handles GET /api/stats
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	rooms := h.roomMgr.ListRooms("")
	totalUsers, _ := h.authStore.CountUsers()
	onlineUsers := h.hub.OnlineUsers()
	completedToday, _ := h.store.CompletedGamesToday()
	totalCompleted, _ := h.store.TotalCompletedGames()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"active_rooms":         len(rooms),
		"rooms":                rooms,
		"total_registered_users": totalUsers,
		"online_users":         len(onlineUsers),
		"online_usernames":     onlineUsers,
		"completed_games_today": completedToday,
		"total_completed_games": totalCompleted,
	})
}
