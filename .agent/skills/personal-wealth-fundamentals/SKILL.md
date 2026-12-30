---
name: personal-wealth-fundamentals
description: "Institutional-grade personal finance and wealth management fundamentals adapted for Indonesian and multi-currency (IDR/USD/SGD/Gold) investors. Use when evaluating investment products (mutual funds, SBN, bonds, ETFs, deposits, gold, equities), deciding currency storage under macro/geopolitical shifts, structuring emergency funds and liquidity tiers, calculating return metrics (TWR/MWR/CAGR), bond duration/convexity, CIP FX carry vs depreciation breakeven, fee/wire drag, KPR DSR stress tests, or rebalancing a live GetFinance portfolio."
---

# Personal Wealth Fundamentals (Indonesia & Multi-Currency)

Distilled from institutional portfolio management fundamentals (`core` math + `wealth-management` frameworks) and adapted for Indonesian investors holding multi-currency assets (IDR, USD, SGD, Gold), Indonesian PPh Final tax rules, OJK mutual fund oversight, and live `GetFinance` ledger integration.

## 6-Step Expert Decision Protocol

Follow this exact sequence whenever evaluating an investment product, allocation change, or currency move.

### Step 1: Ground Every Decision in Live GetFinance Data
Never give abstract advice detached from the user's real balance sheet. Before evaluating any product or move:
1. Call `get_balance_sheet` and `list_goals` (via `getfinance-mcp`) to inspect:
   - Total Assets, Liabilities, Net Worth, and Net Liquid Cash (`Liquid Cash - Short-Term Liabilities`).
   - Currency split across IDR liquid, USD/FX liquid, Gold (FX-linked), Equities, and Crypto.
   - Near-term goal funding gaps (Emergency Fund, House DP + Closing, Wedding, Parallel Portfolio) and deadlines.
2. Run `check_affordability` when assessing whether a ticket size breaches weekly/monthly caps or drops liquid runway below the 6-month Emergency Fund floor.

### Step 2: Apply IPS & Constraint Gates (`LLTU+U` + Risk Capacity vs. Willingness)
Every recommendation must pass five IPS constraints:
- **Liquidity:** Near-term cash needs, 6-month emergency reserve, and settlement lag (`T+0` vs `T+7`).
- **Legal / Regulatory:** OJK licensing, POJK 23/2016 minimum AUM (Rp 10B), and custodian segregation.
- **Time Horizon:** Match instrument maturity/horizon to the goal date (never fund an 18-month goal with a >=3-year mark-to-market bond fund or equities).
- **Tax:** Always compute **after-tax net yield** under Indonesian PPh Final rules (see `references/indonesia-tax-and-ojk.md`).
- **Unique Circumstances:** Variable USD freelance/side income, macro/geopolitical FX risk, family support obligations.

**Risk Conflict Rule:** Assess **Risk Ability** (objective capacity: horizon, surplus, income stability) separately from **Risk Willingness** (behavioral comfort). When they conflict, **the lower of the two governs**.

### Step 3: Enforce Liquidity Tiers & Variable-Income Smoothing
Classify every account by access time and price risk before optimizing yield:

| Tier | Access Time | Role | Typical Vehicles (Indonesia / Global) |
|---|---|---|---|
| **Tier 1 (Immediate)** | Same day (`T+0`) | Bills, operational cash, instant reserve | Checking, IDR RDPU with instant redemption, liquid multi-currency FX wallet |
| **Tier 2 (Short-Term)** | 1-3 business days | Core Emergency Fund, near-term goal parking | IDR RDPU (`T+2`), USD/SGD e-Deposito, 0-3M US T-Bill ETF (`SGOV`) |
| **Tier 3 (Medium-Term)** | 1-4 weeks or early-exit friction | 1-3 yr matched goals | Retail SBN (`ORI`/`SR`/`SBR`/`ST`), institutional bond funds (`T+7`) |
| **Tier 4 (Long-Term)** | 30+ days / volatile | Parallel wealth (3-5+ yr horizon) | Broad equity indices, blue-chip stocks, physical gold (long hold), real estate |

- **Variable Income Rule:** If side/freelance income (e.g., Upwork/Alignerr) fluctuates, budget off base salary + conservative trailing average, and maintain a **2-3 month Income Smoothing Reserve** (distinct from catastrophic Emergency Fund).
- **Operational IDR Floor:** Keep at least **3 months of core IDR living expenses** in Tier 1/Tier 2 IDR liquidity so you are never forced to liquidate FX or Gold at an unfavorable time to pay domestic bills.

