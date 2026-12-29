import React, { useEffect, useMemo, useState } from 'react';
import {
  ArrowRightLeft,
  ArrowUpDown,
  CreditCard,
  Landmark,
  Pencil,
  Plus,
  TrendingUp,
} from 'lucide-react';
import { api, type Account, type Holding, type Instrument, type Ledger } from '../lib/api';
import {
  formatMinor,
  parseHumanAmountToMinor,
  setInstruments as registerInstruments,
  todayISO,
} from '../lib/format';
import { Button, Card, Input, Select } from '../components/ui';
import { CategoriesSection } from '../components/wallets/CategoriesSection';
import { EditAccountModal } from '../components/wallets/EditAccountModal';
import { FamilyWalletsSection } from '../components/wallets/FamilyWalletsSection';
import { HoldingsSection } from '../components/wallets/HoldingsSection';
import { ReorderWalletsModal } from '../components/wallets/ReorderWalletsModal';
import { StatementImporterSection } from '../components/wallets/StatementImporterSection';

const LIQUID_SUBTYPES = new Set(['checking', 'cash', 'ewallet', 'fx_cash']);

interface WalletsPageProps {
  ledgers: Ledger[];
  activeLedger: Ledger;
  accounts: Account[];
  onRefreshAll: () => void;
  onSelectLedger: (id: string) => void;
  onInspectAccount?: (accountId: string) => void;
}

