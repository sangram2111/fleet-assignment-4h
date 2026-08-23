package detector

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/nexcart/fleet-safety/internal/model"
	"github.com/nexcart/fleet-safety/internal/store"
)

// Detector runs detection rules against incoming frames.
type Detector struct {
	store *store.Store

	// Per-trip state for idle detection: tracks the start seq of the current idle run
	// and whether we've already fired for it.
	mu        sync.Mutex
	idleState map[string]*idleRun // key: trip_id
}

type idleRun struct {
	startSeq int
	fired    bool
}

// New creates a new Detector.
func New(s *store.Store) *Detector {
	return &Detector{
		store:     s,
		idleState: make(map[string]*idleRun),
	}
}

// ProcessFrame is the handler called for each frame from the event bus.
// Frames for the same trip must be processed in seq order for correct detection.
func (d *Detector) ProcessFrame(frame model.TelemetryFrame) {
	// Get preceding frames for this trip (needed for speed drop and FCW lookback).
	preceding := d.store.GetPrecedingFrames(frame.TripID, frame.Seq, 90)

	// Rule 3.1 / 3.2: COLLISION or UNVERIFIED_IMPACT
	d.checkImpact(frame, preceding)

	// Rule 3.4: DROWSY_DRIVER
	d.checkDrowsy(frame)

	// Rule 3.5: IDLE_NO_MOTION
	d.checkIdle(frame, preceding)
}

// checkImpact implements rules 3.1 (COLLISION) and 3.2 (UNVERIFIED_IMPACT).
func (d *Detector) checkImpact(frame model.TelemetryFrame, preceding []*model.TelemetryFrame) {
	cs := frame.Sensors.CrashSensor
	if !cs.ImpactDetected || cs.PeakG < 3.5 {
		return
	}

	// Check corroboration.
	var corroborations []string

	// 1. Forward collision warning on this frame or preceding two frames.
	if frame.Cameras.RoadFacing.ForwardCollisionWarning {
		corroborations = append(corroborations, "ROAD_CAMERA_FCW")
	} else {
		// Check the two preceding frames (seq-1 and seq-2).
		for _, pf := range preceding {
			if pf.Seq >= frame.Seq-2 && pf.Seq < frame.Seq {
				if pf.Cameras.RoadFacing.ForwardCollisionWarning {
					corroborations = append(corroborations, "ROAD_CAMERA_FCW")
					break
				}
			}
		}
	}

	// 2. Speed drop: previous_frame.speed_kph - current.speed_kph >= 10.0
	if len(preceding) > 0 {
		// Find the frame with seq == current.seq - 1 (immediately preceding).
		var prevFrame *model.TelemetryFrame
		for _, pf := range preceding {
			if pf.Seq == frame.Seq-1 {
				prevFrame = pf
				break
			}
		}
		if prevFrame != nil {
			speedDrop := prevFrame.SpeedKph - frame.SpeedKph
			if speedDrop >= 10.0 {
				corroborations = append(corroborations, "SPEED_DROP")
			}
		}
	}

	// Build alert based on whether corroborated.
	allCorr := append([]string{"CRASH_SENSOR"}, corroborations...)

	var alert model.Alert
	if len(corroborations) > 0 {
		// COLLISION — corroborated by at least one additional source.
		alert = d.buildAlert(frame, model.AlertTypeCollision, model.SeverityCritical, allCorr)
		alert.Message = fmt.Sprintf("Frontal impact %.1fg, delta-v %.1f kph, corroborated by %s",
			cs.PeakG, cs.DeltaVKph, describeCorroboration(allCorr))
	} else {
		// UNVERIFIED_IMPACT — crash sensor only, no corroboration.
		alert = d.buildAlert(frame, model.AlertTypeUnverifiedImpact, model.SeverityLow, allCorr)
		alert.Message = fmt.Sprintf("Uncorroborated impact %.1fg %s, delta-v %.1f kph — likely road surface",
			cs.PeakG, cs.ImpactDirection, cs.DeltaVKph)
	}

	if d.store.AddAlert(&alert) {
		log.Printf("[ALERT] %s %s on %s seq=%d (%.1fg)", alert.Type, alert.Severity, alert.TripID, alert.TriggerSeq, cs.PeakG)
	}
}

