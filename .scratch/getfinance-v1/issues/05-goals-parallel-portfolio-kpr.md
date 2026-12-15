# 05: 4-Bucket Goal Planner, Parallel Portfolio & KPR Stress Test

**What to build:** Build the **Goals & Wealth** tab with live **Goal Buckets** linked directly to real **Account** balances (Emergency Fund RDPU, Wedding Fund, House DP + Closing, and **Parallel Portfolio** low-to-moderate risk allocation), interactive salary-growth scenario modeling (`NPER`/`FV`), and a KPR floating-rate 35% DSR stress test (`PMT`).

**Blocked by:** 02: Natural Quick-Add & Multi-Currency Double-Entry Ledger

**Status:** ready-for-agent

- [x] **Users** can create, edit, and link **Goal Buckets** (Emergency, Near-Term Cash Goal, House DP+Closing, **Parallel Portfolio**) to one or more **Accounts**, displaying live funded balance, remaining gap, and `% Funded`.
- [x] Interactive Goal & Parallel Investing Planner calculates monthly investable surplus, 80/20 (editable) goal vs parallel wealth split, months to reach near-term cash targets, and projected **Parallel Portfolio** wealth across editable salary/side-income/partner inputs.
- [x] KPR Stress Test computes exact monthly installments (`PMT`) across promo fixed (5.5%), step-up (7.5%), typical floating (9.5%), and stress floating (11.0%) rates for 15-year and 20-year tenors, flagging `PASS` or `FAIL` against a configurable max DSR (default 35%).
- [x] Go tests verify `PMT`, `FV`, `NPER`, and DSR outputs against independent worked financial examples.
