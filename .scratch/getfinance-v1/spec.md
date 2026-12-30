# Spec: GetFinance v1 (Production Personal & Family Finance PWA)

**Status:** ready-for-agent

## Problem Statement

Individuals managing multiple bank accounts, credit cards, e-wallets, and side income struggle with three compounding failures: manual spreadsheet entry is too slow to maintain daily, naive expense trackers break accounting truth (double-counting credit card payments, internal transfers, and friend/partner splits), and generic apps neither answer "can I safely buy this right now?" nor coordinate shared household cash flow alongside isolated personal finances.

## Solution

GetFinance is a self-hosted, Coolify-ready, mobile-first PWA backed by a Go API and PostgreSQL 16 that enforces strict multi-currency double-entry accounting underneath five plain-language **Actions** (`spend`, `income`, `move`, `split`, `sync`). Every **User** gets an isolated **Personal Ledger** and can create or join **Family Wallets** with role-based permissions. Before spending, a deterministic **Affordability Check** evaluates remaining **Weekly Allowance**, monthly category caps, liquid runway, and **Goal Bucket** delay in milliseconds, optionally enriched by outbound BYOK AI providers (OpenAI, Gemini, Anthropic, Ollama), while external AI assistants and bots connect inbound through scoped API keys and a built-in MCP server. Deterministic Indonesian bank PDF parsers (BCA CC, BCA Tahapan + Pokets + Poket Valas USD, CIMB Payroll, CIMB OCTO Pay), generic CSV import, and optional AI fallback import keep every **Ledger** reconciled to a **Reconciliation Residual** of zero.

## User Stories