// checkDrowsy implements rule 3.4 (DROWSY_DRIVER).
func (d *Detector) checkDrowsy(frame model.TelemetryFrame) {
	df := frame.Cameras.DriverFacing

	// Conditions: driver_state is DROWSY or EYES_CLOSED, eye_closure >= 1500ms, speed > 20.
	if (df.DriverState != "DROWSY" && df.DriverState != "EYES_CLOSED") ||
		df.EyeClosureMs < 1500 ||
		frame.SpeedKph <= 20.0 {
		return
	}

	// Debounce: at most one per trip per 60 seconds (30 frames).
	existingAlerts := d.store.GetAlerts("", model.AlertTypeDrowsyDriver, frame.TripID)
	for _, a := range existingAlerts {
		if frame.Seq-a.TriggerSeq < 30 {
			return // Within debounce window.
		}
	}

	corroborations := []string{"DRIVER_CAMERA_DMS"}
	alert := d.buildAlert(frame, model.AlertTypeDrowsyDriver, model.SeverityHigh, corroborations)
	alert.Message = fmt.Sprintf("Driver drowsiness detected: %s, eyes closed %dms at %.0f kph",
		df.DriverState, df.EyeClosureMs, frame.SpeedKph)

	if d.store.AddAlert(&alert) {
		log.Printf("[ALERT] %s on %s seq=%d", alert.Type, alert.TripID, alert.TriggerSeq)
	}
}

// checkIdle implements rule 3.5 (IDLE_NO_MOTION).
// Fire once per idle run when the run reaches >= 90 consecutive frames (180 seconds).
func (d *Detector) checkIdle(frame model.TelemetryFrame, preceding []*model.TelemetryFrame) {
	isIdle := frame.EngineOn && frame.SpeedKph < 2.0 && !frame.Context.TrafficCongestion

	d.mu.Lock()
	defer d.mu.Unlock()

	state, exists := d.idleState[frame.TripID]

	if !isIdle {
		// Reset idle run for this trip.
		if exists {
			delete(d.idleState, frame.TripID)
		}
		return
	}

	// Frame is idle. Check if it continues the current run.
	if !exists {
		// Start a new idle run.
		// Walk backwards through preceding frames to find how far back the idle goes.
		startSeq := frame.Seq
		for i := len(preceding) - 1; i >= 0; i-- {
			pf := preceding[i]
			if pf.Seq != startSeq-1 {
				break
			}
			if !pf.EngineOn || pf.SpeedKph >= 2.0 || pf.Context.TrafficCongestion {
				break
			}
			startSeq = pf.Seq
		}
		state = &idleRun{startSeq: startSeq, fired: false}
		d.idleState[frame.TripID] = state
	} else {
		// Verify continuity: the previous frame (seq-1) should also be idle.
		// If there's a gap, this might be a new run. But since we process in order
		// and reset on non-idle, the existing state should be valid.
	}

	runLength := frame.Seq - state.startSeq

	// Fire once when the run reaches exactly 90 frames (180 seconds).
	if runLength >= 90 && !state.fired {
		state.fired = true

		corroborations := []string{"ENGINE_ON", "NO_MOTION"}
		alert := d.buildAlert(frame, model.AlertTypeIdleNoMotion, model.SeverityMedium, corroborations)
		alert.Message = fmt.Sprintf("Engine idle with no motion for %d seconds", runLength*2)

		if d.store.AddAlert(&alert) {
			log.Printf("[ALERT] %s on %s seq=%d (idle since seq %d)", alert.Type, alert.TripID, alert.TriggerSeq, state.startSeq)
		}
	}
}

