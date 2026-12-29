import { useState } from 'react';
import { Archive, Banknote, ChevronDown, ChevronUp, Pencil, Tag } from 'lucide-react';
import { api, type Account, type Ledger } from '../../lib/api';
import { formatMinor, parseHumanAmountToMinor } from '../../lib/format';
import { Button, Card, Input } from '../ui';

interface CategoriesSectionProps {
  activeLedger: Ledger;
  expenseAccounts: Account[];
  incomeAccounts: Account[];
  ccy: string;
  onInspectAccount?: (accountId: string) => void;
  onRefreshAll: () => void;
}

export function CategoriesSection({
  activeLedger,
  expenseAccounts,
  incomeAccounts,
  ccy,
  onInspectAccount,
  onRefreshAll,
}: CategoriesSectionProps) {
  // Collapsible Expense Categories & Monthly Budgets editor
  const [showExpenseBudgets, setShowExpenseBudgets] = useState(false);
  const [expEditId, setExpEditId] = useState<string | null>(null);
  const [expEditName, setExpEditName] = useState('');
  const [expEditCap, setExpEditCap] = useState('');
  const [expEditInWeekly, setExpEditInWeekly] = useState(true);
  const [expBusy, setExpBusy] = useState(false);
  const [expErr, setExpErr] = useState('');

  const startEditExpense = (a: Account) => {
    setExpEditId(a.id);
    setExpEditName(a.name);
    setExpEditCap(a.monthly_budget_minor > 0 ? String(Math.round(a.monthly_budget_minor / 100)) : '');
    setExpEditInWeekly(a.include_in_weekly_allowance !== false);
    setExpErr('');
  };

  const handleSaveExpense = async (a: Account) => {
    const trimmed = expEditName.trim();
    if (!trimmed) {
      setExpErr('Category name is required.');
      return;
    }
    setExpBusy(true);
    setExpErr('');
    try {
      const capMinor =
        expEditCap.trim() === '' || expEditCap.trim() === '0' ? 0 : parseHumanAmountToMinor(expEditCap);
      await api.updateAccount(activeLedger.id, a.id, {
        name: trimmed,
        monthly_budget_minor: capMinor,
        include_in_weekly_allowance: expEditInWeekly,
      });
      setExpEditId(null);
      onRefreshAll();
    } catch (err) {
      setExpErr(err instanceof Error ? err.message : 'Failed to update category');
    } finally {
      setExpBusy(false);
    }
  };

  const handleArchiveExpense = async (a: Account) => {
    setExpBusy(true);
    setExpErr('');
    try {
      await api.archiveAccount(activeLedger.id, a.id);
      if (expEditId === a.id) setExpEditId(null);
      onRefreshAll();
    } catch (err) {
      setExpErr(err instanceof Error ? err.message : 'Failed to archive category');
    } finally {
      setExpBusy(false);
    }
  };

  // Collapsible Income Sources editor
  const [showIncomeSources, setShowIncomeSources] = useState(false);
  const [incEditId, setIncEditId] = useState<string | null>(null);
  const [incEditName, setIncEditName] = useState('');
  const [incBusy, setIncBusy] = useState(false);
  const [incErr, setIncErr] = useState('');

  const startEditIncome = (a: Account) => {
    setIncEditId(a.id);
    setIncEditName(a.name);
    setIncErr('');
  };

  const handleSaveIncome = async (a: Account) => {
    const trimmed = incEditName.trim();
    if (!trimmed) {
      setIncErr('Income source name is required.');
      return;
    }
    setIncBusy(true);
    setIncErr('');
    try {
      await api.updateAccount(activeLedger.id, a.id, {
        name: trimmed,
      });
      setIncEditId(null);
      onRefreshAll();
    } catch (err) {
      setIncErr(err instanceof Error ? err.message : 'Failed to update income source');
    } finally {
      setIncBusy(false);
    }
  };

  const handleArchiveIncome = async (a: Account) => {
    setIncBusy(true);
    setIncErr('');
    try {
      await api.archiveAccount(activeLedger.id, a.id);
      if (incEditId === a.id) setIncEditId(null);
      onRefreshAll();
    } catch (err) {
      setIncErr(err instanceof Error ? err.message : 'Failed to archive income source');
    } finally {
      setIncBusy(false);
    }
  };

  return (
    <>
      {/* 4. Collapsible Expense Categories & Monthly Budgets */}
      <Card className="space-y-3">
        <button
          type="button"
          aria-expanded={showExpenseBudgets}
          onClick={() => setShowExpenseBudgets((v) => !v)}
          className="w-full flex items-center justify-between gap-2 text-left cursor-pointer"
        >
          <div className="flex items-center gap-2">
            <Tag className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <div>
              <h2 className="text-sm font-bold text-ink">
                Expense Categories &amp; Monthly Budgets ({expenseAccounts.length})
              </h2>
              <p className="text-xs text-muted">
                Rename categories, adjust monthly caps, or toggle weekly allowance inclusion
              </p>
            </div>
          </div>
          {showExpenseBudgets ? (
            <ChevronUp className="w-4 h-4 text-muted shrink-0" />
          ) : (
            <ChevronDown className="w-4 h-4 text-muted shrink-0" />
          )}
        </button>

        {showExpenseBudgets && (
          <div className="pt-2 border-t border-slate-100 dark:border-slate-800 space-y-2">
            {expErr && (
              <div
                role="alert"
                className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl"
              >
                {expErr}
              </div>
            )}
            {expenseAccounts.length === 0 ? (
              <div className="text-xs text-muted">No expense categories yet.</div>
            ) : (
              <div className="divide-y divide-slate-100 dark:divide-slate-800">
                {expenseAccounts.map((cat) => {
                  const isEditingCat = expEditId === cat.id;
                  const canArchive = cat.balance_minor === 0 && cat.base_balance_minor === 0;
                  const inWeekly = cat.include_in_weekly_allowance !== false && cat.subtype !== 'family_transfer';
                  const nameId = `exp-name-${cat.id}`;
                  const capId = `exp-cap-${cat.id}`;
                  const weeklyId = `exp-weekly-${cat.id}`;
                  return (
                    <div key={cat.id} className="py-2.5 space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5 flex-wrap">
                            <button
                              type="button"
                              onClick={() => onInspectAccount?.(cat.id)}
                              className="text-left text-sm font-semibold text-ink hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate max-w-full cursor-pointer"
                              title="View transactions in this category"
                            >
                              {cat.name}
                            </button>
                            <span
                              className={`text-[10px] font-semibold px-1.5 py-0.5 rounded-full shrink-0 ${
                                inWeekly
                                  ? 'bg-emerald-50 text-emerald-700 dark:bg-emerald-950/60 dark:text-emerald-300'
                                  : 'bg-slate-100 text-slate-600 dark:bg-slate-800 dark:text-slate-400'
                              }`}
                            >
                              {inWeekly ? 'Weekly' : 'Monthly only'}
                            </span>
                          </div>
                          <div className="text-xs text-muted tabular-nums">
                            {cat.monthly_budget_minor > 0
                              ? `Cap: ${formatMinor(cat.monthly_budget_minor, ccy)} / mo`
                              : 'No monthly cap'}
                          </div>
                        </div>
                        {activeLedger.role !== 'viewer' && !isEditingCat && (
                          <Button
                            variant="neutral"
                            size="sm"
                            onClick={() => startEditExpense(cat)}
                            className="shrink-0"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </Button>
                        )}
                      </div>

                      {isEditingCat && (
                        <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/80 p-3 space-y-2.5 text-xs">
                          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                            <div>
                              <label
                                htmlFor={nameId}
                                className="block text-xs font-semibold text-muted mb-1"
                              >
                                Category Name
                              </label>
                              <Input
                                id={nameId}
                                type="text"
                                value={expEditName}
                                onChange={(e) => setExpEditName(e.target.value)}
                                className="!bg-surface py-2 text-xs"
                              />
                            </div>
                            <div>
                              <label
                                htmlFor={capId}
                                className="block text-xs font-semibold text-muted mb-1"
                              >
                                Monthly Budget Cap ({ccy}, 0 for none)
                              </label>
                              <Input
                                id={capId}
                                type="text"
                                inputMode="decimal"
                                value={expEditCap}
                                onChange={(e) => setExpEditCap(e.target.value)}
                                placeholder="e.g. 2jt or 500k"
                                className="!bg-surface py-2 text-xs tabular-nums font-semibold"
                              />
                            </div>
                          </div>
                          {cat.subtype !== 'family_transfer' && (
                            <label
                              htmlFor={weeklyId}
                              className="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-200 cursor-pointer pt-0.5"
                            >
                              <input
                                id={weeklyId}
                                type="checkbox"
                                checked={expEditInWeekly}
                                onChange={(e) => setExpEditInWeekly(e.target.checked)}
                                className="rounded accent-emerald-600"
                              />
                              <span>Count in Weekly Safe-to-Spend Allowance (uncheck for recurring/fixed bills)</span>
                            </label>
                          )}
                          <div className="flex items-center justify-between gap-2">
                            <Button
                              variant="danger"
                              size="sm"
                              disabled={expBusy || !canArchive}
                              onClick={() => handleArchiveExpense(cat)}
                              title={
                                canArchive
                                  ? 'Archive this unused category'
                                  : 'Categories with existing entries cannot be archived'
                              }
                            >
                              <Archive className="w-3 h-3" />
                              <span>Archive</span>
                            </Button>
                            <div className="flex gap-2">
                              <Button
                                variant="neutral"
                                size="sm"
                                onClick={() => setExpEditId(null)}
                              >
                                Cancel
                              </Button>
                              <Button
                                variant="primary"
                                size="sm"
                                disabled={expBusy}
                                onClick={() => handleSaveExpense(cat)}
                              >
                                {expBusy ? 'Saving...' : 'Save'}
                              </Button>
                            </div>
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </Card>

      {/* 5. Collapsible Income Sources */}
      <Card className="space-y-3">
        <button
          type="button"
          aria-expanded={showIncomeSources}
          onClick={() => setShowIncomeSources((v) => !v)}
          className="w-full flex items-center justify-between gap-2 text-left cursor-pointer"
        >
          <div className="flex items-center gap-2">
            <Banknote className="w-4 h-4 text-teal-600 dark:text-teal-400" />
            <div>
              <h2 className="text-sm font-bold text-ink">
                Income Sources ({incomeAccounts.length})
              </h2>
              <p className="text-xs text-muted">View, rename, or archive income sources</p>
            </div>
          </div>
          {showIncomeSources ? (
            <ChevronUp className="w-4 h-4 text-muted shrink-0" />
          ) : (
            <ChevronDown className="w-4 h-4 text-muted shrink-0" />
          )}
        </button>

        {showIncomeSources && (
          <div className="pt-2 border-t border-slate-100 dark:border-slate-800 space-y-2">
            {incErr && (
              <div
                role="alert"
                className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl"
              >
                {incErr}
              </div>
            )}
            {incomeAccounts.length === 0 ? (
              <div className="text-xs text-muted">No income sources yet.</div>
            ) : (
              <div className="divide-y divide-slate-100 dark:divide-slate-800">
                {incomeAccounts.map((inc) => {
                  const isEditingSrc = incEditId === inc.id;
                  const canArchive = inc.balance_minor === 0 && inc.base_balance_minor === 0;
                  const incNameId = `inc-name-${inc.id}`;
                  return (
                    <div key={inc.id} className="py-2.5 space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <button
                            type="button"
                            onClick={() => onInspectAccount?.(inc.id)}
                            className="text-left text-sm font-semibold text-ink hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                            title="View transactions for this income source"
                          >
                            {inc.name}
                          </button>
                          <div className="text-xs text-muted uppercase">
                            {inc.currency} &middot; {inc.subtype}
                          </div>
                        </div>
                        {activeLedger.role !== 'viewer' && !isEditingSrc && (
                          <Button
                            variant="neutral"
                            size="sm"
                            onClick={() => startEditIncome(inc)}
                            className="shrink-0"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </Button>
                        )}
                      </div>

                      {isEditingSrc && (
                        <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/80 p-3 space-y-2.5 text-xs">
                          <div>
                            <label
                              htmlFor={incNameId}
                              className="block text-xs font-semibold text-muted mb-1"
                            >
                              Income Source Name
                            </label>
                            <Input
                              id={incNameId}
                              type="text"
                              value={incEditName}
                              onChange={(e) => setIncEditName(e.target.value)}
                              className="!bg-surface py-2 text-xs"
                            />
                          </div>
                          <div className="flex items-center justify-between gap-2">
                            <Button
                              variant="danger"
                              size="sm"
                              disabled={incBusy || !canArchive}
                              onClick={() => handleArchiveIncome(inc)}
                              title={
                                canArchive
                                  ? 'Archive this unused income source'
                                  : 'Income sources with existing entries cannot be archived'
                              }
                            >
                              <Archive className="w-3 h-3" />
                              <span>Archive</span>
                            </Button>
                            <div className="flex gap-2">
                              <Button
                                variant="neutral"
                                size="sm"
                                onClick={() => setIncEditId(null)}
                              >
                                Cancel
                              </Button>
                              <Button
                                variant="primary"
                                size="sm"
                                disabled={incBusy}
                                onClick={() => handleSaveIncome(inc)}
                              >
                                {incBusy ? 'Saving...' : 'Save'}
                              </Button>
                            </div>
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        )}
      </Card>
    </>
  );
}
