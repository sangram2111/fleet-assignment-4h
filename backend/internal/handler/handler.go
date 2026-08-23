package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/nexcart/fleet-safety/internal/bus"
	"github.com/nexcart/fleet-safety/internal/model"
	"github.com/nexcart/fleet-safety/internal/store"
)

// Handler holds dependencies for HTTP handlers.
type Handler struct {
	store   *store.Store
	bus     bus.Publisher
	dataDir string
}

// New creates a new Handler.
func New(s *store.Store, b bus.Publisher, dataDir string) *Handler {
	return &Handler{store: s, bus: b, dataDir: dataDir}
}

// IngestTelemetry handles POST /api/v1/ingest/telemetry.
func (h *Handler) IngestTelemetry(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Frames []model.TelemetryFrame `json:"frames"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "failed to parse request body")
		return
	}

	if len(req.Frames) == 0 || len(req.Frames) > 500 {
		writeError(w, http.StatusBadRequest, "INVALID_BATCH_SIZE", "batch must contain 1-500 frames")
		return
	}

	accepted := 0
	duplicates := 0
	var newFrames []model.TelemetryFrame

	for i := range req.Frames {
		frame := &req.Frames[i]
		if frame.FrameID == "" {
			continue
		}
		if h.store.AddFrame(frame) {
			accepted++
			newFrames = append(newFrames, *frame)
		} else {
			duplicates++
		}
	}

	// Publish new frames to the event bus for detection (async).
	if len(newFrames) > 0 {
		_ = h.bus.Publish(newFrames)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(map[string]int{
		"accepted":   accepted,
		"duplicates": duplicates,
		"rejected":   0,
		"queued":     len(newFrames),
	})
}

// GetTrips handles GET /api/v1/trips.
func (h *Handler) GetTrips(w http.ResponseWriter, r *http.Request) {
	trips := h.store.GetTrips()

	type tripItem struct {
		TripID    string `json:"trip_id"`
		Vehicle   struct {
			VehicleID      string `json:"vehicle_id"`
			RegistrationNo string `json:"registration_no"`
		} `json:"vehicle"`
		Driver struct {
			DriverID string `json:"driver_id"`
			Name     string `json:"name"`
		} `json:"driver"`
		RouteName  string         `json:"route_name"`
		Status     string         `json:"status"`
		StartedAt  *string        `json:"started_at"`
		EndedAt    *string        `json:"ended_at"`
		DistanceKm float64        `json:"distance_km"`
		DurationS  int            `json:"duration_s"`
		FrameCount int            `json:"frame_count"`
		AlertCounts map[string]int `json:"alert_counts"`
	}

	var items []tripItem
	for _, t := range trips {
		item := tripItem{
			TripID:     t.TripID,
			RouteName:  t.RouteName,
			Status:     t.Status,
			StartedAt:  t.StartedAt,
			EndedAt:    t.EndedAt,
			DistanceKm: t.DistanceKm,
			DurationS:  t.DurationS,
			FrameCount: t.FrameCount,
		}

		// Enrich with vehicle info.
		if v := h.store.GetVehicle(t.VehicleID); v != nil {
			item.Vehicle.VehicleID = v.VehicleID
			item.Vehicle.RegistrationNo = v.RegistrationNo
		}

		// Enrich with driver info.
		if d := h.store.GetDriver(t.DriverID); d != nil {
			item.Driver.DriverID = d.DriverID
			item.Driver.Name = d.Name
		}

		// Count alerts by severity.
		alerts := h.store.GetAlertsByTrip(t.TripID)
		counts := map[string]int{"CRITICAL": 0, "HIGH": 0, "MEDIUM": 0, "LOW": 0}
		for _, a := range alerts {
			counts[a.Severity]++
		}
		item.AlertCounts = counts

		items = append(items, item)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": items,
		"total": len(items),
	})
}

// GetTripRoute handles GET /api/v1/trips/{id}/route.
func (h *Handler) GetTripRoute(w http.ResponseWriter, r *http.Request) {
	tripID := r.PathValue("id")
	if tripID == "" {
		writeError(w, http.StatusBadRequest, "MISSING_ID", "trip id required")
		return
	}

	trip := h.store.GetTrip(tripID)
	if trip == nil {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "trip not found")
		return
	}

	frames := h.store.GetTripFrames(tripID)
	if len(frames) == 0 {
		writeError(w, http.StatusNotFound, "NO_TELEMETRY", "no telemetry for this trip")
		return
	}

	// Build polyline points.
	type point struct {
		Seq        int     `json:"seq"`
		Lat        float64 `json:"lat"`
		Lon        float64 `json:"lon"`
		SpeedKph   float64 `json:"speed_kph"`
		RecordedAt string  `json:"recorded_at"`
	}

	points := make([]point, 0, len(frames))
	var minLat, maxLat, minLon, maxLon float64
	for i, f := range frames {
		p := point{
			Seq:        f.Seq,
			Lat:        f.Location.Lat,
			Lon:        f.Location.Lon,
			SpeedKph:   f.SpeedKph,
			RecordedAt: f.RecordedAt,
		}
		points = append(points, p)

		if i == 0 {
			minLat, maxLat = f.Location.Lat, f.Location.Lat
			minLon, maxLon = f.Location.Lon, f.Location.Lon
		} else {
			if f.Location.Lat < minLat { minLat = f.Location.Lat }
			if f.Location.Lat > maxLat { maxLat = f.Location.Lat }
			if f.Location.Lon < minLon { minLon = f.Location.Lon }
			if f.Location.Lon > maxLon { maxLon = f.Location.Lon }
		}
	}

	// Get alerts for this trip.
	alerts := h.store.GetAlertsByTrip(tripID)
	type alertSummary struct {
		AlertID  string  `json:"alert_id"`
		Type     string  `json:"type"`
		Severity string  `json:"severity"`
		Seq      int     `json:"seq"`
		Lat      float64 `json:"lat"`
		Lon      float64 `json:"lon"`
	}
	alertItems := make([]alertSummary, 0, len(alerts))
	for _, a := range alerts {
		alertItems = append(alertItems, alertSummary{
			AlertID:  a.AlertID,
			Type:     a.Type,
			Severity: a.Severity,
			Seq:      a.TriggerSeq,
			Lat:      a.Location.Lat,
			Lon:      a.Location.Lon,
		})
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"trip_id":     tripID,
		"point_count": len(points),
		"bbox":        []float64{minLat, minLon, maxLat, maxLon},
		"points":      points,
		"alerts":      alertItems,
	})
}

// GetAlerts handles GET /api/v1/alerts.
func (h *Handler) GetAlerts(w http.ResponseWriter, r *http.Request) {
	severity := r.URL.Query().Get("severity")
	alertType := r.URL.Query().Get("type")
	tripID := r.URL.Query().Get("trip_id")

	alerts := h.store.GetAlerts(severity, alertType, tripID)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"items": alerts,
		"total": len(alerts),
	})
}

// GetSnapshot handles GET /api/v1/snapshots/{eventID}/{camera}.
func (h *Handler) GetSnapshot(w http.ResponseWriter, r *http.Request) {
	eventID := r.PathValue("eventID")
	camera := r.PathValue("camera")

	if eventID == "" || camera == "" {
		writeError(w, http.StatusBadRequest, "MISSING_PARAMS", "event_id and camera required")
		return
	}

	// Map camera to filename suffix.
	var suffix string
	switch camera {
	case "road_facing":
		suffix = "road"
	case "driver_facing":
		suffix = "driver"
	default:
		writeError(w, http.StatusBadRequest, "INVALID_CAMERA", "camera must be road_facing or driver_facing")
		return
	}

	filename := fmt.Sprintf("%s_%s.png", eventID, suffix)
	path := filepath.Join(h.dataDir, "snapshots", filename)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "snapshot not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "READ_ERROR", "failed to read snapshot")
		return
	}

	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Write(data)
}

// Healthz handles GET /healthz.
func (h *Handler) Healthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"status":          "ok",
		"frames_ingested": h.store.FrameCount(),
		"alerts_raised":   h.store.AlertCount(),
	})
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"error": map[string]interface{}{
			"code":    code,
			"message": message,
		},
	})
}

// Suppress unused import warning.
var _ = strings.TrimSpace
