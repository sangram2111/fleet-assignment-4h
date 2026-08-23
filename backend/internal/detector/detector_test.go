package detector_test

import (
	"testing"

	"github.com/nexcart/fleet-safety/internal/detector"
	"github.com/nexcart/fleet-safety/internal/model"
	"github.com/nexcart/fleet-safety/internal/store"
)

// TestUncorroboratedImpactIsNotCollision verifies that a crash-sensor trigger
// without corroboration (no FCW, no speed drop) produces UNVERIFIED_IMPACT,
// not COLLISION. This is the core fusion rule: the crash sensor fires on
// potholes and speed breakers, and paging the safety team for road surface
// is the failure mode the detection logic exists to prevent.
func TestUncorroboratedImpactIsNotCollision(t *testing.T) {
	s := store.New()
	det := detector.New(s)

	// Create a preceding frame: normal driving at 45 kph, no FCW.
	prevFrame := model.TelemetryFrame{
		FrameID:  "frm_test_prev",
		OrgID:    "org_nxc",
		TripID:   "TRIP-TEST",
		VehicleID: "VEH-001",
		DriverID: "DRV-001",
		DeviceID: "DCAM-TEST",
		Seq:      99,
		RecordedAt: "2026-08-10T10:00:00Z",
		Location: model.Location{Lat: 17.44, Lon: 78.49},
		SpeedKph: 45.0,
		EngineOn: true,
		Sensors: model.Sensors{
			CrashSensor: model.CrashSensor{
				Status:          "ONLINE",
				ImpactDetected:  false,
				PeakG:           1.0,
				DeltaVKph:       0,
				ImpactDirection: "NONE",
			},
		},
		Cameras: model.Cameras{
			RoadFacing: model.RoadFacing{
				Status:                  "ONLINE",
				ForwardCollisionWarning: false,
			},
			DriverFacing: model.DriverFacing{
				Status:      "ONLINE",
				DriverState: "ALERT",
			},
		},
		Context: model.Context{TrafficCongestion: false},
	}

	// Trigger frame: crash sensor fires (4.2g VERTICAL — a pothole), but:
	// - No FCW on this frame or preceding frames
	// - No speed drop (45 kph -> 43 kph, only 2 kph drop, well under 10)
	triggerFrame := model.TelemetryFrame{
		FrameID:  "frm_test_trigger",
		OrgID:    "org_nxc",
		TripID:   "TRIP-TEST",
		VehicleID: "VEH-001",
		DriverID: "DRV-001",
		DeviceID: "DCAM-TEST",
		Seq:      100,
		RecordedAt: "2026-08-10T10:00:02Z",
		Location: model.Location{Lat: 17.44, Lon: 78.49},
		SpeedKph: 43.0, // Only 2 kph drop — NOT corroboration
		EngineOn: true,
		Sensors: model.Sensors{
			CrashSensor: model.CrashSensor{
				Status:          "ONLINE",
				ImpactDetected:  true,
				PeakG:           4.2,
				DeltaVKph:       0.8,
				ImpactDirection: "VERTICAL",
			},
		},
		Cameras: model.Cameras{
			RoadFacing: model.RoadFacing{
				Status:                  "ONLINE",
				ForwardCollisionWarning: false, // No FCW
			},
			DriverFacing: model.DriverFacing{
				Status:      "ONLINE",
				DriverState: "ALERT",
			},
		},
		Context: model.Context{TrafficCongestion: false},
	}

	// Persist the preceding frame so the detector can look it up.
	s.AddFrame(&prevFrame)
	s.AddFrame(&triggerFrame)

	// Run detection on the trigger frame.
	det.ProcessFrame(triggerFrame)

	// Verify: should produce exactly one alert, and it must be UNVERIFIED_IMPACT.
	alerts := s.GetAlerts("", "", "TRIP-TEST")

	if len(alerts) == 0 {
		t.Fatal("expected an alert to be raised for the crash-sensor trigger, got none")
	}

	if len(alerts) != 1 {
		t.Fatalf("expected exactly 1 alert, got %d", len(alerts))
	}

	alert := alerts[0]

	if alert.Type == model.AlertTypeCollision {
		t.Errorf("uncorroborated crash-sensor trigger must NOT produce COLLISION, got: %s", alert.Type)
	}

	if alert.Type != model.AlertTypeUnverifiedImpact {
		t.Errorf("expected UNVERIFIED_IMPACT, got: %s", alert.Type)
	}

	if alert.Severity != model.SeverityLow {
		t.Errorf("UNVERIFIED_IMPACT severity must be LOW, got: %s", alert.Severity)
	}
}

