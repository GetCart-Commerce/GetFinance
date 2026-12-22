#!/usr/bin/env python3
"""Deterministic personal wealth & investment fundamentals calculator.

Pure Python 3 standard library implementation (zero external dependencies)
distilled from institutional finance fundamentals and adapted for Indonesian
and multi-currency (IDR/USD/SGD/Gold) personal portfolios.

Run `--verify` to execute the self-test suite, or `--help` to inspect CLI tools.
"""

from __future__ import annotations

import argparse
import json
import math
import sys
from typing import Dict, List, Sequence, Tuple


# ---------------------------------------------------------------------------
# 1. Time Value of Money & KPR Mortgage Stress Testing
# ---------------------------------------------------------------------------

def future_value(pv: float, rate_per_period: float, n_periods: int, pmt: float = 0.0) -> float:
    """Future value of a lump sum plus optional end-of-period level payments."""
    if n_periods < 0:
        raise ValueError("n_periods must be non-negative")
    if abs(rate_per_period) < 1e-12:
        return pv + pmt * n_periods
    growth = (1.0 + rate_per_period) ** n_periods
    return pv * growth + pmt * ((growth - 1.0) / rate_per_period)


def present_value(fv: float, rate_per_period: float, n_periods: int, pmt: float = 0.0) -> float:
    """Present value of a future lump sum plus optional ordinary annuity payments."""
    if n_periods < 0:
        raise ValueError("n_periods must be non-negative")
    if abs(rate_per_period) < 1e-12:
        return fv + pmt * n_periods
    disc = (1.0 + rate_per_period) ** (-n_periods)
    return fv * disc + pmt * ((1.0 - disc) / rate_per_period)


def required_monthly_savings(
    target_fv: float,
    current_pv: float,
    annual_rate: float,
    months: int,
) -> float:
    """Monthly savings required to reach target_fv in `months` at `annual_rate`."""
    if months <= 0:
        raise ValueError("months must be positive")
    r = annual_rate / 12.0
    fv_existing = future_value(current_pv, r, months)
    shortfall = max(0.0, target_fv - fv_existing)
    if shortfall == 0.0:
        return 0.0
    if abs(r) < 1e-12:
        return shortfall / months
    return shortfall * r / ((1.0 + r) ** months - 1.0)


def loan_monthly_payment(principal: float, annual_rate: float, years: int) -> float:
    """Standard amortizing monthly loan / KPR payment."""
    if principal < 0 or years <= 0:
        raise ValueError("principal must be >= 0 and years > 0")
    n = years * 12
    r = annual_rate / 12.0
    if abs(r) < 1e-12:
        return principal / n
    return principal * (r * (1.0 + r) ** n) / ((1.0 + r) ** n - 1.0)


def real_rate(nominal_rate: float, inflation_rate: float) -> float:
    """Exact Fisher equation real interest rate."""
    return (1.0 + nominal_rate) / (1.0 + inflation_rate) - 1.0


def kpr_stress_test(
    property_price: float,
    dp_pct: float,
    closing_pct: float,
    net_monthly_income: float,
    max_dsr_pct: float = 0.35,
    rates: Sequence[Tuple[str, float, int]] = (
        ("Promo Fixed (20Y)", 0.055, 20),
        ("Mid Step-Up (20Y)", 0.075, 20),
        ("Typical Floating (20Y)", 0.095, 20),
        ("Stress Floating (20Y)", 0.110, 20),
        ("Typical Floating (15Y)", 0.095, 15),
        ("Stress Floating (15Y)", 0.110, 15),
    ),
) -> Dict[str, object]:
    """Run Indonesian KPR upfront cash and multi-rate DSR stress test."""
    loan = property_price * (1.0 - dp_pct)
    dp_amount = property_price * dp_pct
    closing_amount = property_price * closing_pct
    rows = []
    for label, rate, yrs in rates:
        pmt = loan_monthly_payment(loan, rate, yrs)
        dsr = pmt / net_monthly_income if net_monthly_income > 0 else float("inf")
        min_income = pmt / max_dsr_pct
        rows.append(
            {
                "scenario": label,
                "annual_rate_pct": round(rate * 100.0, 2),
                "tenor_years": yrs,
                "monthly_installment": round(pmt, 2),
                "dsr_pct": round(dsr * 100.0, 2),
                "min_required_income": round(min_income, 2),
                "status": "PASS" if dsr <= max_dsr_pct else "FAIL",
            }
        )
    return {
        "property_price": property_price,
        "loan_amount": round(loan, 2),
        "dp_plus_closing": round(dp_amount + closing_amount, 2),
        "dp_amount": round(dp_amount, 2),
        "closing_amount": round(closing_amount, 2),
        "net_monthly_income": net_monthly_income,
        "max_dsr_pct": round(max_dsr_pct * 100.0, 2),
        "scenarios": rows,
    }


