# LivePoll — Real-Time Live Polling Web App

A full-stack live polling web application built with **React (Vite, JSX)**, **Go (Gin)**, **MongoDB**, and **Redis**. Users can create polls, share a link or QR code, and watch audience votes stream in real time with no page refresh.

## Live Links

- **GitHub Repository:** https://github.com/a-anishkumar/livepoll
- **Live Frontend (Vercel):** https://livepoll-chi.vercel.app
- **Live Backend API & WebSocket (Render):** https://livepoll-backend-an5z.onrender.com
- **Health Check:** https://livepoll-backend-an5z.onrender.com/health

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
        HANDLERS["Handlers (HTTP Layer)"]
        SERVICES["Services (Business Logic)"]
        REPO["Repository (Mongo + Redis)"]
        WS_HUB["WebSocket Hub\n(Per-Poll Rooms + Hide-Results Guard)"]
        REDIS_SUB["Redis Subscriber\n(PSUBSCRIBE poll:*:updates)"]
    end

    subgraph Data["Data & Realtime Layer"]
        MONGO[("MongoDB Atlas\nusers, polls, votes\nUnique & TTL Indexes")]
        REDIS[("Upstash Redis (TLS)\nHINCRBY counts\nPUBLISH / PSUBSCRIBE\nSETNX dedupe + ZSET presence + Rate limit")]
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

- **Frontend:** React 19 (Vite 8, JavaScript/JSX), Tailwind CSS 3, React Router 7, Axios, Lucide React icons, `qrcode.react`, Sonner toasts
- **Backend:** Go 1.22+, Gin, Gorilla WebSocket, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, structured JSON logging (`log/slog`)
- **Database:** MongoDB (`users`, `polls`, `votes` collections with unique & TTL indexes)
- **Realtime:** Redis (Hashes for fast reads, Pub/Sub for multi-instance WebSocket fanout, `SET NX` for duplicate-vote prevention, sliding-window IP rate limiter, ZSET heartbeat presence)

---

## Implemented Features

- **Core Flow:** Create poll → Share link or QR code → Audience votes without logging in → Live results via WebSocket (`0` page refreshes).
- **Authentication & Ownership:** Bcrypt-hashed passwords + HS256 JWT (`httpOnly` cookie + `Authorization: Bearer` fallback). Only authenticated users can create polls, and only the poll owner can close or delete their polls.
- **Poll Controls:**
  - Single-choice or multiple-choice selection modes
  - Optional expiry timestamp (`expires_at`)
  - Manual close by owner (broadcasts `status: "closed"` in real time to all connected watchers)
  - Optional **Hide results until voted** (enforced server-side on `GET /polls/:id`, `/export`, and per-client WebSocket fanout)
  - Owner dashboard with vote totals, quick copy-link, close, delete, and authenticated CSV export
- **Resilient UI:** Mobile-first responsive layout, dark/light theme toggle, loading skeletons, empty states, toast notifications, offline network banner, exponential-backoff WebSocket reconnection, and accessible labels/focus states.

---

## Folder Structure

