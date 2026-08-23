# NOTES.md

## 1. How did you decide an impact was real?

Crash sensor fires on potholes too, so I don't trust it alone. I only call it a COLLISION if something else agrees — either the road camera warned about a collision nearby, or the vehicle actually slowed down by ≥10 kph. If nothing else agrees, it's just UNVERIFIED_IMPACT (probably a bad road) and nobody gets woken up.

Result: 2 real collisions (confirmed by camera + speed drop), 2 potholes (no confirmation).

## 2. Where does detection state live?

The detector keeps a small notebook in memory for each trip — "how long has this vehicle been idle?" and "when did I last alert about drowsiness?"

This works because only one worker processes frames. If two workers split the same trip's frames, each only sees half the story and detection breaks. The fix for production: store that notebook in Redis so any worker can read/write it.

## 3. What would you swap the channel for in production?

Redis Streams. It's like a queue that remembers everything — if my detector crashes and restarts, the unprocessed frames are still there waiting. A Go channel loses everything on restart.

With multiple servers: all servers push to the same Redis stream, workers share the load via a consumer group. For live dashboard updates: add a broadcast channel so all servers learn about new alerts, not just the one that detected it.

## 4. What did I cut?

- NEAR_MISS rule
- No database — would use Postgres in production
- No acknowledge endpoint, no frontend polish

With more time: integration test for exact alert counts, fix snapshot serving, add NEAR_MISS rule.

## Libraries

- **Backend:** Go standard library only.
- **Frontend:** Vite, react-leaflet + leaflet, react-router-dom
