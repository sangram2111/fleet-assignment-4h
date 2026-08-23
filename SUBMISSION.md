# Fleet Safety Dashboard — Submission

## Quick Start

### Backend (Go)

```bash
cd backend
go build -o server ./cmd/server/
./server
```

Runs on `http://localhost:8080`. Expects `data/` directory at `../data` relative to the binary (or set `DATA_DIR` env var).

### Frontend (React)

```bash
cd frontend
npm install
npm run dev
```

Runs on `http://localhost:3000`. Proxies API requests to the backend.

### Load Telemetry

With the backend running:

```bash
python3 tools/simulate_live.py --all --speed max \
  --url http://localhost:8080/api/v1/ingest/telemetry \
  --token nxc_demo_token_9f2b41c7
```

