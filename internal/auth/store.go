package auth

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	bolt "go.etcd.io/bbolt"
	"golang.org/x/crypto/bcrypt"
)

var usersBucket = []byte("users")

// User represents a stored user record.
type User struct {
	Username     string    `json:"username"`
	PasswordHash string    `json:"password_hash"`
	CreatedAt    time.Time `json:"created_at"`
}

// Store handles user persistence in bbolt.
type Store struct {
	db *bolt.DB
}

// NewStore creates a new auth store and ensures the users bucket exists.
func NewStore(db *bolt.DB) (*Store, error) {
	err := db.Update(func(tx *bolt.Tx) error {
		_, err := tx.CreateBucketIfNotExists(usersBucket)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("creating users bucket: %w", err)
	}
	return &Store{db: db}, nil
}

// CreateUser creates a new user with the given username and password.
func (s *Store) CreateUser(username, password string, bcryptCost int) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptCost)
	if err != nil {
		return fmt.Errorf("hashing password: %w", err)
	}

	user := User{
		Username:     username,
		PasswordHash: string(hash),
		CreatedAt:    time.Now().UTC(),
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b := tx.Bucket(usersBucket)
		existing := b.Get([]byte(username))
		if existing != nil {
			return fmt.Errorf("username already exists")
		}

		data, err := json.Marshal(user)
		if err != nil {
			return err
		}
		return b.Put([]byte(username), data)
	})
}

// Authenticate verifies a username/password combination.
// Returns the user on success, or an error on failure.
func (s *Store) Authenticate(username, password string) (*User, error) {
	var user User
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(usersBucket)
		if b == nil {
			return fmt.Errorf("invalid credentials")
		}
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("invalid credentials")
		}
		return json.Unmarshal(data, &user)
	})
	if err != nil {
		return nil, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, fmt.Errorf("invalid credentials")
	}

	return &user, nil
}

// GetUser retrieves a user by username.
func (s *Store) GetUser(username string) (*User, error) {
	var user User
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(usersBucket)
		if b == nil {
			return fmt.Errorf("user not found")
		}
		data := b.Get([]byte(username))
		if data == nil {
			return fmt.Errorf("user not found")
		}
		return json.Unmarshal(data, &user)
	})
	if err != nil {
		return nil, err
	}
	return &user, nil
}

// CountUsers returns the total number of registered users.
func (s *Store) CountUsers() (int, error) {
	count := 0
	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(usersBucket)
		if b != nil {
			count = b.Stats().KeyN
		}
		return nil
	})
	return count, err
}

// ListUsers returns a paginated list of users.
// offset: number of users to skip
// limit: maximum number of users to return (default 20)
func (s *Store) ListUsers(offset, limit int) ([]*User, error) {
	var users []*User

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(usersBucket)
		if b == nil {
			return nil
		}

		// Get all key-value pairs as a cursor and collect them
		c := b.Cursor()
		var keys [][]byte

		// Iterate through all keys
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			keys = append(keys, k)
		}

		// Sort keys alphabetically
		sort.Slice(keys, func(i, j int) bool {
			return string(keys[i]) < string(keys[j])
		})

		// Apply pagination
		if len(keys) > offset {
			keys = keys[offset:]
		}
		if len(keys) > limit {
			keys = keys[:limit]
		}

		// Fetch user data for each key
		for _, key := range keys {
			data := b.Get(key)
			if data != nil {
				user := &User{}
				json.Unmarshal(data, user)
				users = append(users, user)
			}
		}
		return nil
	})
	return users, err
}

// TotalPages calculates the total number of pages for pagination.
func (s *Store) TotalUsers(limit int) (int, error) {
	total, err := s.CountUsers()
	if err != nil {
		return 0, err
	}
	return (total + limit - 1) / limit, nil // Ceiling division
}

// TotalPages calculates the total number of pages for pagination.
func (s *Store) TotalPages(limit int) (int, error) {
	total, err := s.CountUsers()
	if err != nil {
		return 0, err
	}
	if total == 0 {
		return 1, nil
	}
	return (total + limit - 1) / limit, nil // Ceiling division
}
