# GetFinance Connections, AI Agent & AI-Only Scheduler Plan

## Goal Description
Build three cohesive, extensible subsystems in GetFinance so the app can connect to external services, run an in-app AI Agent across your live financial data + external connections, and automate recurring tasks via an AI-managed scheduler:

1. **Extensible Connections Page (Gmail v1)**: A pluggable connector registry (`gmail` first; architected so `google_docs`, `gdrive`, `telegram`, or `webhook` can be added later with zero schema rewrites).
2. **In-App AI Agent**: A tool-calling agent powered by your existing BYOK LLM config (`ai_provider_configs`) that can read/write GetFinance ledger data, use any connected integration (e.g. scrape bank/e-wallet emails in a time range), and manage schedules.
3. **AI-Only Custom Scheduler**: A general-purpose cron scheduler with incremental time-window watermarks (`prev_run_at` -> `now`) and persistent `state_json` for any use case. **Only the AI Agent can create, edit, pause, or delete schedules**; the user UI is a read-only monitor showing active schedules and run logs.

---

## Architecture Overview

```mermaid
flowchart LR
    User["User (PWA)"] -->|Connect / Disconnect| ConnUI["Connections Page"]
    User -->|Chat & Tasks| AgentUI["AI Agent Chat"]
    User -->|Read-Only Monitor| SchedUI["Running Schedules View"]

    ConnUI -->|AES-256-GCM Encrypted Creds| DB[(PostgreSQL)]
    AgentUI --> AgentSvc["internal/agent (Tool-Calling Loop)"]
    SchedWorker["internal/scheduler (30s Ticker)"] -->|Due Schedules + prev_run_at| AgentSvc

    AgentSvc -->|Ledger Tools| LedgerSvc["internal/ledger"]
    AgentSvc -->|Dynamic Connector Tools| ConnReg["internal/connectors Registry"]
    AgentSvc -->|AI-Only Mutators| SchedStore["agent_schedules & runs"]

    ConnReg --> Gmail["Gmail Provider (v1)"]
    ConnReg -.-> GDocs["Google Docs (future)"]
    ConnReg -.-> GDrive["Google Drive (future)"]
    ConnReg -.-> Custom["Webhook / Telegram (future)"]
```

---

## Finalized Decisions (Multi-Tenant & Permissions)

> [!IMPORTANT]
> **1. Multi-Tenant Gmail Connector (Per-User Connections)**
> Every `connections` row is strictly scoped to `(user_id, ledger_id)` with its own AES-256-GCM encrypted credentials, so each user connects their own mailbox independently.
> - **Gmail IMAP + App Password (Primary v1, recommended for multi-tenant)**: True unlimited multi-tenant at \$0 cost, zero Google CASA Tier 2 audit, and refresh tokens never expire. Each user enters their own Gmail + 16-char Google App Password (read-only IMAP `EXAMINE`).
> - **Gmail OAuth2 (`gmail.readonly`, supported in the same registry)**: Uses one server `GOOGLE_CLIENT_ID` / `GOOGLE_CLIENT_SECRET` if configured, ready for small personal/test-user setups and reusable later for `Google Docs` / `Google Drive` (`drive.file` scope does not require CASA).

> [!IMPORTANT]
> **2. Scraped Transactions Mode: Configurable (`review_queue` default + `auto_post` option)**
> - Added `agent_staged_entries` table + **Pending Review** inbox on the AI Agent page (1-tap **Approve**, **Approve All**, or **Reject**).
> - Each prompt or schedule can choose `mode: "review_queue"` (default) or `mode: "auto_post"`, both protected by `idempotency_key = "gmail:<message_id>"`.

> [!NOTE]
> **3. Scheduler Access Boundary**
> - **AI Agent**: Full access (`create`, `edit`, `pause`, `resume`, `delete`, `list`).
> - **Human UI / HTTP API**: Can **Read** (`GET /schedules`, `GET /schedules/{id}/runs`), **Stop/Pause** (`POST /schedules/{id}/stop`), and **Delete** (`DELETE /schedules/{id}`). Humans **cannot create or edit** schedules (no `POST /schedules` or `PATCH /schedules/{id}` routes for humans).

