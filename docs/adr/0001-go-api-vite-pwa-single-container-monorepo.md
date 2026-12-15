# Go API + Vite React PWA Single-Container Monorepo for Coolify

We are building GetFinance as a monorepo with a Go HTTP API (`backend/`) and a static React/Vite TypeScript PWA (`web/`) packaged into a single multi-stage Docker container alongside PostgreSQL 16 for Coolify self-hosting. Serving `/api/*`, `/mcp`, and the built PWA static bundle from one Go binary keeps idle VPS memory around 25MB, eliminates CORS configuration between frontend and API, and lets Vite + Workbox deliver an instant-boot offline-capable PWA without SSR hydration friction.

## Considered Options

- **All-in-one Next.js (TypeScript) + PostgreSQL**: Faster single-language DX, rejected because Next.js uses 200-400MB RAM on a small self-hosted VPS and SSR caching complicates native-feeling offline PWA behavior.
- **Rust (Axum) + Vite PWA + PostgreSQL**: Slightly lower runtime memory and compile-time SQL safety, rejected because heavy compile times/RAM (2-4GB) risk OOMing self-hosted Coolify builds and slow solo feature iteration vs Go.
- **Python FastAPI + Vite PWA**: Reuses earlier prototype scripts directly, rejected because Go produces a smaller, faster, zero-runtime-overhead binary and `poppler-utils` (`pdftotext`) gives identical deterministic PDF text extraction inside Alpine.