# ---------------------------------------------------------------------------
# 2. Return Calculations (TWR, MWR/IRR, CAGR, Annualization)
# ---------------------------------------------------------------------------

def time_weighted_return(sub_period_returns: Sequence[float]) -> float:
    """Chain-link sub-period returns to compute TWR."""
    prod = 1.0
    for r in sub_period_returns:
        prod *= 1.0 + r
    return prod - 1.0


def cagr(start_value: float, end_value: float, years: float) -> float:
    """Compound annual growth rate."""
    if start_value <= 0 or end_value <= 0 or years <= 0:
        raise ValueError("start_value, end_value, and years must be positive")
    return (end_value / start_value) ** (1.0 / years) - 1.0


def annualize_return(period_return: float, days: float) -> float:
    """Exact 365-day compounded annualization of a holding-period return."""
    if days <= 0:
        raise ValueError("days must be positive")
    return (1.0 + period_return) ** (365.0 / days) - 1.0


def irr(cash_flows: Sequence[float], tol: float = 1e-10, max_iter: int = 200) -> float:
    """Internal Rate of Return (MWR) via safeguarded Newton-Raphson / bisection."""
    if len(cash_flows) < 2:
        raise ValueError("Need at least two cash flows")
    if not (any(c < 0 for c in cash_flows) and any(c > 0 for c in cash_flows)):
        raise ValueError("Cash flows must contain both negative and positive values")

    def npv(rate: float) -> float:
        return sum(cf / ((1.0 + rate) ** t) for t, cf in enumerate(cash_flows))

    def d_npv(rate: float) -> float:
        return sum(-t * cf / ((1.0 + rate) ** (t + 1)) for t, cf in enumerate(cash_flows) if t > 0)

    r = 0.1
    for _ in range(max_iter):
        val = npv(r)
        if abs(val) < tol:
            return r
        deriv = d_npv(r)
        if abs(deriv) < 1e-14:
            break
        nxt = r - val / deriv
        if nxt <= -0.9999 or nxt > 100.0:
            break
        r = nxt

    # Fallback bisection on [-0.99, 10.0]
    lo, hi = -0.99, 10.0
    f_lo, f_hi = npv(lo), npv(hi)
    if f_lo * f_hi > 0:
        raise ValueError("IRR did not converge within [-99%, 1000%]")
    for _ in range(max_iter):
        mid = 0.5 * (lo + hi)
        f_mid = npv(mid)
        if abs(f_mid) < tol or (hi - lo) < tol:
            return mid
        if f_lo * f_mid <= 0:
            hi, f_hi = mid, f_mid
        else:
            lo, f_lo = mid, f_mid
    return 0.5 * (lo + hi)


# ---------------------------------------------------------------------------
# 3. FX & Multi-Currency Parity (CIP, Carry Cushion, Breakeven Depreciation)
# ---------------------------------------------------------------------------

