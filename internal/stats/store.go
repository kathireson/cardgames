package stats

import (
	"encoding/json"
	"fmt"
	"time"

	bolt "go.etcd.io/bbolt"
)

var historyBucket = []byte("game_history")

// GameRecord stores completed/aborted game info.
type GameRecord struct {
	RoomID    string            `json:"room_id"`
	GameType  string            `json:"game_type"`
	Status    string            `json:"status"` // "completed" | "aborted"
	Players   []string          `json:"players"`
	Winner    string            `json:"winner,omitempty"`
	Scores    map[string]int    `json:"scores,omitempty"`
	StartedAt time.Time         `json:"started_at"`
	EndedAt   time.Time         `json:"ended_at"`
}

// Store handles game history persistence.
type Store struct {
	db *bolt.DB
}

// NewStore creates a new stats store.
func NewStore(db *bolt.DB) (*Store, error) {
	err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(historyBucket)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("creating game_history bucket: %w", err)
	}
	return &Store{db: db}, nil
}

// RecordGame saves a completed or aborted game record.
func (s *Store) RecordGame(record *GameRecord) error {
	key := fmt.Sprintf("%s-%d", record.RoomID, record.EndedAt.UnixMilli())
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(historyBucket)
		data, err := json.Marshal(record)
		if err != nil {
			return err
		}
		return b.Put([]byte(key), data)
	})
}

// CompletedGamesToday returns count of games completed today.
func (s *Store) CompletedGamesToday() (int, error) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	count := 0
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(historyBucket)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var rec GameRecord
			if err := json.Unmarshal(v, &rec); err != nil {
				return nil // skip bad records
			}
			if rec.Status == "completed" && rec.EndedAt.After(today) {
				count++
			}
			return nil
		})
	})
	return count, err
}

// TotalCompletedGames returns total count of completed games.
func (s *Store) TotalCompletedGames() (int, error) {
	count := 0
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(historyBucket)
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var rec GameRecord
			if err := json.Unmarshal(v, &rec); err != nil {
				return nil
			}
			if rec.Status == "completed" {
				count++
			}
			return nil
		})
	})
	return count, err
}