```text
.
├── backend/
│   ├── cmd/server/main.go               # Entrypoint, DB/Redis wiring, cold-start rebuild, graceful shutdown
│   ├── internal/
│   │   ├── config/config.go             # Env loading & CORS origin normalization
│   │   ├── handlers/handlers.go         # HTTP handlers (auth, polls, votes, CSV export)
│   │   ├── middleware/middleware.go     # JWT auth, optional WS auth, logging, recovery, headers, size limit
│   │   ├── models/models.go             # User, Poll, PollOption, Vote, PollWithCounts
│   │   ├── realtime/hub.go              # WebSocket hub, ZSET heartbeat, Redis Pub/Sub subscriber
│   │   ├── repository/
│   │   │   ├── mongo.go                 # MongoDB client, unique & TTL indexes, CRUD, aggregations
│   │   │   ├── mongo_extra.go           # Poll listing for cold-start rebuild
│   │   │   └── redis.go                 # Hashes, SETNX dedupe, ZSET presence, Pub/Sub, rate limit, TLS URL parser
│   │   ├── services/
│   │   │   ├── services.go              # AuthService & PollService (GetPollForViewer, ClosePoll, DeletePoll)
│   │   │   ├── vote.go                  # VoteService (rate limit, dedupe + rollback, HINCRBY, publish) & cold-start rebuild
│   │   │   └── vote_test.go             # Unit tests for VoteService
│   │   └── validation/
│   │       ├── validation.go            # Server-side input validation (question, 2–10 unique options, expiry, ObjectIDs)
│   │       └── validation_test.go       # Unit tests for validation rules
│   ├── .env.example
│   ├── Dockerfile
│   ├── go.mod
│   └── go.sum
├── frontend/
│   ├── public/favicon.svg               # Custom LivePoll SVG icon
│   ├── src/
│   │   ├── components/
│   │   │   ├── ui/index.jsx             # Button, Input, Card, Badge, Skeleton, LiveIndicator, ProgressBar, ThemeToggle, EmptyState, Spinner
│   │   │   ├── Navbar.jsx
│   │   │   ├── ProtectedRoute.jsx
│   │   │   └── SharePanel.jsx           # Copy link + QR code
│   │   ├── context/AuthContext.jsx      # JWT session & auth state
│   │   ├── hooks/useWebSocket.js        # Auto-reconnecting WebSocket hook with backoff & online listener
│   │   ├── lib/utils.js                 # Class merging, vote totals, percentages, date/time helpers
│   │   ├── pages/
│   │   │   ├── HomePage.jsx             # Landing page & 404 page
│   │   │   ├── AuthPages.jsx            # Login & Signup pages
│   │   │   ├── DashboardPage.jsx        # Owner dashboard
│   │   │   ├── CreatePollPage.jsx       # Poll creation form
│   │   │   └── PollPage.jsx             # Public voting & live results page
│   │   ├── services/
│   │   │   ├── api.js                   # Axios client & JWT interceptor
│   │   │   └── polls.js                 # Auth, poll CRUD, vote, and blob CSV export API calls
│   │   ├── App.jsx
│   │   ├── index.css
│   │   └── main.jsx
│   ├── .env.example
│   ├── Dockerfile
│   ├── index.html
│   ├── jsconfig.json
│   ├── netlify.toml
│   ├── nginx.conf
│   ├── package.json
│   ├── postcss.config.js
│   ├── tailwind.config.js
│   ├── vercel.json
│   └── vite.config.js
├── docker-compose.yml
├── load-test.js                         # k6 concurrent voter & WebSocket watcher test
├── render.yaml                          # Render Docker deployment blueprint
└── README.md
```

---

## API & WebSocket Endpoints

| Method & Path | Auth | Description |
|---|---|---|
| `GET /health` | Public | Health check (`{"status":"ok","time":...}`) |
| `POST /api/v1/auth/signup` | Public | Create user account, sets cookie + returns JWT |
| `POST /api/v1/auth/login` | Public | Authenticate user, sets cookie + returns JWT |
| `POST /api/v1/auth/logout` | Public | Clear auth cookie |
| `GET /api/v1/auth/me` | Required | Fetch current authenticated user |
| `POST /api/v1/polls` | Required | Create a new poll (validated server-side) |
| `GET /api/v1/polls/my` | Required | List polls created by current user with live counts |
| `GET /api/v1/polls/:id` | Optional | Fetch poll & counts (redacted if `hide_results` active and unvoted) |
| `PATCH /api/v1/polls/:id/close` | Owner | Close poll and broadcast `status: "closed"` over WebSocket |
| `DELETE /api/v1/polls/:id` | Owner | Delete poll, its votes, and Redis keys; broadcast `"deleted"` |
| `POST /api/v1/polls/:id/vote` | Public | Cast vote (rate-limited, deduplicated, updates Redis + Mongo + Pub/Sub) |
| `GET /api/v1/polls/:id/export` | Optional | Download CSV results (`403` while hidden unless owner or voted) |
| `GET /ws/poll/:id` | Optional | WebSocket stream (`viewers`, `update`, `status`, `deleted`) |

---

## Key Design Decisions

1. **Redis Pub/Sub for Multi-Instance Realtime Fanout:**
   - Every accepted vote, poll close, or deletion publishes an event to `poll:{id}:updates`.
   - Every backend instance subscribes to `poll:*:updates` (`PSUBSCRIBE`) and pushes messages to its local WebSocket rooms, so viewers on different backend replicas stay in sync without sticky sessions.

2. **Two-Layer Double-Vote Prevention:**
   - **Fast path (Redis):** `SETNX poll:{id}:voter:{sha256(pollID|IP|UserAgent)} 1` with TTL rejects repeat voters in O(1) before hitting MongoDB. If a transient MongoDB write failure occurs, the Redis lock is rolled back via `DEL`.
   - **Durable source of truth (MongoDB):** The `votes` collection enforces a unique compound index on `{ poll_id: 1, voter_fp: 1 }`. Client-side `localStorage` remembers voted polls for UX convenience only.

3. **Redis & MongoDB Consistency:**
   - MongoDB is the persistent source of truth. On startup, `RebuildRedisFromMongo` aggregates vote documents from MongoDB and populates `poll:{id}:counts` hashes. On cache miss in `GetPollForViewer`, counts are rebuilt from MongoDB and cached in Redis.

