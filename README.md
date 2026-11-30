# LivePoll — Real-Time Live Polling Web App

A production-quality full-stack live polling application built with **React (Vite, JSX)**, **Go (Gin)**, **MongoDB**, and **Redis** (hashes, Pub/Sub, rate limiting, deduplication, and viewer presence).

## Live Deployment

- **Frontend (Vercel / Netlify):** `https://your-livepoll-frontend.vercel.app` *(replace after deploying)*
- **Backend API & WebSocket (Render / Railway / Fly.io):** `https://your-livepoll-backend.onrender.com` *(replace after deploying)*
- **Health Check:** `https://your-livepoll-backend.onrender.com/health`

---

## Architecture

```mermaid
flowchart TD
    subgraph Client["Browser (React + Vite JSX)"]
        UI["Poll UI\n(Vote / Animated Results)"]
        WS_CLIENT["useWebSocket Hook\n(Auto-reconnect + Backoff)"]
        AUTH_CTX["AuthContext\n(JWT Cookie + Bearer)"]
    end

    subgraph Backend["Go + Gin Backend (Horizontally Scalable)"]
        GIN["Gin Router\n(/api/v1/* + /ws/poll/:id)"]
        MW["Middleware\n(CORS, Auth, Body Limit, Secure Headers)"]
        HANDLERS["Handlers (HTTP Only)"]
        SERVICES["Services (Business Logic)"]
        REPO["Repository (Mongo + Redis)"]
        WS_HUB["WebSocket Hub\n(Per-Poll Rooms)"]
        REDIS_SUB["Redis Subscriber\n(PSUBSCRIBE poll:*:updates)"]
    end

    subgraph Data["Data & Realtime Layer"]
        MONGO[("MongoDB\nusers, polls, votes\nUnique & TTL Indexes")]
        REDIS[("Redis\nHINCRBY counts\nPUBLISH / PSUBSCRIBE\nSETNX dedupe + INCR viewers")]
    end

    UI -->|REST HTTPS| GIN
    WS_CLIENT <-->|WSS| WS_HUB
    GIN --> MW --> HANDLERS --> SERVICES --> REPO
    REPO --> MONGO
    REPO --> REDIS
    SERVICES -->|PUBLISH poll:id:updates| REDIS
    REDIS -->|Pub/Sub fanout to all instances| REDIS_SUB
    REDIS_SUB --> WS_HUB --> WS_CLIENT
```

---

## Tech Stack

- **Frontend:** React 19 (Vite, JavaScript/JSX), Tailwind CSS, React Router, Axios, QRCode (`qrcode.react`), Sonner toasts
- **Backend:** Go 1.22, Gin, Gorilla WebSocket, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, `slog` JSON logging
- **Database:** MongoDB (`users`, `polls`, `votes` collections with unique & TTL indexes)
- **Realtime:** Redis (Hashes for fast reads, Pub/Sub for multi-instance WebSocket fanout, `SET NX` for duplicate vote prevention, sliding-window rate limiter, presence counters)

---

## Folder Structure

```text
.
├── backend/
│   ├── cmd/server/main.go             # App entrypoint, wiring, graceful shutdown
│   ├── internal/
│   │   ├── config/config.go           # Environment loading & validation
│   │   ├── handlers/handlers.go       # HTTP handlers (auth, polls, votes, CSV export)
│   │   ├── middleware/middleware.go   # JWT auth, logging, recovery, security headers, size limit
│   │   ├── models/models.go           # Domain models (User, Poll, Vote)
│   │   ├── realtime/hub.go            # WebSocket hub + Redis Pub/Sub subscriber
│   │   ├── repository/
│   │   │   ├── mongo.go               # MongoDB client, indexes, CRUD, aggregations
│   │   │   ├── mongo_extra.go         # Poll listing for cold-start rebuild
│   │   │   └── redis.go               # Redis hashes, SETNX dedupe, presence, Pub/Sub, rate limit
│   │   ├── services/
│   │   │   ├── services.go            # AuthService & PollService
│   │   │   ├── vote.go                # VoteService & cold-start Redis rebuild
│   │   │   └── vote_test.go           # Unit tests for VoteService
│   │   └── validation/
│   │       ├── validation.go          # Strict server-side input validation
│   │       └── validation_test.go     # Unit tests for validation rules
│   ├── .env.example
│   ├── Dockerfile
│   └── go.mod
├── frontend/
│   ├── src/
│   │   ├── components/                # UI primitives, Navbar, ProtectedRoute, SharePanel
│   │   ├── context/AuthContext.jsx    # JWT auth state
│   │   ├── hooks/useWebSocket.js      # Reconnecting WebSocket hook with backoff
│   │   ├── lib/utils.js               # Helpers (percentages, formatting, class merging)
│   │   ├── pages/                     # Home, Auth, Dashboard, CreatePoll, Poll, 404
│   │   ├── services/                  # Axios client & API functions
│   │   ├── App.jsx
│   │   └── main.jsx
│   ├── .env.example
│   ├── Dockerfile
│   ├── nginx.conf
│   ├── netlify.toml
│   ├── vercel.json
│   └── package.json
├── docker-compose.yml
├── load-test.js                       # k6 concurrent voter & WebSocket watcher test
├── render.yaml
└── README.md
```

