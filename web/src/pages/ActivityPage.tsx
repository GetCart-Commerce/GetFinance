import React, { useState } from 'react';
import { Search, ChevronDown, ChevronUp, ArrowDownLeft, ArrowUpRight, ArrowLeftRight } from 'lucide-react';
import type { JournalEntry, Ledger } from '../lib/api';
import { formatMinor } from '../lib/format';

interface ActivityPageProps {
  ledger: Ledger;
  entries: JournalEntry[];
  month: string;
  actionFilter: string;
  query: string;
  onChangeMonth: (m: string) => void;
  onChangeAction: (a: string) => void;
  onChangeQuery: (q: string) => void;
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
  entries,
  month,
  actionFilter,
  query,
  onChangeMonth,
  onChangeAction,
  onChangeQuery,
}: ActivityPageProps) {
  const [expandedId, setExpandedId] = useState<string | null>(null);
  const ccy = ledger.base_currency || 'IDR';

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

      {/* Entries List */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 divide-y divide-slate-100 dark:divide-slate-800 overflow-hidden">
        {entries.length === 0 ? (
          <div className="p-10 text-center text-sm text-slate-500 dark:text-slate-400">
            No matching entries for {month}.
          </div>
        ) : (
          entries.map((entry) => {
            const expanded = expandedId === entry.id;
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
                  <div className="mt-3 pt-3 border-t border-slate-100 dark:border-slate-800 space-y-2">
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                      Account Flow (Source: {entry.source})
                    </div>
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
