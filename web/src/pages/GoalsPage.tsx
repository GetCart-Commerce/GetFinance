import React, { useEffect, useMemo, useState } from 'react';
import { Target, TrendingUp, Home, Save, CheckCircle2, XCircle, Plus, Pencil, Trash2, X, ChevronRight } from 'lucide-react';
import { api, type Account, type Goal, type GoalsOverview, type Ledger, type PlannerProfile } from '../lib/api';
import { formatMinor, parseHumanAmountToMinor } from '../lib/format';
import { ModalSheet } from '../components/ModalSheet';
import { ConfirmDialog } from '../components/ConfirmDialog';

interface GoalsPageProps {
  ledger: Ledger;
  accounts?: Account[];
  overview: GoalsOverview | null;
  onRefresh: () => void;
  onSelectGoal?: (goalId: string) => void;
}

const BUCKET_OPTIONS = [
  { value: 'custom', label: 'Custom Goal' },
  { value: 'emergency', label: 'Emergency Fund (High Priority)' },
  { value: 'wedding', label: 'Wedding (Near-Term)' },
  { value: 'house_dp', label: 'House DP (Near-Term)' },
  { value: 'house_closing', label: 'House Closing (Near-Term)' },
  { value: 'parallel_portfolio', label: 'Parallel Portfolio (Long-Term)' },
];

const RISK_OPTIONS = [
  { value: 'cash', label: 'Cash (0-3%)' },
  { value: 'low', label: 'Low Risk (4-6%)' },
  { value: 'low_moderate', label: 'Low-Moderate (6-8%)' },
  { value: 'moderate', label: 'Moderate (8-12%)' },
];

