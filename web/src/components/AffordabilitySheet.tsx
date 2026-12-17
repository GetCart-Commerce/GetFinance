import React, { useMemo, useState } from 'react';
import { X, ShieldCheck, AlertTriangle, Ban, Sparkles } from 'lucide-react';
import { api, type Account, type CheckResult, type Ledger } from '../lib/api';
import { formatMinor, parseHumanAmountToMinor } from '../lib/format';

interface AffordabilitySheetProps {
  open: boolean;
  onClose: () => void;
  ledger: Ledger;
  month: string;
  accounts: Account[];
}

export function AffordabilitySheet({ open, onClose, ledger, month, accounts }: AffordabilitySheetProps) {
  const [itemName, setItemName] = useState('');
  const [amountInput, setAmountInput] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [loading, setLoading] = useState(false);
  const [askingAI, setAskingAI] = useState(false);
  const [result, setResult] = useState<CheckResult | null>(null);
  const [aiAdvice, setAiAdvice] = useState('');
  const [usedAI, setUsedAI] = useState(false);
  const [error, setError] = useState('');

  const expenseAccounts = useMemo(() => accounts.filter((a) => a.account_type === 'expense'), [accounts]);

  if (!open) return null;

  const amountMinor = parseHumanAmountToMinor(amountInput);

  const runCheck = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setAiAdvice('');
    if (amountMinor <= 0) {
      setError('Enter a valid amount (e.g. 500k or 3.5jt).');
      return;
    }
    setLoading(true);
    try {
      const res = await api.checkAffordability(ledger.id, month, {
        amount_minor: amountMinor,
        item_name: itemName.trim() || 'Planned purchase',
        category_account_id: categoryId || undefined,
      });
      setResult(res);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Affordability check failed');
    } finally {
      setLoading(false);
    }
  };

  const runAskAI = async () => {
    if (amountMinor <= 0) return;
    setAskingAI(true);
    setError('');
    try {
      const res = await api.askAdvisor(ledger.id, month, {
        amount_minor: amountMinor,
        item_name: itemName.trim() || 'Planned purchase',
        category_account_id: categoryId || undefined,
      });
      setResult(res.check);
      setAiAdvice(res.advice);
      setUsedAI(res.used_ai);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Advisor request failed');
    } finally {
      setAskingAI(false);
    }
  };

  const verdictStyle = (v: CheckResult['verdict']) => {
    if (v === 'approve') {
      return {
        bg: 'bg-emerald-50 dark:bg-emerald-950/50 border-emerald-200 dark:border-emerald-800',
        badge: 'bg-emerald-600 text-white',
        icon: ShieldCheck,
        label: 'APPROVE',
      };
    }
    if (v === 'caution') {
      return {
        bg: 'bg-amber-50 dark:bg-amber-950/50 border-amber-200 dark:border-amber-800',
        badge: 'bg-amber-500 text-slate-950',
        icon: AlertTriangle,
        label: 'CAUTION',
      };
    }
    return {
      bg: 'bg-rose-50 dark:bg-rose-950/50 border-rose-200 dark:border-rose-800',
      badge: 'bg-rose-600 text-white',
      icon: Ban,
      label: 'BLOCK',
    };
  };

  return (
    <div className="fixed inset-0 z-50 flex items-end md:items-center justify-center bg-slate-950/60 backdrop-blur-xs">
      <div className="absolute inset-0" onClick={onClose} />
      <div className="relative w-full md:max-w-lg bg-white dark:bg-slate-900 rounded-t-3xl md:rounded-3xl shadow-2xl border border-slate-200 dark:border-slate-800 max-h-[92vh] overflow-y-auto animate-sheet safe-bottom">
        <div className="sticky top-0 bg-white/95 dark:bg-slate-900/95 backdrop-blur-sm px-5 pt-3 pb-3 border-b border-slate-100 dark:border-slate-800 flex items-center justify-between">
          <div>
            <div className="w-10 h-1 bg-slate-300 dark:bg-slate-700 rounded-full mx-auto mb-2 md:hidden" />
            <h2 className="text-lg font-bold text-slate-900 dark:text-white">Can I Buy This?</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Deterministic pre-spend guardrail for {ledger.name}
            </p>
          </div>
          <button
            onClick={onClose}
            aria-label="Close Affordability Check"
            className="p-2 rounded-full text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="p-5 space-y-4">
          <form onSubmit={runCheck} className="space-y-3">
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">
                What do you want to buy?
              </label>
              <input
                type="text"
                value={itemName}
                onChange={(e) => setItemName(e.target.value)}
                placeholder="e.g. Mechanical keyboard, weekend trip"
                className="w-full rounded-xl px-3.5 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">
                  Price ({ledger.base_currency})
                </label>
                <input
                  type="text"
                  inputMode="decimal"
                  value={amountInput}
                  onChange={(e) => setAmountInput(e.target.value)}
                  placeholder="e.g. 850k or 2.5jt"
                  className="w-full rounded-xl px-3.5 py-2.5 text-sm font-bold tabular-nums bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                  required
                />
              </div>
              <div>
                <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">
                  Category (optional)
                </label>
                <select
                  value={categoryId}
                  onChange={(e) => setCategoryId(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                >
                  <option value="">Any category</option>
                  {expenseAccounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="flex gap-2">
              <button
                type="submit"
                disabled={loading}
                className="flex-1 py-3 rounded-xl bg-slate-900 dark:bg-emerald-600 hover:opacity-95 text-white font-semibold text-sm disabled:opacity-50 cursor-pointer"
              >
                {loading ? 'Checking...' : 'Check Math Instantly'}
              </button>
              <button
                type="button"
                onClick={runAskAI}
                disabled={askingAI || amountMinor <= 0}
                className="px-4 py-3 rounded-xl bg-emerald-50 hover:bg-emerald-100 dark:bg-emerald-950/70 dark:hover:bg-emerald-900/70 text-emerald-800 dark:text-emerald-300 border border-emerald-200 dark:border-emerald-800 font-semibold text-sm flex items-center gap-1.5 disabled:opacity-50 cursor-pointer"
              >
                <Sparkles className="w-4 h-4" />
                <span>{askingAI ? '...' : 'AI Counsel'}</span>
              </button>
            </div>
          </form>

          {error && (
            <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl">
              {error}
            </div>
          )}

          {result && (
            <div className={`rounded-2xl border p-4 space-y-3 ${verdictStyle(result.verdict).bg}`}>
              <div className="flex items-center justify-between gap-2">
                <span className={`inline-flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-bold ${verdictStyle(result.verdict).badge}`}>
                  {React.createElement(verdictStyle(result.verdict).icon, { className: 'w-3.5 h-3.5' })}
                  {verdictStyle(result.verdict).label}
                </span>
                <span className="text-sm font-bold tabular-nums text-slate-900 dark:text-white">
                  {formatMinor(result.amount_minor, ledger.base_currency)}
                </span>
              </div>

              <div className="text-sm font-semibold text-slate-900 dark:text-white">{result.headline}</div>

              <div className="grid grid-cols-2 gap-2 text-xs">
                <div className="rounded-xl bg-white/80 dark:bg-slate-900/70 p-2.5">
                  <div className="text-slate-500 dark:text-slate-400">Weekly Left After</div>
                  <div className={`font-bold tabular-nums mt-0.5 ${result.weekly_remaining_after_minor < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-slate-900 dark:text-white'}`}>
                    {formatMinor(result.weekly_remaining_after_minor, ledger.base_currency)}
                  </div>
                </div>
                <div className="rounded-xl bg-white/80 dark:bg-slate-900/70 p-2.5">
                  <div className="text-slate-500 dark:text-slate-400">Monthly Cap After</div>
                  <div className={`font-bold tabular-nums mt-0.5 ${result.monthly_remaining_after_minor < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-slate-900 dark:text-white'}`}>
                    {formatMinor(result.monthly_remaining_after_minor, ledger.base_currency)}
                  </div>
                </div>
                <div className="rounded-xl bg-white/80 dark:bg-slate-900/70 p-2.5">
                  <div className="text-slate-500 dark:text-slate-400">Liquid Runway</div>
                  <div className="font-bold tabular-nums mt-0.5 text-slate-900 dark:text-white">
                    {result.liquid_runway_months.toFixed(1)} mo
                  </div>
                </div>
                <div className="rounded-xl bg-white/80 dark:bg-slate-900/70 p-2.5">
                  <div className="text-slate-500 dark:text-slate-400">Goal Delay Impact</div>
                  <div className="font-bold tabular-nums mt-0.5 text-slate-900 dark:text-white">
                    {result.goal_delay_days} days
                  </div>
                </div>
              </div>

              {result.reasons && result.reasons.length > 0 && (
                <ul className="text-xs text-slate-700 dark:text-slate-300 space-y-1 list-disc pl-4">
                  {result.reasons.map((r, i) => (
                    <li key={i}>{r}</li>
                  ))}
                </ul>
              )}
            </div>
          )}

          {aiAdvice && (
            <div className="rounded-2xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-800/70 p-4 space-y-1.5">
              <div className="flex items-center justify-between text-xs font-semibold text-emerald-700 dark:text-emerald-400">
                <span className="flex items-center gap-1.5">
                  <Sparkles className="w-3.5 h-3.5" />
                  Advisor Note
                </span>
                <span className="text-[10px] uppercase text-slate-500 dark:text-slate-400">{usedAI ? 'BYOK LLM' : 'Deterministic'}</span>
              </div>
              <p className="text-sm text-slate-700 dark:text-slate-200 whitespace-pre-line leading-relaxed">{aiAdvice}</p>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
