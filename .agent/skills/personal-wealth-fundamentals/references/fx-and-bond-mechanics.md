# FX, Fixed Income, Portfolio & Risk Mechanics

Core quantitative formulas distilled from institutional wealth management (`currencies-and-fx`, `fixed-income-sovereign`, `fund-vehicles`, `forward-risk`, `return-calculations`, `asset-allocation`, `rebalancing`). All formulas are implemented and verified in `scripts/wealth_calc.py`.

---

## 1. Currencies & FX Parity

- **Covered Interest Rate Parity (CIP) Forward Rate:**
  `F = S * (1 + r_domestic) / (1 + r_foreign)`
  *(Quote convention: domestic units per 1 foreign unit, e.g., USD/IDR = 18,430 where `r_domestic = r_IDR` and `r_foreign = r_USD`.)*
- **Implied Annual Carry / Forward Premium:**
  `Forward Premium = (F - S) / S = (r_domestic - r_foreign) / (1 + r_foreign)`
- **After-Tax FX Breakeven Depreciation:**
  How much the domestic currency (IDR) must depreciate per year before holding a foreign-currency asset (`r_foreign_net`) beats a domestic asset (`r_domestic_net`):
  `Breakeven_Depr = (1 + r_domestic_net) / (1 + r_foreign_net) - 1`
  - **Decision Rule:** If `Breakeven_Depr` is thin (e.g., 1.5%-2.5% p.a.) while geopolitical/capital-flow tail risk threatens 8%-15% depreciation, the carry trade is **negatively skewed** (small steady carry, sudden crash loss). Maintain a hard-currency reserve rather than chasing thin domestic carry.
- **Real Exchange Rate (Long-Run Purchasing Power):**
  `Real_Rate = Nominal_Rate * (CPI_foreign / CPI_domestic)`
  PPP holds poorly over 1-3 years (capital flows and interest rate differentials dominate), so never rely on PPP alone for near-term (< 3 yr) goals.

---

## 2. Fixed Income: Pricing, Duration & Convexity

- **Bond Price:**
  `P = sum_{t=1..n} [C / (1 + y)^t] + Face / (1 + y)^n`
  *(For semi-annual bonds: `C = Face * coupon / 2`, `y = YTM / 2`, `n = years * 2`.)*
- **Macaulay Duration (`D_mac`):** Weighted average time (in years) to receive discounted cash flows.
- **Modified Duration (`D_mod`):**
  `D_mod = D_mac / (1 + YTM / m)`
  Approximate % price change for a parallel yield shift `dy`:
- **Price Change with Convexity:**
  `dP / P ~= -D_mod * dy + 0.5 * Convexity * (dy)^2`
- **DV01 (Dollar Duration):** `DV01 = D_mod * P * 0.0001` (value change per 1 bp yield move).
- **Rate-Cycle Playbook:**
  - **Central banks hiking (Fed / BI):** Keep duration **< 0.5 years** (money market / 0-3M T-bills) or **floating-rate with floor** (`SBR`/`ST`). Avoid 3-10 yr fixed-rate bond funds taking mark-to-market losses.
  - **Central banks peaking / cutting:** Lock in 2-5 yr fixed-rate sovereign yields (`ORI`/duration bonds) to capture both coupon and positive duration capital gain.

---

## 3. Return Measurement & Fee Drag

- **Time-Weighted Return (TWR):** Chain-links sub-period returns between cash flows: `TWR = prod(1 + r_i) - 1`. Use TWR to evaluate **manager/fund skill** independent of when you deposited or withdrew.
- **Money-Weighted Return (MWR / IRR):** Discount rate setting `NPV(cash flows) = 0`. Use MWR to measure **your actual realized dollar/Rupiah experience** when making irregular contributions.
- **Annualizing Short-Period Returns (exact day count):**
  `R_annual = (1 + R_period)^(365 / days) - 1`
  *(Never multiply a 7-month return by 12/7 linearly; compound properly, and always flag < 1-year tracks as unseasoned.)*
- **Compounded Expense Ratio Drag:**
  `FV_net = PV * (1 + r_gross - ER)^n`
  Expense ratio is the single most reliable negative predictor of future fund performance within an asset class.
- **Wire / Sales Load Breakeven Years:**
  `Breakeven_Years ~= Total_Upfront_and_Exit_Fee_% / Annual_Net_Yield_Advantage_%`
  If a wire/load fee takes > 1 year of excess yield just to break even on a < 3-year horizon, reject the vehicle.

---

## 4. Forward Risk, Stress Testing & Rebalancing

- **Parametric VaR (Single / Multi-Asset):**
  `VaR_alpha = W * z_alpha * sigma_p` (`z = 1.645` for 95%, `2.326` for 99%; `sigma_p = sqrt(w' * Sigma * w)`).
- **Conditional VaR / Expected Shortfall (CVaR):**
  Average loss *given* losses exceed VaR. For normal returns: `CVaR_alpha = W * sigma_p * phi(z_alpha) / (1 - alpha)` (`phi(1.645)/0.05 ~= 2.063` vs `z = 1.645`). Always evaluate CVaR alongside VaR because financial returns have fat tails.
- **Crisis Correlation Rule:** Historical calm-period correlations break down in stress regimes (equities, EM bonds, and EM currencies can fall simultaneously). Always test portfolios with **explicit shock scenarios** (e.g., IDR `-15%`, IDX `-30%`, rates `+200 bps`, gold `+10%` or `-10%`).
- **Threshold Rebalancing:**
  Set Strategic Asset Allocation (SAA) target weights and **+/- 5% absolute tolerance bands** (or calendar semi-annual review with threshold trigger). Prefer **cash-flow rebalancing** (directing new monthly surplus to underweight buckets) over selling appreciated assets to avoid spreads, transaction taxes, and FX conversion fees.
- **Position Sizing / Concentration Cap:**
  Never let a single unseasoned or illiquid vehicle exceed **10% of Liquid Cash** or **5% of Net Worth** without explicit IPS justification.