def cip_forward_rate(
    spot: float,
    r_domestic: float,
    r_foreign: float,
    years: float = 1.0,
) -> Dict[str, float]:
    """Covered Interest Rate Parity forward rate & carry cushion.

    Convention: `spot` is domestic units per 1 foreign unit (e.g., USD/IDR = 18430).
    """
    if spot <= 0 or years <= 0:
        raise ValueError("spot and years must be positive")
    fwd = spot * (((1.0 + r_domestic) / (1.0 + r_foreign)) ** years)
    total_prem = (fwd - spot) / spot
    ann_prem = (1.0 + r_domestic) / (1.0 + r_foreign) - 1.0
    return {
        "spot": spot,
        "forward_rate": round(fwd, 4),
        "total_forward_premium_pct": round(total_prem * 100.0, 4),
        "annualized_carry_cushion_pct": round(ann_prem * 100.0, 4),
    }


def fx_breakeven_depreciation(
    r_domestic_gross: float,
    tax_domestic: float,
    r_foreign_gross: float,
    tax_foreign: float,
) -> Dict[str, float]:
    """Annual domestic currency depreciation needed for foreign asset to match domestic after tax."""
    r_dom_net = r_domestic_gross * (1.0 - tax_domestic)
    r_for_net = r_foreign_gross * (1.0 - tax_foreign)
    breakeven = (1.0 + r_dom_net) / (1.0 + r_for_net) - 1.0
    return {
        "domestic_net_yield_pct": round(r_dom_net * 100.0, 4),
        "foreign_net_yield_pct": round(r_for_net * 100.0, 4),
        "annual_breakeven_depreciation_pct": round(breakeven * 100.0, 4),
    }


# ---------------------------------------------------------------------------
# 4. Fixed Income Pricing, Duration, Convexity & Rate-Shock Analysis
# ---------------------------------------------------------------------------

def bond_analytics(
    face: float,
    coupon_rate: float,
    ytm: float,
    years: float,
    freq: int = 2,
    shock_bps: Sequence[int] = (-100, 50, 100, 200),
) -> Dict[str, object]:
    """Exact option-free bond pricing, Macaulay/Modified duration, DV01, convexity, and shocks."""
    if face <= 0 or years <= 0 or freq <= 0:
        raise ValueError("face, years, and freq must be positive")
    n = int(round(years * freq))
    c = face * coupon_rate / freq
    y = ytm / freq

    price = 0.0
    weighted_t = 0.0
    conv_sum = 0.0
    for t in range(1, n + 1):
        cf = c + (face if t == n else 0.0)
        pv_cf = cf / ((1.0 + y) ** t)
        price += pv_cf
        weighted_t += (t / freq) * pv_cf
        conv_sum += t * (t + 1) * pv_cf / ((1.0 + y) ** 2)

    mac_dur = weighted_t / price
    mod_dur = mac_dur / (1.0 + y)
    convexity = conv_sum / (price * (freq ** 2))
    dv01 = mod_dur * price * 0.0001

    shocks = []
    for bp in shock_bps:
        dy = bp / 10000.0
        est_pct = -mod_dur * dy + 0.5 * convexity * (dy ** 2)
        shocks.append(
            {
                "yield_shock_bps": bp,
                "est_price_change_pct": round(est_pct * 100.0, 3),
                "est_new_price": round(price * (1.0 + est_pct), 2),
            }
        )

    return {
        "price": round(price, 4),
        "macaulay_duration_yrs": round(mac_dur, 4),
        "modified_duration_yrs": round(mod_dur, 4),
        "convexity": round(convexity, 4),
        "dv01": round(dv01, 4),
        "rate_shocks": shocks,
    }


# ---------------------------------------------------------------------------
# 5. Fund Fee Drag, Wire Friction & OJK Rp 10B AUM Check
# ---------------------------------------------------------------------------

