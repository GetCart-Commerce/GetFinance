import React, { useState } from 'react';
import { Search, ChevronDown, ChevronUp, ArrowDownLeft, ArrowUpRight, ArrowLeftRight, Pencil, Trash2, X } from 'lucide-react';
import { api, type Account, type JournalEntry, type Ledger } from '../lib/api';
import { formatMinor } from '../lib/format';

interface ActivityPageProps {
  ledger: Ledger;
  accounts?: Account[];
  entries: JournalEntry[];
  month: string;
  actionFilter: string;
  accountFilter?: string;
  query: string;
  onChangeMonth: (m: string) => void;
  onChangeAction: (a: string) => void;
  onChangeAccountFilter?: (accountId: string) => void;
  onChangeQuery: (q: string) => void;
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

export function ActivityPage({
  ledger,
  accounts = [],
  entries,
  month,
  actionFilter,
  accountFilter = '',
  query,
  onChangeMonth,
  onChangeAction,
  onChangeAccountFilter,
  onChangeQuery,
  onRefreshAll,
}: ActivityPageProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const [editId, setEditId] = useState<string | null>(null);
  const [editDate, setEditDate] = useState('');
  const [editMerchant, setEditMerchant] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editAmount, setEditAmount] = useState('');
  const [busyId, setBusyId] = useState<string | null>(null);
  const [errMsg, setErrMsg] = useState('');
  const ccy = ledger.base_currency || 'IDR';
  const activeAccountObj = accountFilter ? accounts.find((a) => a.id === accountFilter) : undefined;

  const canEditLines = (entry: JournalEntry) =>
    entry.lines.length === 2 && entry.lines.every((l) => l.currency === ccy);

  const startEdit = (entry: JournalEntry) => {
    const pos = entry.lines.find((l) => l.base_amount_minor > 0);
    setEditId(entry.id);
    setEditDate(entry.tx_date);
    setEditMerchant(entry.merchant || '');
    setEditDesc(entry.description || '');
    setEditAmount(pos ? String(pos.base_amount_minor / 100) : '');
    setErrMsg('');
  };

  const handleSaveEntry = async (entry: JournalEntry) => {
    setBusyId(entry.id);
    setErrMsg('');
    try {
      const payload: { tx_date?: string; merchant?: string; description?: string; amount_minor?: number } = {
        tx_date: editDate,
        merchant: editMerchant.trim(),
        description: editDesc.trim(),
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

  const handleDeleteEntry = async (entry: JournalEntry) => {
    if (!window.confirm(`Delete "${entry.merchant || entry.description}" (${entry.tx_date})?`)) return;
    setBusyId(entry.id);
    setErrMsg('');
    try {
      await api.deleteEntry(ledger.id, entry.id);
      if (expandedId === entry.id) setExpandedId(null);
      if (editId === entry.id) setEditId(null);
      onRefreshAll?.();
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : 'Failed to delete entry');
    } finally {
      setBusyId(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Activity</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            Plain-language actions backed by strict zero-sum double-entry lines
          </p>
        </div>
        <input
          type="month"
          value={month}
          onChange={(e) => onChangeMonth(e.target.value)}
          className="rounded-xl px-3 py-1.5 text-xs font-semibold bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 text-slate-700 dark:text-slate-200 tabular-nums self-start sm:self-auto"
        />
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
            className="w-full pl-9 pr-3.5 py-2.5 rounded-2xl text-sm bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 focus:outline-none focus:ring-2 focus:ring-emerald-500"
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
                  : 'bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300 border border-slate-200 dark:border-slate-800'
              }`}
            >
              {a.label}
            </button>
          ))}
        </div>
      </div>

      {accountFilter && (
        <div className="flex items-center gap-2">
          <span className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full bg-emerald-50 dark:bg-emerald-950/60 border border-emerald-200 dark:border-emerald-800 text-xs font-semibold text-emerald-800 dark:text-emerald-300">
            <span>Account: {activeAccountObj ? activeAccountObj.name : accountFilter.slice(0, 8)}</span>
            <button
              type="button"
              onClick={() => onChangeAccountFilter?.('')}
              aria-label="Clear account filter"
              className="p-0.5 rounded-full hover:bg-emerald-200/70 dark:hover:bg-emerald-900 cursor-pointer"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </span>
        </div>
      )}

      {errMsg && (
        <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-2xl">
          {errMsg}
        </div>
      )}

      {/* Entries List */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 divide-y divide-slate-100 dark:divide-slate-800 overflow-hidden">
        {entries.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-500 dark:text-slate-400">
            No matching entries for {month}.
          </div>
        ) : (
          entries.map((entry) => {
            const expanded = expandedId === entry.id;
            const isEditing = editId === entry.id;
            const amt = entry.lines
              .filter((l) => l.base_amount_minor > 0)
              .reduce((s, l) => s + l.base_amount_minor, 0);
            const isIncome = entry.ux_action === 'income';
            const isSpend = entry.ux_action === 'spend';
            const debitAcct = entry.lines.find((l) => l.amount_minor > 0)?.account_name;
            const creditAcct = entry.lines.find((l) => l.amount_minor < 0)?.account_name;

            return (
              <div key={entry.id} className="p-4">
                <button
                  type="button"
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
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-semibold text-slate-900 dark:text-white truncate">
                          {entry.merchant || entry.description}
                        </span>
                        <span className="text-[10px] uppercase font-bold px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-500 dark:text-slate-400">
                          {entry.ux_action}
                        </span>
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
                            onClick={() => startEdit(entry)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-xs font-semibold text-slate-700 dark:text-slate-200 cursor-pointer"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </button>
                          <button
                            type="button"
                            disabled={busyId === entry.id}
                            onClick={() => handleDeleteEntry(entry)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-rose-50 dark:bg-rose-950/50 hover:bg-rose-100 text-xs font-semibold text-rose-600 dark:text-rose-400 cursor-pointer"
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
                            className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700"
                          />
                          <input
                            value={editMerchant}
                            onChange={(e) => setEditMerchant(e.target.value)}
                            placeholder="Merchant"
                            className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700"
                          />
                          <input
                            value={editDesc}
                            onChange={(e) => setEditDesc(e.target.value)}
                            placeholder="Description"
                            className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 sm:col-span-2"
                          />
                          {canEditLines(entry) && (
                            <input
                              inputMode="decimal"
                              value={editAmount}
                              onChange={(e) => setEditAmount(e.target.value)}
                              placeholder={`Amount (${ccy})`}
                              className="rounded-xl px-2.5 py-2 bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 font-semibold tabular-nums sm:col-span-2"
                            />
                          )}
                        </div>
                        <div className="flex justify-end gap-2">
                          <button
                            type="button"
                            onClick={() => setEditId(null)}
                            className="px-3 py-1.5 rounded-lg bg-slate-200 dark:bg-slate-700 font-semibold cursor-pointer"
                          >
                            Cancel
                          </button>
                          <button
                            type="button"
                            disabled={busyId === entry.id}
                            onClick={() => handleSaveEntry(entry)}
                            className="px-3 py-1.5 rounded-lg bg-emerald-600 text-white font-semibold cursor-pointer"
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
          })
        )}
      </div>
    </div>
  );
}