func (d *Detector) buildAlert(frame model.TelemetryFrame, alertType, severity string, corroborations []string) model.Alert {
	// Extract event_id from snapshot URL if available (e.g., "/snapshots/evt_657a1de657b4b82c_road.png")
	// This ensures we use the same ID as the files on disk.
	eventID := extractEventID(frame.Cameras.RoadFacing.SnapshotUrl, frame.Cameras.DriverFacing.SnapshotUrl)
	if eventID == "" {
		eventID = generateEventID(frame.TripID, alertType, frame.Seq)
	}
	alertID := "alt_" + generateID(frame.FrameID, alertType)

	// Determine snapshots.
	var roadSnap, driverSnap *string
	switch alertType {
	case model.AlertTypeCollision, model.AlertTypeUnverifiedImpact:
		if frame.Cameras.RoadFacing.SnapshotUrl != nil {
			url := fmt.Sprintf("/api/v1/snapshots/%s/road_facing", eventID)
			roadSnap = &url
		}
		if frame.Cameras.DriverFacing.SnapshotUrl != nil {
			url := fmt.Sprintf("/api/v1/snapshots/%s/driver_facing", eventID)
			driverSnap = &url
		}
	case model.AlertTypeDrowsyDriver:
		if frame.Cameras.DriverFacing.SnapshotUrl != nil {
			url := fmt.Sprintf("/api/v1/snapshots/%s/driver_facing", eventID)
			driverSnap = &url
		}
	case model.AlertTypeIdleNoMotion:
		if frame.Cameras.RoadFacing.SnapshotUrl != nil {
			url := fmt.Sprintf("/api/v1/snapshots/%s/road_facing", eventID)
			roadSnap = &url
		}
	}

	return model.Alert{
		AlertID:        alertID,
		EventID:        eventID,
		Type:           alertType,
		Severity:       severity,
		OrgID:          frame.OrgID,
		TripID:         frame.TripID,
		VehicleID:      frame.VehicleID,
		DriverID:       frame.DriverID,
		DetectedAt:     frame.RecordedAt,
		IngestedAt:     time.Now(),
		TriggerFrameID: frame.FrameID,
		TriggerSeq:     frame.Seq,
		Location: model.AlertLocation{
			Lat: frame.Location.Lat,
			Lon: frame.Location.Lon,
		},
		SpeedKph:       frame.SpeedKph,
		GForce:         frame.Sensors.CrashSensor.PeakG,
		Snapshots: model.AlertSnapshots{
			RoadFacing:   roadSnap,
			DriverFacing: driverSnap,
		},
		CorroboratedBy: corroborations,
		Message:        "",
	}
}

// extractEventID pulls the event ID from a snapshot URL like "/snapshots/evt_657a1de657b4b82c_road.png"
func extractEventID(roadURL, driverURL *string) string {
	urls := []*string{roadURL, driverURL}
	for _, u := range urls {
		if u == nil {
			continue
		}
		// URL format: /snapshots/evt_XXXX_road.png or /snapshots/evt_XXXX_driver.png
		s := *u
		// Find "evt_" prefix
		start := strings.Index(s, "evt_")
		if start == -1 {
			continue
		}
		// Find the last underscore before .png (separates event_id from camera type)
		rest := s[start:] // "evt_657a1de657b4b82c_road.png"
		// Find last "_" which separates event_id from "road" or "driver"
		lastUnderscore := strings.LastIndex(rest, "_")
		if lastUnderscore == -1 {
			continue
		}
		return rest[:lastUnderscore] // "evt_657a1de657b4b82c"
	}
	return ""
}

func generateEventID(tripID, alertType string, seq int) string {
	data := fmt.Sprintf("%s:%s:%d", tripID, alertType, seq)
	hash := sha256.Sum256([]byte(data))
	return "evt_" + hex.EncodeToString(hash[:8])
}

func generateID(frameID, alertType string) string {
	data := fmt.Sprintf("%s:%s", frameID, alertType)
	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:8])
}

func describeCorroboration(corr []string) string {
	desc := ""
	for _, c := range corr {
		if c == "CRASH_SENSOR" {
			continue
		}
		if desc != "" {
			desc += " + "
		}
		switch c {
		case "ROAD_CAMERA_FCW":
			desc += "road camera FCW"
		case "SPEED_DROP":
			desc += "speed drop"
		default:
			desc += c
		}
	}
	return desc
}
