# Indonesia Tax, OJK Fund Audit & KPR Reference

Jurisdiction-specific rules replacing US-centric IRS/401(k)/SEC assumptions. Always verify if new PMK/PP/POJK revisions took effect after your last check.

---

## 1. Indonesian Investment Tax Matrix (PPh Final & Reporting)

Always compare investment vehicles on an **after-tax net yield** basis, never gross headline yield.

| Instrument | Tax Treatment | Legal Basis / Notes | Net Yield Formula |
|---|---|---|---|
| **Reksa Dana (RDPU / RDPT / Saham / USD Mutual Fund)** | **0% at investor level** (*Bukan Objek PPh*) on redemption gains & distributions | UU PPh Pasal 4 ayat (3) huruf i. **Note:** Tax is already deducted *inside* the fund (10% PPh Final on bond coupons, 20% on deposits), so published NAV return is already net of fund-level tax and fees. | `NAV Return` (minus any sub/redemption/wire fee) |
| **Retail SBN (ORI, SR, SBR, ST) & Domestic Bonds** | **10% PPh Final** on coupon and capital gain/discount | PP No. 91 Tahun 2021. Applies to domestic individual taxpayers and mutual funds. | `Gross Coupon * 0.90` |
| **Bank Deposito (IDR & Valas USD/SGD)** | **20% PPh Final** on interest (balances > Rp 7.5M) | PP No. 123 Tahun 2015 / PMK 212/2018. Check LPS deposit insurance cap (Rp 2B per bank) and maximum LPS insured rate (deposits above LPS rate are **not** insured). | `Gross Rate * 0.80` |
| **IDX Listed Equities (BBCA, TLKM, etc.)** | **0.1% PPh Final** on gross sale proceeds (regardless of profit/loss); dividends **0%** if reinvested in Indonesia >= 3 yrs (UU HPP / PMK 18/2021), else **10% PPh Final** | UU PPh Pasal 4(2) & UU HPP. No US-style tax-loss harvesting offset against income. | `Sale Proceeds * 0.999` |
| **Physical Gold (Antam / UBS)** | **0.25% PPh 22** on buy from bullion/manufacturer with NPWP (subject to current PMK); capital gain on personal sale reported under SPT progressive rules if realized | Wide retail buy-sell spread (~8-12% on small bars) dominates short-term cost; treat physical gold as **>= 3-5 year** store of value, not short-term liquidity. | Factor buy-sell spread first |
| **Offshore US ETFs (`SGOV`, `VOO`, etc.)** | **15% US dividend withholding** with valid W-8BEN under US-Indonesia tax treaty (**30%** without); worldwide income (dividends & realized capital gains) subject to Indonesian **progressive PPh** (5% to 35%) on annual SPT | Foreign tax credit (PPh Pasal 24) offsets US withholding up to Indonesian effective rate. Factor wire/FX conversion fees on small tickets. | `Gross * (1 - effective_tax) - FX/wire drag` |

---

## 2. OJK Mutual Fund Forensic Red-Flag Checklist (POJK 23/2016)

Before approving any Indonesian Reksa Dana (IDR or USD), verify every row against the **Prospectus**, **latest Fund Fact Sheet (FFS)**, and **live market data (Bareksa/Bibit/KSEI)**:

| Check | Red Flag / Hard Stop | Why It Matters |
|---|---|---|
| **AUM Survival Threshold** | AUM < **Rp 10B** (converted at BI mid-rate for USD funds) or shrinking post-launch. Practical safety floor: **>= Rp 25B (IDR)** / **>= $2M (USD)**. | Under POJK 23/2016 (Bab XII), OJK mandates **forced dissolution & liquidation** if AUM < Rp 10B within **90 trading days** post-effective OR for **120 consecutive trading days** (or < 10 unitholders for 120 trading days). Redemptions freeze immediately upon dissolution notice. |
| **Fee Cap & Disclosure Drift** | Management fee > **1.0%** (money market) or > **1.5%-2.0%** (bond fund), OR Custodian/Sub/Redemption fee differs between Prospectus and FFS. | High fee caps compress net bond yields; Prospectus-vs-FFS mismatches signal weak internal governance or stale/draft docs. |
| **Bank Wire / Transfer Friction** | Flat USD wire fee ($25-$40 per transfer) when transacting outside custodian/collection banks (e.g., non-BCA/Hana). | On a $1,000 ticket, $40 one-way = **4.0% instant drag** (8.0% round-trip), erasing 1.5-3 years of net bond yield. |
| **Realized Return vs. Risk-Free** | Annualized inception/1Y NAV return trails `3M US T-Bills` (USD) or `top IDR RDPU` (IDR) despite taking credit/duration risk. | Paying active fees + taking EM credit & duration risk for sub-risk-free return is negative alpha. |
| **Liquidity & Gating Terms** | Settlement > `T+3` (e.g., `T+7`), daily redemption cap (e.g., **20% of AUM**), or *serah aset* (in-kind delivery) clauses in a micro-AUM fund. | At $326k AUM, a 20% daily gate is triggered by just $65k of redemptions; unsuitable for emergency or near-term funds. |
| **Portfolio Concentration** | > 40-50% in a single bond series or uninvested cash drag > 30% well past launch. | Violates diversification value proposition; exposes NAV to single-issue liquidity or cash drag. |
| **Draft / Team Polish** | `TBA` effective dates, blank legal/audit chapters, former MI company names copy-pasted, or thin/junior PM bench (< 5 yrs). | Operational governance risk; wait for >= 1 full audited financial year before allocating. |

---

## 3. Indonesian KPR (Mortgage) Stress-Test Standards

Indonesian mortgages typically carry a **1-5 year promo fixed rate** (5.0%-6.5%) followed by a **bank floating rate** (9.5%-12.0%+), which spikes further when Bank Indonesia raises rates.

- **Strict Debt Service Ratio (DSR) Ceiling:** Total monthly debt installments (KPR + all other loans) must stay **<= 35% of verified net monthly income** not just at the promo rate, but at **Typical Floating (9.5%)** and ideally **Stress Floating (11.0%)**.
- **Upfront Cash Requirement:** Budget **20% Down Payment + 7% Closing Costs** (BPHTB 5%, notary/AJB/Balik Nama, KPR provision/appraisal/life & fire insurance) = **27% of property price** in liquid Tier 1/2/3 IDR cash before signing.
- **Documentation Protection:** Banks require clean **SPT Tahunan** (tax filings), stable payroll history (no active job probation), and clean **SLIK OJK** (pay credit cards in full, avoid BNPL/pinjol).
