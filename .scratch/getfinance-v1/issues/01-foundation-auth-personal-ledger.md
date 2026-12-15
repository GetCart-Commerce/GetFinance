# 01: Foundation, Auth & Isolated Personal Ledger

**What to build:** Initialize the Coolify-ready monorepo (Go API + React/Vite TypeScript PWA + PostgreSQL 16 with embedded migrations), user signup and login via Email/Password (Argon2id + HttpOnly cookies) and Google OAuth2, automatic isolated **Personal Ledger** provisioning with practical default **Accounts** on registration, and the installable mobile-first PWA shell (4-tab bottom bar + center `+`, desktop sidebar extension, Light/Dark theme, manifest + Service Worker).

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [x] A new **User** can register with Email/Password, log in, stay authenticated via HttpOnly cookies, and log out; Google OAuth2 routes activate cleanly when configured.
- [x] Registration automatically creates one isolated **Personal Ledger** (Base Currency IDR) with default **Accounts** (checking, credit card, e-wallet, savings, income, and core expense categories).
- [x] User B cannot read or modify User A's **Personal Ledger** or **Accounts** (HTTP 403/404 verified at the HTTP API seam against real PostgreSQL).
- [x] The mobile-first React/Vite PWA builds cleanly, renders responsive mobile bottom navigation + desktop sidebar with Light/Dark fintech styling, and exposes `/healthz` plus a valid PWA manifest.
