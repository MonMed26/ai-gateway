# AI Gateway

Reseller LLM platform: multi-provider gateway (OpenAI- & Anthropic-compatible), IDR wallet topup via Paymenku, referral & promo program. Built with Go + Next.js + Postgres + Redis.

## Domains

- `api.domain.com` — Go gateway (proxy + REST + admin + webhook)
- `domain.com` — Next.js dashboard
- `docs.domain.com` — docs site (later)

## Quick start (development)

```bash
# 1. Copy env and fill values
cp .env.example .env

# 2. Bring up Postgres + Redis + backend + frontend
docker compose up --build

# 3. Open
#   Dashboard:  http://localhost:3000
#   Gateway:    http://localhost:8080
#   Caddy:      http://app.localhost  /  http://api.localhost   (optional)
```

Run backend stand-alone:

```bash
cd backend
go run ./cmd/server
```

Run frontend stand-alone:

```bash
cd frontend
npm install
npm run dev
```

## Repo layout

```
backend/        Go server (gateway + dashboard REST + admin REST + webhook)
frontend/       Next.js 15 dashboard (App Router + shadcn/ui)
docker-compose.yml
Caddyfile       reverse proxy for local dev (api.localhost / app.localhost)
.env.example
AGENTS.md       conventions for AI coding agents
```

See `.kiro/plans/` for the detailed architecture plan.
