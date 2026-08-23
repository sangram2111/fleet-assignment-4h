import { useEffect, useState } from "react";
import { useParams } from "react-router-dom";
import { MapContainer, TileLayer, Polyline, CircleMarker, Popup } from "react-leaflet";
import { getTripRoute, getAlerts, fetchSnapshot, TripRoute, Alert } from "../api/client";
import "leaflet/dist/leaflet.css";

// Severity -> color mapping for markers. Must be distinguishable at a glance.
const SEVERITY_COLORS: Record<string, string> = {
  CRITICAL: "#dc2626", // red
  HIGH: "#ea580c",     // orange
  MEDIUM: "#ca8a04",   // amber
  LOW: "#6b7280",      // gray
};

const SEVERITY_RADIUS: Record<string, number> = {
  CRITICAL: 12,
  HIGH: 10,
  MEDIUM: 8,
  LOW: 7,
};

export default function TripDetailPage() {
  const { id } = useParams<{ id: string }>();
  const [route, setRoute] = useState<TripRoute | null>(null);
  const [alerts, setAlerts] = useState<Alert[]>([]);
  const [selectedAlert, setSelectedAlert] = useState<Alert | null>(null);
  const [snapshots, setSnapshots] = useState<{ road?: string; driver?: string }>({});
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    if (!id) return;
    Promise.all([getTripRoute(id), getAlerts(id)])
      .then(([routeData, alertData]) => {
        setRoute(routeData);
        setAlerts(alertData.items || []);
      })
      .catch(console.error)
      .finally(() => setLoading(false));
  }, [id]);

  // When an alert is selected, fetch its snapshots.
  useEffect(() => {
    if (!selectedAlert) {
      setSnapshots({});
      return;
    }
    const snaps = selectedAlert.snapshots;
    const promises: Promise<void>[] = [];

    if (snaps.road_facing) {
      promises.push(
        fetchSnapshot(snaps.road_facing).then((url) =>
          setSnapshots((prev) => ({ ...prev, road: url }))
        )
      );
    }
    if (snaps.driver_facing) {
      promises.push(
        fetchSnapshot(snaps.driver_facing).then((url) =>
          setSnapshots((prev) => ({ ...prev, driver: url }))
        )
      );
    }
    Promise.all(promises).catch(console.error);
  }, [selectedAlert]);

  if (loading) return <div className="loading">Loading trip detail...</div>;
  if (!route) return <div className="error">Trip not found or no telemetry.</div>;

  // Build polyline from route points.
  const polyline: [number, number][] = route.points.map((p) => [p.lat, p.lon]);

  // Map center from bounding box.
  const center: [number, number] = [
    (route.bbox[0] + route.bbox[2]) / 2,
    (route.bbox[1] + route.bbox[3]) / 2,
  ];

  return (
    <div className="trip-detail-page">
      <h1>Trip {id}</h1>
      <div className="trip-detail-layout">
        {/* Map */}
        <div className="map-container">
          <MapContainer
            center={center}
            zoom={13}
            style={{ height: "500px", width: "100%" }}
            scrollWheelZoom={true}
          >
            <TileLayer
              attribution='&copy; <a href="https://www.openstreetmap.org/copyright">OSM</a>'
              url="https://{s}.tile.openstreetmap.org/{z}/{x}/{y}.png"
            />
            {/* Route polyline */}
            <Polyline positions={polyline} color="#3b82f6" weight={3} opacity={0.8} />

            {/* Event markers — color-coded by severity */}
            {route.alerts.map((a) => (
              <CircleMarker
                key={a.alert_id}
                center={[a.lat, a.lon]}
                radius={SEVERITY_RADIUS[a.severity] || 8}
                pathOptions={{
                  color: SEVERITY_COLORS[a.severity] || "#6b7280",
                  fillColor: SEVERITY_COLORS[a.severity] || "#6b7280",
                  fillOpacity: 0.8,
                  weight: 2,
                }}
                eventHandlers={{
                  click: () => {
                    const full = alerts.find((al) => al.alert_id === a.alert_id);
                    setSelectedAlert(full || null);
                    setSnapshots({});
                  },
                }}
              >
                <Popup>
                  <strong>{a.type}</strong> ({a.severity})
                </Popup>
              </CircleMarker>
            ))}
          </MapContainer>

          {/* Legend */}
          <div className="legend">
            {Object.entries(SEVERITY_COLORS).map(([sev, color]) => (
              <span key={sev} className="legend-item">
                <span className="legend-dot" style={{ backgroundColor: color }}></span>
                {sev}
              </span>
            ))}
          </div>
        </div>

        {/* Alert detail panel */}
        <div className="alert-panel">
          {selectedAlert ? (
            <div className="alert-detail">
              <h3>
                {selectedAlert.type}{" "}
                <span className={`severity-tag ${selectedAlert.severity.toLowerCase()}`}>
                  {selectedAlert.severity}
                </span>
              </h3>
              <dl>
                <dt>Time</dt>
                <dd>{new Date(selectedAlert.detected_at).toLocaleString()}</dd>
                <dt>Speed</dt>
                <dd>{selectedAlert.speed_kph} kph</dd>
                <dt>G-Force</dt>
                <dd>{selectedAlert.g_force.toFixed(2)} g</dd>
                <dt>Location</dt>
                <dd>
                  {selectedAlert.location.lat.toFixed(5)},{" "}
                  {selectedAlert.location.lon.toFixed(5)}
                </dd>
                {selectedAlert.corroborated_by && (
                  <>
                    <dt>Corroborated by</dt>
                    <dd>{selectedAlert.corroborated_by.join(", ")}</dd>
                  </>
                )}
                <dt>Message</dt>
                <dd>{selectedAlert.message}</dd>
              </dl>

              {/* Dashcam stills side by side */}
              <div className="snapshots">
                {snapshots.road && (
                  <div className="snapshot">
                    <h4>Road-Facing</h4>
                    <img src={snapshots.road} alt="Road-facing camera" />
                  </div>
                )}
                {snapshots.driver && (
                  <div className="snapshot">
                    <h4>Driver-Facing</h4>
                    <img src={snapshots.driver} alt="Driver-facing camera" />
                  </div>
                )}
                {!snapshots.road && !snapshots.driver && (
                  <p className="no-snapshots">No snapshots available for this event.</p>
                )}
              </div>
            </div>
          ) : (
            <div className="no-selection">
              <p>Click an event marker on the map to see details and dashcam stills.</p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
