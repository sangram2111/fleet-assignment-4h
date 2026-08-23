# NOTES.md

## 1. How did you decide an impact was real?

The crash sensor can't tell a pothole from a collision — it just sees g-force. So I look for a second opinion before calling something a COLLISION.

Two things count as corroboration:
- The road camera's FCW fired on the same frame or the two before it (ADAS sees the obstacle before impact)
- Speed dropped by ≥10 kph from the previous frame (the vehicle actually lost momentum)

If neither is present, it's UNVERIFIED_IMPACT and goes to a review queue. In the dataset, the two real hits are 5.2g FRONT with big delta-v and FCW active beforehand. The two fakes are 4.2g VERTICAL with basically zero delta-v — classic potholes. The direction alone is a giveaway, but I stuck to the spec's corroboration rules rather than adding heuristics.

## 2. Where does detection state live?

State lives in the detector goroutine itself — a map keyed by trip_id tracking idle runs (start seq + whether we've fired), and the drowsy debounce is checked by looking at existing alerts in the store.

This works because there's one consumer. If I had two workers sharing a consumer group, a trip's frames could split between them. Worker A sees half the idle run, Worker B sees the other half — neither crosses the 90-frame threshold. Or both see an impact frame and create duplicate alerts.

The fix is either partition by trip_id so all frames for one trip land on one worker, or move per-trip state into Redis (a hash with `idle_start_seq`, `idle_fired`, `last_drowsy_seq`). I'd go with the Redis hash approach in production — it makes workers stateless and you can scale them freely.

## 3. What would you swap the channel for in production?

Redis Streams with a consumer group. The ingest handler XADDs to `fleet:telemetry`, workers call XREADGROUP to claim entries. Streams give durability (messages survive consumer restarts), a pending-entries list for crash recovery, and XACK for explicit completion.

Pub/Sub would be wrong here — it drops messages when no one's listening, so restarting the detector loses frames silently.

With three API instances: ingest stays stateless (all three XADD to the same stream). Workers share the consumer group so each frame is processed once. For live push to dashboards, I'd add a second Pub/Sub channel (`fleet:alerts:live`) that the detector publishes to after creating an alert. Each API instance subscribes and fans out to its own WebSocket connections. The in-process connection list is the thing that breaks with horizontal scaling — you need the broadcast channel to reach clients connected to other instances.

## 4. What did I cut?

- NEAR_MISS (out of scope per instructions)
- Proper snapshot serving — the files on disk use `evt_xxx_road.png` naming but my detector generates different event IDs. I serve from disk by event_id but the mapping isn't wired up for all events. Would fix by copying/symlinking on alert creation.
- Database schema — would use Postgres with frames partitioned by trip_id, alerts indexed on (trip_id, detected_at), and a GIN index for severity filtering
- Acknowledge endpoint
- Frontend polish (error boundaries, loading spinners for snapshots)

With more time I'd add an integration test that ingests all trips and asserts exact alert counts, implement proper snapshot mapping, and add the NEAR_MISS rule with the precedence check (impact takes priority over near-miss on the same frame).

## Libraries

- **Backend:** Go standard library only. No external deps.
- **Frontend:** Vite, react-leaflet + leaflet, react-router-dom
