CREATE EXTENSION IF NOT EXISTS "pgcrypto";

-- Users & Auth Sessions
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    password_hash TEXT,
    google_sub TEXT UNIQUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);

-- Ledgers (Personal Ledger + Shared Family Wallets)
CREATE TABLE IF NOT EXISTS ledgers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('personal', 'family')),
    base_currency TEXT NOT NULL DEFAULT 'IDR',
    monthly_expense_cap_minor BIGINT NOT NULL DEFAULT 1000000000, -- Rp 10,000,000.00 (minor unit = 1/100)
    weekly_allowance_minor BIGINT NOT NULL DEFAULT 100000000,    -- Rp 1,000,000.00
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ledger_members (
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    joined_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (ledger_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_ledger_members_user ON ledger_members(user_id);

CREATE TABLE IF NOT EXISTS ledger_invites (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    token_hash TEXT NOT NULL UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('owner', 'editor', 'viewer')),
    invited_email TEXT,
    created_by UUID NOT NULL REFERENCES users(id),
    expires_at TIMESTAMPTZ NOT NULL,
    accepted_by UUID REFERENCES users(id),
    accepted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Double-Entry Accounts
CREATE TABLE IF NOT EXISTS accounts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    account_type TEXT NOT NULL CHECK (account_type IN ('asset', 'liability', 'receivable', 'equity', 'income', 'expense')),
    subtype TEXT NOT NULL DEFAULT 'general',
    currency TEXT NOT NULL DEFAULT 'IDR',
    monthly_budget_minor BIGINT NOT NULL DEFAULT 0,
    is_archived BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ledger_id, name, account_type)
);
CREATE INDEX IF NOT EXISTS idx_accounts_ledger ON accounts(ledger_id);

-- Immutable Double-Entry Journal Entries & Lines
CREATE TABLE IF NOT EXISTS journal_entries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    tx_date DATE NOT NULL,
    ux_action TEXT NOT NULL CHECK (ux_action IN ('spend', 'income', 'move', 'split', 'sync', 'pass_through')),
    description TEXT NOT NULL DEFAULT '',
    merchant TEXT NOT NULL DEFAULT '',
    paid_by_user_id UUID REFERENCES users(id),
    source TEXT NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'ai_chat', 'pdf_import', 'csv_import', 'mcp', 'family_transfer')),
    source_file TEXT NOT NULL DEFAULT '',
    dedup_hash TEXT,
    idempotency_key TEXT,
    notes TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_journal_entries_ledger_date ON journal_entries(ledger_id, tx_date DESC);
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_dedup ON journal_entries(ledger_id, dedup_hash) WHERE dedup_hash IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_journal_entries_idempotency ON journal_entries(ledger_id, idempotency_key) WHERE idempotency_key IS NOT NULL;

CREATE TABLE IF NOT EXISTS journal_lines (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entry_id UUID NOT NULL REFERENCES journal_entries(id) ON DELETE CASCADE,
    account_id UUID NOT NULL REFERENCES accounts(id),
    amount_minor BIGINT NOT NULL,       -- positive = debit, negative = credit (in native currency minor units)
    currency TEXT NOT NULL DEFAULT 'IDR',
    fx_rate_micros BIGINT NOT NULL DEFAULT 1000000, -- 1.000000 = 1,000,000
    base_amount_minor BIGINT NOT NULL   -- SUM(base_amount_minor) per entry MUST equal 0
);
CREATE INDEX IF NOT EXISTS idx_journal_lines_entry ON journal_lines(entry_id);
CREATE INDEX IF NOT EXISTS idx_journal_lines_account ON journal_lines(account_id);

-- Statement Imports & Audit Log
CREATE TABLE IF NOT EXISTS statement_imports (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    file_name TEXT NOT NULL,
    bank_format TEXT NOT NULL,
    account_label TEXT NOT NULL,
    sub_account TEXT NOT NULL DEFAULT '',
    period TEXT NOT NULL,
    currency TEXT NOT NULL DEFAULT 'IDR',
    opening_minor BIGINT NOT NULL,
    total_credit_minor BIGINT NOT NULL,
    total_debit_minor BIGINT NOT NULL,
    closing_minor BIGINT NOT NULL,
    residual_minor BIGINT NOT NULL,
    economic_count INT NOT NULL DEFAULT 0,
    excluded_count INT NOT NULL DEFAULT 0,
    excluded_payload JSONB NOT NULL DEFAULT '[]'::jsonb,
    imported_by UUID NOT NULL REFERENCES users(id),
    imported_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_statement_imports_ledger ON statement_imports(ledger_id, imported_at DESC);

-- Goal Buckets & Parallel Investment / KPR Planner Profile
CREATE TABLE IF NOT EXISTS goals (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    bucket_kind TEXT NOT NULL CHECK (bucket_kind IN ('emergency', 'wedding', 'house_dp', 'house_closing', 'parallel_portfolio', 'custom')),
    target_minor BIGINT NOT NULL DEFAULT 0,
    target_date DATE,
    expected_yield_bps INT NOT NULL DEFAULT 550, -- 5.50% = 550 bps
    risk_tier TEXT NOT NULL DEFAULT 'low' CHECK (risk_tier IN ('cash', 'low', 'low_moderate', 'moderate')),
    vehicle_note TEXT NOT NULL DEFAULT '',
    linked_account_ids UUID[] NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_goals_ledger ON goals(ledger_id);

CREATE TABLE IF NOT EXISTS planner_profiles (
    ledger_id UUID PRIMARY KEY REFERENCES ledgers(id) ON DELETE CASCADE,
    current_salary_minor BIGINT NOT NULL DEFAULT 1500000000,
    target_salary_minor BIGINT NOT NULL DEFAULT 2500000000,
    side_income_minor BIGINT NOT NULL DEFAULT 500000000,
    partner_income_minor BIGINT NOT NULL DEFAULT 0,
    expense_cap_minor BIGINT NOT NULL DEFAULT 1000000000,
    goal_split_pct INT NOT NULL DEFAULT 80,
    parallel_split_pct INT NOT NULL DEFAULT 20,
    house_price_minor BIGINT NOT NULL DEFAULT 100000000000,
    house_dp_pct INT NOT NULL DEFAULT 20,
    house_closing_pct INT NOT NULL DEFAULT 7,
    wedding_target_minor BIGINT NOT NULL DEFAULT 20000000000,
    target_horizon_months INT NOT NULL DEFAULT 24,
    max_dsr_pct INT NOT NULL DEFAULT 35,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- External AI: Scoped Inbound API Keys & Encrypted Outbound BYOK Config
CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL,
    key_prefix TEXT NOT NULL,
    key_hash TEXT NOT NULL UNIQUE,
    scopes TEXT[] NOT NULL DEFAULT ARRAY['read'],
    allowed_ledger_ids UUID[] NOT NULL DEFAULT '{}',
    last_used_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_api_keys_user ON api_keys(user_id);

CREATE TABLE IF NOT EXISTS ai_provider_configs (
    user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (provider IN ('openai', 'gemini', 'anthropic', 'ollama')),
    base_url TEXT NOT NULL DEFAULT '',
    model TEXT NOT NULL DEFAULT '',
    encrypted_api_key BYTEA,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