---

## Key Design Decisions

1. **Why Redis Pub/Sub for Realtime Fanout?**
   - Each vote triggers `PUBLISH poll:{id}:updates` in Redis.
   - Every backend instance runs a dedicated Redis subscriber (`PSUBSCRIBE poll:*:updates`) that pushes updates into its local in-memory WebSocket rooms.
   - Because Redis acts as the broadcast bus, clients connected to **Instance A** immediately receive votes submitted to **Instance B** without sticky sessions or inter-instance RPC.

2. **How Double Votes Are Prevented (Two-Layer Defense):**
   - **Fast path (Redis):** `SETNX poll:{id}:voter:{sha256(pollID|IP|UserAgent)} 1 EX <ttl>` rejects repeat voters in O(1) before touching MongoDB.
   - **Durable source of truth (MongoDB):** The `votes` collection has a unique compound index on `{ poll_id: 1, voter_fp: 1 }`. Even if Redis restarts or loses volatile state, MongoDB guarantees at most one vote per voter fingerprint per poll.
   - Client-side `localStorage` remembers voted polls for UX convenience, while the server enforces the rule.

3. **How Redis and MongoDB Stay Consistent:**
   - MongoDB is the persistent source of truth.
   - On backend startup (`RebuildRedisFromMongo`), the server aggregates existing vote documents from MongoDB and populates `poll:{id}:counts` Redis hashes, preventing drift after a cold start or Redis restart.
   - On `GET /polls/:id`, if a Redis hash is empty/missing, it falls back to MongoDB aggregation and warms Redis.

4. **Poll Expiry & TTL Index:**
   - The `polls` collection defines a sparse TTL index on `expires_at` (`expireAfterSeconds: 86400`), so expired polls remain readable with an `"expired"` status for 24 hours (returning `410 Gone` on vote attempts) before MongoDB automatically purges them.

