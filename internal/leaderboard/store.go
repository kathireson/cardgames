package leaderboard

import (
	"encoding/json"
	"fmt"
	"sort"

	bolt "go.etcd.io/bbolt"
)

// Entry represents a player's leaderboard record for a game type.
type Entry struct {
	Username          string `json:"username"`
	Wins              int    `json:"wins"`
	Losses            int    `json:"losses"`
	TotalPenaltyPoints int   `json:"total_penalty_points"`
	TotalScorePoints  int    `json:"total_score_points"`
	GamesPlayed       int    `json:"games_played"`
}

// Store handles leaderboard persistence.
type Store struct {
	db *bolt.DB
}

// NewStore creates a new leaderboard store.
func NewStore(db *bolt.DB) *Store {
	return &Store{db: db}
}

// InitGame initializes the store for a specific game type, creating the bucket if needed.
func (s *Store) InitGame(gameType string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucketName(gameType))
		return err
	})
}

func bucketName(gameType string) []byte {
	return []byte("leaderboard:" + gameType)
}

// EnsureBucket creates the leaderboard bucket for a game type.
func (s *Store) EnsureBucket(gameType string) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(bucketName(gameType))
		return err
	})
}

// UpdateEntry updates a player's leaderboard entry after a game.
func (s *Store) UpdateEntry(gameType string, username string, won bool, penaltyPoints int, scorePoints int) error {
	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketName(gameType))
		if b == nil {
			var err error
			b, err = tx.CreateBucketIfNotExists(bucketName(gameType))
			if err != nil {
				return err
			}
		}

		var entry Entry
		data := b.Get([]byte(username))
		if data != nil {
			if err := json.Unmarshal(data, &entry); err != nil {
				return err
			}
		}

		entry.Username = username
		entry.GamesPlayed++
		if won {
			entry.Wins++
		} else {
			entry.Losses++
		}
		entry.TotalPenaltyPoints += penaltyPoints
		entry.TotalScorePoints += scorePoints

		newData, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		return b.Put([]byte(username), newData)
	})
}

// GetTopN returns the top N players for a game type, sorted by ranking strategy.
func (s *Store) GetTopN(gameType, rankingStrategy string, n int) ([]Entry, error) {
	var entries []Entry
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(bucketName(gameType))
		if b == nil {
			return nil
		}
		return b.ForEach(func(k, v []byte) error {
			var e Entry
			if err := json.Unmarshal(v, &e); err != nil {
				return nil // skip bad records
			}
			entries = append(entries, e)
			return nil
		})
	})
	if err != nil {
		return nil, fmt.Errorf("reading leaderboard: %w", err)
	}

	// Sort based on ranking strategy
	switch rankingStrategy {
	case "least_penalty":
		sort.Slice(entries, func(i, j int) bool {
			if entries[i].GamesPlayed == 0 {
				return false
			}
			if entries[j].GamesPlayed == 0 {
				return true
			}
			// Lower penalty per game is better
			avgI := float64(entries[i].TotalPenaltyPoints) / float64(entries[i].GamesPlayed)
			avgJ := float64(entries[j].TotalPenaltyPoints) / float64(entries[j].GamesPlayed)
			return avgI < avgJ
		})
	case "most_wins":
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Wins > entries[j].Wins
		})
	case "most_points":
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].TotalScorePoints > entries[j].TotalScorePoints
		})
	default:
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].Wins > entries[j].Wins
		})
	}

	if n > 0 && len(entries) > n {
		entries = entries[:n]
	}
	return entries, nil
}