4. **Poll Expiry & Grace Period:**
   - `polls.expires_at` uses a sparse MongoDB TTL index with `expireAfterSeconds: 86400`, while `GetPollForViewer` and `CastVote` evaluate expiry immediately against `time.Now()`. Expired polls render the `"expired"` state and reject new votes (`410 Gone`) for 24 hours before MongoDB automatically removes them.

5. **Crash-Safe Presence & Server-Enforced Privacy:**
   - Viewers are tracked in a Redis ZSET (`poll:{id}:presence`) keyed by connection ID and refreshed every 30s on the WebSocket ping loop (`75s` stale expiry), avoiding negative or permanently stuck counts if a server crashes.
   - `hide_results` is enforced server-side across REST (`GET /polls/:id`), CSV export (`403`), and WebSocket broadcasts (per-client redaction for unvoted viewers).

---

## Running Locally

### Option 1: Docker Compose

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
| `REDIS_ADDR` | Redis `host:port` or `redis://` / `rediss://` URL | `rediss://default:...@...upstash.io:6379` |
| `REDIS_PASSWORD` | Redis password (optional if embedded in URL) | `""` |
| `REDIS_DB` | Redis DB index | `0` |
| `CORS_ORIGINS` | Comma-separated allowed frontend origins | `https://livepoll-chi.vercel.app` |
| `TRUSTED_PROXIES` | Trusted proxy IPs/CIDRs (`*` on Render/Railway) | `127.0.0.1,::1` |
| `RATE_LIMIT_VOTES_PER_MINUTE` | Max vote requests per IP per minute | `10` |

### Frontend (`frontend/.env.example`)

| Variable | Description | Example |
|---|---|---|
| `VITE_API_URL` | Backend REST API base URL | `https://livepoll-backend-an5z.onrender.com/api/v1` |
| `VITE_WS_URL` | Backend WebSocket base URL | `wss://livepoll-backend-an5z.onrender.com` |

---

## Testing & Load Verification

### Go Unit Tests

```bash
cd backend
go test -v ./...
```

- `internal/validation/validation_test.go` (9 tests): question trimming/length, 2–10 non-empty unique options, single vs. multiple choice, invalid option IDs, past expiry.
- `internal/services/vote_test.go` (10 tests): vote casting + Pub/Sub emission, Redis rollback on transient DB error, duplicate rejection, closed/expired poll rejection, rate limiting, deterministic fingerprinting, count aggregation.

### Frontend Production Build

```bash
cd frontend
npm run build
```

### Realtime & Concurrency Load Test (`load-test.js`)

Uses [k6](https://k6.io/) to open 50 concurrent WebSocket watchers while ramping up to 100 concurrent voters:

```bash
k6 run -e BASE_URL=http://localhost:8080 -e WS_URL=ws://localhost:8080 -e POLL_ID=<YOUR_POLL_ID> load-test.js
```

---

## Step-by-Step Live Deployment Guide

1. **MongoDB Atlas (Free M0):** Create a cluster, create a DB user, allow `0.0.0.0/0` in **Network Access**, and copy the `mongodb+srv://...` URI.
2. **Upstash Redis (Free Tier):** Create a Redis database and copy its TLS URL (`rediss://...`) for `REDIS_ADDR`.
3. **Render (Backend):** Deploy `backend/Dockerfile` (or via `render.yaml`), set `ENV=production`, `TRUSTED_PROXIES=*`, `MONGO_URI`, `MONGO_DB`, `REDIS_ADDR`, `JWT_SECRET`, and `CORS_ORIGINS`, and set **Health Check Path** to `/health`.
4. **Vercel (Frontend):** Import the repo with **Root Directory** `frontend` (`frontend/vercel.json` handles SPA rewrites), set `VITE_API_URL` and `VITE_WS_URL` to your Render `https://` / `wss://` URLs, deploy, and ensure `CORS_ORIGINS` on Render matches your Vercel domain.

---

## Known Limitations

1. **Voter Deduplication Behind Shared NAT/Corporate Proxies:** Because audience voting requires no login, voter fingerprinting hashes `pollID + IP + User-Agent`. Multiple users on the same shared Wi-Fi using identical browser User-Agents share a fingerprint and will be blocked after the first vote.
2. **Free-Tier Cold Starts (Render):** On Render's free plan, the backend spins down after 15 minutes of inactivity; the first request takes ~30–50s to wake up and run `RebuildRedisFromMongo`.
3. **Presence Heartbeat Lag on Hard Crashes:** If a backend container is killed abruptly (`SIGKILL`), its sockets age out of the `poll:{id}:presence` ZSET within 75 seconds rather than immediately.
4. **Single-Origin Load-Test Behavior:** Running `load-test.js` from a single IP triggers duplicate-vote (`409`) and IP rate-limit (`429`) protections after the first vote unless tested across distributed client IPs or with a higher dev rate limit.
