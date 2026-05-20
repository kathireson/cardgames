package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	bolt "go.etcd.io/bbolt"

	"cardgames/internal/auth"
	"cardgames/internal/cleanup"
	"cardgames/internal/config"
	"cardgames/internal/game"
	"cardgames/internal/games/ace"
	"cardgames/internal/games/indian_rummy"
	"cardgames/internal/games/rummy"
	"cardgames/internal/leaderboard"
	"cardgames/internal/room"
	"cardgames/internal/stats"
	"cardgames/internal/ws"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	// Load config
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}
	log.Printf("Config loaded (port=%d, db=%s)", cfg.Server.Port, cfg.Database.Path)

	// Ensure database directory exists
	if dir := filepath.Dir(cfg.Database.Path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0750); err != nil {
			log.Fatalf("Failed to create database directory %s: %v", dir, err)
		}
	}

	// Open database
	db, err := bolt.Open(cfg.Database.Path, 0600, &bolt.Options{Timeout: 5 * time.Second})
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()
	log.Println("Database opened:", cfg.Database.Path)

	// Initialize stores
	authStore, err := auth.NewStore(db)
	if err != nil {
		log.Fatalf("Failed to init auth store: %v", err)
	}

	roomStore, err := room.NewStore(db)
	if err != nil {
		log.Fatalf("Failed to init room store: %v", err)
	}

	statsStore, err := stats.NewStore(db)
	if err != nil {
		log.Fatalf("Failed to init stats store: %v", err)
	}

	lbStore := leaderboard.NewStore(db)

	// Register game engines
	registry := game.NewRegistry()
	registry.Register(rummy.NewEngine())
	registry.Register(indian_rummy.NewEngine())
	registry.Register(ace.NewEngine())
	log.Printf("Registered game engines: %v", registry.List())

	// Ensure leaderboard buckets for all registered games
	for _, gt := range registry.List() {
		if err := lbStore.EnsureBucket(gt); err != nil {
			log.Fatalf("Failed to init leaderboard bucket for %s: %v", gt, err)
		}
	}

	// Initialize managers
	jwtMgr := auth.NewJWTManager(cfg.Auth.JWTSecret, cfg.Auth.TokenExpiry)
	roomMgr := room.NewManager(roomStore, registry)
	hub := ws.NewHub(roomMgr, registry, jwtMgr)

	// Create handlers
	isTLS := cfg.TLS.CertFile != "" && cfg.TLS.KeyFile != ""
	authHandler := auth.NewHandler(authStore, jwtMgr, cfg.Auth.BcryptCost, isTLS)
	statsHandler := stats.NewHandler(statsStore, roomMgr, hub, authStore)
	lbHandler := leaderboard.NewHandler(lbStore, registry)

	// Build router
	r := chi.NewRouter()
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Compress(5))

	// Public auth endpoints
	r.Post("/api/auth/signup", authHandler.Signup)
	r.Post("/api/auth/login", authHandler.Login)

	// Public game list
	r.Get("/api/games", func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"games":%s}`, mustJSON(registry.ListInfo()))
	})

	// Authenticated endpoints
	r.Group(func(r chi.Router) {
		r.Use(auth.Middleware(jwtMgr))

		r.Post("/api/auth/logout", authHandler.Logout)
		r.Get("/api/auth/me", authHandler.Me)

		// Room endpoints
		r.Get("/api/rooms", func(w http.ResponseWriter, req *http.Request) {
			gameType := req.URL.Query().Get("gameType")
			rooms := roomMgr.ListRooms(gameType)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"rooms":%s}`, mustJSON(rooms))
		})
		r.Post("/api/rooms", func(w http.ResponseWriter, req *http.Request) {
			username := auth.UsernameFromContext(req.Context())
			var body struct {
				GameType string `json:"gameType"`
			}
			if err := decodeJSON(req, &body); err != nil || body.GameType == "" {
				http.Error(w, `{"error":"gameType is required"}`, http.StatusBadRequest)
				return
			}
			rm, err := roomMgr.CreateRoom(body.GameType, username)
			if err != nil {
				http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusBadRequest)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusCreated)
			fmt.Fprintf(w, `{"roomId":"%s"}`, rm.ID)
		})
		r.Post("/api/rooms/{id}/join", func(w http.ResponseWriter, req *http.Request) {
			roomID := chi.URLParam(req, "id")
			username := auth.UsernameFromContext(req.Context())
			rm, err := roomMgr.JoinRoom(roomID, username)
			if err != nil {
				http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusBadRequest)
				return
			}
			hub.BroadcastRoomUpdate(rm)
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprintf(w, `{"roomId":"%s","players":%s}`, rm.ID, mustJSON(rm.Players))
		})

		// Leaderboard
		r.Get("/api/leaderboard/{gameType}", lbHandler.GetLeaderboard)

		// Admin stats and maintenance
		r.Group(func(r chi.Router) {
			r.Use(auth.AdminMiddleware(cfg.Admin.Usernames))
			r.Get("/api/stats", statsHandler.Stats)
			r.Get("/api/users", statsHandler.GetUserList)
			r.Post("/api/admin/wipe", func(w http.ResponseWriter, req *http.Request) {
				log.Println("Wiping database...")

				err := cleanup.WipeDatabase(db)
				if err != nil {
					http.Error(w, fmt.Sprintf(`{"error":"%s"}`, err.Error()), http.StatusInternalServerError)
					return
				}

				w.WriteHeader(http.StatusOK)
				fmt.Fprint(w, `{"message":"Database wiped successfully."}`)
			})
		})
	})

	// WebSocket endpoint
	r.Get("/ws", hub.ServeWS)

	// Static file serving
	r.Get("/", serveFile("web/home/index.html"))
	r.Handle("/games/rummy/*", http.StripPrefix("/games/rummy/", http.FileServer(http.Dir("web/games/rummy"))))
	r.Handle("/games/indian_rummy/*", http.StripPrefix("/games/indian_rummy/", http.FileServer(http.Dir("web/games/indian_rummy"))))
	r.Handle("/games/ace/*", http.StripPrefix("/games/ace/", http.FileServer(http.Dir("web/games/ace"))))

	// Start cleanup goroutine
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cleaner := cleanup.NewCleaner(cfg.Rooms.CleanupInterval, cfg.Rooms.IdleTimeout, roomMgr, statsStore)
	go cleaner.Run(ctx)

	// Start server
	addr := fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port)
	srv := &http.Server{
		Addr:         addr,
		Handler:      r,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Graceful shutdown
	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Println("Shutting down...")
		cancel()
		shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutCancel()
		srv.Shutdown(shutCtx)
	}()

	// Start with TLS if cert files exist, otherwise plain HTTP
	if cfg.TLS.CertFile != "" && cfg.TLS.KeyFile != "" {
		if _, err := os.Stat(cfg.TLS.CertFile); err == nil {
			log.Printf("Starting HTTPS server on %s", addr)
			if err := srv.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile); err != http.ErrServerClosed {
				log.Fatalf("Server error: %v", err)
			}
			return
		}
		log.Printf("TLS cert not found at %s, falling back to HTTP", cfg.TLS.CertFile)
	}

	log.Printf("Starting HTTP server on %s (no TLS)", addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatalf("Server error: %v", err)
	}
}

func serveFile(path string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, path)
	}
}

func mustJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func decodeJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}
