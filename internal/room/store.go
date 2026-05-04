package room

import (
	"encoding/json"
	"fmt"

	bolt "go.etcd.io/bbolt"
)

var roomsBucket = []byte("rooms")

// Store handles room persistence in bbolt.
type Store struct {
	db *bolt.DB
}

// DB returns the underlying bolt.DB instance.
func (s *Store) DB() *bolt.DB {
	return s.db
}

// NewStore creates a new room store and ensures the rooms bucket exists.
func NewStore(db *bolt.DB) (*Store, error) {
	err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(roomsBucket)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("creating rooms bucket: %w", err)
	}
	return &Store{db: db}, nil
}

// RoomRecord is the serialized form of a room for bbolt.
type RoomRecord struct {
	ID           string   `json:"id"`
	GameType     string   `json:"game_type"`
	Status       string   `json:"status"`
	Players      []string `json:"players"`
	CreatedAt    string   `json:"created_at"`
	LastActivity string   `json:"last_activity"`
	GameStateRaw json.RawMessage `json:"game_state"`
}

// Save persists a room and its serialized game state.
func (s *Store) Save(room *Room, gameStateBytes []byte) error {
	record := RoomRecord{
		ID:           room.ID,
		GameType:     room.GameType,
		Status:       room.Status,
		Players:      room.Players,
		CreatedAt:    room.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		LastActivity: room.LastActivity.Format("2006-01-02T15:04:05Z07:00"),
		GameStateRaw: gameStateBytes,
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(roomsBucket)
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		return b.Put([]byte(room.ID), data)
	})
}

// Load retrieves a room record by ID.
func (s *Store) Load(roomID string) (*RoomRecord, error) {
	var record RoomRecord
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(roomsBucket)
		if b == nil {
			return fmt.Errorf("room not found: %s", roomID)
		}
		data := b.Get([]byte(roomID))
		if data == nil {
			return fmt.Errorf("room not found: %s", roomID)
		}
		return json.Unmarshal(data, &record)
	})
	if err != nil {
		return nil, err
	}
	return &record, nil
}

// Delete removes a room from the store.
func (s *Store) Delete(roomID string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(roomsBucket)
		return b.Delete([]byte(roomID))
	})
}

// ListAll returns all room records.
func (s *Store) ListAll() ([]*RoomRecord, error) {
	var records []*RoomRecord
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(roomsBucket)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var record RoomRecord
			if err := json.Unmarshal(v, &record); err != nil {
				return err
			}
			records = append(records, &record)
			return nil
		})
	})
	return records, err
}