---

## Proposed Changes

### 1. Database Migration (`backend/internal/db/migrations`)

#### [NEW] `004_connections_agent_scheduler.sql`
Four clean, provider-agnostic tables:
1. `connections`:
   - `id UUID PRIMARY KEY`, `user_id UUID NOT NULL`, `ledger_id UUID NOT NULL`
   - `provider TEXT NOT NULL` (`gmail`, `gmail_imap`, future: `google_docs`, `gdrive`, `webhook`)
   - `auth_type TEXT NOT NULL` (`oauth2`, `app_password`, `api_key`)
   - `status TEXT NOT NULL` (`connected`, `expired`, `error`, `disconnected`)
   - `account_label TEXT NOT NULL` (e.g. `user@gmail.com`)
   - `encrypted_credentials BYTEA NOT NULL` (AES-256-GCM encrypted JSON blob via existing `authSvc.EncryptSecret`)
   - `scopes TEXT[]`, `config_json JSONB NOT NULL DEFAULT '{}'`
   - `token_expires_at TIMESTAMPTZ`, `last_synced_at TIMESTAMPTZ`, `last_error TEXT`
2. `agent_conversations` & `agent_messages`:
   - Persists chat history (`role`: `user | assistant | tool`, `content`, `tool_calls_json`, `tool_results_json`) per `(ledger_id, user_id)`.
3. `agent_schedules`:
   - `id UUID PRIMARY KEY`, `ledger_id UUID NOT NULL`, `created_by_user_id UUID NOT NULL`
   - `name TEXT NOT NULL`, `description TEXT NOT NULL`
   - `cron_expr TEXT NOT NULL` (5-field cron, e.g. `0 */6 * * *`), `timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta'`
   - `status TEXT NOT NULL` (`active`, `paused`)
   - `prompt_template TEXT NOT NULL` (supports `{{prev_run_at}}`, `{{current_time}}`, `{{ledger_name}}`)
   - `allowed_connection_ids UUID[] NOT NULL DEFAULT '{}'` (least-privilege scoping per schedule)
   - `config_json JSONB NOT NULL DEFAULT '{}'` (e.g. `{"mode":"auto_post","max_emails":50}`)
   - `state_json JSONB NOT NULL DEFAULT '{}'` (persistent key-value state across runs for any custom use case)
   - `last_cursor_at TIMESTAMPTZ`, `last_run_at TIMESTAMPTZ`, `next_run_at TIMESTAMPTZ NOT NULL`
4. `agent_schedule_runs`:
   - `id UUID PRIMARY KEY`, `schedule_id UUID NOT NULL REFERENCES agent_schedules(id) ON DELETE CASCADE`
   - `status TEXT NOT NULL` (`running`, `success`, `failed`)
   - `cursor_from TIMESTAMPTZ`, `cursor_to TIMESTAMPTZ`
   - `summary TEXT`, `tool_calls_count INT`, `entries_created INT`, `error_message TEXT`
   - `started_at TIMESTAMPTZ`, `finished_at TIMESTAMPTZ`

---

### 2. Extensible Connector Registry (`backend/internal/connectors`)

#### [NEW] `registry.go`
Defines the pluggable `Provider` interface so future connectors (`google_docs`, `gdrive`, `telegram`, etc.) require only 1 file + 1 `Register(...)` call:
- `Metadata() ProviderMeta` (id, display name, description, auth type, required fields/scopes, available vs coming_soon)
- `Tools() []ToolDef` (JSON-schema tool specs exposed dynamically to the AI Agent)
- `ExecuteTool(ctx, creds, toolName, args) (any, error)`
- `TestConnection(ctx, creds) error`
- `RefreshIfNeeded(ctx, creds) (*RefreshedCreds, error)`

