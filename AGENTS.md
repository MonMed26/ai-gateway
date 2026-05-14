# AGENTS.md

Conventions for AI coding agents working on this repo.

## Repo

Monorepo with two apps:

- `backend/` — Go 1.22+ HTTP server (single binary). Routes split by host/path: gateway (`/v1/*`, `/anthropic/v1/*`), dashboard REST (`/api/*`), admin REST (`/api/admin/*`), webhook receiver (`/webhooks/*`). Uses `chi`, `pgx/v5`, `sqlc`, `goose`, `redis/go-redis`, `slog`.
- `frontend/` — Next.js 15 App Router + TypeScript + shadcn/ui + Tailwind v4 + TanStack Query + React Hook Form + Zod.

## Domains (production)

- `api.domain.com` → backend
- `domain.com` → frontend
- `docs.domain.com` → docs site (later, Mintlify/Nextra)

## Backend conventions

- All money in **micro-IDR** (1 IDR = 1_000_000) stored as `bigint`. Convert at the API boundary only.
- Wallet has two buckets: `balance` (real money, refundable) and `bonus_balance` (promo/referral, non-refundable). Charge bonus first, refund to original bucket.
- 100% parameterized SQL via sqlc. Never string-concat queries.
- Provider API keys in DB are AES-GCM encrypted with `MASTER_KEY` env (32-byte base64).
- Logger: `slog` JSON to stdout. Always include `request_id`, `user_id` when in request scope.
- Errors: return JSON `{"error": {"code": "...", "message": "..."}}`. Use HTTP standard codes (401 auth, 402 insufficient balance, 422 validation, 429 rate, 5xx upstream).
- Don't log full API keys, passwords, secrets, or full prompt/response bodies.

## Frontend conventions

- Use shadcn/ui primitives in `components/ui/`. Composite components in `components/`.
- Forms: React Hook Form + Zod resolver.
- Data: TanStack Query, base API client in `lib/api.ts`.
- Auth: backend session cookie is source of truth. Frontend reads via `/api/me`.
- Tailwind v4. Dark mode via `next-themes`.

## Coding rules

- Don't introduce new libraries without justification.
- Match existing file structure and naming.
- Add migrations as new timestamped SQL files in `backend/internal/db/migrations/`.
- After schema changes, regenerate sqlc: `cd backend && sqlc generate`.
- Tests use `testing` + `testcontainers-go` (Postgres + Redis ephemeral) for integration.

## Security checklist for any auth/billing change

- Atomic balance updates (single SQL UPDATE with WHERE on sufficient funds).
- Webhook HMAC verify + timestamp drift ≤ 5 min.
- bcrypt cost 12 for passwords.
- Session cookies: HttpOnly + Secure + SameSite=Lax.
- API keys: store sha256 hash only.
