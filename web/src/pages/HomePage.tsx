import React, { useMemo, useState } from 'react';
import {
  ShieldCheck,
  TrendingUp,
  CreditCard,
  Landmark,
  Users,
  ArrowUpRight,
  ArrowDownLeft,
  ArrowLeftRight,
  ChevronRight,
  PieChart,
  SlidersHorizontal,
  X,
} from 'lucide-react';
import { api, type JournalEntry, type LedgerSummary } from '../lib/api';
import { formatMinor, getInstrument } from '../lib/format';
import { ModalSheet } from '../components/ModalSheet';

interface HomePageProps {
  summary: LedgerSummary | null;
  recentEntries: JournalEntry[];
  month: string;
  loadError?: string;
  onRetry?: () => void;
  onRefreshAll?: () => void;
  onChangeMonth: (month: string) => void;
  onOpenAffordability: () => void;
  onOpenQuickAdd: () => void;
  onGoActivity: () => void;
  onGoWallets?: () => void;
}

export function HomePage({
  summary,
  recentEntries,
  month,
  loadError,
  onRetry,
  onRefreshAll,
  onChangeMonth,
  onOpenAffordability,
  onOpenQuickAdd,
  onGoActivity,
  onGoWallets,
}: HomePageProps) {
  const [customizerOpen, setCustomizerOpen] = useState(false);
  const [draftWeeklyCatIds, setDraftWeeklyCatIds] = useState<string[]>([]);
  const [savingWeeklyCats, setSavingWeeklyCats] = useState(false);
  const [weeklyCatErr, setWeeklyCatErr] = useState('');

  const expenseCategories = useMemo(
    () =>
      (summary?.accounts || [])
        .filter((a) => a.account_type === 'expense' && a.subtype !== 'family_transfer' && !a.is_archived)
        .sort((a, b) => a.name.localeCompare(b.name)),
    [summary?.accounts],
  );

  const includedWeeklyCount = useMemo(
    () => expenseCategories.filter((c) => c.include_in_weekly_allowance !== false).length,
    [expenseCategories],
  );

  const openWeeklyCustomizer = () => {
    setDraftWeeklyCatIds(
      expenseCategories.filter((c) => c.include_in_weekly_allowance !== false).map((c) => c.id),
    );
    setWeeklyCatErr('');
    setCustomizerOpen(true);
  };

  const toggleDraftWeeklyCat = (id: string) => {
    setDraftWeeklyCatIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  const saveWeeklyCategories = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!summary) return;
    setSavingWeeklyCats(true);
    setWeeklyCatErr('');
    try {
      await api.updateLedger(summary.ledger.id, {
        weekly_category_ids: draftWeeklyCatIds,
      });
      setCustomizerOpen(false);
      onRefreshAll?.();
    } catch (err) {
      setWeeklyCatErr(err instanceof Error ? err.message : 'Failed to update weekly categories');
    } finally {
      setSavingWeeklyCats(false);
    }
  };

  if (!summary) {
    if (loadError) {
      return (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-rose-200 dark:border-rose-900 p-6 text-center space-y-3">
          <div className="text-sm font-bold text-rose-700 dark:text-rose-300">Could not load ledger overview</div>
          <p className="text-xs text-slate-600 dark:text-slate-400">{loadError}</p>
          {onRetry && (
            <button
              onClick={onRetry}
              className="px-4 py-2 rounded-xl bg-emerald-700 text-white text-xs font-semibold cursor-pointer"
            >
              Retry
            </button>
          )}
        </div>
      );
    }
    return (
      <div className="space-y-4 animate-pulse">
        <div className="h-36 rounded-3xl bg-slate-200 dark:bg-slate-800" />
        <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
          {[1, 2, 3, 4].map((i) => (
            <div key={i} className="h-24 rounded-2xl bg-slate-200 dark:bg-slate-800" />
          ))}
        </div>
      </div>
    );
  }

  const ccy = summary.ledger.base_currency || 'IDR';
  const weeklyCap = Math.max(summary.ledger.weekly_allowance_minor, 1);
  const weeklyPct = Math.min(100, Math.max(0, Math.round((summary.weekly_spent_minor / weeklyCap) * 100)));
  const monthlyCap = Math.max(summary.ledger.monthly_expense_cap_minor, 1);
  const monthlyPct = Math.min(100, Math.max(0, Math.round((summary.monthly_expense_minor / monthlyCap) * 100)));
  const weeklyExcludedSpent = summary.weekly_excluded_spent_minor ?? 0;

  const weeklyTone =
    summary.weekly_remaining_minor < 0
      ? 'bg-rose-500'
      : weeklyPct >= 80
        ? 'bg-amber-500'
        : 'bg-emerald-500';
  const monthlyTone =
    summary.monthly_remaining_minor < 0
      ? 'bg-rose-500'
      : monthlyPct >= 85
        ? 'bg-amber-500'
        : 'bg-emerald-500';

  const entryDisplayAmount = (entry: JournalEntry): number => {
    const pos = entry.lines.filter((l) => l.base_amount_minor > 0).reduce((s, l) => s + l.base_amount_minor, 0);
    return pos;
  };

  return (
    <div className="space-y-5">
      {/* Month Selector & Quick Greeting */}
      <div className="flex items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Overview</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Real-time double-entry balance and weekly guardrails
          </p>
        </div>
        <input
          type="month"
          aria-label="Select month"
          value={month}
          onChange={(e) => onChangeMonth(e.target.value)}
          className="rounded-xl px-3 py-1.5 text-xs font-semibold bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 text-slate-700 dark:text-slate-200 tabular-nums"
        />
      </div>

      {/* Hero Bento Row: Weekly Allowance + Can I Buy This? */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        {/* Weekly Allowance & Monthly Cap Card */}
        <div className="lg:col-span-2 rounded-3xl bg-slate-900 dark:bg-slate-900 text-white p-5 sm:p-6 shadow-sm border border-slate-800 relative overflow-hidden">
          <div className="flex items-center justify-between gap-2">
            <div className="text-xs font-medium uppercase tracking-wider text-slate-400">
              Weekly Safe-to-Spend Left
            </div>
            <span
              className={`inline-flex items-center shrink-0 whitespace-nowrap px-2.5 py-1 rounded-full text-xs font-semibold tabular-nums ring-1 ring-inset ${
                summary.weekly_remaining_minor < 0
                  ? 'bg-rose-500/15 text-rose-300 ring-rose-500/30'
                  : weeklyPct >= 80
                    ? 'bg-amber-500/15 text-amber-300 ring-amber-500/30'
                    : 'bg-emerald-500/15 text-emerald-300 ring-emerald-500/30'
              }`}
            >
              {weeklyPct}% used
            </span>
          </div>
          <div className={`text-3xl sm:text-4xl font-extrabold tabular-nums mt-2 ${summary.weekly_remaining_minor < 0 ? 'text-rose-400' : 'text-white'}`}>
            {formatMinor(summary.weekly_remaining_minor, ccy)}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400 mt-1 tabular-nums">
            <span>
              Spent {formatMinor(summary.weekly_spent_minor, ccy)} of {formatMinor(summary.ledger.weekly_allowance_minor, ccy)} weekly cap
            </span>
            {expenseCategories.length > 0 && (
              summary.ledger.role === 'owner' ? (
                <button
                  type="button"
                  onClick={openWeeklyCustomizer}
                  className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-slate-800 hover:bg-slate-700 text-slate-200 text-[11px] font-semibold transition cursor-pointer"
                >
                  <SlidersHorizontal className="w-3 h-3 text-emerald-400" />
                  <span>{includedWeeklyCount} of {expenseCategories.length} categories</span>
                </button>
              ) : (
                <span className="text-[11px] text-slate-400">
                  {includedWeeklyCount} of {expenseCategories.length} categories
                </span>
              )
            )}
          </div>

          <div className="mt-4 h-2.5 w-full rounded-full bg-slate-800 overflow-hidden">
            <div className={`h-full rounded-full transition-[width] duration-300 ease-out ${weeklyTone}`} style={{ width: `${weeklyPct}%` }} />
          </div>

          {weeklyExcludedSpent > 0 && (
            <div className="text-[11px] text-slate-400 mt-2 tabular-nums">
              Excluded recurring/fixed this week: <span className="text-slate-300 font-semibold">{formatMinor(weeklyExcludedSpent, ccy)}</span> (in monthly cap)
            </div>
          )}

          <div className="mt-5 pt-4 border-t border-slate-800">
            <div className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1 text-xs mb-1.5">
              <span className="text-slate-400">Monthly Expense Cap ({month})</span>
              <span className="font-semibold tabular-nums whitespace-nowrap">
                {formatMinor(summary.monthly_expense_minor, ccy)} / {formatMinor(summary.ledger.monthly_expense_cap_minor, ccy)}
              </span>
            </div>
            <div className="h-2 w-full rounded-full bg-slate-800 overflow-hidden">
              <div className={`h-full rounded-full transition-[width] duration-300 ease-out ${monthlyTone}`} style={{ width: `${monthlyPct}%` }} />
            </div>
            <div className="flex items-center justify-between text-[11px] text-slate-400 mt-2 tabular-nums">
              <span>Income: {formatMinor(summary.monthly_income_minor, ccy, true)}</span>
              <span className={summary.monthly_surplus_minor >= 0 ? 'text-emerald-400 font-semibold' : 'text-rose-400 font-semibold'}>
                Net Surplus: {formatMinor(summary.monthly_surplus_minor, ccy, true)}
              </span>
            </div>
          </div>
        </div>

        {/* 1-Tap Pre-Spend Guardrail CTA Card */}
        <div className="rounded-3xl bg-gradient-to-br from-emerald-700 to-teal-800 text-white p-5 sm:p-6 flex flex-col justify-between shadow-sm">
          <div>
            <div className="w-10 h-10 rounded-2xl bg-white/15 flex items-center justify-center mb-3">
              <ShieldCheck className="w-5 h-5 text-white" />
            </div>
            <h2 className="text-lg font-bold leading-snug">Thinking about buying something?</h2>
            <p className="text-xs text-emerald-100 mt-1.5 leading-relaxed">
              Check your weekly allowance, liquid runway, and exact Wedding/House goal delay before you tap pay.
            </p>
          </div>
          <div className="mt-4 flex flex-col gap-2">
            <button
              onClick={onOpenAffordability}
              className="w-full py-2.5 px-4 rounded-xl bg-white text-emerald-800 font-bold text-sm hover:bg-emerald-50 active:scale-[0.99] transition cursor-pointer"
            >
              Can I Buy This?
            </button>
            <button
              onClick={onOpenQuickAdd}
              className="md:hidden w-full py-2 px-4 rounded-xl bg-emerald-800/50 text-white font-semibold text-xs hover:bg-emerald-800/70 transition cursor-pointer"
            >
              + Log Entry
            </button>
          </div>
        </div>
      </div>

      {/* Balance Sheet Bento Grid */}
      <div className="grid grid-cols-2 md:grid-cols-4 gap-3">
        <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4">
          <div className="flex items-center justify-between text-xs text-slate-500 dark:text-slate-400">
            <span>Net Worth</span>
            <TrendingUp className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          </div>
          <div className="text-lg sm:text-xl font-extrabold tabular-nums mt-1.5 text-slate-900 dark:text-white">
            {formatMinor(summary.net_worth_minor, ccy, true)}
          </div>
          <div className="text-xs text-slate-600 dark:text-slate-400 tabular-nums mt-0.5">{formatMinor(summary.net_worth_minor, ccy)}</div>
        </div>

        <button
          type="button"
          onClick={onGoWallets}
          className="text-left rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-sky-300 dark:hover:border-sky-700 p-4 transition cursor-pointer"
        >
          <div className="flex items-center justify-between text-xs text-slate-600 dark:text-slate-400">
            <span>Liquid Cash</span>
            <Landmark className="w-4 h-4 text-sky-600 dark:text-sky-400" />
          </div>
          <div className="text-lg sm:text-xl font-extrabold tabular-nums mt-1.5 text-slate-900 dark:text-white">
            {formatMinor(summary.liquid_cash_minor, ccy, true)}
          </div>
          <div className="text-xs text-slate-600 dark:text-slate-400 tabular-nums mt-0.5">{formatMinor(summary.liquid_cash_minor, ccy)}</div>
        </button>

        <button
          type="button"
          onClick={onGoWallets}
          className="text-left rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 hover:border-violet-300 dark:hover:border-violet-700 p-4 transition cursor-pointer"
        >
          <div className="flex items-center justify-between text-xs text-slate-600 dark:text-slate-400">
            <span>Investments</span>
            <TrendingUp className="w-4 h-4 text-violet-600 dark:text-violet-400" />
          </div>
          <div className="text-lg sm:text-xl font-extrabold tabular-nums mt-1.5 text-slate-900 dark:text-white">
            {formatMinor(summary.investment_assets_minor, ccy, true)}
          </div>
          <div className="text-xs text-slate-600 dark:text-slate-400 tabular-nums mt-0.5">
            Receivables: {formatMinor(summary.receivables_minor, ccy, true)}
          </div>
        </button>

        <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4">
          <div className="flex items-center justify-between text-xs text-slate-600 dark:text-slate-400">
            <span>CC &amp; Debt</span>
            <CreditCard className="w-4 h-4 text-rose-500 dark:text-rose-400" />
          </div>
          <div className={`text-lg sm:text-xl font-extrabold tabular-nums mt-1.5 ${summary.total_liabilities_minor > 0 ? 'text-rose-600 dark:text-rose-400' : 'text-slate-900 dark:text-white'}`}>
            {formatMinor(summary.total_liabilities_minor, ccy, true)}
          </div>
          <div className="text-xs text-slate-600 dark:text-slate-400 tabular-nums mt-0.5">{formatMinor(summary.total_liabilities_minor, ccy)}</div>
        </div>
      </div>

      {/* Asset Allocation Breakdown */}
      {(() => {
        const buckets = {
          liquid_idr: 0,
          foreign_cash: 0,
          gold: 0,
          stocks: 0,
          crypto: 0,
          other_invest: 0,
        };
        const LIQUID_SUBTYPES = new Set(['checking', 'cash', 'ewallet']);
        for (const a of summary.accounts || []) {
          if (a.account_type !== 'asset' || a.base_balance_minor <= 0) continue;
          const inst = getInstrument(a.currency);
          const kind = inst?.kind;
          if (a.currency === 'GOLD' || a.subtype === 'gold' || kind === 'metal') {
            buckets.gold += a.base_balance_minor;
          } else if (a.subtype === 'stocks' || kind === 'stock_idx' || kind === 'stock_foreign') {
            buckets.stocks += a.base_balance_minor;
          } else if (a.subtype === 'crypto' || kind === 'crypto') {
            buckets.crypto += a.base_balance_minor;
          } else if (a.currency !== ccy && (a.subtype === 'fx_cash' || kind === 'fiat' || a.currency === 'USD')) {
            buckets.foreign_cash += a.base_balance_minor;
          } else if (a.currency === ccy && LIQUID_SUBTYPES.has(a.subtype)) {
            buckets.liquid_idr += a.base_balance_minor;
          } else {
            buckets.other_invest += a.base_balance_minor;
          }
        }
        const segments = [
          { key: 'liquid_idr', label: `Liquid Cash (${ccy})`, amount: buckets.liquid_idr, color: 'bg-sky-500' },
          { key: 'foreign_cash', label: 'Foreign Cash (USD/FX)', amount: buckets.foreign_cash, color: 'bg-teal-500' },
          { key: 'gold', label: 'Gold', amount: buckets.gold, color: 'bg-amber-500' },
          { key: 'stocks', label: 'Stocks', amount: buckets.stocks, color: 'bg-indigo-500' },
          { key: 'crypto', label: 'Crypto', amount: buckets.crypto, color: 'bg-violet-500' },
          { key: 'other_invest', label: 'Other Investments', amount: buckets.other_invest, color: 'bg-emerald-500' },
        ].filter((s) => s.amount > 0);

        const totalPosAssets = segments.reduce((sum, s) => sum + s.amount, 0);
        if (totalPosAssets <= 0) return null;

        return (
          <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <PieChart className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
                <h2 className="text-sm font-bold text-slate-900 dark:text-white">Asset Allocation</h2>
              </div>
              <span className="text-xs font-bold tabular-nums text-slate-600 dark:text-slate-300">
                {formatMinor(totalPosAssets, ccy, true)}
              </span>
            </div>

            <div className="h-3 w-full rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden flex">
              {segments.map((seg) => {
                const pct = (seg.amount / totalPosAssets) * 100;
                return (
                  <div
                    key={seg.key}
                    className={`${seg.color} h-full transition-[width] duration-300 ease-out`}
                    style={{ width: `${pct}%` }}
                    title={`${seg.label}: ${formatMinor(seg.amount, ccy)} (${pct.toFixed(1)}%)`}
                  />
                );
              })}
            </div>

            <div className="grid grid-cols-2 sm:grid-cols-3 gap-2.5 pt-1">
              {segments.map((seg) => {
                const pct = (seg.amount / totalPosAssets) * 100;
                return (
                  <div key={seg.key} className="flex items-start gap-2 text-xs">
                    <span className={`w-2.5 h-2.5 rounded-full ${seg.color} shrink-0 mt-1`} />
                    <div className="min-w-0">
                      <div className="font-semibold text-slate-800 dark:text-slate-200 truncate">{seg.label}</div>
                      <div className="text-xs text-slate-500 dark:text-slate-400 tabular-nums">
                        {formatMinor(seg.amount, ccy, true)} ({pct.toFixed(1)}%)
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          </div>
        );
      })()}

      {/* Family Wallet Member Contributions (only shown on Family Wallets) */}
      {summary.ledger.kind === 'family' && summary.member_contributions && summary.member_contributions.length > 0 && (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
          <div className="flex items-center gap-2 mb-3">
            <Users className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Family Member Contributions ({month})</h2>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            {summary.member_contributions.map((m) => (
              <div
                key={m.user_id}
                className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 p-3.5 flex items-center justify-between"
              >
                <div>
                  <div className="text-sm font-semibold text-slate-900 dark:text-white">{m.name}</div>
                  <div className="text-xs text-slate-500 dark:text-slate-400">Member activity</div>
                </div>
                <div className="text-right tabular-nums text-xs space-y-0.5">
                  <div className="text-emerald-600 dark:text-emerald-400 font-semibold">
                    In: {formatMinor(m.contributed_minor, ccy)}
                  </div>
                  <div className="text-slate-600 dark:text-slate-300">
                    Spent: {formatMinor(m.spent_minor, ccy)}
                  </div>
                </div>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Lower Grid: Category Caps + Recent Activity */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Category Spend Guardrails */}
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
          <h2 className="text-sm font-bold text-slate-900 dark:text-white mb-3">Category Caps ({month})</h2>
          <div className="space-y-3">
            {summary.category_spends.filter((c) => c.monthly_budget_minor > 0 || c.spent_minor > 0).length === 0 ? (
              <p className="text-xs text-slate-500 dark:text-slate-400">No spending logged this month yet.</p>
            ) : (
              summary.category_spends
                .filter((c) => c.monthly_budget_minor > 0 || c.spent_minor > 0)
                .slice(0, 8)
                .map((cat) => {
                  const pct =
                    cat.monthly_budget_minor > 0
                      ? Math.min(100, Math.round((cat.spent_minor / cat.monthly_budget_minor) * 100))
                      : 0;
                  const over = cat.monthly_budget_minor > 0 && cat.spent_minor > cat.monthly_budget_minor;
                  return (
                    <div key={cat.account_id} className="space-y-1">
                      <div className="flex items-center justify-between gap-2 text-xs">
                        <div className="flex items-center gap-1.5 min-w-0">
                          <span className="font-medium text-slate-700 dark:text-slate-200 truncate">{cat.name}</span>
                          {cat.include_in_weekly_allowance === false && (
                            <span className="text-[10px] font-medium px-1.5 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400 shrink-0">
                              Monthly only
                            </span>
                          )}
                        </div>
                        <span className={`tabular-nums font-semibold shrink-0 ${over ? 'text-rose-600 dark:text-rose-400' : 'text-slate-600 dark:text-slate-300'}`}>
                          {formatMinor(cat.spent_minor, ccy, true)}
                          {cat.monthly_budget_minor > 0 && (
                            <span className="text-slate-400 font-normal"> / {formatMinor(cat.monthly_budget_minor, ccy, true)}</span>
                          )}
                        </span>
                      </div>
                      <div className="h-1.5 rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                        <div
                          className={`h-full rounded-full ${over ? 'bg-rose-500' : pct >= 80 ? 'bg-amber-500' : 'bg-emerald-500'}`}
                          style={{ width: `${cat.monthly_budget_minor > 0 ? pct : Math.min(100, cat.spent_minor > 0 ? 15 : 0)}%` }}
                        />
                      </div>
                    </div>
                  );
                })
            )}
          </div>
        </div>

        {/* Recent Activity */}
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
          <div className="flex items-center justify-between mb-3">
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Recent Activity</h2>
            <button
              onClick={onGoActivity}
              className="text-xs font-semibold text-emerald-600 dark:text-emerald-400 flex items-center gap-0.5 hover:underline cursor-pointer"
            >
              <span>See all</span>
              <ChevronRight className="w-3.5 h-3.5" />
            </button>
          </div>
          {recentEntries.length === 0 ? (
            <div className="text-center py-8 text-xs text-slate-500 dark:text-slate-400">
              No entries yet. Tap <span className="font-semibold text-emerald-700 dark:text-emerald-400">+</span> to log your first entry or import a bank statement.
            </div>
          ) : (
            <div className="divide-y divide-slate-100 dark:divide-slate-800">
              {recentEntries.slice(0, 6).map((entry) => {
                const amt = entryDisplayAmount(entry);
                const isIncome = entry.ux_action === 'income';
                const isSpend = entry.ux_action === 'spend';
                return (
                  <div key={entry.id} className="py-2.5 flex items-center justify-between gap-3">
                    <div className="flex items-center gap-3 min-w-0">
                      <div
                        className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 ${
                          isIncome
                            ? 'bg-emerald-50 text-emerald-600 dark:bg-emerald-950/60 dark:text-emerald-400'
                            : isSpend
                              ? 'bg-rose-50 text-rose-600 dark:bg-rose-950/60 dark:text-rose-400'
                              : 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-300'
                        }`}
                      >
                        {isIncome ? (
                          <ArrowDownLeft className="w-4 h-4" />
                        ) : isSpend ? (
                          <ArrowUpRight className="w-4 h-4" />
                        ) : (
                          <ArrowLeftRight className="w-4 h-4" />
                        )}
                      </div>
                      <div className="min-w-0">
                        <div className="text-sm font-semibold text-slate-900 dark:text-white truncate">
                          {entry.merchant || entry.description}
                        </div>
                        <div className="text-[11px] text-slate-500 dark:text-slate-400 truncate">
                          {entry.tx_date} &middot; {entry.ux_action}
                          {entry.paid_by_name ? ` · ${entry.paid_by_name}` : ''}
                        </div>
                      </div>
                    </div>
                    <div
                      className={`text-sm font-bold tabular-nums shrink-0 ${
                        isIncome
                          ? 'text-emerald-600 dark:text-emerald-400'
                          : isSpend
                            ? 'text-slate-900 dark:text-white'
                            : 'text-slate-500 dark:text-slate-400'
                      }`}
                    >
                      {isIncome ? '+' : isSpend ? '-' : ''}
                      {formatMinor(amt, ccy)}
                    </div>
                  </div>
                );
              })}
            </div>
          )}
        </div>
      </div>

      {/* Weekly Allowance Categories Customizer Modal */}
      <ModalSheet
        open={customizerOpen}
        onClose={() => setCustomizerOpen(false)}
        titleId="weekly-categories-modal-title"
        maxWidthClass="sm:max-w-md"
      >
        <form onSubmit={saveWeeklyCategories} className="p-5 space-y-4">
          <div className="flex items-start justify-between gap-2">
            <div>
              <h3 id="weekly-categories-modal-title" className="text-base font-bold text-slate-900 dark:text-white">
                Weekly Allowance Categories
              </h3>
              <p className="text-xs text-slate-600 dark:text-slate-400 mt-0.5">
                Pick which categories count toward your weekly cap. Unchecked recurring/fixed expenses still count toward your monthly cap.
              </p>
            </div>
            <button
              type="button"
              onClick={() => setCustomizerOpen(false)}
              aria-label="Close weekly categories modal"
              className="min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer shrink-0"
            >
              <X className="w-5 h-5" />
            </button>
          </div>

          <div className="flex items-center justify-between text-xs">
            <span className="font-semibold text-slate-700 dark:text-slate-300">
              {draftWeeklyCatIds.length} of {expenseCategories.length} selected
            </span>
            <button
              type="button"
              onClick={() =>
                setDraftWeeklyCatIds(
                  draftWeeklyCatIds.length === expenseCategories.length
                    ? []
                    : expenseCategories.map((c) => c.id),
                )
              }
              className="font-semibold text-emerald-600 dark:text-emerald-400 hover:underline cursor-pointer"
            >
              {draftWeeklyCatIds.length === expenseCategories.length ? 'Unselect all' : 'Select all'}
            </button>
          </div>

          <div className="divide-y divide-slate-100 dark:divide-slate-800 max-h-72 overflow-y-auto rounded-2xl border border-slate-200 dark:border-slate-800">
            {expenseCategories.map((cat) => {
              const checked = draftWeeklyCatIds.includes(cat.id);
              return (
                <label
                  key={cat.id}
                  className="flex items-center justify-between gap-3 px-3.5 py-2.5 cursor-pointer hover:bg-slate-50 dark:hover:bg-slate-800/60"
                >
                  <div className="flex items-center gap-2.5 min-w-0">
                    <input
                      type="checkbox"
                      checked={checked}
                      onChange={() => toggleDraftWeeklyCat(cat.id)}
                      className="rounded accent-emerald-600 w-4 h-4 shrink-0"
                    />
                    <div className="min-w-0">
                      <div className="text-sm font-semibold text-slate-900 dark:text-white truncate">{cat.name}</div>
                      <div className="text-[11px] text-slate-500 dark:text-slate-400 tabular-nums">
                        {cat.monthly_budget_minor > 0
                          ? `Monthly cap: ${formatMinor(cat.monthly_budget_minor, ccy, true)}`
                          : 'No monthly cap'}
                      </div>
                    </div>
                  </div>
                  <span
                    className={`text-[10px] font-semibold px-2 py-0.5 rounded-full shrink-0 ${
                      checked
                        ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'
                        : 'bg-slate-100 text-slate-500 dark:bg-slate-800 dark:text-slate-400'
                    }`}
                  >
                    {checked ? 'Weekly' : 'Monthly only'}
                  </span>
                </label>
              );
            })}
          </div>

          {weeklyCatErr && (
            <div role="alert" className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
              {weeklyCatErr}
            </div>
          )}

          <div className="flex justify-end gap-2 pt-1">
            <button
              type="button"
              onClick={() => setCustomizerOpen(false)}
              className="px-4 min-h-11 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={savingWeeklyCats}
              className="px-4 min-h-11 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
            >
              {savingWeeklyCats ? 'Saving...' : 'Save Categories'}
            </button>
          </div>
        </form>
      </ModalSheet>
    </div>
  );
}