### Step 4: Asset-Liability Matching & Multi-Currency Overlay
Do not treat IDR vs. USD as an emotional all-or-nothing choice. Separate **asset return** from **currency exposure**:
1. **Compute CIP Carry Cushion & FX Breakeven:** Use `scripts/wealth_calc.py fx` (see `references/fx-and-bond-mechanics.md`).
   - Compare after-tax IDR yield against after-tax USD/SGD yield.
   - Remember **carry-trade crash risk**: high-rate EM currencies earn steady carry in calm markets but suffer fat-tail depreciation during global tightening or capital-flight shocks (e.g., Fed hiking cycles, foreign equity outflows).
2. **Respect Liability Currency & Glide Path:**
   - Holding hard currency (USD, SGD, Gold) is fundamentally sound when domestic carry is thin relative to macro/geopolitical tail risk.
   - However, for **defined IDR liabilities** (e.g., House DP or Wedding within 6-12 months), gradually glide funds into liability-matched IDR instruments (RDPU / floating-with-floor SBN) as closing approaches so a sudden IDR rally does not create a funding shortfall.
3. **Avoid Over-Hedging Blindly:** Count **USD Cash + Physical Gold + Crypto** together when measuring total FX/hard-currency exposure against Net Worth.

### Step 5: Forensic Product & Manager Due Diligence (Five Ps + OJK Audit)
Evaluate every fund or fixed-income product across the **Five Ps** (**Philosophy, Process, People, Performance, Price**) plus these mandatory quantitative checks (full checklist in `references/indonesia-tax-and-ojk.md`):
1. **OJK Survival Scale Check:** Flag any Indonesian mutual fund with AUM below **Rp 10B** (or < Rp 25B practical safety margin) as **mandatory dissolution risk** under POJK 23/2016 (90 trading days post-effective or 120 consecutive trading days below Rp 10B).
2. **Fee & Wire Friction Audit:** Check Management Fee + Custodian Fee + Prospectus-vs-FFS discrepancies + fixed bank transfer/wire fees (e.g., $25-$40 SWIFT/TT on small tickets). Run `scripts/wealth_calc.py fee-drag` to measure breakeven holding period and compounded fee drag.
3. **Realized vs. Marketing Yield:** Annualize actual inception/YTD NAV performance (`scripts/wealth_calc.py returns`) and compare directly against risk-free alternatives (`3M US T-Bills / SGOV` for USD; `IDR RDPU` / `Retail SBN` for IDR). Never accept marketing target returns at face value.
4. **Duration & Rate-Cycle Check:** Run `scripts/wealth_calc.py bond` to quantify `Modified Duration` and `dP/P` under `+100 bps` and `+200 bps` shocks. **During active central bank hiking cycles (Fed or BI), favor ultra-short duration (<0.5y) or floating-rate (`SBR`/`ST`) over medium/long-duration fixed-rate bond funds.**
5. **Liquidity Gates & Concentration:** Check daily redemption gates (e.g., 20% of AUM), `T+7` settlement, in-kind redemption (*serah aset*) clauses, single-issuer concentration, and minimum-ticket concentration (% of liquid cash / Net Worth).

### Step 6: Stress Test & Behavioral Audit
Before finalizing any `APPROVE` / `CAUTION` / `DO NOT INVEST` verdict:
1. Run a multi-factor **Stress Test** (`scripts/wealth_calc.py stress`) assuming crisis correlations spike toward `1.0` (e.g., IDR `-15%`, domestic equities `-30%`, rates `+200 bps`).
2. Audit for **behavioral biases**: recency bias (chasing FX after a 10% move), yield chasing in illiquid/sub-scale products, home bias (100% IDR), panic bias (100% offshore cash ignoring domestic bills), and sunk-cost fallacy.
3. Present a **decisive verdict**, exact IDR/USD numbers, and **2 concrete, better alternatives** (one aligned with domestic goals, one for hard-currency preservation).

## Reference Files & Deterministic Calculator

Load references only when needed for the specific calculation or jurisdiction rule:
- [references/indonesia-tax-and-ojk.md](references/indonesia-tax-and-ojk.md): Indonesian PPh Final tax matrix, OJK POJK 23/2016 fund audit red flags, and KPR floating-rate DSR rules.
- [references/fx-and-bond-mechanics.md](references/fx-and-bond-mechanics.md): CIP/UIP FX parity, Modified Duration & Convexity, TWR vs. MWR, VaR/CVaR stress testing, and rebalancing bands.
- [scripts/wealth_calc.py](scripts/wealth_calc.py): Pure Python 3 stdlib calculator (zero external dependencies). Run `--verify` to validate all formulas, or invoke subcommands (`tvm`, `kpr`, `returns`, `fx`, `bond`, `fee-drag`, `stress`) directly for exact numbers.

```bash
python3 .agent/skills/personal-wealth-fundamentals/scripts/wealth_calc.py --verify
python3 .agent/skills/personal-wealth-fundamentals/scripts/wealth_calc.py --help
```