export function WalletsPage({
  ledgers,
  activeLedger,
  accounts,
  onRefreshAll,
  onSelectLedger,
  onInspectAccount,
}: WalletsPageProps) {
  const ccy = activeLedger.base_currency || 'IDR';

  // Add account state
  const [showAddAccount, setShowAddAccount] = useState(false);
  const [acctName, setAcctName] = useState('');
  const [acctType, setAcctType] = useState('asset');
  const [acctSubtype, setAcctSubtype] = useState('cash');
  const [acctCurrency, setAcctCurrency] = useState('IDR');
  const [acctBudget, setAcctBudget] = useState('');
  const [acctInWeekly, setAcctInWeekly] = useState(true);
  const [acctMsg, setAcctMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  // Holdings & instruments data (shared between liquid FX accounts, holdings section, and add-account currency selector)
  const [instruments, setInstrumentList] = useState<Instrument[]>([]);
  const [holdings, setHoldings] = useState<Holding[]>([]);

  // Inline FX rate editor for non-base-currency liquid accounts
  const [fxPriceEdit, setFxPriceEdit] = useState<string | null>(null);
  const [fxPriceInput, setFxPriceInput] = useState('');
  const [fxMsg, setFxMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  const loadHoldings = React.useCallback(() => {
    api
      .instruments(activeLedger.id)
      .then((r) => {
        registerInstruments(r.instruments || []);
        setInstrumentList(r.instruments || []);
      })
      .catch(() => {});
    api
      .holdings(activeLedger.id)
      .then((r) => setHoldings(r.holdings || []))
      .catch(() => {});
  }, [activeLedger.id]);

  useEffect(() => {
    loadHoldings();
  }, [loadHoldings, accounts]);

  const nativeCodes = useMemo(
    () => new Set(instruments.filter((i) => i.kind !== 'fiat').map((i) => i.code)),
    [instruments],
  );

  const handleSetFxPrice = async (code: string) => {
    setFxMsg(null);
    const rp = Number(fxPriceInput.replace(/\./g, '').replace(',', '.'));
    if (!Number.isFinite(rp) || rp < 0) {
      setFxMsg({ kind: 'err', text: 'Enter the rate in Rp per 1 unit.' });
      return;
    }
    try {
      await api.setPrice(activeLedger.id, {
        code,
        price_micros: Math.round(rp * 1_000_000),
        date: todayISO(),
      });
      setFxPriceEdit(null);
      setFxPriceInput('');
      setFxMsg({ kind: 'ok', text: `Rate for ${code} updated.` });
      loadHoldings();
      onRefreshAll();
    } catch (err) {
      setFxMsg({ kind: 'err', text: err instanceof Error ? err.message : 'Failed to update rate' });
    }
  };

  const [showEmpty, setShowEmpty] = useState(false);
  const [editingAcct, setEditingAcct] = useState<Account | null>(null);
  const [showReorder, setShowReorder] = useState(false);

  const holdingByAcct = useMemo(() => {
    const m = new Map<string, Holding>();
    for (const h of holdings) m.set(h.account_id, h);
    return m;
  }, [holdings]);

  const nonFiatHoldings = useMemo(
    () => holdings.filter((h) => h.kind !== 'fiat'),
    [holdings],
  );

  const openEdit = (a: Account) => {
    setEditingAcct(a);
  };

  const groupedAccounts = useMemo(() => {
    const isNative = (a: Account) => nativeCodes.has(a.currency);
    const liquid = accounts.filter(
      (a) => a.account_type === 'asset' && !isNative(a) && LIQUID_SUBTYPES.has(a.subtype),
    );
    const invest = accounts.filter(
      (a) => a.account_type === 'asset' && !isNative(a) && !LIQUID_SUBTYPES.has(a.subtype),
    );
    const debt = accounts.filter((a) => a.account_type === 'liability');
    const recv = accounts.filter((a) => a.account_type === 'receivable');
    const expense = accounts
      .filter((a) => a.account_type === 'expense')
      .sort((a, b) => a.name.localeCompare(b.name));
    const income = accounts
      .filter((a) => a.account_type === 'income')
      .sort((a, b) => a.name.localeCompare(b.name));
    return { liquid, invest, debt, recv, expense, income };
  }, [accounts, nativeCodes]);

  const handleAddAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    setAcctMsg(null);
    try {
      await api.createAccount(activeLedger.id, {
        name: acctName.trim(),
        account_type: acctType,
        subtype: acctSubtype,
        currency: acctCurrency,
        monthly_budget_minor: acctBudget ? parseHumanAmountToMinor(acctBudget) : 0,
        include_in_weekly_allowance: acctType === 'expense' ? acctInWeekly : undefined,
      });
      setAcctName('');
      setAcctBudget('');
      setAcctInWeekly(true);
      setShowAddAccount(false);
      setAcctMsg({ kind: 'ok', text: 'Account created.' });
      onRefreshAll();
    } catch (err) {
      setAcctMsg({ kind: 'err', text: err instanceof Error ? err.message : 'Failed to create account' });
    }
  };

  const hasCustomOrder = useMemo(
    () => accounts.some((a) => (a.sort_order ?? 0) > 0),
    [accounts],
  );

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-ink">Wallets &amp; Imports</h1>
          <p className="text-xs text-muted">
            Accounts, Shared Family Wallets, and zero-residual PDF/CSV statement ingestion
          </p>
        </div>
        {activeLedger.role !== 'viewer' && (
          <div className="flex items-center gap-2">
            <Button variant="neutral" size="sm" onClick={() => setShowReorder(true)}>
              <ArrowUpDown className="w-3.5 h-3.5" />
              <span>Reorder</span>
            </Button>
            <Button
              variant="secondary"
              size="sm"
              aria-expanded={showAddAccount}
              onClick={() => setShowAddAccount((v) => !v)}
            >
              <Plus className="w-3.5 h-3.5" />
              <span>Add Account</span>
            </Button>
          </div>
        )}
      </div>

      {acctMsg && !showAddAccount && (
        <div
          role={acctMsg.kind === 'err' ? 'alert' : 'status'}
          className={
            acctMsg.kind === 'err'
              ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl'
              : 'text-xs text-emerald-800 dark:text-emerald-300 bg-emerald-50 dark:bg-emerald-950/50 p-3 rounded-xl'
          }
        >
          {acctMsg.text}
        </div>
      )}

      {/* Add Account Collapsible Form */}
      {showAddAccount && (
        <Card as="form" onSubmit={handleAddAccount} className="space-y-3">
          <h2 className="text-sm font-bold text-ink">New Account in {activeLedger.name}</h2>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 text-xs">
            <Input
              type="text"
              required
              aria-label="Account name"
              value={acctName}
              onChange={(e) => setAcctName(e.target.value)}
              placeholder="Account Name (e.g. Bibit RDPT)"
              className="text-xs"
            />
            <Select
              aria-label="Account type"
              value={acctType}
              onChange={(e) => {
                setAcctType(e.target.value);
                if (e.target.value === 'liability') setAcctSubtype('credit_card');
                else if (e.target.value === 'asset') setAcctSubtype('cash');
                else setAcctSubtype('general');
              }}
              className="text-xs"
            >
              <option value="asset">Asset (Cash / Investment)</option>
              <option value="liability">Liability (Credit Card / Loan)</option>
              <option value="receivable">Receivable (Friend Split)</option>
              <option value="expense">Expense Category</option>
              <option value="income">Income Source</option>
            </Select>
            <Select
              aria-label="Account subtype"
              value={acctSubtype}
              onChange={(e) => setAcctSubtype(e.target.value)}
              className="text-xs"
            >
              <option value="cash">Liquid Cash / Bank</option>
              <option value="investment">Investment / RDPU / RDPT</option>
              <option value="credit_card">Credit Card</option>
              <option value="general">General</option>
            </Select>
            <Select
              aria-label="Account currency or instrument"
              value={acctCurrency}
              onChange={(e) => setAcctCurrency(e.target.value)}
              className="text-xs"
            >
              {instruments.length === 0 && <option value="IDR">IDR</option>}
              {['fiat', 'crypto', 'metal', 'stock_idx', 'stock_foreign', 'fund', 'bond', 'other'].map(
                (k) => {
                  const list = instruments.filter((i) => i.kind === k);
                  if (list.length === 0) return null;
                  return (
                    <optgroup key={k} label={k.replace('_', ' ')}>
                      {list.map((i) => (
                        <option key={i.code} value={i.code}>
                          {i.code} ({i.unit_label})
                        </option>
                      ))}
                    </optgroup>
                  );
                },
              )}
            </Select>
          </div>
          {acctType === 'expense' && (
            <div className="space-y-2">
              <Input
                type="text"
                aria-label="Monthly category cap"
                value={acctBudget}
                onChange={(e) => setAcctBudget(e.target.value)}
                placeholder="Monthly category cap (optional, e.g. 2jt)"
                className="py-2 text-xs"
              />
              <label className="flex items-center gap-2 text-xs text-slate-700 dark:text-slate-200 cursor-pointer">
                <input
                  type="checkbox"
                  checked={acctInWeekly}
                  onChange={(e) => setAcctInWeekly(e.target.checked)}
                  className="rounded accent-emerald-600"
                />
                <span>Count in Weekly Safe-to-Spend Allowance (uncheck for recurring/fixed bills)</span>
              </label>
            </div>
          )}
          <div className="flex gap-2">
            <Button type="submit" variant="primary" size="md">
              Save Account
            </Button>
            <Button variant="neutral" size="md" onClick={() => setShowAddAccount(false)}>
              Cancel
            </Button>
          </div>
          {acctMsg && (
            <div
              role={acctMsg.kind === 'err' ? 'alert' : 'status'}
              className={
                acctMsg.kind === 'err'
                  ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl'
                  : 'text-xs text-emerald-700 dark:text-emerald-400'
              }
            >
              {acctMsg.text}
            </div>
          )}
        </Card>
      )}

      {/* 1. Liquid Cash & Bank (Top Priority) */}
      {(() => {
        const allLiquid = hasCustomOrder
          ? [...groupedAccounts.liquid]
          : [...groupedAccounts.liquid].sort((a, b) => b.base_balance_minor - a.base_balance_minor);
        const visibleLiquid = showEmpty
          ? allLiquid
          : allLiquid.filter((a) => a.balance_minor !== 0 || a.base_balance_minor !== 0);
        const hiddenLiquidCount = allLiquid.length - visibleLiquid.length;
        const liquidTotal = allLiquid.reduce((s, a) => s + a.base_balance_minor, 0);
        return (
          <Card className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Landmark className="w-4 h-4 text-sky-600 dark:text-sky-400" />
                <h2 className="text-sm font-bold text-ink">Liquid Cash &amp; Bank</h2>
              </div>
              <div className="flex items-center gap-3">
                {hiddenLiquidCount > 0 && (
                  <Button variant="ghost" size="sm" onClick={() => setShowEmpty((v) => !v)}>
                    {showEmpty ? 'Hide empty' : `Show ${hiddenLiquidCount} empty`}
                  </Button>
                )}
                <span className="text-sm font-extrabold tabular-nums text-ink">
                  {formatMinor(liquidTotal, ccy)}
                </span>
              </div>
            </div>
            {fxMsg && (
              <div
                role={fxMsg.kind === 'err' ? 'alert' : 'status'}
                className={
                  fxMsg.kind === 'err'
                    ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl'
                    : 'text-xs text-emerald-700 dark:text-emerald-400'
                }
              >
                {fxMsg.text}
              </div>
            )}
            {visibleLiquid.length === 0 ? (
              <div className="text-xs text-muted">No liquid accounts yet.</div>
            ) : (
              <div className="divide-y divide-slate-100 dark:divide-slate-800">
                {visibleLiquid.map((a) => {
                  const h = holdingByAcct.get(a.id);
                  return (
                    <div key={a.id} className="py-2.5 space-y-1">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <button
                            type="button"
                            onClick={() => onInspectAccount?.(a.id)}
                            className="text-left text-sm font-semibold text-ink hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                            title="View transactions for this account"
                          >
                            {a.name}
                          </button>
                          <div className="text-xs text-muted uppercase">
                            {a.currency} &middot; {a.subtype}
                          </div>
                        </div>
                        <div className="flex items-center gap-2.5 shrink-0">
                          <div className="text-right tabular-nums">
                            <div
                              className={`text-sm font-bold ${
                                a.balance_minor < 0
                                  ? 'text-rose-600 dark:text-rose-400'
                                  : 'text-ink'
                              }`}
                            >
                              {formatMinor(a.balance_minor, a.currency)}
                            </div>
                            {a.currency !== ccy && (
                              <div className="text-xs text-muted">
                                {formatMinor(a.base_balance_minor, ccy)}
                              </div>
                            )}
                          </div>
                          {activeLedger.role !== 'viewer' && (
                            <Button
                              variant="neutral"
                              size="sm"
                              onClick={() => openEdit(a)}
                              title="Edit account or balance"
                            >
                              <Pencil className="w-3 h-3" />
                              <span>Edit</span>
                            </Button>
                          )}
                        </div>
                      </div>
                      {a.currency !== ccy && h && (
                        <div className="flex items-center justify-between gap-2 text-xs text-muted">
                          <span>
                            {h.price_micros > 0
                              ? `@ ${formatMinor(Math.round(h.price_micros / 10_000), ccy)} per ${h.unit_label}${h.price_date ? ` on ${h.price_date}` : ''}`
                              : 'No FX rate set'}
                          </span>
                          {activeLedger.role !== 'viewer' &&
                            (fxPriceEdit === h.code ? (
                              <span className="flex items-center gap-1">
                                <Input
                                  autoFocus
                                  inputMode="decimal"
                                  aria-label={`FX rate in Rp per ${h.unit_label} for ${h.code}`}
                                  value={fxPriceInput}
                                  onChange={(e) => setFxPriceInput(e.target.value)}
                                  placeholder={`Rp per ${h.unit_label}`}
                                  className="!w-28 rounded-lg px-2 py-1.5 text-xs"
                                />
                                <Button
                                  variant="primary"
                                  size="sm"
                                  onClick={() => handleSetFxPrice(h.code)}
                                >
                                  Save
                                </Button>
                                <Button
                                  variant="neutral"
                                  size="sm"
                                  onClick={() => setFxPriceEdit(null)}
                                >
                                  Cancel
                                </Button>
                              </span>
                            ) : (
                              <Button
                                variant="ghost"
                                size="sm"
                                onClick={() => {
                                  setFxPriceEdit(h.code);
                                  setFxPriceInput('');
                                }}
                                className="text-emerald-700 dark:text-emerald-400"
                              >
                                Update rate
                              </Button>
                            ))}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </Card>
        );
      })()}

      {/* 2. Holdings in native units (Stocks, Crypto, Metals) */}
      <HoldingsSection
        activeLedger={activeLedger}
        accounts={accounts}
        nonFiatHoldings={nonFiatHoldings}
        ccy={ccy}
        hasCustomOrder={hasCustomOrder}
        onOpenEdit={openEdit}
        onInspectAccount={onInspectAccount}
        onReload={() => {
          loadHoldings();
          onRefreshAll();
        }}
      />

      {/* 3. Other Investments, Liabilities & Receivables */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {[
          {
            title: 'Credit Cards & Liabilities',
            icon: CreditCard,
            color: 'text-rose-500 dark:text-rose-400',
            list: groupedAccounts.debt,
          },
          {
            title: 'Other Investments & Goal Buckets',
            icon: TrendingUp,
            color: 'text-violet-600 dark:text-violet-400',
            list: groupedAccounts.invest,
          },
          {
            title: 'Receivables (Split Bills)',
            icon: ArrowRightLeft,
            color: 'text-amber-500 dark:text-amber-400',
            list: groupedAccounts.recv,
          },
        ].map((grp) => {
          const Icon = grp.icon;
          const visible = showEmpty
            ? grp.list
            : grp.list.filter((a) => a.balance_minor !== 0 || a.base_balance_minor !== 0);
          const hiddenCount = grp.list.length - visible.length;
          return (
            <Card key={grp.title}>
              <div className="flex items-center justify-between gap-2 mb-3">
                <div className="flex items-center gap-2">
                  <Icon className={`w-4 h-4 ${grp.color}`} />
                  <h2 className="text-sm font-bold text-ink">{grp.title}</h2>
                </div>
                {hiddenCount > 0 && (
                  <Button variant="ghost" size="sm" onClick={() => setShowEmpty((v) => !v)}>
                    {showEmpty ? 'Hide empty' : `Show ${hiddenCount} empty`}
                  </Button>
                )}
              </div>
              {visible.length === 0 ? (
                <div className="text-xs text-muted">No active accounts in this group.</div>
              ) : (
                <div className="divide-y divide-slate-100 dark:divide-slate-800">
                  {visible.map((a) => (
                    <div key={a.id} className="py-2.5 flex items-center justify-between gap-2">
                      <div className="min-w-0">
                        <button
                          type="button"
                          onClick={() => onInspectAccount?.(a.id)}
                          className="text-left text-sm font-semibold text-ink hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                          title="View transactions for this account"
                        >
                          {a.name}
                        </button>
                        <div className="text-xs text-muted uppercase">
                          {a.currency} &middot; {a.subtype}
                        </div>
                      </div>
                      <div className="flex items-center gap-2.5 shrink-0">
                        <div className="text-right tabular-nums">
                          <div
                            className={`text-sm font-bold ${
                              a.account_type === 'liability' && a.balance_minor < 0
                                ? 'text-rose-600 dark:text-rose-400'
                                : 'text-ink'
                            }`}
                          >
                            {formatMinor(
                              a.account_type === 'liability' ? -a.balance_minor : a.balance_minor,
                              a.currency,
                            )}
                          </div>
                          {a.currency !== ccy && (
                            <div className="text-xs text-muted">
                              {formatMinor(
                                a.account_type === 'liability'
                                  ? -a.base_balance_minor
                                  : a.base_balance_minor,
                                ccy,
                              )}
                            </div>
                          )}
                        </div>
                        {activeLedger.role !== 'viewer' && (
                          <Button
                            variant="neutral"
                            size="sm"
                            onClick={() => openEdit(a)}
                            title="Edit account or balance"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </Button>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </Card>
          );
        })}
      </div>

      {/* 4 & 5. Collapsible Expense Categories & Income Sources */}
      <CategoriesSection
        activeLedger={activeLedger}
        expenseAccounts={groupedAccounts.expense}
        incomeAccounts={groupedAccounts.income}
        ccy={ccy}
        onInspectAccount={onInspectAccount}
        onRefreshAll={onRefreshAll}
      />

      {/* Edit Account / Direct Balance Reconciliation Modal */}
      <EditAccountModal
        account={editingAcct}
        ledgerId={activeLedger.id}
        onClose={() => setEditingAcct(null)}
        onSaved={() => {
          loadHoldings();
          onRefreshAll();
        }}
      />

      {/* Customize Wallet & "Pay From" Order Modal */}
      <ReorderWalletsModal
        open={showReorder}
        ledgerId={activeLedger.id}
        currency={ccy}
        accounts={accounts}
        onClose={() => setShowReorder(false)}
        onSaved={() => {
          loadHoldings();
          onRefreshAll();
        }}
      />

      {/* Bank Statement PDF & CSV Importer */}
      <StatementImporterSection ledgerId={activeLedger.id} onRefreshAll={onRefreshAll} />

      {/* Shared Family Wallets Management */}
      <FamilyWalletsSection
        ledgers={ledgers}
        activeLedger={activeLedger}
        onRefreshAll={onRefreshAll}
        onSelectLedger={onSelectLedger}
      />
    </div>
  );
}
