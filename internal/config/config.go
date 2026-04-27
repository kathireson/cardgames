package config

import (
	"fmt"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config holds the entire application configuration.
type Config struct {
	Server   ServerConfig              `yaml:"server"`
	TLS      TLSConfig                 `yaml:"tls"`
	Auth     AuthConfig                `yaml:"auth"`
	Admin    AdminConfig               `yaml:"admin"`
	Database DatabaseConfig            `yaml:"database"`
	Rooms    RoomsConfig               `yaml:"rooms"`
	Games    map[string]GameTypeConfig `yaml:"games"`
}

type ServerConfig struct {
	Host         string        `yaml:"host"`
	Port         int           `yaml:"port"`
	ReadTimeout  time.Duration `yaml:"read_timeout"`
	WriteTimeout time.Duration `yaml:"write_timeout"`
}

type TLSConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
}

type AuthConfig struct {
	JWTSecret   string        `yaml:"-"` // loaded from env var, never from YAML
	TokenExpiry time.Duration `yaml:"token_expiry"`
	BcryptCost  int           `yaml:"bcrypt_cost"`
}

type AdminConfig struct {
	Usernames []string `yaml:"usernames"`
}

type DatabaseConfig struct {
	Path string `yaml:"path"`
}

type RoomsConfig struct {
	IdleTimeout     time.Duration `yaml:"idle_timeout"`
	CleanupInterval time.Duration `yaml:"cleanup_interval"`
	MaxRooms        int           `yaml:"max_rooms"`
}

type GameTypeConfig struct {
	MinPlayers         int    `yaml:"min_players"`
	MaxPlayers         int    `yaml:"max_players"`
	CardsPerHand       int    `yaml:"cards_per_hand"`
	LeaderboardRanking string `yaml:"leaderboard_ranking"`
}

// Load reads configuration from a YAML file and environment variables.
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}

	cfg := &Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("parsing config file: %w", err)
	}

	// Load JWT secret from environment variable — never from config file
	cfg.Auth.JWTSecret = os.Getenv("CARDGAMES_JWT_SECRET")
	if cfg.Auth.JWTSecret == "" {
		return nil, fmt.Errorf("CARDGAMES_JWT_SECRET env var is required")
	}

	// Apply defaults
	if cfg.Server.Port == 0 {
		cfg.Server.Port = 8443
	}
	if cfg.Server.ReadTimeout == 0 {
		cfg.Server.ReadTimeout = 15 * time.Second
	}
	if cfg.Server.WriteTimeout == 0 {
		cfg.Server.WriteTimeout = 15 * time.Second
	}
	if cfg.Auth.TokenExpiry == 0 {
		cfg.Auth.TokenExpiry = 24 * time.Hour
	}
	if cfg.Auth.BcryptCost == 0 {
		cfg.Auth.BcryptCost = 12
	}
	if cfg.Rooms.IdleTimeout == 0 {
		cfg.Rooms.IdleTimeout = 30 * time.Minute
	}
	if cfg.Rooms.CleanupInterval == 0 {
		cfg.Rooms.CleanupInterval = 5 * time.Minute
	}
	if cfg.Rooms.MaxRooms == 0 {
		cfg.Rooms.MaxRooms = 50
	}

	return cfg, nil
}

// IsAdmin checks whether the given username is in the admin list.
func (c *Config) IsAdmin(username string) bool {
	for _, u := range c.Admin.Usernames {
		if u == username {
			return true
		}
	}
	return false
}
