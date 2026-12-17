-- Custom instruments per ledger and manual price quotes. The built-in catalog (fiat, crypto, metals,
-- stocks in lots, funds) is defined in ledger/catalog.go.
-- An account's currency column holds the instrument code (BTC, BBCA, GOLD, USD...).
-- Quantity is stored in the smallest unit of the instrument: 10^-decimals of the display unit.
CREATE TABLE IF NOT EXISTS instruments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE, -- custom instruments only; the system catalog lives in Go (ledger/catalog.go)
    code TEXT NOT NULL,
    name TEXT NOT NULL,
    kind TEXT NOT NULL CHECK (kind IN ('fiat','crypto','metal','stock_idx','stock_foreign','fund','bond','other')),
    unit_label TEXT NOT NULL,
    decimals INT NOT NULL CHECK (decimals BETWEEN 0 AND 10)
);
CREATE UNIQUE INDEX IF NOT EXISTS idx_instruments_scope_code ON instruments (ledger_id, code);

-- price_micros = Rp per 1 display unit (1 BTC, 1 lot, 1 gr, 1 USD) multiplied by 1,000,000
CREATE TABLE IF NOT EXISTS prices (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ledger_id UUID NOT NULL REFERENCES ledgers(id) ON DELETE CASCADE,
    code TEXT NOT NULL,
    price_date DATE NOT NULL,
    price_micros BIGINT NOT NULL CHECK (price_micros >= 0),
    source TEXT NOT NULL DEFAULT 'manual',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (ledger_id, code, price_date)
);
