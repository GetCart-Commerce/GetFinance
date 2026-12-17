-- Extensible Connections, In-App AI Agent Conversations, Review Queue & AI-Only Scheduler

ALTER TABLE journal_entries DROP CONSTRAINT IF EXISTS journal_entries_source_check;
ALTER TABLE journal_entries ADD CONSTRAINT journal_entries_source_check
    CHECK (source IN ('manual', 'ai_chat', 'ai_agent', 'pdf_import', 'csv_import', 'mcp', 'family_transfer'));

-- 1. Multi-tenant External Connections (strictly isolated per user_id + ledger_id)
CREATE TABLE IF NOT EXISTS connections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    provider TEXT NOT NULL,
    auth_type TEXT NOT NULL CHECK (auth_type IN ('app_password', 'oauth2', 'api_key')),
    status TEXT NOT NULL DEFAULT 'connected' CHECK (status IN ('connected', 'expired', 'error', 'disconnected')),
    account_label TEXT NOT NULL,
    encrypted_credentials BYTEA NOT NULL,
    scopes TEXT[] NOT NULL DEFAULT '{}',
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    token_expires_at TIMESTAMPTZ,
    last_synced_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (user_id, ledger_id, provider, account_label)
);
CREATE INDEX IF NOT EXISTS idx_connections_user_ledger ON connections(user_id, ledger_id);
CREATE INDEX IF NOT EXISTS idx_connections_ledger ON connections(ledger_id);

-- 2. In-App AI Agent Conversations & Tool-Calling Message History
CREATE TABLE IF NOT EXISTS agent_conversations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    title TEXT NOT NULL DEFAULT 'New Chat',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agent_conversations_user_ledger
    ON agent_conversations(user_id, ledger_id, updated_at DESC);

CREATE TABLE IF NOT EXISTS agent_messages (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES agent_conversations(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('user', 'assistant', 'tool')),
    content TEXT NOT NULL DEFAULT '',
    tool_calls_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    tool_results_json JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agent_messages_conv
    ON agent_messages(conversation_id, created_at ASC);

-- 3. AI-Only Custom Scheduler & Run Logs
CREATE TABLE IF NOT EXISTS agent_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    cron_expr TEXT NOT NULL,
    timezone TEXT NOT NULL DEFAULT 'Asia/Jakarta',
    status TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active', 'paused')),
    prompt_template TEXT NOT NULL,
    allowed_connection_ids UUID[] NOT NULL DEFAULT '{}',
    config_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    state_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    last_cursor_at TIMESTAMPTZ,
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_agent_schedules_due
    ON agent_schedules(status, next_run_at) WHERE status = 'active';
CREATE INDEX IF NOT EXISTS idx_agent_schedules_ledger
    ON agent_schedules(ledger_id, created_at DESC);

CREATE TABLE IF NOT EXISTS agent_schedule_runs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    schedule_id UUID NOT NULL REFERENCES agent_schedules(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('running', 'success', 'failed')),
    cursor_from TIMESTAMPTZ,
    cursor_to TIMESTAMPTZ,
    summary TEXT NOT NULL DEFAULT '',
    tool_calls_count INT NOT NULL DEFAULT 0,
    entries_created INT NOT NULL DEFAULT 0,
    entries_staged INT NOT NULL DEFAULT 0,
    error_message TEXT NOT NULL DEFAULT '',
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    finished_at TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_agent_schedule_runs_sched
    ON agent_schedule_runs(schedule_id, started_at DESC);

-- 4. Agent Staged Entries (Review Queue Inbox)
CREATE TABLE IF NOT EXISTS agent_staged_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    conversation_id UUID REFERENCES agent_conversations(id) ON DELETE SET NULL,
    schedule_run_id UUID REFERENCES agent_schedule_runs(id) ON DELETE SET NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'approved', 'rejected')),
    tx_date DATE NOT NULL,
    ux_action TEXT NOT NULL CHECK (ux_action IN ('spend', 'income', 'move', 'split', 'sync', 'pass_through')),
    amount_minor BIGINT NOT NULL CHECK (amount_minor > 0),
    currency TEXT NOT NULL DEFAULT 'IDR',
    fx_rate_micros BIGINT NOT NULL DEFAULT 1000000,
    from_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    to_account_id UUID NOT NULL REFERENCES accounts(id) ON DELETE CASCADE,
    merchant TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    idempotency_key TEXT NOT NULL,
    source_connection_id UUID REFERENCES connections(id) ON DELETE SET NULL,
    source_metadata_json JSONB NOT NULL DEFAULT '{}'::jsonb,
    committed_entry_id UUID REFERENCES journal_entries(id) ON DELETE SET NULL,
    reviewed_by UUID REFERENCES users(id) ON DELETE SET NULL,
    reviewed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ledger_id, idempotency_key)
);
CREATE INDEX IF NOT EXISTS idx_agent_staged_entries_ledger_status
    ON agent_staged_entries(ledger_id, status, created_at DESC);
