package model

// Trip represents a trip loaded from trips.json.
type Trip struct {
	TripID           string      `json:"trip_id"`
	OrgID            string      `json:"org_id"`
	VehicleID        string      `json:"vehicle_id"`
	DriverID         string      `json:"driver_id"`
	RouteName        string      `json:"route_name"`
	Origin           LatLon      `json:"origin"`
	Destination      LatLon      `json:"destination"`
	ScheduledStartAt *string     `json:"scheduled_start_at"`
	StartedAt        *string     `json:"started_at"`
	EndedAt          *string     `json:"ended_at"`
	Status           string      `json:"status"`
	DistanceKm       float64     `json:"distance_km"`
	DurationS        int         `json:"duration_s"`
	TelemetryFile    *string     `json:"telemetry_file"`
	FrameCount       int         `json:"frame_count"`
	Cargo            Cargo       `json:"cargo"`
	LiveReplay       bool        `json:"live_replay"`
}

type LatLon struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type Cargo struct {
	ManifestID string `json:"manifest_id"`
	WeightKg   int    `json:"weight_kg"`
	Type       string `json:"type"`
}

// Driver represents a driver from drivers.json.
type Driver struct {
	DriverID      string `json:"driver_id"`
	Name          string `json:"name"`
	Phone         string `json:"phone"`
	LicenceNo     string `json:"licence_no"`
	LicenceExpiry string `json:"licence_expiry"`
	Status        string `json:"status"`
	SafetyScore   int    `json:"safety_score"`
	JoinedOn      string `json:"joined_on"`
}

// Vehicle represents a vehicle from vehicles.json.
type Vehicle struct {
	VehicleID      string `json:"vehicle_id"`
	RegistrationNo string `json:"registration_no"`
	Make           string `json:"make"`
	Model          string `json:"model"`
	VehicleType    string `json:"vehicle_type"`
	Status         string `json:"status"`
}