1. As a **User**, I want to register with Email and Password or Google OAuth2 so that I can securely access my isolated **Personal Ledger** from any device.
2. As a **User**, I want my **Personal Ledger** pre-seeded with practical default **Accounts** (bank checking, credit card, e-wallet, savings, income, and simplified expense categories) so that I can start logging immediately without setting up a chart of accounts.
3. As a **User**, I want to install GetFinance on Android and iOS home screens as a standalone PWA with safe-area padding, bottom sheets, and Light/Dark mode so that it feels like a native mobile app.
4. As a desktop or tablet **User**, I want the mobile bottom-bar layout to expand seamlessly into a sidebar rail and multi-column dashboard so that monthly reviews and statement imports are effortless on larger screens.
5. As a **User**, I want to record a **Spend**, **Income**, **Move Money** (transfer, CC payment, or investment purchase), **Split / Receivable**, or **Balance Sync** in under 5 seconds without ever seeing accounting jargon ("debit" or "credit"), while the backend enforces zero-sum double-entry **Journal Lines** in exact integer **Minor Units**.
6. As a **User**, I want paying my credit card bill or moving money between my bank, Poket, and investment **Accounts** to have Rp 0 impact on my monthly spending total so that transfers never distort my budget.
7. As a **User**, I want expenses paid on behalf of my partner or friends to be tracked under a **Receivable** **Account** and cleared upon reimbursement so that third-party spending never skews my personal spending or income.
8. As a **User**, I want to hold native multi-currency **Accounts** (such as IDR and USD) inside my **Ledger** with stored FX rates so that USD freelance holdings and foreign card charges roll accurately into my **Base Currency** Net Worth.
9. As a **User**, I want to create a **Family Wallet**, invite family members via link with `owner`, `editor`, or `viewer` roles, and switch **Ledgers** from a top pill selector so that we manage household expenses together without exposing each other's private **Personal Ledgers**.
10. As a **Family Wallet** member, I want every shared **Journal Entry** to tag who paid or contributed (`paid_by_user_id`) and support clean transfers from my **Personal Ledger** into the **Family Wallet** so that pooled family totals and per-member contributions stay transparent.
11. As a **User**, I want to see my remaining **Weekly Allowance** and monthly spending cap right on the Home screen so that I always know my safe spending headroom at a glance.
12. As a **User**, I want to run an instant **Affordability Check** ("Can I buy this?") by entering an amount and category so that I receive a deterministic `approve`, `caution`, or `block` verdict showing remaining weekly/monthly caps, liquid runway impact, and exact days delayed on my active **Goal Buckets**.
13. As a **User**, I want to track my 4 **Goal Buckets** (Emergency Fund, Wedding Fund, House DP + Closing, and **Parallel Portfolio**) linked live to real **Account** balances so that I always see exact `% Funded` progress.
14. As a **User**, I want an interactive Salary Growth & KPR Stress Test calculator inside Goals & Wealth so that I can model income increases, 80/20 parallel investment splits, months to goal (`NPER`), projected **Parallel Portfolio** value (`FV`), and 35% DSR floating-rate mortgage readiness (`PMT`).
15. As a **User**, I want to upload monthly bank statement PDFs (BCA CC, BCA Tahapan + Pokets + Poket Valas USD, CIMB Payroll, CIMB OCTO Pay) or generic CSV files, preview parsed economic vs internal/**Pass-Through** rows with a verified `Opening + In - Out == Closing` check, and commit only deduplicated new entries (`dedup_hash`).
16. As a **User** with an unsupported bank PDF format, I want an optional BYOK AI fallback parser gated by the same arithmetic balance verification so that I can still import statements safely without corrupting my ledger.
17. As a **User**, I want to configure my own encrypted BYOK LLM key (OpenAI, Gemini, Anthropic, or Ollama) in Settings so that I can type natural text (`"ramen 120k pakai bca cc"`) for instant drafted entry or ask follow-up questions on top of my deterministic **Affordability Check**.
18. As a power **User**, I want to generate scoped API keys (`gf_live_...`) and connect external AI assistants (Claude, ChatGPT, Antigravity, Telegram bots, n8n) to GetFinance's built-in MCP server (`/mcp`) and REST API so that external agents can query balances, check affordability, and log spend within permitted **Ledgers**.
19. As a mobile **User** in poor signal, I want GetFinance to boot instantly from a cached app shell, display my last-synced balances from IndexedDB, and let me queue Quick-Add entries into an **Offline Outbox** that syncs automatically via idempotency keys once reconnected.
20. As a self-hosting **User**, I want a single multi-stage `Dockerfile` and `docker-compose.yml` ready for Coolify deployment with automatic SQL migrations, rate limiting, CSRF protection, and `/healthz` checks.

## Implementation Decisions

- **Monorepo & Deployment**: Go HTTP server (`chi`, `pgx/v5`, embedded SQL migrations, `argon2id`) serving `/api/v1/*`, `/mcp`, `/healthz`, and the built Vite React TypeScript PWA static bundle on a single origin (`Dockerfile` + `docker-compose.yml` + `poppler-utils` for `pdftotext`), per ADR-0001.
- **Accounting Engine**: Deep `ledger` module owning double-entry validation (`SUM(base_amount_minor) == 0` across all **Journal Lines**), `BIGINT` integer **Minor Units**, multi-currency `fx_rate_micros`, `idempotency_key` deduplication (for **Offline Outbox**), and `dedup_hash` deduplication (for **Statement Imports**), per ADR-0002.
- **Multi-Tenant Isolation & RBAC**: Every **Ledger** query and write passes through membership middleware enforcing `user_id` + `ledger_id` + role (`owner`, `editor`, `viewer`); **Personal Ledger** rows are strictly unreachable by any other **User**, per ADR-0003.
- **Auth & Security**: Email + Password (`Argon2id` + HttpOnly Secure SameSite cookies with rotating refresh/session tokens), Google OAuth2 (enabled when `GOOGLE_CLIENT_ID`/`GOOGLE_CLIENT_SECRET` are configured), open public signup with IP/route rate limiting, CSRF header/origin enforcement, AES-256-GCM encryption for BYOK LLM keys, and SHA-256 hashed scoped API keys (`gf_live_...`).
- **Deterministic Guardrail + AI**: Pure Go `advisor` module evaluates **Weekly Allowance**, monthly cap, liquid runway, goal delay days, and KPR DSR deterministically first; `ai` module wraps provider-agnostic outbound BYOK adapters (OpenAI-compatible, Gemini, Anthropic, Ollama) and inbound MCP JSON-RPC tool handlers (`/mcp`), per ADR-0004.
- **Statement Ingestion**: Pure Go `importer` module executes `pdftotext` and runs deterministic parsers for BCA CC (Visa + SQ Signature + meterai + FX), BCA Tahapan (Main Checking + Poket Emergency + Poket Other Expenses + Poket Valas USD), CIMB OCTO Sav Payroll Pro, and CIMB OCTO Pay, plus generic CSV parsing and optional BYOK AI extraction fallback. All imports record opening/closing balances and excluded internal/**Pass-Through** audit items.
- **Mobile-First PWA**: React + Vite + TypeScript + Tailwind CSS (`Clean Modern Fintech` Light + Dark theme, `tabular-nums`, safe-area insets, bottom tab bar + center `+` Quick Add expanding to desktop sidebar), `vite-plugin-pwa` Workbox Service Worker, and IndexedDB read cache + **Offline Outbox** sync manager.

## Testing Decisions

Tests live strictly at three pre-agreed high-level seams, verifying external behavior against real dependencies or independent ground truth (never mocking internal collaborators or asserting implementation details):

1. **HTTP API Seam (Go integration tests against real PostgreSQL)**: Exercises auth, **Ledger** isolation, **Family Wallet** RBAC, double-entry zero-sum invariants, multi-currency net worth, **Affordability Check**, **Goal Buckets** + KPR DSR math, and `/mcp` JSON-RPC tools end-to-end.
2. **Statement Parser Seam (Go tests against sample PDF/CSV fixtures)**: Exercises all 4 Indonesian bank parsers and CSV parser directly against sample bank statement PDFs, asserting `Opening + In - Out == Closing` (`Reconciliation Residual == 0`), exact economic/excluded counts, and `dedup_hash` stability.
3. **PWA Offline & Mobile UI Seam (Vitest + Playwright)**: Exercises IndexedDB read cache + **Offline Outbox** idempotency and live mobile (390x844) + desktop (1280x800) UI rendering and interactive flows.

## Out of Scope

- Direct credential-scraping bank connections (BCA/CIMB/Mandiri password storage or automated OTP scraping).
- Tax filing generation (SPT Tahunan PDF export) or automated brokerage order execution.
- Native Swift/Kotlin app store binaries (covered by standalone iOS/Android PWA).

## Further Notes

All domain terms follow `GLOSSARY.md` at repo root. All 4 architectural trade-offs are recorded in `docs/adr/0001` through `0004`.
