const API_BASE = "/api/v1";
const TOKEN = "nxc_demo_token_9f2b41c7";

async function apiFetch<T>(path: string): Promise<T> {
  const res = await fetch(`${API_BASE}${path}`, {
    headers: { Authorization: `Bearer ${TOKEN}` },
  });
  if (!res.ok) {
    throw new Error(`API error: ${res.status} ${res.statusText}`);
  }
  return res.json();
}

export interface TripItem {
  trip_id: string;
  vehicle: { vehicle_id: string; registration_no: string };
  driver: { driver_id: string; name: string };
  route_name: string;
  status: string;
  started_at: string | null;
  ended_at: string | null;
  distance_km: number;
  duration_s: number;
  frame_count: number;
  alert_counts: { CRITICAL: number; HIGH: number; MEDIUM: number; LOW: number };
}

export interface RoutePoint {
  seq: number;
  lat: number;
  lon: number;
  speed_kph: number;
  recorded_at: string;
}

export interface AlertSummary {
  alert_id: string;
  type: string;
  severity: string;
  seq: number;
  lat: number;
  lon: number;
}

export interface TripRoute {
  trip_id: string;
  point_count: number;
  bbox: [number, number, number, number];
  points: RoutePoint[];
  alerts: AlertSummary[];
}

export interface Alert {
  alert_id: string;
  event_id: string;
  type: string;
  severity: string;
  org_id: string;
  trip_id: string;
  vehicle_id: string;
  driver_id: string;
  detected_at: string;
  trigger_frame_id: string;
  trigger_seq: number;
  location: { lat: number; lon: number };
  speed_kph: number;
  g_force: number;
  snapshots: { road_facing: string | null; driver_facing: string | null };
  corroborated_by: string[] | null;
  message: string;
}

export async function getTrips(): Promise<{ items: TripItem[]; total: number }> {
  return apiFetch("/trips");
}

export async function getTripRoute(tripId: string): Promise<TripRoute> {
  return apiFetch(`/trips/${tripId}/route`);
}

export async function getAlerts(tripId?: string): Promise<{ items: Alert[]; total: number }> {
  const query = tripId ? `?trip_id=${tripId}` : "";
  return apiFetch(`/alerts${query}`);
}

// Fetch snapshot image with auth header, return as object URL for img src.
export async function fetchSnapshot(path: string): Promise<string> {
  const url = path.startsWith("/api/v1") ? path : `/api/v1${path}`;
  const res = await fetch(url, {
    headers: { Authorization: `Bearer ${TOKEN}` },
  });
  if (!res.ok) return "";
  const blob = await res.blob();
  return URL.createObjectURL(blob);
}
