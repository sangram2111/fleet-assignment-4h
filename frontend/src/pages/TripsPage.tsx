import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { getTrips, TripItem } from "../api/client";

export default function TripsPage() {
  const [trips, setTrips] = useState<TripItem[]>([]);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    getTrips()
      .then((data) => setTrips(data.items || []))
      .catch(console.error)
      .finally(() => setLoading(false));
  }, []);

  if (loading) return <div className="loading">Loading trips...</div>;

  return (
    <div className="trips-page">
      <h1>Trips</h1>
      <table className="trips-table">
        <thead>
          <tr>
            <th>Trip</th>
            <th>Route</th>
            <th>Driver</th>
            <th>Status</th>
            <th>Duration</th>
            <th>Alerts</th>
          </tr>
        </thead>
        <tbody>
          {trips.map((trip) => {
            const totalAlerts =
              trip.alert_counts.CRITICAL +
              trip.alert_counts.HIGH +
              trip.alert_counts.MEDIUM +
              trip.alert_counts.LOW;
            return (
              <tr key={trip.trip_id}>
                <td>
                  <Link to={`/trips/${trip.trip_id}`}>{trip.trip_id}</Link>
                </td>
                <td>{trip.route_name}</td>
                <td>{trip.driver.name}</td>
                <td>
                  <span className={`status status-${trip.status.toLowerCase()}`}>
                    {trip.status.replace(/_/g, " ")}
                  </span>
                </td>
                <td>{formatDuration(trip.duration_s)}</td>
                <td>
                  {totalAlerts > 0 ? (
                    <span className="alert-badge">
                      {trip.alert_counts.CRITICAL > 0 && (
                        <span className="badge critical">{trip.alert_counts.CRITICAL} CRITICAL</span>
                      )}
                      {trip.alert_counts.HIGH > 0 && (
                        <span className="badge high">{trip.alert_counts.HIGH} HIGH</span>
                      )}
                      {trip.alert_counts.MEDIUM > 0 && (
                        <span className="badge medium">{trip.alert_counts.MEDIUM} MED</span>
                      )}
                      {trip.alert_counts.LOW > 0 && (
                        <span className="badge low">{trip.alert_counts.LOW} LOW</span>
                      )}
                    </span>
                  ) : (
                    <span className="no-alerts">None</span>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

function formatDuration(seconds: number): string {
  const m = Math.floor(seconds / 60);
  const s = seconds % 60;
  return `${m}m ${s}s`;
}