def fund_fee_and_ojk_audit(
    ticket_amount: float,
    gross_return: float,
    expense_ratio: float,
    benchmark_er: float,
    years: float,
    wire_fee_one_way: float = 0.0,
    sub_fee_pct: float = 0.0,
    redemption_fee_pct: float = 0.0,
    fund_aum_usd: float | None = None,
    usd_idr_rate: float = 18430.0,
) -> Dict[str, object]:
    """Quantify compounded fee drag, wire/load drag on ticket, and OJK Rp 10B survival check."""
    if ticket_amount <= 0 or years <= 0:
        raise ValueError("ticket_amount and years must be positive")
    net_entry = ticket_amount * (1.0 - sub_fee_pct) - wire_fee_one_way
    if net_entry <= 0:
        raise ValueError("Upfront fees exceed ticket amount")

    fv_fund_gross_exit = net_entry * ((1.0 + gross_return - expense_ratio) ** years)
    fv_fund_net = fv_fund_gross_exit * (1.0 - redemption_fee_pct) - wire_fee_one_way
    fv_bench = ticket_amount * ((1.0 + gross_return - benchmark_er) ** years)

    round_trip_wire_pct = (2.0 * wire_fee_one_way) / ticket_amount
    eff_cagr_fund = cagr(ticket_amount, max(fv_fund_net, 1e-6), years)
    eff_cagr_bench = gross_return - benchmark_er

    result: Dict[str, object] = {
        "ticket_amount": ticket_amount,
        "years": years,
        "fund_terminal_value": round(fv_fund_net, 2),
        "benchmark_terminal_value": round(fv_bench, 2),
        "total_wealth_drag": round(fv_bench - fv_fund_net, 2),
        "round_trip_wire_drag_pct": round(round_trip_wire_pct * 100.0, 3),
        "effective_fund_cagr_pct": round(eff_cagr_fund * 100.0, 3),
        "benchmark_cagr_pct": round(eff_cagr_bench * 100.0, 3),
    }

    if fund_aum_usd is not None:
        aum_idr = fund_aum_usd * usd_idr_rate
        ojk_min_idr = 10_000_000_000.0
        result["ojk_aum_check"] = {
            "fund_aum_usd": fund_aum_usd,
            "fund_aum_idr_billions": round(aum_idr / 1e9, 2),
            "ojk_mandatory_min_idr_billions": 10.0,
            "ojk_min_usd_at_spot": round(ojk_min_idr / usd_idr_rate, 2),
            "status": "PASS" if aum_idr >= ojk_min_idr else "DISSOLUTION_RISK",
        }
    return result


# ---------------------------------------------------------------------------
# 6. Forward Risk: Parametric VaR, Normal CVaR & Multi-Asset Stress Test
# ---------------------------------------------------------------------------

def normal_var_cvar(
    portfolio_value: float,
    annual_vol: float,
    confidence: float = 0.95,
    horizon_days: int = 252,
) -> Dict[str, float]:
    """Parametric normal VaR and Expected Shortfall (CVaR) using stdlib only."""
    z_map = {0.90: 1.28155, 0.95: 1.64485, 0.99: 2.32635}
    if confidence not in z_map:
        raise ValueError("Supported confidence levels: 0.90, 0.95, 0.99")
    z = z_map[confidence]
    phi_z = math.exp(-0.5 * z * z) / math.sqrt(2.0 * math.pi)
    sigma_h = annual_vol * math.sqrt(horizon_days / 252.0)
    var_val = portfolio_value * z * sigma_h
    cvar_val = portfolio_value * sigma_h * (phi_z / (1.0 - confidence))
    return {
        "portfolio_value": portfolio_value,
        "confidence_pct": round(confidence * 100.0, 1),
        "horizon_days": horizon_days,
        "var_loss": round(var_val, 2),
        "var_pct": round((var_val / portfolio_value) * 100.0, 3),
        "cvar_expected_shortfall": round(cvar_val, 2),
        "cvar_pct": round((cvar_val / portfolio_value) * 100.0, 3),
    }