#### [NEW] `gmail.go`
Implements Gmail v1 connector:
- Supports OAuth2 (`gmail.readonly`, auto token refresh) and/or IMAP App Password (based on Decision 1).
- Exposes compact, token-efficient tools to the AI Agent:
  - `gmail_search_emails(query, after_iso, before_iso, max_results)`: searches bank/e-wallet emails in the exact time range; returns `message_id`, `date`, `from`, `subject`, `snippet`.
  - `gmail_read_email(message_id)`: fetches full body, strips HTML/CSS noise to clean plain text (capped at ~4 KB per email) so LLM costs stay tiny.
- Built-in rate-limit pacing & retry backoff (prevents Gmail `Total Query Cost` 429 errors).

#### [NEW] `catalog_placeholders.go`
Registers metadata entries for upcoming connectors (`google_docs`, `gdrive`) marked `status: "coming_soon"` so the Connections page immediately shows the extensible catalog.

---

### 3. In-App AI Agent (`backend/internal/agent`)

#### [NEW] `agent.go`
Tool-calling execution engine reusing your existing BYOK LLM config (`ai.Service`):
- Supports structured tool calling across OpenAI / OpenRouter / Gemini / Anthropic providers (extending `ai.Service` with `CompleteWithTools`).
- Safe execution guardrails:
  - Max 12 tool-call steps per run, 90-second timeout per run.
  - Only attaches tools from `connections` that belong to the active ledger (and for scheduled runs, only `allowed_connection_ids`).
  - System prompt automatically injects live ledger context: account names/IDs/currencies (BCA Checking, Credit Card, OCTO Pay, CIMB Payroll, OVO, GoPay, DANA, etc.), expense categories, and deduplication rules (`idempotency_key = "gmail:<message_id>"`, skip internal self-transfers and paired reversals).
- **Tool sets**:
  - **Ledger tools**: `get_balance_sheet`, `list_accounts`, `list_entries`, `record_transaction` (with `idempotency_key`).
  - **Connector tools**: dynamically injected from active connections (`gmail_search_emails`, `gmail_read_email`, and future `gdocs_*`).
  - **AI-Only Scheduler tools**: `create_schedule`, `update_schedule`, `pause_schedule`, `resume_schedule`, `delete_schedule`, `list_schedules`.

---

### 4. AI-Only Custom Scheduler (`backend/internal/scheduler`)

#### [NEW] `scheduler.go`
- Uses `github.com/robfig/cron/v3` to validate cron expressions and compute `next_run_at` in the schedule's timezone (default `Asia/Jakarta`).
- Background worker started in `backend/cmd/server/main.go`:
  - Polls every 30 seconds for due schedules (`status = 'active' AND next_run_at <= NOW()`), claiming them atomically with `FOR UPDATE SKIP LOCKED`.
  - Computes incremental window: `cursor_from = COALESCE(last_cursor_at, NOW() - INTERVAL '24 hours')`, `cursor_to = NOW()`.
  - Renders `prompt_template` with `{{prev_run_at}}`, `{{current_time}}`, and passes `state_json` into the AI Agent.
  - On success: updates `last_cursor_at = cursor_to`, `last_run_at = NOW()`, `next_run_at = nextCron(NOW())`, and records run summary + `entries_created` in `agent_schedule_runs`.
  - On failure: logs `error_message` and leaves `last_cursor_at` unchanged so the next iteration retries the missed time window without losing transactions.

---

### 5. HTTP API (`backend/internal/httpapi/server.go`)

- **Connections** (user-managed, `editor`/`write` for mutations):
  - `GET /api/v1/ledgers/{id}/connectors/catalog` (available + coming soon providers)
  - `GET /api/v1/ledgers/{id}/connections`
  - `POST /api/v1/ledgers/{id}/connections` (connect via API key / App Password, or start OAuth2 flow)
  - `GET /api/v1/connectors/oauth/{provider}/callback` (OAuth2 callback handler, CSRF `state` token validated)
  - `POST /api/v1/ledgers/{id}/connections/{connID}/test`
  - `DELETE /api/v1/ledgers/{id}/connections/{connID}`
