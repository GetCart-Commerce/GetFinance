# GetFinance

Self-hosted, mobile-first personal and family finance PWA built on strict multi-currency double-entry accounting, deterministic pre-spend guardrails, 4-bucket parallel wealth planning, zero-residual PDF/CSV bank statement ingestion, and bidirectional External AI integration (BYOK LLM + inbound `/mcp` server).

## Architecture

- **Backend**: Go 1.24 (`chi/v5`, `pgx/v5`, `Argon2id`, AES-256-GCM BYOK encryption, embedded PostgreSQL 16 migrations)
- **Frontend**: React 19 + TypeScript + Tailwind CSS v4 + `vite-plugin-pwa` (Workbox standalone PWA, IndexedDB Read Cache + Offline Quick-Add Outbox)
- **Database**: PostgreSQL 16 (`BIGINT` minor units, `SUM(base_amount_minor) == 0` double-entry ledger, strictly isolated personal ledgers and RBAC shared family wallets)
- **Statement Engine**: Deterministic Go PDF parsers via `pdftotext -layout` (BCA Credit Card, BCA Tahapan + Pokets + Poket Valas USD, CIMB Payroll, CIMB OCTO Pay) plus generic CSV and optional BYOK AI fallback, gated by `Opening + In - Out == Closing` zero-residual checks and SHA-256 deduplication.

## Quick Start (Docker / Coolify)

1. Copy `.env.example` to `.env` and set a strong random 32-byte key for `ENCRYPTION_KEY`.
2. Deploy with Docker Compose or point Coolify at this repository using the root `Dockerfile` (single service on port `8080` + PostgreSQL 16):

```bash
docker compose up -d --build
```

3. Open `http://localhost:8080` (or your Coolify HTTPS domain for full Android/iOS PWA installability).

## Local Development (Without Docker)

If you have Go, Node.js, and PostgreSQL installed locally, you can run the full stack without Docker:

```bash
# Start local PostgreSQL (port 5439), Go backend (port 8080), and Vite dev server (port 5173)
make dev

# Or build the frontend and serve everything from the Go backend on http://localhost:8080
make dev-static

# Run backend + frontend test suites against the local PostgreSQL instance
make test

# Stop the local PostgreSQL cluster
make down
```

The runner script (`scripts/dev-local.sh`) initializes a project-local PostgreSQL cluster in `.pgdata/` (no root/sudo required), creates the `getfinance` and `getfinance_test` databases automatically, and uses `-mod=vendor` automatically if `backend/vendor/` is present.

### Environment Variables

See [`.env.example`](.env.example). Key variables:
- `DATABASE_URL`: PostgreSQL 16 connection string
- `ENCRYPTION_KEY`: 32-byte key (or passphrase hashed to 32 bytes) encrypting BYOK LLM API keys at rest
- `APP_URL`: public URL (e.g. `https://finance.yourdomain.com`)
- `COOKIE_SECURE`: set `true` behind HTTPS in production (Coolify Traefik)
- `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET`: optional Google OAuth2 sign-in

## External AI & MCP Integration

- **Inbound (`/mcp` & REST)**: Generate a scoped `gf_live_...` Bearer API key under **Settings & AI** (read-only or read+write, restricted to selected ledgers). Exposed MCP tools:
  - `get_balance_sheet`
  - `get_spending_summary`
  - `check_affordability`
  - `log_expense`
  - `list_goals`
- **Outbound (BYOK)**: Connect OpenAI, Google Gemini, Anthropic, or self-hosted Ollama in **Settings & AI** to power natural-text Quick Entry, AI-enriched Affordability advice, and fallback statement parsing.

## Verification Tests

```bash
# Backend seam tests (HTTP API against real PostgreSQL 16 + Statement Parser against real PDFs/CSV)
cd backend && go test -v ./...

# Frontend offline IndexedDB cache, outbox sync, and formatter tests
cd web && npm test && npm run build
```