// TestCorroboratedImpactIsCollision verifies that a crash-sensor trigger WITH
// corroboration (FCW active on preceding frame + speed drop >= 10) correctly
// produces a COLLISION alert.
func TestCorroboratedImpactIsCollision(t *testing.T) {
	s := store.New()
	det := detector.New(s)

	// Preceding frame: FCW active, driving at 55 kph.
	prevFrame := model.TelemetryFrame{
		FrameID:  "frm_coll_prev",
		OrgID:    "org_nxc",
		TripID:   "TRIP-COLL",
		VehicleID: "VEH-003",
		DriverID: "DRV-003",
		DeviceID: "DCAM-TEST",
		Seq:      539,
		RecordedAt: "2026-08-10T22:48:58Z",
		Location: model.Location{Lat: 17.55, Lon: 78.48},
		SpeedKph: 55.0,
		EngineOn: true,
		Sensors: model.Sensors{
			CrashSensor: model.CrashSensor{
				Status:         "ONLINE",
				ImpactDetected: false,
				PeakG:          1.0,
			},
		},
		Cameras: model.Cameras{
			RoadFacing: model.RoadFacing{
				Status:                  "ONLINE",
				ForwardCollisionWarning: true, // FCW warning before impact
			},
			DriverFacing: model.DriverFacing{
				Status:      "ONLINE",
				DriverState: "ALERT",
			},
		},
		Context: model.Context{TrafficCongestion: false},
	}

	// Trigger frame: real collision — 5.2g FRONT, 43 kph delta-v, speed drops from 55->12.
	triggerFrame := model.TelemetryFrame{
		FrameID:  "frm_coll_trigger",
		OrgID:    "org_nxc",
		TripID:   "TRIP-COLL",
		VehicleID: "VEH-003",
		DriverID: "DRV-003",
		DeviceID: "DCAM-TEST",
		Seq:      540,
		RecordedAt: "2026-08-10T22:49:00Z",
		Location: model.Location{Lat: 17.55, Lon: 78.48},
		SpeedKph: 12.0, // 43 kph drop — corroboration via speed
		EngineOn: true,
		Sensors: model.Sensors{
			CrashSensor: model.CrashSensor{
				Status:          "ONLINE",
				ImpactDetected:  true,
				PeakG:           5.2,
				DeltaVKph:       43.2,
				ImpactDirection: "FRONT",
			},
		},
		Cameras: model.Cameras{
			RoadFacing: model.RoadFacing{
				Status:                  "ONLINE",
				ForwardCollisionWarning: true, // Also FCW on this frame
			},
			DriverFacing: model.DriverFacing{
				Status:      "ONLINE",
				DriverState: "ALERT",
			},
		},
		Context: model.Context{TrafficCongestion: false},
	}

	s.AddFrame(&prevFrame)
	s.AddFrame(&triggerFrame)

	det.ProcessFrame(triggerFrame)

	alerts := s.GetAlerts("", "", "TRIP-COLL")

	if len(alerts) != 1 {
		t.Fatalf("expected exactly 1 alert, got %d", len(alerts))
	}

	alert := alerts[0]

	if alert.Type != model.AlertTypeCollision {
		t.Errorf("corroborated impact must produce COLLISION, got: %s", alert.Type)
	}

	if alert.Severity != model.SeverityCritical {
		t.Errorf("COLLISION severity must be CRITICAL, got: %s", alert.Severity)
	}

	if len(alert.CorroboratedBy) < 2 {
		t.Errorf("expected at least 2 corroboration sources, got: %v", alert.CorroboratedBy)
	}
}
