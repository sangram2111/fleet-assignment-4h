package model

import "time"

// Alert types
const (
	AlertTypeCollision        = "COLLISION"
	AlertTypeUnverifiedImpact = "UNVERIFIED_IMPACT"
	AlertTypeDrowsyDriver     = "DROWSY_DRIVER"
	AlertTypeIdleNoMotion     = "IDLE_NO_MOTION"
)

// Severity levels
const (
	SeverityCritical = "CRITICAL"
	SeverityHigh     = "HIGH"
	SeverityMedium   = "MEDIUM"
	SeverityLow      = "LOW"
)

// Alert represents a detected safety event.
type Alert struct {
	AlertID        string         `json:"alert_id"`
	EventID        string         `json:"event_id"`
	Type           string         `json:"type"`
	Severity       string         `json:"severity"`
	OrgID          string         `json:"org_id"`
	TripID         string         `json:"trip_id"`
	VehicleID      string         `json:"vehicle_id"`
	DriverID       string         `json:"driver_id"`
	DetectedAt     string         `json:"detected_at"`
	IngestedAt     time.Time      `json:"ingested_at"`
	TriggerFrameID string         `json:"trigger_frame_id"`
	TriggerSeq     int            `json:"trigger_seq"`
	Location       AlertLocation  `json:"location"`
	SpeedKph       float64        `json:"speed_kph"`
	GForce         float64        `json:"g_force"`
	Snapshots      AlertSnapshots `json:"snapshots"`
	CorroboratedBy []string       `json:"corroborated_by,omitempty"`
	Message        string         `json:"message"`
	Acknowledged   bool           `json:"acknowledged"`
	AcknowledgedBy *string        `json:"acknowledged_by"`
	AcknowledgedAt *time.Time     `json:"acknowledged_at"`
}

type AlertLocation struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type AlertSnapshots struct {
	RoadFacing   *string `json:"road_facing"`
	DriverFacing *string `json:"driver_facing"`
}
