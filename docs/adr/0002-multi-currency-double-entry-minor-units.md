# Multi-Currency Double-Entry Core Stored in Integer Minor Units

Every financial event in GetFinance is recorded as a balanced double-entry **Journal Entry** (`SUM(base_amount_minor) == 0`) with all monetary values stored as 64-bit integer **Minor Units** (`BIGINT`) plus per-line `currency` and `fx_rate_micros`, even though the UI exposes only five plain-language **Actions** (`spend`, `income`, `move`, `split`, `sync`). Enforcing double-entry and multi-currency from migration 001 eliminates floating-point drift, prevents internal transfers and credit card payments from double-counting as expenses, and supports native USD/foreign accounts without a breaking schema rewrite later.

## Consequences

- Every write path (manual quick-add, AI quick-entry, PDF/CSV import, MCP tool) must construct balanced **Journal Lines** through the single ledger module; direct single-row balance mutations are forbidden.
- Statement imports verify `Opening + In - Out == Closing` in exact minor units before committing.