export function GoalsPage({ ledger, accounts = [], overview, onRefresh, onSelectGoal }: GoalsPageProps) {
  const [form, setForm] = useState<PlannerProfile | null>(null);
  const [saving, setSaving] = useState(false);
  const [savedMsg, setSavedMsg] = useState('');
  const [error, setError] = useState('');
  const [pendingDeleteGoal, setPendingDeleteGoal] = useState<Goal | null>(null);
  const [deletingGoal, setDeletingGoal] = useState(false);

  // Goal create/edit modal state
  const [goalModalOpen, setGoalModalOpen] = useState(false);
  const [editingGoalId, setEditingGoalId] = useState<string | null>(null);
  const [goalName, setGoalName] = useState('');
  const [goalTarget, setGoalTarget] = useState('');
  const [goalTargetDate, setGoalTargetDate] = useState('');
  const [goalBucket, setGoalBucket] = useState('custom');
  const [goalRisk, setGoalRisk] = useState('low');
  const [goalYieldPct, setGoalYieldPct] = useState('5.5');
  const [goalVehicle, setGoalVehicle] = useState('');
  const [goalLinkedAcctId, setGoalLinkedAcctId] = useState('');
  const [goalBusy, setGoalBusy] = useState(false);
  const [goalErr, setGoalErr] = useState('');

  const assetAccounts = useMemo(
    () => accounts.filter((a) => a.account_type === 'asset'),
    [accounts],
  );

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

  const openNewGoal = () => {
    setEditingGoalId(null);
    setGoalName('');
    setGoalTarget('');
    setGoalTargetDate('');
    setGoalBucket('custom');
    setGoalRisk('low');
    setGoalYieldPct('5.5');
    setGoalVehicle('');
    setGoalLinkedAcctId('');
    setGoalErr('');
    setGoalModalOpen(true);
  };

  const openEditGoal = (g: Goal) => {
    setEditingGoalId(g.id);
    setGoalName(g.name);
    setGoalTarget(g.target_minor > 0 ? String(Math.round(g.target_minor / 100)) : '');
    setGoalTargetDate(g.target_date || '');
    setGoalBucket(g.bucket_kind || 'custom');
    setGoalRisk(g.risk_tier || 'low');
    setGoalYieldPct((g.expected_yield_bps / 100).toFixed(1));
    setGoalVehicle(g.vehicle_note || '');
    setGoalLinkedAcctId(g.linked_account_ids?.[0] || '');
    setGoalErr('');
    setGoalModalOpen(true);
  };

  const handleSaveGoal = async (e: React.FormEvent) => {
    e.preventDefault();
    const nameTrim = goalName.trim();
    if (!nameTrim) {
      setGoalErr('Goal name is required.');
      return;
    }
    const targetMinor = parseHumanAmountToMinor(goalTarget);
    if (targetMinor <= 0) {
      setGoalErr('Enter a target amount greater than 0.');
      return;
    }
    setGoalBusy(true);
    setGoalErr('');
    try {
      const yieldBps = Math.max(0, Math.round((Number(goalYieldPct) || 0) * 100));
      await api.upsertGoal(ledger.id, {
        id: editingGoalId || undefined,
        name: nameTrim,
        bucket_kind: goalBucket,
        target_minor: targetMinor,
        target_date: goalTargetDate.trim() || undefined,
        expected_yield_bps: yieldBps,
        risk_tier: goalRisk,
        vehicle_note: goalVehicle.trim(),
        linked_account_ids: goalLinkedAcctId ? [goalLinkedAcctId] : [],
      });
      setGoalModalOpen(false);
      onRefresh();
    } catch (err) {
      setGoalErr(err instanceof Error ? err.message : 'Failed to save goal');
    } finally {
      setGoalBusy(false);
    }
  };

  const handleDeleteGoal = (g: Goal) => {
    setPendingDeleteGoal(g);
  };

  const confirmDeleteGoal = async () => {
    if (!pendingDeleteGoal) return;
    setDeletingGoal(true);
    setError('');
    try {
      await api.deleteGoal(ledger.id, pendingDeleteGoal.id);
      setPendingDeleteGoal(null);
      onRefresh();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to delete goal');
    } finally {
      setDeletingGoal(false);
    }
  };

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
      <div className="flex items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Goals &amp; Parallel Wealth</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Goal buckets linked to live ledger balances, salary growth scenarios, and 35% DSR KPR stress test
          </p>
        </div>
        {ledger.role !== 'viewer' && (
          <button
            type="button"
            onClick={openNewGoal}
            className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-slate-900 dark:bg-emerald-700 text-white text-xs font-semibold shrink-0 cursor-pointer"
          >
            <Plus className="w-3.5 h-3.5" />
            <span>Add Goal</span>
          </button>
        )}
      </div>

      {/* Goal Buckets */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {overview.goals.map((g) => {
          const pct = Math.min(100, Math.max(0, Math.round(g.percent_funded)));
          const linkedName = g.linked_account_ids?.length
            ? assetAccounts.find((a) => a.id === g.linked_account_ids[0])?.name
            : undefined;
          return (
            <div
              key={g.id}
              className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 flex flex-col justify-between transition"
            >
              <div>
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <div className="flex flex-wrap items-center gap-1.5">
                      <span className="text-[10px] uppercase font-bold tracking-wider px-2 py-0.5 rounded-full bg-emerald-50 dark:bg-emerald-950/60 text-emerald-800 dark:text-emerald-300">
                        {g.risk_tier} &middot; {(g.expected_yield_bps / 100).toFixed(1)}% p.a.
                      </span>
                      {g.target_date && (
                        <span className="text-[10px] font-semibold px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-300 tabular-nums">
                          Target {g.target_date}
                        </span>
                      )}
                    </div>
                    <h2 className="text-base font-bold text-slate-900 dark:text-white mt-2">{g.name}</h2>
                  </div>
                  <div className="flex items-center gap-1 shrink-0">
                    <span className="text-sm font-extrabold tabular-nums text-emerald-700 dark:text-emerald-400 mr-1">{pct}%</span>
                    {ledger.role !== 'viewer' && (
                      <>
                        <button
                          type="button"
                          onClick={() => openEditGoal(g)}
                          aria-label={`Edit goal ${g.name}`}
                          title="Edit goal"
                          className="min-h-11 min-w-11 flex items-center justify-center rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-300 cursor-pointer"
                        >
                          <Pencil className="w-4 h-4" />
                        </button>
                        <button
                          type="button"
                          onClick={() => handleDeleteGoal(g)}
                          aria-label={`Delete goal ${g.name}`}
                          title="Delete goal"
                          className="min-h-11 min-w-11 flex items-center justify-center rounded-xl bg-rose-50 dark:bg-rose-950/40 hover:bg-rose-100 dark:hover:bg-rose-900/60 text-rose-700 dark:text-rose-400 cursor-pointer"
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </>
                    )}
                  </div>
                </div>
                {g.vehicle_note && <p className="text-xs text-slate-600 dark:text-slate-400 mt-1">{g.vehicle_note}</p>}
                {linkedName && (
                  <p className="text-[11px] text-slate-600 dark:text-slate-400 mt-1">Linked: {linkedName}</p>
                )}
              </div>

              <div className="mt-4 space-y-2">
                <div className="h-2.5 rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                  <div className="h-full rounded-full bg-emerald-500 transition-[width] duration-300 ease-out" style={{ width: `${pct}%` }} />
                </div>
                <div className="flex items-center justify-between text-xs tabular-nums">
                  <span className="font-semibold text-slate-800 dark:text-slate-200">
                    Funded: {formatMinor(g.funded_minor, ccy, true)}
                  </span>
                  <span className="text-slate-600 dark:text-slate-400">
                    Target: {formatMinor(g.target_minor, ccy, true)}
                  </span>
                </div>
                {onSelectGoal && (
                  <button
                    type="button"
                    onClick={() => onSelectGoal(g.id)}
                    className="w-full pt-2.5 pb-1 border-t border-slate-100 dark:border-slate-800 flex items-center justify-between text-xs font-semibold text-emerald-700 dark:text-emerald-400 hover:text-emerald-800 dark:hover:text-emerald-300 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-600 rounded-lg cursor-pointer"
                  >
                    <span>
                      {(g.tagged_entries_count ?? 0) > 0
                        ? `${g.tagged_entries_count} ${g.tagged_entries_count === 1 ? 'transaction' : 'transactions'}`
                        : 'View transactions'}
                    </span>
                    <ChevronRight className="w-4 h-4" />
                  </button>
                )}
              </div>
            </div>
          );
        })}
      </div>

      {/* Add / Edit Goal Modal */}
      <ModalSheet
        open={goalModalOpen}
        onClose={() => setGoalModalOpen(false)}
        titleId="goal-modal-title"
        maxWidthClass="sm:max-w-md"
      >
        <form onSubmit={handleSaveGoal} className="p-5 space-y-4">
          <div className="flex items-center justify-between gap-2">
            <h3 id="goal-modal-title" className="text-base font-bold text-slate-900 dark:text-white">
              {editingGoalId ? 'Edit Goal' : 'New Goal'}
            </h3>
            <button
              type="button"
              onClick={() => setGoalModalOpen(false)}
              aria-label="Close goal modal"
              className="min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
            >
              <X className="w-5 h-5" />
            </button>
          </div>

          <div className="space-y-3 text-xs">
            <div>
              <label htmlFor="goal-name" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Goal Name</label>
              <input
                id="goal-name"
                required
                value={goalName}
                onChange={(e) => setGoalName(e.target.value)}
                placeholder="e.g. Emergency Fund or Japan Trip"
                className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-sm"
              />
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="goal-target" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Target Amount ({ccy})
                </label>
                <input
                  id="goal-target"
                  required
                  inputMode="decimal"
                  value={goalTarget}
                  onChange={(e) => setGoalTarget(e.target.value)}
                  placeholder="e.g. 50jt or 25000000"
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-sm font-bold tabular-nums"
                />
              </div>
              <div>
                <label htmlFor="goal-target-date" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Target Date (optional)
                </label>
                <input
                  id="goal-target-date"
                  type="date"
                  value={goalTargetDate}
                  onChange={(e) => setGoalTargetDate(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 text-sm"
                />
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="goal-bucket" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Priority / Bucket
                </label>
                <select
                  id="goal-bucket"
                  value={goalBucket}
                  onChange={(e) => setGoalBucket(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 text-sm"
                >
                  {BUCKET_OPTIONS.map((b) => (
                    <option key={b.value} value={b.value}>{b.label}</option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="goal-risk" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Risk Tier
                </label>
                <select
                  id="goal-risk"
                  value={goalRisk}
                  onChange={(e) => setGoalRisk(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 text-sm"
                >
                  {RISK_OPTIONS.map((r) => (
                    <option key={r.value} value={r.value}>{r.label}</option>
                  ))}
                </select>
              </div>
            </div>

            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="goal-linked-account" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Linked Account
                </label>
                <select
                  id="goal-linked-account"
                  value={goalLinkedAcctId}
                  onChange={(e) => setGoalLinkedAcctId(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 text-sm"
                >
                  <option value="">None (manual tracking)</option>
                  {assetAccounts.map((a) => (
                    <option key={a.id} value={a.id}>
                      {a.name} ({formatMinor(a.base_balance_minor, ccy, true)})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label htmlFor="goal-yield" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                  Expected Yield (% p.a.)
                </label>
                <input
                  id="goal-yield"
                  type="number"
                  step="0.1"
                  min="0"
                  value={goalYieldPct}
                  onChange={(e) => setGoalYieldPct(e.target.value)}
                  className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-sm tabular-nums"
                />
              </div>
            </div>

            <div>
              <label htmlFor="goal-vehicle" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                Vehicle / Note (optional)
              </label>
              <input
                id="goal-vehicle"
                value={goalVehicle}
                onChange={(e) => setGoalVehicle(e.target.value)}
                placeholder="e.g. RDPU / SBN / High-yield savings"
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
            </div>
          </div>

          {goalErr && (
            <div role="alert" className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
              {goalErr}
            </div>
          )}

          <div className="flex justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
            <button
              type="button"
              onClick={() => setGoalModalOpen(false)}
              className="px-4 min-h-11 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
            >
              Cancel
            </button>
            <button
              type="submit"
              disabled={goalBusy}
              className="px-4 min-h-11 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
            >
              {goalBusy ? 'Saving...' : editingGoalId ? 'Save Goal' : 'Create Goal'}
            </button>
          </div>
        </form>
      </ModalSheet>

      {/* Interactive Salary Growth & Split Planner */}
      <form
        onSubmit={handleSavePlanner}
        className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4"
      >
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <TrendingUp className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Salary Growth &amp; Split Assumptions</h2>
          </div>
          {ledger.role !== 'viewer' && (
            <button
              type="submit"
              disabled={saving}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold disabled:opacity-50 cursor-pointer"
            >
              <Save className="w-3.5 h-3.5" />
              <span>{saving ? 'Saving...' : 'Recalculate'}</span>
            </button>
          )}
        </div>

        <div className="grid grid-cols-2 md:grid-cols-4 gap-3 text-xs">
          <div>
            <label htmlFor="planner-current-salary" className="block text-slate-600 dark:text-slate-400 mb-1">Current Salary (IDR/mo)</label>
            <input
              id="planner-current-salary"
              type="number"
              value={toMajor(form.current_salary_minor)}
              onChange={(e) => setForm({ ...form, current_salary_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-target-salary" className="block text-slate-600 dark:text-slate-400 mb-1">Target Salary (IDR/mo)</label>
            <input
              id="planner-target-salary"
              type="number"
              value={toMajor(form.target_salary_minor)}
              onChange={(e) => setForm({ ...form, target_salary_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-side-income" className="block text-slate-600 dark:text-slate-400 mb-1">Side Income (IDR/mo)</label>
            <input
              id="planner-side-income"
              type="number"
              value={toMajor(form.side_income_minor)}
              onChange={(e) => setForm({ ...form, side_income_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-partner-income" className="block text-slate-600 dark:text-slate-400 mb-1">Partner Income (IDR/mo)</label>
            <input
              id="planner-partner-income"
              type="number"
              value={toMajor(form.partner_income_minor)}
              onChange={(e) => setForm({ ...form, partner_income_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-expense-cap" className="block text-slate-600 dark:text-slate-400 mb-1">Monthly Expense Cap</label>
            <input
              id="planner-expense-cap"
              type="number"
              value={toMajor(form.expense_cap_minor)}
              onChange={(e) => setForm({ ...form, expense_cap_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-goal-split" className="block text-slate-600 dark:text-slate-400 mb-1">Goals Split (%)</label>
            <input
              id="planner-goal-split"
              type="number"
              min={10}
              max={95}
              value={form.goal_split_pct}
              onChange={(e) => {
                const g = Math.min(95, Math.max(10, Number(e.target.value) || 70));
                setForm({ ...form, goal_split_pct: g, parallel_split_pct: 100 - g });
              }}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-house-price" className="block text-slate-600 dark:text-slate-400 mb-1">House Price Target</label>
            <input
              id="planner-house-price"
              type="number"
              value={toMajor(form.house_price_minor)}
              onChange={(e) => setForm({ ...form, house_price_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="planner-wedding-target" className="block text-slate-600 dark:text-slate-400 mb-1">Wedding Target</label>
            <input
              id="planner-wedding-target"
              type="number"
              value={toMajor(form.wedding_target_minor)}
              onChange={(e) => setForm({ ...form, wedding_target_minor: toMinor(e.target.value) })}
              className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
        </div>

        {savedMsg && <div role="status" className="text-xs text-emerald-700 dark:text-emerald-400">{savedMsg}</div>}
        {error && <div role="alert" className="text-xs text-rose-600 dark:text-rose-400">{error}</div>}
      </form>

      {/* 4 Income & Parallel Investing Scenarios */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
        <div className="flex items-center gap-2 mb-3">
          <Target className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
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
          <Home className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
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
      <ConfirmDialog
        open={Boolean(pendingDeleteGoal)}
        title="Delete Goal"
        description={pendingDeleteGoal ? `Delete goal "${pendingDeleteGoal.name}"? Linked transactions will remain in your ledger.` : ''}
        confirmLabel="Delete Goal"
        busy={deletingGoal}
        onConfirm={confirmDeleteGoal}
        onCancel={() => setPendingDeleteGoal(null)}
      />
    </div>
  );
}
