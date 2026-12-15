# 08: Offline-Capable PWA Cache, Quick-Add Outbox & Coolify Production Hardening

**What to build:** Complete the native-feeling Android/iOS PWA experience with IndexedDB read caching (instant boot in poor signal), **Offline Outbox** automatic idempotent sync on reconnect, iOS/Android safe-area + maskable icon + install prompt polish, production security hardening (rate limiting, CSRF protection, security headers), Coolify multi-stage Docker build verification, two-axis `code-review`, and live mobile/desktop browser verification.

**Blocked by:** 03: Shared Family Wallets & Member Roles, 04: Deterministic Affordability Check & Weekly Allowance Guardrails, 05: 4-Bucket Goal Planner, Parallel Portfolio & KPR Stress Test, 06: Bank Statement PDF/CSV Importer & Zero-Residual Reconciliation, 07: External AI Suite (Inbound MCP/API Keys + Outbound BYOK Advisor & Quick Entry)

**Status:** ready-for-agent

- [ ] IndexedDB read cache hydrates Home balances, caps, and recent activity immediately on boot and refreshes in the background when online.
- [ ] Quick-Add entries submitted while offline queue into the **Offline Outbox** with deterministic `idempotency_key`s, show a pending sync badge, and flush automatically upon reconnection without creating duplicates (verified by Vitest).
- [ ] Multi-stage `Dockerfile` and `docker-compose.yml` build and run cleanly end-to-end with PostgreSQL 16, serving `/healthz`, `/api/v1/*`, `/mcp`, and the standalone PWA with rate limiting and security headers.
- [ ] Two-axis `code-review` (Standards + Spec) issues resolved and live mobile (390x844) + desktop (1280x800) browser checks pass cleanly.
