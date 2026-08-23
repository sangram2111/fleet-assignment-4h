package store

import (
	"sort"
	"sync"

	"github.com/nexcart/fleet-safety/internal/model"
)

// Store is the in-memory data store for frames, alerts, trips, drivers, and vehicles.
type Store struct {
	mu sync.RWMutex

	// Frames indexed by frame_id for deduplication.
	frames map[string]*model.TelemetryFrame

	// Frames indexed by trip_id, ordered by seq.
	tripFrames map[string][]*model.TelemetryFrame

	// Alerts indexed by alert_id.
	alerts map[string]*model.Alert

	// Alert deduplication: key is "trip_id:type:trigger_seq"
	alertDedup map[string]bool

	// Trips loaded from trips.json.
	trips map[string]*model.Trip

	// Drivers loaded from drivers.json.
	drivers map[string]*model.Driver

	// Vehicles loaded from vehicles.json.
	vehicles map[string]*model.Vehicle
}

// New creates a new empty store.
func New() *Store {
	return &Store{
		frames:     make(map[string]*model.TelemetryFrame),
		tripFrames: make(map[string][]*model.TelemetryFrame),
		alerts:     make(map[string]*model.Alert),
		alertDedup: make(map[string]bool),
		trips:      make(map[string]*model.Trip),
		drivers:    make(map[string]*model.Driver),
		vehicles:   make(map[string]*model.Vehicle),
	}
}

// AddFrame stores a frame. Returns true if it was new, false if duplicate.
func (s *Store) AddFrame(frame *model.TelemetryFrame) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.frames[frame.FrameID]; exists {
		return false
	}

	s.frames[frame.FrameID] = frame

	// Insert into trip frames in seq order.
	s.tripFrames[frame.TripID] = append(s.tripFrames[frame.TripID], frame)

	return true
}

// HasFrame checks if a frame_id already exists.
func (s *Store) HasFrame(frameID string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, exists := s.frames[frameID]
	return exists
}

// GetTripFrames returns all frames for a trip, sorted by seq.
func (s *Store) GetTripFrames(tripID string) []*model.TelemetryFrame {
	s.mu.RLock()
	defer s.mu.RUnlock()

	frames := s.tripFrames[tripID]
	sorted := make([]*model.TelemetryFrame, len(frames))
	copy(sorted, frames)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Seq < sorted[j].Seq
	})
	return sorted
}

// GetPrecedingFrames returns up to `count` frames with seq < given seq for a trip.
func (s *Store) GetPrecedingFrames(tripID string, seq int, count int) []*model.TelemetryFrame {
	s.mu.RLock()
	defer s.mu.RUnlock()

	frames := s.tripFrames[tripID]
	var preceding []*model.TelemetryFrame
	for _, f := range frames {
		if f.Seq < seq {
			preceding = append(preceding, f)
		}
	}
	sort.Slice(preceding, func(i, j int) bool {
		return preceding[i].Seq < preceding[j].Seq
	})

	if len(preceding) > count {
		preceding = preceding[len(preceding)-count:]
	}
	return preceding
}

// AddAlert stores an alert. Returns true if new, false if duplicate.
func (s *Store) AddAlert(alert *model.Alert) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	dedupKey := alert.TripID + ":" + alert.Type + ":" + string(rune(alert.TriggerSeq))
	// Use a proper string key
	dedupKey = alert.TripID + ":" + alert.Type + ":" + itoa(alert.TriggerSeq)

	if s.alertDedup[dedupKey] {
		return false
	}

	s.alerts[alert.AlertID] = alert
	s.alertDedup[dedupKey] = true
	return true
}

// GetAlerts returns all alerts, newest first.
func (s *Store) GetAlerts(severity, alertType, tripID string) []*model.Alert {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*model.Alert
	for _, a := range s.alerts {
		if severity != "" && a.Severity != severity {
			continue
		}
		if alertType != "" && a.Type != alertType {
			continue
		}
		if tripID != "" && a.TripID != tripID {
			continue
		}
		result = append(result, a)
	}

	sort.Slice(result, func(i, j int) bool {
		return result[i].DetectedAt > result[j].DetectedAt
	})
	return result
}

// GetAlertsByTrip returns all alerts for a given trip.
func (s *Store) GetAlertsByTrip(tripID string) []*model.Alert {
	return s.GetAlerts("", "", tripID)
}

// SetTrips loads trips into the store.
func (s *Store) SetTrips(trips []model.Trip) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range trips {
		s.trips[trips[i].TripID] = &trips[i]
	}
}

// GetTrips returns all trips.
func (s *Store) GetTrips() []*model.Trip {
	s.mu.RLock()
	defer s.mu.RUnlock()

	var result []*model.Trip
	for _, t := range s.trips {
		result = append(result, t)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].TripID < result[j].TripID
	})
	return result
}

// GetTrip returns a single trip by ID.
func (s *Store) GetTrip(tripID string) *model.Trip {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.trips[tripID]
}

// SetDrivers loads drivers.
func (s *Store) SetDrivers(drivers []model.Driver) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range drivers {
		s.drivers[drivers[i].DriverID] = &drivers[i]
	}
}

// GetDriver returns a driver by ID.
func (s *Store) GetDriver(driverID string) *model.Driver {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.drivers[driverID]
}

// SetVehicles loads vehicles.
func (s *Store) SetVehicles(vehicles []model.Vehicle) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range vehicles {
		s.vehicles[vehicles[i].VehicleID] = &vehicles[i]
	}
}

// GetVehicle returns a vehicle by ID.
func (s *Store) GetVehicle(vehicleID string) *model.Vehicle {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.vehicles[vehicleID]
}

// FrameCount returns total ingested frames.
func (s *Store) FrameCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.frames)
}

// AlertCount returns total alerts.
func (s *Store) AlertCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.alerts)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	result := ""
	neg := false
	if n < 0 {
		neg = true
		n = -n
	}
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	if neg {
		result = "-" + result
	}
	return result
}
