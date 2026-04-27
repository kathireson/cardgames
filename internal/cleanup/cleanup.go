package cleanup

import (
	"context"
	"fmt"
	"log"
	"time"

	bolt "go.etcd.io/bbolt"

	"cardgames/internal/room"
	"cardgames/internal/stats"
)

// Cleaner periodically removes idle rooms.
type Cleaner struct {
	interval    time.Duration
	idleTimeout time.Duration
	roomMgr     *room.Manager
	statsStore  *stats.Store
}

// NewCleaner creates a new idle room cleaner.
func NewCleaner(interval, idleTimeout time.Duration, roomMgr *room.Manager, statsStore *stats.Store) *Cleaner {
	return &Cleaner{
		interval:    interval,
		idleTimeout: idleTimeout,
		roomMgr:     roomMgr,
		statsStore:  statsStore,
	}
}

// Run starts the cleanup loop. It blocks until ctx is cancelled.
func (c *Cleaner) Run(ctx context.Context) {
	ticker := time.NewTicker(c.interval)
	defer ticker.Stop()
	log.Printf("Cleanup goroutine started (interval=%s, idle_timeout=%s)", c.interval, c.idleTimeout)
	for {
		select {
		case <-ticker.C:
			c.reapIdleRooms()
		case <-ctx.Done():
			log.Println("Cleanup goroutine stopped")
			return
		}
	}
}

func (c *Cleaner) reapIdleRooms() {
	now := time.Now()
	for _, rm := range c.roomMgr.ListAllRooms() {
		if now.Sub(rm.LastActivity) > c.idleTimeout {
			log.Printf("Reaping idle room %s (game=%s, status=%s, idle=%s)",
				rm.ID, rm.GameType, rm.Status, now.Sub(rm.LastActivity))

			if rm.Status == "playing" {
				c.statsStore.RecordGame(&stats.GameRecord{
					RoomID:   rm.ID,
					GameType: rm.GameType,
					Status:   "aborted",
					Players:  rm.Players,
					EndedAt:  now,
				})
			}
			c.roomMgr.DeleteRoom(rm.ID)
		}
	}
}

// WipeDatabase wipes all data from the database by emptying all buckets.
func WipeDatabase(db *bolt.DB) error {
	if db == nil {
		return fmt.Errorf("database is required")
	}

	return db.Update(func(tx *bolt.Tx) error {
		var buckets []string
		err := tx.ForEach(func(name []byte, _ *bolt.Bucket) error {
			buckets = append(buckets, string(name))
			return nil
		})
		if err != nil {
			return fmt.Errorf("iterating buckets: %w", err)
		}

		for _, name := range buckets {
			if err := tx.DeleteBucket([]byte(name)); err != nil {
				return fmt.Errorf("deleting bucket %s: %w", name, err)
			}
		}

		for _, name := range buckets {
			if _, err := tx.CreateBucket([]byte(name)); err != nil {
				return fmt.Errorf("recreating bucket %s: %w", name, err)
			}
		}

		return nil
	})
}

	