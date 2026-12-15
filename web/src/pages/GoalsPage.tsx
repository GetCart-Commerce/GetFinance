import React, { useEffect, useState } from 'react';
import { Target, TrendingUp, Home, Save, CheckCircle2, XCircle } from 'lucide-react';
import { api, type GoalsOverview, type Ledger, type PlannerProfile } from '../lib/api';
import { formatMinor } from '../lib/format';

interface GoalsPageProps {
  ledger: Ledger;
  overview: GoalsOverview | null;
  onRefresh: () => void;
}

export function GoalsPage({ ledger, overview, onRefresh }: GoalsPageProps) {
  const [form, setForm] = useState<PlannerProfile | null>(null);
  const [saving, setSaving] = useState(false);
  const [savedMsg, setSavedMsg] = useState('');
  const [error, setError] = useState('');

  useEffect(() => {
    if (overview?.profile) {
      setForm(overview.profile);
    }
  }, [overview]);

  if (!overview || !form) {
    return (
      <div className="space-y-4 animate-pulse">
        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="h-32 rounded-3xl bg-slate-200 dark:bg-slate-800" />
          ))}
        </div>
      </div>
    );
  }

  const ccy = ledger.base_currency || 'IDR';
  const toMajor = (minor: number) => Math.round(minor / 100);
  const toMinor = (majorStr: string) => Math.max(0, Math.round(Number(majorStr || '0') * 100));

  const handleSavePlanner = async (e: React.FormEvent) => {
    e.preventDefault();
    setSaving(true);
    setError('');
    setSavedMsg('');
    try {
      await api.updatePlanner(ledger.id, form);
      setSavedMsg('Planner updated and scenarios recalculated.');
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update planner');
    } finally {
      setSaving(false);
    }
  };

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Goals &amp; Parallel Wealth</h1>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          4-bucket roadmap linked to live ledger balances, salary growth scenarios, and 35% DSR KPR stress test
        </p>
      </div>

      {/* 4 Goal Buckets */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {overview.goals.map((g) => {
          const pct = Math.min(100, Math.max(0, Math.round(g.percent_funded)));
          return (
            <div
              key={g.id}
              className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 flex flex-col justify-between"
            >
              <div>
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <span className="text-[10px] uppercase font-bold tracking-wider px-2 py-0.5 rounded-full bg-emerald-50 dark:bg-emerald-950/60 text-emerald-700 dark:text-emerald-300">
                      {g.risk_tier} &middot; {(g.expected_yield_bps / 100).toFixed(1)}% p.a.
                    </span>
                    <h2 className="text-base font-bold text-slate-900 dark:text-white mt-2">{g.name}</h2>
                  </div>
                  <span className="text-sm font-extrabold tabular-nums text-emerald-600 dark:text-emerald-400">{pct}%</span>
                </div>
                <p className="text-xs text-slate-500 dark:text-slate-400 mt-1">{g.vehicle_note}</p>
              </div>

              <div className="mt-4 space-y-2">
                <div className="h-2.5 rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                  <div className="h-full rounded-full bg-emerald-500 transition-all" style={{ width: `${pct}%` }} />
                </div>
                <div className="flex items-center justify-between text-xs tabular-nums">
                  <span className="font-semibold text-slate-800 dark:text-slate-200">
                    Funded: {formatMinor(g.funded_minor, ccy, true)}
                  </span>
                  <span className="text-slate-500 dark:text-slate-400">
                    Target: {formatMinor(g.target_minor, ccy, true)}
                  </span>
                </div>
              </div>
            </div>
          );
        })}
      </div>

      {/* Interactive Salary Growth & Split Planner */}
      <form
        onSubmit={handleSavePlanner}
        className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4"
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <TrendingUp className="w-4 h-4 text-emerald-600" />
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Salary Growth &amp; Split Assumptions</h2>
          </div>
          {ledger.role !== 'viewer' && (
            <button
              type="submit"
              disabled={saving}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-600 hover:bg-emerald-700 text-white text-xs font-semibold disabled:opacity-50 cursor-pointer"
            >
              <Save className="w-3.5 h-3.5" />
              <span>{saving ? 'Saving...' : 'Recalculate'}</span>
            </button>
          )}
        </div>

        <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs">
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Current Salary (IDR/mo)</label>
            <input
              type="number"
              value={toMajor(form.current_salary_minor)}
              onChange={(e) => setForm({ ...form, current_salary_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Target Salary (IDR/mo)</label>
            <input
              type="number"
              value={toMajor(form.target_salary_minor)}
              onChange={(e) => setForm({ ...form, target_salary_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Side Income (IDR/mo)</label>
            <input
              type="number"
              value={toMajor(form.side_income_minor)}
              onChange={(e) => setForm({ ...form, side_income_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Partner Income (IDR/mo)</label>
            <input
              type="number"
              value={toMajor(form.partner_income_minor)}
              onChange={(e) => setForm({ ...form, partner_income_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Monthly Expense Cap</label>
            <input
              type="number"
              value={toMajor(form.expense_cap_minor)}
              onChange={(e) => setForm({ ...form, expense_cap_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Goals Split (%)</label>
            <input
              type="number"
              min={10}
              max={95}
              value={form.goal_split_pct}
              onChange={(e) => {
                const g = Math.min(95, Math.max(10, Number(e.target.value) || 70));
                setForm({ ...form, goal_split_pct: g, parallel_split_pct: 100 - g });
              }}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">House Price Target</label>
            <input
              type="number"
              value={toMajor(form.house_price_minor)}
              onChange={(e) => setForm({ ...form, house_price_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Wedding Target</label>
            <input
              type="number"
              value={toMajor(form.wedding_target_minor)}
              onChange={(e) => setForm({ ...form, wedding_target_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
        </div>

        {savedMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{savedMsg}</div>}
        {error && <div className="text-xs text-rose-600 dark:text-rose-400">{error}</div>}
      </form>

      {/* 4 Income & Parallel Investing Scenarios */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
        <div className="flex items-center gap-2 mb-3">
          <Target className="w-4 h-4 text-emerald-600" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">
            4-Scenario Timeline (Goals {form.goal_split_pct}% / Parallel Portfolio {form.parallel_split_pct}%)
          </h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs tabular-nums">
            <thead>
              <tr className="border-b border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400">
                <th className="py-2 pr-3 font-semibold">Scenario</th>
                <th className="py-2 px-2 font-semibold">Net Income</th>
                <th className="py-2 px-2 font-semibold">Surplus/mo</th>
                <th className="py-2 px-2 font-semibold">To Goals</th>
                <th className="py-2 px-2 font-semibold">To Parallel</th>
                <th className="py-2 px-2 font-semibold">Months to Goals</th>
                <th className="py-2 pl-2 font-semibold text-right">Parallel at {form.target_horizon_months}m</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
              {overview.scenarios.map((sc) => (
                <tr key={sc.name}>
                  <td className="py-2.5 pr-3 font-semibold text-slate-900 dark:text-white">{sc.name}</td>
                  <td className="py-2.5 px-2">{formatMinor(sc.net_monthly_income_minor, ccy, true)}</td>
                  <td className="py-2.5 px-2 text-emerald-600 dark:text-emerald-400 font-semibold">
                    {formatMinor(sc.monthly_surplus_minor, ccy, true)}
                  </td>
                  <td className="py-2.5 px-2">{formatMinor(sc.monthly_to_goals_minor, ccy, true)}</td>
                  <td className="py-2.5 px-2">{formatMinor(sc.monthly_to_parallel_minor, ccy, true)}</td>
                  <td className="py-2.5 px-2 font-bold">
                    {sc.months_to_fund_goals < 0 || sc.months_to_fund_goals >= 999
                      ? 'N/A'
                      : `${sc.months_to_fund_goals.toFixed(1)} mo`}
                  </td>
                  <td className="py-2.5 pl-2 text-right font-bold text-violet-600 dark:text-violet-400">
                    {formatMinor(sc.parallel_wealth_at_horizon_minor, ccy, true)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>

      {/* KPR 35% DSR Stress Test */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
        <div className="flex items-center gap-2 mb-3">
          <Home className="w-4 h-4 text-emerald-600" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">
            KPR Mortgage Stress Test (Max {form.max_dsr_pct}% DSR)
          </h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs tabular-nums">
            <thead>
              <tr className="border-b border-slate-200 dark:border-slate-800 text-slate-500 dark:text-slate-400">
                <th className="py-2 pr-3 font-semibold">Scenario</th>
                <th className="py-2 px-2 font-semibold">Loan</th>
                <th className="py-2 px-2 font-semibold">Rate / Tenor</th>
                <th className="py-2 px-2 font-semibold">Installment/mo</th>
                <th className="py-2 px-2 font-semibold">Min Income</th>
                <th className="py-2 px-2 font-semibold">DSR</th>
                <th className="py-2 pl-2 font-semibold text-right">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100 dark:divide-slate-800">
              {overview.kpr_stress_test.map((row) => (
                <tr key={row.label}>
                  <td className="py-2.5 pr-3 font-semibold text-slate-900 dark:text-white">{row.label}</td>
                  <td className="py-2.5 px-2">{formatMinor(row.loan_minor, ccy, true)}</td>
                  <td className="py-2.5 px-2">
                    {row.annual_rate_pct.toFixed(1)}% / {row.tenor_years}y
                  </td>
                  <td className="py-2.5 px-2 font-bold">{formatMinor(row.monthly_installment_minor, ccy)}</td>
                  <td className="py-2.5 px-2">{formatMinor(row.min_required_income_minor, ccy, true)}</td>
                  <td className="py-2.5 px-2">{row.dsr_pct.toFixed(1)}%</td>
                  <td className="py-2.5 pl-2 text-right">
                    <span
                      className={`inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-bold ${
                        row.status === 'PASS'
                          ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300'
                          : 'bg-rose-100 text-rose-800 dark:bg-rose-950/70 dark:text-rose-300'
                      }`}
                    >
                      {row.status === 'PASS' ? <CheckCircle2 className="w-3 h-3" /> : <XCircle className="w-3 h-3" />}
                      {row.status}
                    </span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}