def portfolio_stress_test(
    holdings: Dict[str, float],
    shocks: Dict[str, float],
) -> Dict[str, object]:
    """Compute exact P&L impact under a named multi-factor shock scenario."""
    total_before = sum(holdings.values())
    total_pnl = 0.0
    breakdown = {}
    for asset, value in holdings.items():
        shock = shocks.get(asset, 0.0)
        pnl = value * shock
        total_pnl += pnl
        breakdown[asset] = {
            "before": round(value, 2),
            "shock_pct": round(shock * 100.0, 2),
            "pnl": round(pnl, 2),
            "after": round(value + pnl, 2),
        }
    return {
        "total_before": round(total_before, 2),
        "total_pnl": round(total_pnl, 2),
        "total_pnl_pct": round((total_pnl / total_before) * 100.0, 3) if total_before else 0.0,
        "total_after": round(total_before + total_pnl, 2),
        "breakdown": breakdown,
    }


# ---------------------------------------------------------------------------
# Verification Suite (`--verify`)
# ---------------------------------------------------------------------------

def run_verification() -> int:
    """Assert deterministic accuracy against textbook and real-world benchmarks."""
    checks: List[Tuple[str, float, float, float]] = []

    # 1. TVM & Mortgage amortization (classic $300k @ 6.5% 30yr -> $1,896.20)
    pmt = loan_monthly_payment(300_000.0, 0.065, 30)
    checks.append(("30Y mortgage payment", pmt, 1896.20, 0.02))

    # 2. IRR check ([-100000, 30000, 40000, 40000, 45000] -> ~18.92% or textbook [-100k,30k,35k,40k,45k] -> 17.0937%)
    calc_irr = irr([-100_000, 30_000, 35_000, 40_000, 45_000])
    checks.append(("IRR 4-yr cashflows", calc_irr * 100.0, 17.0937, 0.01))

    # 3. CIP Forward Rate (USD/JPY 150, r_JPY=0.5%, r_USD=5% -> 143.5714)
    cip_jpy = cip_forward_rate(150.0, 0.005, 0.05, 1.0)
    checks.append(("CIP USD/JPY 1Y forward", cip_jpy["forward_rate"], 143.5714, 0.01))

    # 4. CIP USD/IDR (18430, BI 6.25%, Fed 4.25% -> 18783.55, carry cushion 1.9185%)
    cip_idr = cip_forward_rate(18430.0, 0.0625, 0.0425, 1.0)
    checks.append(("CIP USD/IDR carry cushion %", cip_idr["annualized_carry_cushion_pct"], 1.9185, 0.01))

    # 5. Bond Pricing & Duration (5Y 4% semi-annual @ 5% YTM -> $956.24)
    b = bond_analytics(1000.0, 0.04, 0.05, 5.0, freq=2)
    checks.append(("5Y 4% bond @ 5% YTM price", float(b["price"]), 956.24, 0.02))

    # 6. Annualization (1.44% over 211 days -> ~2.504%)
    ann = annualize_return(0.0144, 211)
    checks.append(("211-day +1.44% annualized %", ann * 100.0, 2.504, 0.02))

    # 7. Fee drag ($100k, 30y, 8% gross, 0.75% ER vs 0.03% ER -> $181,484 drag)
    fd = fund_fee_and_ojk_audit(100_000.0, 0.08, 0.0075, 0.0003, 30.0)
    checks.append(("30Y 72bps fee drag", float(fd["total_wealth_drag"]), 181_484.0, 5.0))

    # 8. Parametric 95% 1-day VaR ($1M, 15% vol -> $15,545)
    v = normal_var_cvar(1_000_000.0, 0.15, confidence=0.95, horizon_days=1)
    checks.append(("1-day 95% parametric VaR", v["var_loss"], 15_545.0, 10.0))

    failed = 0
    for name, actual, expected, tol in checks:
        ok = abs(actual - expected) <= tol
        status = "PASS" if ok else "FAIL"
        print(f"  [{status}] {name}: actual={actual:.4f}, expected={expected:.4f}, tol={tol}")
        if not ok:
            failed += 1

    # Also verify OJK dissolution trigger flag
    ojk = fund_fee_and_ojk_audit(1000.0, 0.05, 0.02, 0.0009, 1.0, wire_fee_one_way=40.0, fund_aum_usd=326_207.0, usd_idr_rate=18430.0)
    assert ojk["ojk_aum_check"]["status"] == "DISSOLUTION_RISK", "Expected DISSOLUTION_RISK for $326k AUM"
    print(f"  [PASS] OJK AUM dissolution check: {ojk['ojk_aum_check']['fund_aum_idr_billions']}B IDR -> DISSOLUTION_RISK")

    if failed:
        print(f"\n{failed} check(s) FAILED.")
        return 1
    print("\nAll wealth_calc verification checks PASSED.")
    return 0


