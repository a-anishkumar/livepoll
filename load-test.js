// k6 load test: simulates N concurrent voters and verifies realtime updates.
// Run with: k6 run --vus 50 --duration 30s load-test.js
//
// Prerequisites:
//   brew install k6  (macOS) or see https://k6.io/docs/get-started/installation/
//
// Adjust BASE_URL and WS_URL to point to your running server.

import http from 'k6/http'
import ws from 'k6/ws'
import { check, sleep } from 'k6'
import { Counter, Rate, Trend } from 'k6/metrics'

const BASE_URL = __ENV.BASE_URL || 'http://localhost:8080'
const WS_URL   = __ENV.WS_URL   || 'ws://localhost:8080'
const POLL_ID  = __ENV.POLL_ID  || 'REPLACE_WITH_REAL_POLL_ID'

const voteOK     = new Rate('vote_ok')
const voteConflict = new Counter('vote_conflict')
const wsUpdates  = new Counter('ws_updates_received')
const voteDuration = new Trend('vote_duration_ms', true)

export const options = {
  scenarios: {
    // 50 concurrent WS watchers
    watchers: {
      executor: 'constant-vus',
      vus: 50,
      duration: '30s',
      exec: 'watchPoll',
    },
    // Ramp up voters: 0 → 100 → 0 over 30s
    voters: {
      executor: 'ramping-vus',
      startVUs: 0,
      stages: [
        { duration: '10s', target: 100 },
        { duration: '10s', target: 100 },
        { duration: '10s', target: 0 },
      ],
      exec: 'castVote',
    },
  },
  thresholds: {
    vote_ok: ['rate>0.5'],      // at least 50% of votes should succeed (rest are duplicates)
    vote_duration_ms: ['p95<2000'], // 95th percentile under 2 seconds
    ws_updates_received: ['count>0'], // at least one WS update received
  },
}

/** Watcher VU: open a WebSocket connection and count updates for 30s. */
export function watchPoll() {
  const url = `${WS_URL}/ws/poll/${POLL_ID}`
  const res = ws.connect(url, {}, function(socket) {
    socket.on('message', (data) => {
      try {
        const msg = JSON.parse(data)
        if (msg.type === 'update' || msg.type === 'viewers') {
          wsUpdates.add(1)
        }
      } catch (_) {}
    })
    socket.on('error', (e) => { /* ignore */ })
    socket.setTimeout(() => socket.close(), 28000)
  })
  check(res, { 'ws connected': (r) => r && r.status === 101 })
}

/** Voter VU: cast one vote per iteration. */
export function castVote() {
  // Fetch the poll to get a valid option ID
  const pollRes = http.get(`${BASE_URL}/api/v1/polls/${POLL_ID}`)
  const pollOK = check(pollRes, { 'poll loaded': (r) => r.status === 200 })
  if (!pollOK) { sleep(1); return }

  const poll = JSON.parse(pollRes.body).poll
  const optionId = poll.options[Math.floor(Math.random() * poll.options.length)].id

  const start = Date.now()
  const voteRes = http.post(
    `${BASE_URL}/api/v1/polls/${POLL_ID}/vote`,
    JSON.stringify({ option_ids: [optionId] }),
    { headers: { 'Content-Type': 'application/json' } }
  )
  voteDuration.add(Date.now() - start)

  if (voteRes.status === 201) {
    voteOK.add(1)
  } else if (voteRes.status === 409) {
    // Already voted — expected for duplicate IPs
    voteConflict.add(1)
  } else {
    voteOK.add(0)
    console.warn(`Unexpected vote status: ${voteRes.status} ${voteRes.body}`)
  }

  sleep(0.5)
}
