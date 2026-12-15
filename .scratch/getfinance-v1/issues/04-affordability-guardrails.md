# 04: Deterministic Affordability Check & Weekly Allowance Guardrails

**What to build:** Add **Weekly Allowance** and monthly expense cap tracking to every **Ledger**, display the **Weekly Allowance** ring and monthly cap progress prominently on **Home**, and ship the 1-tap **"Can I Buy This?"** bottom sheet backed by a pure deterministic Go **Affordability Check** engine (`approve`, `caution`, `block`).

**Blocked by:** 02: Natural Quick-Add & Multi-Currency Double-Entry Ledger

**Status:** ready-for-agent

- [x] **Ledgers** store configurable **Weekly Allowance** and monthly spending caps; Home displays live remaining weekly and monthly headroom calculated solely from real expense **Journal Entries** (excluding transfers and reimbursed splits).
- [x] `POST /api/v1/ledgers/{id}/advisor/check` runs deterministic accounting math (<10ms, zero LLM dependency) returning verdict (`approve`, `caution`, `block`), post-purchase weekly/monthly remaining headroom, liquid runway months, emergency-fund risk flag, and exact days delayed on active **Goal Buckets**.
- [x] Mobile **"Can I Buy This?"** bottom sheet lets a **User** enter an amount + item/category and immediately see a clear verdict card with actionable explanation before spending.
- [x] HTTP API integration tests verify `approve`, `caution`, and `block` verdicts against known worked numeric scenarios.