- **AI Agent** (`editor`/`write`):
  - `GET /api/v1/ledgers/{id}/agent/conversations`
  - `POST /api/v1/ledgers/{id}/agent/chat` (runs a user message through the tool-calling agent loop and returns reply + tool call trace)
- **Schedules (STRICTLY READ-ONLY for humans, `viewer`/`read`)**:
  - `GET /api/v1/ledgers/{id}/schedules`
  - `GET /api/v1/ledgers/{id}/schedules/{scheduleID}/runs`
  - *(No human `POST`/`PATCH`/`DELETE` routes; all schedule mutations happen exclusively inside `internal/agent`.)*

---

### 6. Frontend UI (`web/src`)

#### [NEW] `web/src/pages/ConnectionsPage.tsx`
- **Connected Services**: cards showing provider icon, account label (`user@gmail.com`), status badge (`Connected`, `Expired`, `Error`), last synced time, **Test**, and **Disconnect**.
- **Available Connectors**: rendered dynamically from `/connectors/catalog` (Gmail active; Google Docs & Google Drive shown as extensible upcoming connectors).

#### [NEW] `web/src/pages/AgentPage.tsx`
Two clean mobile-first tabs (full dark mode support):
1. **AI Agent Chat**:
   - Quick-action starter chips: *"Scrape Gmail transactions (last 7 days)"*, *"Create a daily Gmail sync schedule"*, *"Audit this month's spending"*.
   - Conversational thread showing collapsible tool-call steps (e.g. `gmail_search_emails (12 found)` -> `record_transaction (4 logged)` -> `create_schedule`).
2. **Running Schedules (Read-Only)**:
   - Clear banner: `Schedules are created and managed exclusively by the AI Agent. Ask the Agent in Chat to add, edit, or pause a schedule.`
   - List of all schedules with status badge (`Active` / `Paused`), cron cadence, next run time, last scraped window (`prev_run_at` -> `last_run_at`), attached connections, and expandable run history logs (status, entries created, summary, error).

#### [MODIFY] [Layout.tsx](file:///home/antigravity/get-finance/web/src/components/Layout.tsx) & [App.tsx](file:///home/antigravity/get-finance/web/src/App.tsx)
- Add navigation access to **AI Agent** and **Connections** (keeping mobile bottom nav clean and uncluttered: e.g. `Agent` in main nav / header, `Connections` accessible from both `Agent` and `Settings`).

---

## Verification Plan

### Automated Tests
1. **Backend unit & integration tests**:
   ```bash
   cd /home/antigravity/get-finance/backend
   go vet ./...
   go test -count=1 ./internal/connectors ./internal/agent ./internal/scheduler ./internal/httpapi
   ```
   - Mock Gmail provider returning sample BCA/CIMB/GoPay emails -> verify `agent.Chat` extracts transactions with `gmail:<msg_id>` idempotency keys and skips duplicates on re-run.
   - Verify `scheduler` computes incremental `cursor_from` -> `cursor_to`, advances `last_cursor_at` on success, preserves `last_cursor_at` on failure, and enforces `FOR UPDATE SKIP LOCKED`.
   - Verify HTTP API returns `404`/`405` for any direct human `POST`/`DELETE` to `/schedules`, confirming only the AI Agent can mutate schedules.
   - Verify connector credentials are stored encrypted (never plaintext in DB or API responses).
2. **Frontend tests & build**:
   ```bash
   cd /home/antigravity/get-finance/web
   npm test
   npm run build
   ```

### Manual Verification
1. Open **Connections** -> connect Gmail -> tap **Test** -> verify `Connected`.
2. Open **AI Agent** -> ask *"Scrape my Gmail from Dec 15 to Dec 17 for BCA, CIMB, GoPay, OVO, DANA transactions"* -> verify tool trace and deduplicated entries in Activity.
3. Ask the AI Agent: *"Create a schedule every 6 hours to scrape new bank/e-wallet emails since the previous run"* -> switch to **Running Schedules** tab -> verify the schedule appears with read-only status, next run time, and run logs after execution.
