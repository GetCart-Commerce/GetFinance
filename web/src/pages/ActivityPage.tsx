import React, { useMemo, useState } from 'react';
import {
  Search,
  ChevronDown,
  ChevronUp,
  ArrowDownLeft,
  ArrowUpRight,
  ArrowLeftRight,
  Pencil,
  Trash2,
  X,
  SlidersHorizontal,
  Layers,
  RotateCcw,
} from 'lucide-react';
import { api, type Account, type Goal, type JournalEntry, type Ledger } from '../lib/api';
import { formatMinor, parseHumanAmountToMinor } from '../lib/format';
import {
  DEFAULT_ACTIVITY_FILTERS,
  countActiveFilters,
  entryTotalMinor,
  filterAndSortEntries,
  groupEntries,
  type ActivityFilters,
  type BudgetStatusFilter,
  type GroupByMode,
  type SortByMode,
} from '../lib/activityFilter';
import { ConfirmDialog } from '../components/ConfirmDialog';

interface ActivityPageProps {
  ledger: Ledger;
  accounts?: Account[];
  goals?: Goal[];
  entries: JournalEntry[];
  month: string;
  actionFilter: string;
  accountFilter?: string;
  goalFilter?: string;
  query: string;
  onChangeMonth: (m: string) => void;
  onChangeAction: (a: string) => void;
  onChangeAccountFilter?: (accountId: string) => void;
  onChangeGoalFilter?: (goalId: string) => void;
  onChangeQuery: (q: string) => void;
  onEditEntry?: (entry: JournalEntry) => void;
  onRefreshAll?: () => void;
}

const ACTIONS = [
  { key: '', label: 'All' },
  { key: 'spend', label: 'Spend' },
  { key: 'income', label: 'Income' },
  { key: 'move', label: 'Move' },
  { key: 'split', label: 'Split' },
  { key: 'sync', label: 'Sync' },
];

const GROUP_OPTIONS: { key: GroupByMode; label: string }[] = [
  { key: 'none', label: 'List' },
  { key: 'category', label: 'Category & Budget' },
  { key: 'account', label: 'Account' },
  { key: 'date', label: 'Date' },
  { key: 'action', label: 'Type' },
];

