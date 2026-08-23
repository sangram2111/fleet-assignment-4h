package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/nexcart/fleet-safety/internal/bus"
	"github.com/nexcart/fleet-safety/internal/detector"
	"github.com/nexcart/fleet-safety/internal/handler"
	"github.com/nexcart/fleet-safety/internal/middleware"
	"github.com/nexcart/fleet-safety/internal/model"
	"github.com/nexcart/fleet-safety/internal/store"
)

func main() {
	// Determine data directory relative to the binary or from env.
	dataDir := os.Getenv("DATA_DIR")
	if dataDir == "" {
		// Default: assume run from backend/ and data is at ../data
		dataDir = "../data"
	}

	// Load seed data.
	s := store.New()
	loadSeedData(s, dataDir)

	// Create event bus (in-process channel implementation).
	eventBus := bus.NewChannelBus(10000)

	// Create detector and start consuming.
	det := detector.New(s)
	go func() {
		if err := eventBus.Subscribe(det.ProcessFrame); err != nil {
			log.Printf("detector consumer stopped: %v", err)
		}
	}()

	// Create handlers.
	h := handler.New(s, eventBus, dataDir)

	// Set up routes.
	mux := http.NewServeMux()

	// API routes.
	mux.HandleFunc("POST /api/v1/ingest/telemetry", h.IngestTelemetry)
	mux.HandleFunc("GET /api/v1/trips", h.GetTrips)
	mux.HandleFunc("GET /api/v1/trips/{id}/route", h.GetTripRoute)
	mux.HandleFunc("GET /api/v1/alerts", h.GetAlerts)
	mux.HandleFunc("GET /api/v1/snapshots/{eventID}/{camera}", h.GetSnapshot)
	mux.HandleFunc("GET /healthz", h.Healthz)

	// Apply middleware.
	token := "nxc_demo_token_9f2b41c7"
	var wrapped http.Handler = mux
	wrapped = middleware.Auth(token)(wrapped)
	wrapped = middleware.CORS(wrapped)

	startTime := time.Now()
	_ = startTime

	addr := ":8080"
	log.Printf("Fleet Safety API starting on %s", addr)
	log.Printf("Data directory: %s", dataDir)
	if err := http.ListenAndServe(addr, wrapped); err != nil {
		log.Fatalf("server error: %v", err)
	}
}

func loadSeedData(s *store.Store, dataDir string) {
	// Load trips.
	trips := loadJSON[[]model.Trip](filepath.Join(dataDir, "trips.json"))
	s.SetTrips(trips)
	log.Printf("Loaded %d trips", len(trips))

	// Load drivers.
	drivers := loadJSON[[]model.Driver](filepath.Join(dataDir, "drivers.json"))
	s.SetDrivers(drivers)
	log.Printf("Loaded %d drivers", len(drivers))

	// Load vehicles.
	vehicles := loadJSON[[]model.Vehicle](filepath.Join(dataDir, "vehicles.json"))
	s.SetVehicles(vehicles)
	log.Printf("Loaded %d vehicles", len(vehicles))
}

func loadJSON[T any](path string) T {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatalf("failed to read %s: %v", path, err)
	}
	var result T
	if err := json.Unmarshal(data, &result); err != nil {
		log.Fatalf("failed to parse %s: %v", path, err)
	}
	return result
}

// Placeholder to avoid unused import.
var _ = fmt.Sprintf