# ---------------------------------------------------------------------------
# CLI Entrypoint
# ---------------------------------------------------------------------------

def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(description="Personal Wealth Fundamentals Calculator (stdlib-only)")
    p.add_argument("--verify", action="store_true", help="Run verification test suite")
    sub = p.add_subparsers(dest="cmd")

    p_fx = sub.add_parser("fx", help="CIP forward rate & after-tax FX depreciation breakeven")
    p_fx.add_argument("--spot", type=float, required=True, help="Domestic per 1 foreign (e.g. 18430)")
    p_fx.add_argument("--r-dom", type=float, required=True, help="Domestic gross annual rate (decimal, e.g. 0.0625)")
    p_fx.add_argument("--r-for", type=float, required=True, help="Foreign gross annual rate (decimal, e.g. 0.0425)")
    p_fx.add_argument("--tax-dom", type=float, default=0.10, help="Domestic tax rate (default 0.10 SBN)")
    p_fx.add_argument("--tax-for", type=float, default=0.0, help="Foreign tax rate (default 0.0)")
    p_fx.add_argument("--years", type=float, default=1.0)

    p_bond = sub.add_parser("bond", help="Bond price, Modified Duration, DV01, Convexity & shocks")
    p_bond.add_argument("--face", type=float, default=1000.0)
    p_bond.add_argument("--coupon", type=float, required=True, help="Annual coupon rate (decimal)")
    p_bond.add_argument("--ytm", type=float, required=True, help="Annual YTM (decimal)")
    p_bond.add_argument("--years", type=float, required=True)
    p_bond.add_argument("--freq", type=int, default=2)

    p_fee = sub.add_parser("fee-drag", help="Fund fee drag, wire friction & OJK Rp 10B check")
    p_fee.add_argument("--ticket", type=float, required=True)
    p_fee.add_argument("--gross", type=float, required=True, help="Expected gross annual return (decimal)")
    p_fee.add_argument("--er", type=float, required=True, help="Fund expense ratio (decimal)")
    p_fee.add_argument("--bench-er", type=float, default=0.0009, help="Low-cost benchmark ER (default 0.0009)")
    p_fee.add_argument("--years", type=float, default=3.0)
    p_fee.add_argument("--wire", type=float, default=0.0, help="One-way wire fee in ticket currency")
    p_fee.add_argument("--aum-usd", type=float, default=None, help="Optional USD AUM for OJK Rp 10B check")
    p_fee.add_argument("--usd-idr", type=float, default=18430.0)

    p_kpr = sub.add_parser("kpr", help="Indonesian KPR DP+closing & DSR floating-rate stress test")
    p_kpr.add_argument("--price", type=float, required=True, help="Property price in IDR")
    p_kpr.add_argument("--income", type=float, required=True, help="Net monthly income in IDR")
    p_kpr.add_argument("--dp-pct", type=float, default=0.20)
    p_kpr.add_argument("--closing-pct", type=float, default=0.07)
    p_kpr.add_argument("--max-dsr", type=float, default=0.35)

    p_ret = sub.add_parser("returns", help="Annualize a holding-period return from exact days")
    p_ret.add_argument("--period-return", type=float, required=True, help="Cumulative return (decimal, e.g. 0.0144)")
    p_ret.add_argument("--days", type=float, required=True, help="Holding period in calendar days")

    p_tvm = sub.add_parser("tvm", help="Goal savings PMT, FV projection, and real Fisher rate")
    p_tvm.add_argument("--target", type=float, required=True, help="Target future value")
    p_tvm.add_argument("--current", type=float, default=0.0, help="Current savings PV")
    p_tvm.add_argument("--rate", type=float, required=True, help="Expected annual return (decimal)")
    p_tvm.add_argument("--months", type=int, required=True, help="Months until goal")
    p_tvm.add_argument("--inflation", type=float, default=0.03, help="Expected annual inflation (default 0.03)")

    p_var = sub.add_parser("var", help="Parametric Normal VaR & Expected Shortfall (CVaR)")
    p_var.add_argument("--value", type=float, required=True)
    p_var.add_argument("--vol", type=float, required=True, help="Annualized volatility (decimal)")
    p_var.add_argument("--conf", type=float, default=0.95)
    p_var.add_argument("--days", type=int, default=252)

    p_stress = sub.add_parser("stress", help="Multi-asset crisis stress-test P&L from JSON holdings/shocks")
    p_stress.add_argument("--holdings", type=str, required=True, help='JSON object, e.g. \'{"idr_cash":39.1,"usd":40.8,"gold":28.5,"stocks":6.8}\'')
    p_stress.add_argument("--shocks", type=str, required=True, help='JSON object, e.g. \'{"idr_cash":0,"usd":0.15,"gold":0.10,"stocks":-0.30}\'')

    return p