5. **Security & Privacy Enforcement:**
   - Passwords hashed with `bcrypt`.
   - JWT signed with `HS256` and sent via both `httpOnly` cookie (`SameSite=None; Secure` in production) and Bearer token.
   - Strict server-side validation (trimmed strings, 2–10 unique options, max lengths, ObjectID verification).
   - Server-side `hide_results` enforcement across `GET /polls/:id`, `GET /polls/:id/export`, and WebSocket fanout so unvoted viewers cannot inspect hidden counts before voting.
   - WebSocket `CheckOrigin` validates against `CORS_ORIGINS` (allowing empty `Origin` only for non-browser CLI/load-test clients), and presence uses Redis ZSET heartbeats (`75s` TTL) so crashed instances self-heal.
   - 1 MB request body limit, security headers (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`), configurable `TRUSTED_PROXIES`, and Redis IP rate limiting on votes.

---

## Running Locally

### Option 1: Docker Compose (Recommended)

```bash
docker compose up --build
```

- Frontend: `http://localhost:5173`
- Backend API: `http://localhost:8080`
- Health Check: `http://localhost:8080/health`

### Option 2: Run Manually

**Prerequisites:** Go 1.22+, Node.js 20+, MongoDB, Redis.

1. **Backend:**
   ```bash
   cd backend
   cp .env.example .env
   go mod tidy
   go run ./cmd/server
   ```

2. **Frontend:**
   ```bash
   cd frontend
   cp .env.example .env.local
   npm install
   npm run dev
   ```

---

## Environment Variables

### Backend (`backend/.env.example`)

| Variable | Description | Example |
|---|---|---|
| `PORT` | HTTP listen port | `8080` |
| `ENV` | `development` or `production` | `production` |
| `JWT_SECRET` | Secret key for signing JWTs | `long-random-secret` |
| `JWT_EXPIRY_HOURS` | Token lifetime in hours | `24` |
| `MONGO_URI` | MongoDB connection string | `mongodb+srv://...` |
| `MONGO_DB` | Database name | `livepoll` |
| `REDIS_ADDR` | Redis `host:port` or `rediss://` URL (Upstash) | `rediss://default:...@...upstash.io:6379` |
| `REDIS_PASSWORD` | Redis password (optional if embedded in URL) | `""` |
| `REDIS_DB` | Redis DB index | `0` |
| `CORS_ORIGINS` | Comma-separated allowed frontend origins | `https://livepoll.vercel.app` |
| `TRUSTED_PROXIES` | Trusted proxy IPs/CIDRs (`*` on Render/Railway) | `127.0.0.1,::1` |
| `RATE_LIMIT_VOTES_PER_MINUTE` | Max vote requests per IP per minute | `10` |

### Frontend (`frontend/.env.example`)

| Variable | Description | Example |
|---|---|---|
| `VITE_API_URL` | Backend REST API base URL | `https://livepoll-backend.onrender.com/api/v1` |
| `VITE_WS_URL` | Backend WebSocket base URL | `wss://livepoll-backend.onrender.com` |

---

## Testing & Load Verification

### Go Unit Tests

```bash
cd backend
go test -v ./...
```

Covers:
- `internal/validation/validation_test.go`: Question length, option count (2–10), blank/duplicate options, single vs multiple choice, invalid option IDs, past expiry.
- `internal/services/vote_test.go`: Vote casting + Pub/Sub emission, Redis duplicate rejection, closed/expired poll rejection, rate limiting, deterministic fingerprinting.

### Realtime & Concurrency Load Test (`load-test.js`)

Uses [k6](https://k6.io/) to open 50 concurrent WebSocket watchers while ramping up to 100 concurrent voters:

```bash
# 1. Create a poll via the UI or API and copy its ID
k6 run -e BASE_URL=http://localhost:8080 -e WS_URL=ws://localhost:8080 -e POLL_ID=<YOUR_POLL_ID> load-test.js
```

---

## Step-by-Step Live Deployment Guide

### 1. Provision MongoDB Atlas (Free M0)
1. Create a free cluster on [MongoDB Atlas](https://www.mongodb.com/atlas).
2. Create a database user and allow network access (`0.0.0.0/0` for Render/Railway dynamic IPs).
3. Copy the connection string (`mongodb+srv://user:pass@cluster.mongodb.net/?retryWrites=true&w=majority`).

### 2. Provision Upstash Redis (Free Tier)
1. Create a Redis database on [Upstash](https://upstash.com/).
2. Copy the **TLS Redis URL** (`rediss://default:<password>@<endpoint>.upstash.io:6379`).
3. Set this directly as `REDIS_ADDR` (the backend natively parses `rediss://` URLs with TLS).

### 3. Deploy Backend to Render (or Railway / Fly.io)
*(Render natively supports WebSockets on `wss://` over HTTPS.)*
1. Push this repository to GitHub.
2. In Render, click **New > Blueprint** (uses `render.yaml`) or **New > Web Service** pointing to `./backend/Dockerfile`.
3. Set environment variables:
   - `ENV=production`
   - `JWT_SECRET=<strong-random-32+-char-string>`
   - `MONGO_URI=<your-atlas-uri>`
   - `MONGO_DB=livepoll`
   - `REDIS_ADDR=<your-upstash-rediss-url>`
   - `CORS_ORIGINS=https://<your-vercel-domain>.vercel.app`
4. Deploy and verify `GET https://<your-backend>.onrender.com/health` returns `{"status":"ok",...}`.

### 4. Deploy Frontend to Vercel (or Netlify)
1. Import the repo in [Vercel](https://vercel.com/) with **Root Directory** set to `frontend`.
2. Framework preset: **Vite** (`npm run build`, output `dist`). `frontend/vercel.json` handles SPA routing.
3. Add environment variables:
   - `VITE_API_URL=https://<your-backend>.onrender.com/api/v1`
   - `VITE_WS_URL=wss://<your-backend>.onrender.com`
4. Deploy, then update `CORS_ORIGINS` on Render if your Vercel URL changed.

---

## Known Limitations

1. **Voter Deduplication Behind Shared NAT/Corporate Proxies:** Because anonymous audience voting does not require login, voter fingerprinting hashes `pollID + IP + User-Agent`. Multiple users on the exact same office Wi-Fi using identical browser versions may share a fingerprint and be blocked after the first vote.
2. **Free-Tier Cold Starts (Render):** On Render's free plan, the Go server spins down after 15 minutes of inactivity; the first request takes ~30–50s to wake up and run `RebuildRedisFromMongo`.
3. **Presence Heartbeat Lag on Hard Crashes:** If a backend instance is killed abruptly (`SIGKILL`), its disconnected sockets drop out of the `poll:{id}:presence` ZSET within 75 seconds rather than instantaneously.