export function ActivityPage({
  ledger,
  accounts = [],
  goals = [],
  entries,
  month,
  actionFilter,
  accountFilter = '',
  goalFilter = '',
  query,
  onChangeMonth,
  onChangeAction,
  onChangeAccountFilter,
  onChangeGoalFilter,
  onChangeQuery,
  onEditEntry,
  onRefreshAll,
}: ActivityPageProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [editId, setEditId] = useState<string | null>(null);
  const [editDate, setEditDate] = useState('');
  const [editMerchant, setEditMerchant] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editAmount, setEditAmount] = useState('');
  const [editGoalId, setEditGoalId] = useState('');
  const [busyId, setBusyId] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState('');
  const [pendingDeleteEntry, setPendingDeleteEntry] = useState<JournalEntry | null>(null);

  // Advanced filter & grouping state
  const [groupBy, setGroupBy] = useState<GroupByMode>('none');
  const [showFilters, setShowFilters] = useState(false);
  const [collapsedGroups, setCollapsedGroups] = useState<Record<string, boolean>>({});
  const [localAccountId, setLocalAccountId] = useState('');
  const [categoryId, setCategoryId] = useState('');
  const [budgetStatus, setBudgetStatus] = useState<BudgetStatusFilter>('all');
  const [sourceFilter, setSourceFilter] = useState('');
  const [minAmountInput, setMinAmountInput] = useState('');
  const [maxAmountInput, setMaxAmountInput] = useState('');
  const [dateFrom, setDateFrom] = useState('');
  const [dateTo, setDateTo] = useState('');
  const [sortBy, setSortBy] = useState<SortByMode>('date_desc');

  const ccy = ledger.base_currency || 'IDR';
  const effectiveAccountId = accountFilter || localAccountId;

  const walletAccounts = useMemo(
    () => accounts.filter((a) => a.account_type === 'asset' || a.account_type === 'liability'),
    [accounts],
  );
  const categoryAccounts = useMemo(
    () =>
      accounts
        .filter((a) => a.account_type === 'expense' || a.account_type === 'income')
        .sort((a, b) => a.account_type.localeCompare(b.account_type) || a.name.localeCompare(b.name)),
    [accounts],
  );

  const filters: ActivityFilters = useMemo(
    () => ({
      accountId: effectiveAccountId,
      categoryId,
      budgetStatus,
      source: sourceFilter,
      minAmountMinor: minAmountInput.trim() ? parseHumanAmountToMinor(minAmountInput) : 0,
      maxAmountMinor: maxAmountInput.trim() ? parseHumanAmountToMinor(maxAmountInput) : 0,
      dateFrom,
      dateTo,
      sortBy,
    }),
    [effectiveAccountId, categoryId, budgetStatus, sourceFilter, minAmountInput, maxAmountInput, dateFrom, dateTo, sortBy],
  );

  const activeFilterCount = useMemo(() => countActiveFilters(filters), [filters]);
  const filteredEntries = useMemo(
    () => filterAndSortEntries(entries, accounts, filters),
    [entries, accounts, filters],
  );
  const groups = useMemo(
    () => groupEntries(filteredEntries, accounts, groupBy),
    [filteredEntries, accounts, groupBy],
  );

  const totals = useMemo(() => {
    let spend = 0;
    let income = 0;
    for (const e of filteredEntries) {
      const amt = entryTotalMinor(e);
      if (e.ux_action === 'spend') spend += amt;
      if (e.ux_action === 'income') income += amt;
    }
    return { spend, income, net: income - spend };
  }, [filteredEntries]);

  const resetAllFilters = () => {
    setLocalAccountId('');
    onChangeAccountFilter?.('');
    onChangeGoalFilter?.('');
    setCategoryId('');
    setBudgetStatus('all');
    setSourceFilter('');
    setMinAmountInput('');
    setMaxAmountInput('');
    setDateFrom('');
    setDateTo('');
    setSortBy('date_desc');
  };

  const canEditLines = (entry: JournalEntry) =>
    entry.lines.length === 2 && entry.lines.every((l) => l.currency === ccy);

  const startEdit = (entry: JournalEntry) => {
    const pos = entry.lines.find((l) => l.base_amount_minor > 0);
    setEditId(entry.id);
    setEditDate(entry.tx_date);
    setEditMerchant(entry.merchant || '');
    setEditDesc(entry.description || '');
    setEditAmount(pos ? String(pos.base_amount_minor / 100) : '');
    setEditGoalId(entry.goal_id || '');
    setErrMsg('');
  };

  const handleSaveEntry = async (entry: JournalEntry) => {
    setBusyId(entry.id);
    setErrMsg('');
    try {
      const payload: { tx_date?: string; merchant?: string; description?: string; goal_id?: string; amount_minor?: number } = {
        tx_date: editDate,
        merchant: editMerchant.trim(),
        description: editDesc.trim(),
        goal_id: editGoalId,
      };
      if (canEditLines(entry) && editAmount.trim() !== '') {
        const parsed = Number(editAmount.replace(/,/g, ''));
        if (!Number.isFinite(parsed) || parsed <= 0) {
          throw new Error('Enter a positive amount');
        }
        payload.amount_minor = Math.round(parsed * 100);
      }
      await api.updateEntry(ledger.id, entry.id, payload);
      setEditId(null);
      onRefreshAll?.();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : 'Failed to update entry');
    } finally {
      setBusyId(null);
    }
  };

  const handleDeleteEntry = (entry: JournalEntry) => {
    setPendingDeleteEntry(entry);
  };

  const confirmDeleteEntry = async () => {
    if (!pendingDeleteEntry) return;
    const entry = pendingDeleteEntry;
    setBusyId(entry.id);
    setErrMsg('');
    try {
      await api.deleteEntry(ledger.id, entry.id);
      if (expandedId === entry.id) setExpandedId(null);
      if (editId === entry.id) setEditId(null);
      setPendingDeleteEntry(null);
      onRefreshAll?.();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : 'Failed to delete entry');
    } finally {
      setBusyId(null);
    }
  };

  const toggleAllGroups = () => {
    const anyExpanded = groups.some((g) => !collapsedGroups[g.key]);
    const next: Record<string, boolean> = {};
    for (const g of groups) next[g.key] = anyExpanded;
    setCollapsedGroups(next);
  };

  const renderEntryRow = (entry: JournalEntry) => {
    const expanded = expandedId === entry.id;
    const isEditing = editId === entry.id;
    const amt = entryTotalMinor(entry);
    const isIncome = entry.ux_action === 'income';
    const isSpend = entry.ux_action === 'spend';
    const debitAcct = entry.lines.find((l) => l.amount_minor > 0)?.account_name;
    const creditAcct = entry.lines.find((l) => l.amount_minor < 0)?.account_name;

    return (
      <div key={entry.id} className="p-4">
        <button
          type="button"
          aria-expanded={expanded}
          onClick={() => setExpandedId(expanded ? null : entry.id)}
          className="w-full flex items-center justify-between gap-3 text-left cursor-pointer"
        >
          <div className="flex items-center gap-3 min-w-0">
            <div
              className={`w-10 h-10 rounded-xl flex items-center justify-center shrink-0 ${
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
              <div className="flex flex-wrap items-center gap-1.5">
                <span className="text-sm font-semibold text-slate-900 dark:text-white truncate">
                  {entry.merchant || entry.description}
                </span>
                <span className="text-[10px] uppercase font-bold px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400">
                  {entry.ux_action}
                </span>
                {entry.goal_name && (
                  <span className="text-[10px] font-bold px-1.5 py-0.5 rounded bg-violet-50 dark:bg-violet-950/60 text-violet-700 dark:text-violet-300">
                    Goal: {entry.goal_name}
                  </span>
                )}
              </div>
              <div className="text-xs text-slate-500 dark:text-slate-400 truncate mt-0.5">
                {entry.tx_date}
                {creditAcct && debitAcct ? ` · ${creditAcct} -> ${debitAcct}` : ''}
                {entry.paid_by_name ? ` · Paid by ${entry.paid_by_name}` : ''}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 shrink-0">
            <span
              className={`text-sm font-bold tabular-nums ${
                isIncome
                  ? 'text-emerald-600 dark:text-emerald-400'
                  : isSpend
                    ? 'text-slate-900 dark:text-white'
                    : 'text-slate-500 dark:text-slate-400'
              }`}
            >
              {isIncome ? '+' : isSpend ? '-' : ''}
              {formatMinor(amt, ccy)}
            </span>
            {expanded ? (
              <ChevronUp className="w-4 h-4 text-slate-400" />
            ) : (
              <ChevronDown className="w-4 h-4 text-slate-400" />
            )}
          </div>
        </button>

        {expanded && (
          <div className="mt-3 pt-3 border-t border-slate-100 dark:border-slate-800 space-y-2.5">
            <div className="flex items-center justify-between gap-2">
              <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                Account Flow (Source: {entry.source})
              </div>
              {ledger.role !== 'viewer' && !isEditing && (
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    onClick={() => (onEditEntry ? onEditEntry(entry) : startEdit(entry))}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-xs font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
                  >
                    <Pencil className="w-3 h-3" />
                    <span>Edit</span>
                  </button>
                  <button
                    type="button"
                    disabled={busyId === entry.id}
                    onClick={() => handleDeleteEntry(entry)}
                    className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-rose-50 dark:bg-rose-950/50 hover:bg-rose-100 dark:hover:bg-rose-900/60 text-xs font-semibold text-rose-600 dark:text-rose-400 cursor-pointer"
                  >
                    <Trash2 className="w-3 h-3" />
                    <span>Delete</span>
                  </button>
                </div>
              )}
            </div>

            {isEditing && (
              <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/80 p-3 space-y-2 text-xs">
                <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                  <input
                    type="date"
                    value={editDate}
                    onChange={(e) => setEditDate(e.target.value)}
                    className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
                  />
                  <input
                    value={editMerchant}
                    onChange={(e) => setEditMerchant(e.target.value)}
                    placeholder="Merchant"
                    className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
                  />
                  <input
                    value={editDesc}
                    onChange={(e) => setEditDesc(e.target.value)}
                    placeholder="Description"
                    className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 sm:col-span-2"
                  />
                  {canEditLines(entry) && (
                    <input
                      inputMode="decimal"
                      value={editAmount}
                      onChange={(e) => setEditAmount(e.target.value)}
                      placeholder={`Amount (${ccy})`}
                      className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 font-semibold tabular-nums sm:col-span-2"
                    />
                  )}
                  {goals.length > 0 && (
                    <select
                      value={editGoalId}
                      onChange={(e) => setEditGoalId(e.target.value)}
                      className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 sm:col-span-2"
                    >
                      <option value="">Goal Bucket: None</option>
                      {goals.map((g) => (
                        <option key={g.id} value={g.id}>
                          Goal: {g.name}
                        </option>
                      ))}
                    </select>
                  )}
                </div>
                <div className="flex justify-end gap-2">
                  <button
                    type="button"
                    onClick={() => setEditId(null)}
                    className="px-3 py-1.5 rounded-lg bg-slate-200 dark:bg-slate-700 hover:bg-slate-300 dark:hover:bg-slate-600 text-slate-700 dark:text-slate-200 font-semibold cursor-pointer"
                  >
                    Cancel
                  </button>
                  <button
                    type="button"
                    disabled={busyId === entry.id}
                    onClick={() => handleSaveEntry(entry)}
                    className="px-3 py-1.5 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer"
                  >
                    {busyId === entry.id ? 'Saving...' : 'Save'}
                  </button>
                </div>
              </div>
            )}

            <div className="rounded-xl bg-slate-50 dark:bg-slate-800/70 p-2.5 space-y-1.5 text-xs">
              {entry.lines.map((line) => (
                <div key={line.id} className="flex items-center justify-between gap-2 tabular-nums">
                  <div>
                    <span className="font-medium text-slate-800 dark:text-slate-200">{line.account_name}</span>
                    <span className="ml-1.5 text-[10px] uppercase text-slate-400">{line.account_type}</span>
                  </div>
                  <div className={line.amount_minor >= 0 ? 'text-emerald-700 dark:text-emerald-400 font-semibold' : 'text-rose-600 dark:text-rose-400 font-semibold'}>
                    {line.amount_minor >= 0 ? '+ ' : '- '}
                    {formatMinor(Math.abs(line.amount_minor), line.currency)}
                    {line.currency !== ccy && (
                      <span className="text-slate-400 font-normal ml-1">
                        ({formatMinor(Math.abs(line.base_amount_minor), ccy)})
                      </span>
                    )}
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>
    );
  };

  const activeAccountObj = effectiveAccountId ? accounts.find((a) => a.id === effectiveAccountId) : undefined;
  const activeCategoryObj = categoryId ? accounts.find((a) => a.id === categoryId) : undefined;

  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Activity</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Filter, group by category &amp; budget or account, and edit entries inline
          </p>
        </div>
        <div className="flex items-center gap-2 self-start sm:self-auto">
          <input
            type="month"
            value={month}
            onChange={(e) => onChangeMonth(e.target.value)}
            className="rounded-xl px-3 py-1.5 text-xs font-semibold bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 text-slate-700 dark:text-slate-200 tabular-nums"
          />
          <button
            type="button"
            aria-expanded={showFilters}
            onClick={() => setShowFilters((v) => !v)}
            className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl text-xs font-semibold border transition cursor-pointer ${
              showFilters || activeFilterCount > 0
                ? 'bg-emerald-700 text-white border-emerald-700'
                : 'bg-white dark:bg-slate-900 text-slate-700 dark:text-slate-200 border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800'
            }`}
          >
            <SlidersHorizontal className="w-3.5 h-3.5" />
            <span>Filters{activeFilterCount > 0 ? ` (${activeFilterCount})` : ''}</span>
          </button>
        </div>
      </div>

      {/* Search & Action Filter */}
      <div className="flex flex-col sm:flex-row gap-2.5">
        <div className="relative flex-1">
          <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            value={query}
            onChange={(e) => onChangeQuery(e.target.value)}
            placeholder="Search merchant or description..."
            className="w-full pl-9 pr-3.5 py-2.5 rounded-2xl text-sm bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
          />
        </div>
        <div className="flex gap-1.5 overflow-x-auto pb-1 sm:pb-0">
          {ACTIONS.map((a) => (
            <button
              key={a.key || 'all'}
              onClick={() => onChangeAction(a.key)}
              className={`px-3 py-2 rounded-xl text-xs font-semibold shrink-0 transition cursor-pointer ${
                actionFilter === a.key
                  ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900'
                  : 'bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800'
              }`}
            >
              {a.label}
            </button>
          ))}
        </div>
      </div>

      {/* Group By Bar */}
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-1.5 overflow-x-auto pb-0.5">
          <span className="inline-flex items-center gap-1 text-[11px] font-semibold text-slate-500 dark:text-slate-400 mr-1 shrink-0">
            <Layers className="w-3.5 h-3.5" />
            Group:
          </span>
          {GROUP_OPTIONS.map((opt) => (
            <button
              key={opt.key}
              type="button"
              onClick={() => {
                setGroupBy(opt.key);
                setCollapsedGroups({});
              }}
              className={`px-3 py-1.5 rounded-xl text-xs font-semibold shrink-0 transition cursor-pointer ${
                groupBy === opt.key
                  ? 'bg-emerald-700 text-white'
                  : 'bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-800 hover:bg-slate-50 dark:hover:bg-slate-800'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
        {groupBy !== 'none' && groups.length > 0 && (
          <button
            type="button"
            onClick={toggleAllGroups}
            className="text-[11px] font-semibold text-slate-500 hover:text-slate-800 dark:text-slate-400 dark:hover:text-slate-200 cursor-pointer"
          >
            {groups.some((g) => !collapsedGroups[g.key]) ? 'Collapse all' : 'Expand all'}
          </button>
        )}
      </div>

      {/* Collapsible Advanced Filters Panel */}
      {showFilters && (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-4 space-y-3 text-xs">
          <div className="flex items-center justify-between">
            <span className="font-bold text-slate-800 dark:text-slate-100">Advanced Filters</span>
            {activeFilterCount > 0 && (
              <button
                type="button"
                onClick={resetAllFilters}
                className="inline-flex items-center gap-1 text-rose-600 dark:text-rose-400 font-semibold cursor-pointer"
              >
                <RotateCcw className="w-3 h-3" />
                <span>Reset all</span>
              </button>
            )}
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3">
            <div>
              <label htmlFor="act-filter-account" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Account / Wallet</label>
              <select
                id="act-filter-account"
                value={effectiveAccountId}
                onChange={(e) => {
                  const v = e.target.value;
                  setLocalAccountId(v);
                  onChangeAccountFilter?.(v);
                }}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="">All accounts</option>
                {walletAccounts.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name} ({a.currency})
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="act-filter-category" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Category</label>
              <select
                id="act-filter-category"
                value={categoryId}
                onChange={(e) => setCategoryId(e.target.value)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="">All categories</option>
                {categoryAccounts.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name} ({c.account_type})
                  </option>
                ))}
              </select>
            </div>

            <div>
              <label htmlFor="act-filter-budget" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Budget Status</label>
              <select
                id="act-filter-budget"
                value={budgetStatus}
                onChange={(e) => setBudgetStatus(e.target.value as BudgetStatusFilter)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="all">All categories</option>
                <option value="over">Over budget (&gt;100%)</option>
                <option value="near">Near cap (80% to 100%)</option>
                <option value="has_budget">Has monthly budget cap</option>
                <option value="unbudgeted">No budget cap</option>
              </select>
            </div>

            <div>
              <label htmlFor="act-filter-source" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Source</label>
              <select
                id="act-filter-source"
                value={sourceFilter}
                onChange={(e) => setSourceFilter(e.target.value)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="">All sources</option>
                <option value="manual">Manual</option>
                <option value="csv_import">Gmail / CSV Import</option>
                <option value="pdf_import">PDF Statement</option>
                <option value="mcp">MCP / AI</option>
                <option value="ai_chat">AI Chat</option>
                <option value="ai_agent">AI Agent</option>
              </select>
            </div>

            <div>
              <label htmlFor="act-filter-min-amt" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Min Amount ({ccy})</label>
              <input
                id="act-filter-min-amt"
                value={minAmountInput}
                onChange={(e) => setMinAmountInput(e.target.value)}
                placeholder="e.g. 50k"
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums"
              />
            </div>

            <div>
              <label htmlFor="act-filter-max-amt" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Max Amount ({ccy})</label>
              <input
                id="act-filter-max-amt"
                value={maxAmountInput}
                onChange={(e) => setMaxAmountInput(e.target.value)}
                placeholder="e.g. 1jt"
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums"
              />
            </div>

            <div>
              <label htmlFor="act-filter-from-date" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">From Date</label>
              <input
                id="act-filter-from-date"
                type="date"
                value={dateFrom}
                onChange={(e) => setDateFrom(e.target.value)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              />
            </div>

            <div>
              <label htmlFor="act-filter-sort" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Sort By</label>
              <select
                id="act-filter-sort"
                value={sortBy}
                onChange={(e) => setSortBy(e.target.value as SortByMode)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="date_desc">Newest first</option>
                <option value="date_asc">Oldest first</option>
                <option value="amount_desc">Highest amount</option>
                <option value="amount_asc">Lowest amount</option>
              </select>
            </div>
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <div>
              <label htmlFor="act-filter-to-date" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">To Date</label>
              <input
                id="act-filter-to-date"
                type="date"
                value={dateTo}
                onChange={(e) => setDateTo(e.target.value)}
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              />
            </div>
            {goals.length > 0 && (
              <div>
                <label htmlFor="act-filter-goal" className="block text-[11px] font-semibold text-slate-600 dark:text-slate-400 mb-1">Goal Bucket</label>
                <select
                  id="act-filter-goal"
                  value={goalFilter}
                  onChange={(e) => onChangeGoalFilter?.(e.target.value)}
                  className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
                >
                  <option value="">All goals</option>
                  {goals.map((g) => (
                    <option key={g.id} value={g.id}>
                      {g.name}
                    </option>
                  ))}
                </select>
              </div>
            )}
          </div>
        </div>
      )}

      {/* Active Filter Chips */}
      {(activeFilterCount > 0 || Boolean(goalFilter)) && (
        <div className="flex flex-wrap items-center gap-1.5">
          {goalFilter && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-violet-50 dark:bg-violet-950/60 border border-violet-200 dark:border-violet-800 text-xs font-semibold text-violet-800 dark:text-violet-300">
              <span>Goal: {goals.find((g) => g.id === goalFilter)?.name || goalFilter.slice(0, 8)} (all dates)</span>
              <button
                type="button"
                onClick={() => onChangeGoalFilter?.('')}
                aria-label="Clear goal filter"
                className="p-0.5 rounded-full hover:bg-violet-200/70 dark:hover:bg-violet-900 cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {effectiveAccountId && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-emerald-50 dark:bg-emerald-950/60 border border-emerald-200 dark:border-emerald-800 text-xs font-semibold text-emerald-800 dark:text-emerald-300">
              <span>Account: {activeAccountObj ? activeAccountObj.name : effectiveAccountId.slice(0, 8)}</span>
              <button
                type="button"
                onClick={() => {
                  setLocalAccountId('');
                  onChangeAccountFilter?.('');
                }}
                aria-label="Clear account filter"
                className="p-0.5 rounded-full hover:bg-emerald-200/70 dark:hover:bg-emerald-900 cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {categoryId && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-sky-50 dark:bg-sky-950/60 border border-sky-200 dark:border-sky-800 text-xs font-semibold text-sky-800 dark:text-sky-300">
              <span>Category: {activeCategoryObj ? activeCategoryObj.name : categoryId.slice(0, 8)}</span>
              <button type="button" onClick={() => setCategoryId('')} className="p-0.5 rounded-full hover:bg-sky-200/70 dark:hover:bg-sky-900/70 cursor-pointer">
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {budgetStatus !== 'all' && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-amber-50 dark:bg-amber-950/60 border border-amber-200 dark:border-amber-800 text-xs font-semibold text-amber-800 dark:text-amber-300">
              <span>Budget: {budgetStatus}</span>
              <button type="button" onClick={() => setBudgetStatus('all')} className="p-0.5 rounded-full hover:bg-amber-200/70 dark:hover:bg-amber-900/70 cursor-pointer">
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {sourceFilter && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-slate-100 dark:bg-slate-800 text-xs font-semibold text-slate-700 dark:text-slate-200">
              <span>Source: {sourceFilter}</span>
              <button type="button" onClick={() => setSourceFilter('')} className="p-0.5 rounded-full hover:bg-slate-200 dark:hover:bg-slate-700 cursor-pointer">
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {(filters.minAmountMinor > 0 || filters.maxAmountMinor > 0) && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-slate-100 dark:bg-slate-800 text-xs font-semibold text-slate-700 dark:text-slate-200 tabular-nums">
              <span>
                Amount: {filters.minAmountMinor > 0 ? formatMinor(filters.minAmountMinor, ccy, true) : '0'} to{' '}
                {filters.maxAmountMinor > 0 ? formatMinor(filters.maxAmountMinor, ccy, true) : 'any'}
              </span>
              <button
                type="button"
                onClick={() => {
                  setMinAmountInput('');
                  setMaxAmountInput('');
                }}
                className="p-0.5 rounded-full hover:bg-slate-200 dark:hover:bg-slate-700 cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
          {(dateFrom || dateTo) && (
            <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-slate-100 dark:bg-slate-800 text-xs font-semibold text-slate-700 dark:text-slate-200 tabular-nums">
              <span>Dates: {dateFrom || '...'} to {dateTo || '...'}</span>
              <button
                type="button"
                onClick={() => {
                  setDateFrom('');
                  setDateTo('');
                }}
                className="p-0.5 rounded-full hover:bg-slate-200 dark:hover:bg-slate-700 cursor-pointer"
              >
                <X className="w-3 h-3" />
              </button>
            </span>
          )}
        </div>
      )}

      {/* Filtered Summary Strip */}
      {(activeFilterCount > 0 || groupBy !== 'none' || actionFilter || query) && (
        <div className="rounded-2xl bg-slate-50 dark:bg-slate-900/70 border border-slate-200 dark:border-slate-800 px-4 py-2.5 flex flex-wrap items-center justify-between gap-3 text-xs tabular-nums">
          <span className="font-semibold text-slate-600 dark:text-slate-300">
            {filteredEntries.length} matching {filteredEntries.length === 1 ? 'entry' : 'entries'}
            {groupBy !== 'none' ? ` across ${groups.length} groups` : ''}
          </span>
          <div className="flex flex-wrap items-center gap-4">
            <span className="text-rose-600 dark:text-rose-400 font-semibold">Spend: {formatMinor(totals.spend, ccy)}</span>
            <span className="text-emerald-600 dark:text-emerald-400 font-semibold">Income: {formatMinor(totals.income, ccy)}</span>
          </div>
        </div>
      )}

      {errMsg && (
        <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-2xl">
          {errMsg}
        </div>
      )}

      {/* Entries List (Flat or Grouped) */}
      {filteredEntries.length === 0 ? (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-10 text-center text-sm text-slate-500 dark:text-slate-400">
          No matching entries for {month}.
        </div>
      ) : groupBy === 'none' ? (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 divide-y divide-slate-100 dark:divide-slate-800 overflow-hidden">
          {filteredEntries.map(renderEntryRow)}
        </div>
      ) : (
        <div className="space-y-3">
          {groups.map((grp) => {
            const collapsed = Boolean(collapsedGroups[grp.key]);
            const hasBudget = Boolean(grp.budgetMinor && grp.budgetMinor > 0);
            const pct = grp.budgetPct ?? 0;
            const barWidth = Math.min(100, Math.max(0, pct));
            const overBudget = hasBudget && grp.spendMinor > (grp.budgetMinor || 0);
            const nearBudget = hasBudget && !overBudget && pct >= 80;
            const barColor = overBudget ? 'bg-rose-500' : nearBudget ? 'bg-amber-500' : 'bg-emerald-500';
            const remMinor = (grp.budgetMinor || 0) - grp.spendMinor;

            return (
              <div
                key={grp.key}
                className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 overflow-hidden"
              >
                <button
                  type="button"
                  onClick={() => setCollapsedGroups((prev) => ({ ...prev, [grp.key]: !collapsed }))}
                  className="w-full px-5 py-3.5 text-left hover:bg-slate-50/70 dark:hover:bg-slate-800/40 transition cursor-pointer space-y-2"
                >
                  <div className="flex items-center justify-between gap-3">
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-bold text-slate-900 dark:text-white truncate">{grp.label}</span>
                        <span className="text-[11px] font-semibold px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400">
                          {grp.entries.length}
                        </span>
                      </div>
                      {grp.sublabel && (
                        <div className="text-[11px] text-slate-400 mt-0.5">{grp.sublabel}</div>
                      )}
                    </div>
                    <div className="flex items-center gap-2 shrink-0 tabular-nums">
                      <div className="text-right">
                        <div className="text-sm font-extrabold text-slate-900 dark:text-white">
                          {formatMinor(grp.totalMinor, ccy)}
                        </div>
                        {hasBudget && (
                          <div className={`text-[11px] font-semibold ${overBudget ? 'text-rose-600 dark:text-rose-400' : 'text-slate-400'}`}>
                            {overBudget
                              ? `Over by ${formatMinor(Math.abs(remMinor), ccy)}`
                              : `${formatMinor(remMinor, ccy)} left of ${formatMinor(grp.budgetMinor || 0, ccy)}`}
                          </div>
                        )}
                      </div>
                      {collapsed ? (
                        <ChevronDown className="w-4 h-4 text-slate-400" />
                      ) : (
                        <ChevronUp className="w-4 h-4 text-slate-400" />
                      )}
                    </div>
                  </div>
                  {hasBudget && (
                    <div className="space-y-1">
                      <div className="h-1.5 w-full rounded-full bg-slate-100 dark:bg-slate-800 overflow-hidden">
                        <div className={`h-full rounded-full transition-[width] duration-300 ease-out ${barColor}`} style={{ width: `${barWidth}%` }} />
                      </div>
                      <div className="flex justify-between text-[10px] text-slate-600 dark:text-slate-400 tabular-nums">
                        <span>{pct}% of monthly budget</span>
                        <span>Cap: {formatMinor(grp.budgetMinor || 0, ccy)}</span>
                      </div>
                    </div>
                  )}
                </button>
                {!collapsed && (
                  <div className="border-t border-slate-100 dark:border-slate-800 divide-y divide-slate-100 dark:divide-slate-800">
                    {grp.entries.map(renderEntryRow)}
                  </div>
                )}
              </div>
            );
          })}
        </div>
      )}

      <ConfirmDialog
        open={Boolean(pendingDeleteEntry)}
        title="Delete Entry"
        description={
          pendingDeleteEntry
            ? `Delete "${pendingDeleteEntry.merchant || pendingDeleteEntry.description}" (${pendingDeleteEntry.tx_date})? This cannot be undone.`
            : ''
        }
        confirmLabel="Delete Entry"
        busy={Boolean(pendingDeleteEntry && busyId === pendingDeleteEntry.id)}
        onConfirm={confirmDeleteEntry}
        onCancel={() => setPendingDeleteEntry(null)}
      />
    </div>
  );
}