def main(argv: Sequence[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)

    if args.verify:
        return run_verification()

    if args.cmd == "tvm":
        pmt = required_monthly_savings(args.target, args.current, args.rate, args.months)
        out = {
            "target_fv": args.target,
            "current_pv": args.current,
            "months": args.months,
            "nominal_annual_rate_pct": round(args.rate * 100.0, 3),
            "real_annual_rate_pct": round(real_rate(args.rate, args.inflation) * 100.0, 3),
            "required_monthly_savings": round(pmt, 2),
        }
        print(json.dumps(out, indent=2))
        return 0

    if args.cmd == "fx":
        out = {
            "cip": cip_forward_rate(args.spot, args.r_dom, args.r_for, args.years),
            "after_tax_breakeven": fx_breakeven_depreciation(
                args.r_dom, args.tax_dom, args.r_for, args.tax_for
            ),
        }
        print(json.dumps(out, indent=2))
        return 0

    if args.cmd == "bond":
        print(json.dumps(bond_analytics(args.face, args.coupon, args.ytm, args.years, args.freq), indent=2))
        return 0

    if args.cmd == "fee-drag":
        out = fund_fee_and_ojk_audit(
            args.ticket,
            args.gross,
            args.er,
            args.bench_er,
            args.years,
            wire_fee_one_way=args.wire,
            fund_aum_usd=args.aum_usd,
            usd_idr_rate=args.usd_idr,
        )
        print(json.dumps(out, indent=2))
        return 0

    if args.cmd == "kpr":
        out = kpr_stress_test(args.price, args.dp_pct, args.closing_pct, args.income, args.max_dsr)
        print(json.dumps(out, indent=2))
        return 0

    if args.cmd == "returns":
        ann = annualize_return(args.period_return, args.days)
        print(json.dumps({"period_return_pct": round(args.period_return * 100.0, 4), "days": args.days, "annualized_return_pct": round(ann * 100.0, 4)}, indent=2))
        return 0

    if args.cmd == "var":
        print(json.dumps(normal_var_cvar(args.value, args.vol, args.conf, args.days), indent=2))
        return 0

    if args.cmd == "stress":
        holdings = json.loads(args.holdings)
        shocks = json.loads(args.shocks)
        print(json.dumps(portfolio_stress_test(holdings, shocks), indent=2))
        return 0

    parser.print_help()
    return 0


if __name__ == "__main__":
    sys.exit(main())
