# 02: Natural Quick-Add & Multi-Currency Double-Entry Ledger

**What to build:** Implement the strict double-entry accounting engine (`SUM(base_amount_minor) == 0` in exact integer **Minor Units**, native multi-currency with stored FX rates) mapped cleanly to five plain-language **Actions** (`spend`, `income`, `move`, `split`, `sync`), along with the 3-second mobile bottom-sheet Quick Add, live **Activity** feed, **Account** CRUD, and real-time Net Worth + account balances on **Home**.

**Blocked by:** 01: Foundation, Auth & Isolated Personal Ledger

**Status:** ready-for-agent

- [x] Recording `spend`, `income`, `move` (internal transfer / CC bill payment / investment move), `split` (**Receivable** + reimbursement), and `sync` creates balanced zero-sum **Journal Lines** in exact integer **Minor Units**.
- [x] Paying a credit card bill or moving funds between asset **Accounts** produces Rp 0 monthly spending impact while updating balances accurately.
- [x] Multi-currency **Accounts** (e.g., USD alongside IDR) store native **Minor Units**, FX rate, and **Base Currency** equivalent, rolling cleanly into Net Worth.
- [x] Unbalanced or cross-ledger **Journal Entries** are rejected atomically; duplicate `idempotency_key` writes return the original entry without double-posting.
- [x] Mobile Quick-Add bottom sheet and **Activity** screen allow creating, filtering, and viewing entries naturally without exposing debit/credit jargon.
