# Live Poll

Create an unlisted poll, share a link or QR code, and watch responses arrive in real time. Only creators need an account. A participant can change or withdraw their vote until voting closes.

**[Live demo](https://livepoll-sathish.onrender.com)** · [Deployment guide](DEPLOYMENT.md)

## Try it in two windows

1. Sign up with an email and password. Create a multiple-choice poll with at least two options.
2. Open My Polls in the creator window. Paste the shared link into a private window or scan the QR code on a phone.
3. Vote, change the choice and check that the creator's totals update without refreshing.
4. Close voting from the creator account. The participant should see final results. To try automatic closure, set a one-minute timer when creating another poll.

## Run locally

Install Docker Desktop with Linux containers and Node.js 22.14 or later. From the repository root run the following commands.

```sh
node tools/preview.mjs
docker compose -f compose.preview.yaml up --build -d --wait
```

Open [localhost:9090](http://localhost:9090) using that exact hostname. The preview uses its own MongoDB volume and Redis instance. The first command creates private local voter keys and preserves existing ones. Keep .env.preview out of Git.

```sh
docker compose -f compose.preview.yaml down
```

This stops the preview and preserves poll data. The development setup below uses a separate database.

## Development and tests

Stop the preview before running the development server on port 9090. Use Go 1.24 or later, Node.js 22.14 or later and Docker Compose. In the first terminal run the backend and integration tests.

```sh
docker compose up -d --wait
cd backend
go test ./...
go test -tags=integration -count=1 ./...
go run ./cmd/server
```

In a second terminal, starting at the repository root, run the frontend.

```sh
cd frontend
npm ci
node --test
npm run build
npm run dev
```

Open [127.0.0.1:5173](http://127.0.0.1:5173). Vite proxies API traffic to Go. The integration tests use local MongoDB and Redis and cover concurrent voting, ownership, duplicate submissions, scheduled closure and live updates.

## Design decisions

- **React and Go** share an origin in deployment. Go serves the compiled frontend, REST API and Server-Sent Events (SSE) streams.
- **MongoDB** stores accounts, sessions and polls. Each ballot update checks voting eligibility and the deadline in the same database operation that updates the tallies and poll version.
- **Redis Pub/Sub** signals changes. Go sends fresh snapshots to viewers. Periodic reads recover missed notifications. A degraded subscription shows Delayed.
- **Voting formats** include single or multiple selections, date and time options, five-star ratings and ranking. In rankings, the first choice receives N points and the last receives one. Multiple-selection percentages can sum to more than 100%.
- **Creator access** uses password hashing with Argon2id, server-side sessions and ownership checks. The default idle timeout is 30 minutes with a seven-day absolute limit. Passwords accept 8–128 characters. NIST recommends a 15-character minimum for password-only authentication.

## Limitations

- The free host may sleep during inactivity. Allow time for the first request to wake it.
- One active vote is tied to a browser profile. Clearing cookies or switching profiles can allow additional votes. Scripted cookie creation can exhaust the 1,000-participant cap. Anyone sharing a browser profile can change its vote until closure, even after creator logout.
- Anyone with a poll link can open it. Use a trusted group for sharing. This app is intended for informal decisions.
- Drafts live in browser storage. Custom closing times use India Standard Time. A sleeping server may announce closure late, but expired polls reject new votes.
- Without verified proxy settings, visitors behind the same proxy can share a login rate limit.

## Operations

Use [the deployment guide](DEPLOYMENT.md) for production settings. The app exposes `/readyz` for startup readiness and `/api/health` for dependency diagnostics. The isolated Go probe in `tools/pubsub` reads REDIS_URL from the environment and verifies two TLS publish/subscribe round trips.

Built by [Sathish V](https://github.com/SathishVeera01).
