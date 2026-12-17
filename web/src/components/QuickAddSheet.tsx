import React, { useEffect, useMemo, useState } from 'react';
import { X, Sparkles, WifiOff, CheckCircle2 } from 'lucide-react';
import { api, type Account, type Goal, type JournalEntry, type Ledger, type RecordActionPayload } from '../lib/api';
import { formatMinor, formatQuantity, getInstrument, parseHumanAmountToMinor, todayISO } from '../lib/format';
import { enqueueOutbox } from '../lib/offline';

type ActionKind = 'spend' | 'income' | 'move' | 'split' | 'sync';

interface QuickAddSheetProps {
  open: boolean;
  onClose: () => void;
  ledger: Ledger;
  accounts: Account[];
  goals?: Goal[];
  editingEntry?: JournalEntry | null;
  isOnline: boolean;
  onSuccess: (queuedOffline: boolean) => void;
}

const ACTION_TABS: { key: ActionKind; label: string; hint: string }[] = [
  { key: 'spend', label: 'Spend', hint: 'Expense from bank or credit card' },
  { key: 'income', label: 'Income', hint: 'Salary, bonus, or interest into bank' },
  { key: 'move', label: 'Move', hint: 'Transfer, buy/sell holdings, or pay CC bill' },
  { key: 'split', label: 'Split', hint: 'Paid for a friend (tracks receivable)' },
  { key: 'sync', label: 'Sync', hint: 'Adjust opening or reconciled balance' },
];

export function QuickAddSheet({ open, onClose, ledger, accounts, goals = [], editingEntry = null, isOnline, onSuccess }: QuickAddSheetProps) {
  const [action, setAction] = useState<ActionKind>('spend');
  const [naturalText, setNaturalText] = useState('');
  const [parsingAI, setParsingAI] = useState(false);
  const [aiNote, setAiNote] = useState('');

  const [amountInput, setAmountInput] = useState('');
  const [qtyInput, setQtyInput] = useState('');
  const [totalRpInput, setTotalRpInput] = useState('');
  const [merchant, setMerchant] = useState('');
  const [description, setDescription] = useState('');
  const [txDate, setTxDate] = useState(todayISO());
  const [fromId, setFromId] = useState('');
  const [toId, setToId] = useState('');
  const [goalId, setGoalId] = useState('');
  const [fxRateInput, setFxRateInput] = useState('16000');

  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState('');

  const cashAndLiability = useMemo(
    () => accounts.filter((a) => a.account_type === 'asset' || a.account_type === 'liability'),
    [accounts],
  );
  const expenseAccounts = useMemo(() => accounts.filter((a) => a.account_type === 'expense'), [accounts]);
  const incomeAccounts = useMemo(() => accounts.filter((a) => a.account_type === 'income'), [accounts]);
  const receivableAccounts = useMemo(() => accounts.filter((a) => a.account_type === 'receivable'), [accounts]);
  const equityAccounts = useMemo(() => accounts.filter((a) => a.account_type === 'equity'), [accounts]);

  const fromOptions = useMemo(() => {
    switch (action) {
      case 'spend':
      case 'split':
        return cashAndLiability;
      case 'income':
        return incomeAccounts;
      case 'move':
        return [...cashAndLiability, ...receivableAccounts];
      case 'sync':
        return [...equityAccounts, ...cashAndLiability];
    }
  }, [action, cashAndLiability, incomeAccounts, receivableAccounts, equityAccounts]);

  const toOptions = useMemo(() => {
    switch (action) {
      case 'spend':
        return expenseAccounts;
      case 'income':
        return cashAndLiability;
      case 'move':
        return cashAndLiability;
      case 'split':
        return receivableAccounts.length > 0 ? receivableAccounts : cashAndLiability;
      case 'sync':
        return [...cashAndLiability, ...equityAccounts];
    }
  }, [action, cashAndLiability, expenseAccounts, receivableAccounts, equityAccounts]);

  useEffect(() => {
    if (!open || !editingEntry) return;
    const act: ActionKind =
      editingEntry.ux_action === 'pass_through'
        ? 'move'
        : (editingEntry.ux_action as ActionKind);
    setAction(act);
    setTxDate(editingEntry.tx_date || todayISO());
    setMerchant(editingEntry.merchant || '');
    setDescription(editingEntry.description || '');
    setGoalId(editingEntry.goal_id || '');
    setError('');
    setAiNote('');

    const creditLine =
      editingEntry.lines.find((l) => l.base_amount_minor < 0) ||
      editingEntry.lines.find((l) => l.amount_minor < 0);
    const debitLine =
      editingEntry.lines.find((l) => l.base_amount_minor > 0) ||
      editingEntry.lines.find((l) => l.amount_minor > 0);
    if (creditLine) setFromId(creditLine.account_id);
    if (debitLine) setToId(debitLine.account_id);

    const baseCcy = ledger.base_currency || 'IDR';
    const nonFiatLine = editingEntry.lines.find((l) => {
      const inst = getInstrument(l.currency);
      return l.currency !== baseCcy && inst && inst.kind !== 'fiat';
    });
    if (nonFiatLine && act === 'move') {
      const inst = getInstrument(nonFiatLine.currency);
      const dec = inst?.decimals ?? 2;
      const qtyMajor = Math.abs(nonFiatLine.amount_minor) / Math.pow(10, dec);
      setQtyInput(dec === 0 ? String(Math.round(qtyMajor)) : String(Number(qtyMajor.toFixed(dec))));
      setTotalRpInput(String(Math.abs(nonFiatLine.base_amount_minor) / 100));
      setAmountInput('');
    } else {
      const foreignLine = editingEntry.lines.find((l) => l.currency !== baseCcy);
      if (foreignLine) {
        setAmountInput(String(Math.abs(foreignLine.amount_minor) / 100));
        if (foreignLine.fx_rate_micros > 0) {
          setFxRateInput(String(foreignLine.fx_rate_micros / 1_000_000));
        }
      } else if (debitLine) {
        setAmountInput(String(Math.abs(debitLine.base_amount_minor) / 100));
      }
      setQtyInput('');
      setTotalRpInput('');
    }
  }, [open, editingEntry, ledger.base_currency]);

  useEffect(() => {
    if (!open) return;
    setError('');
    setAiNote('');
    if (fromOptions.length > 0 && !fromOptions.some((a) => a.id === fromId)) {
      setFromId(fromOptions[0].id);
    }
    if (toOptions.length > 0 && !toOptions.some((a) => a.id === toId)) {
      const alt = toOptions.find((a) => a.id !== fromOptions[0]?.id) || toOptions[0];
      setToId(alt.id);
    }
  }, [open, action, fromOptions, toOptions, fromId, toId]);

  if (!open) return null;

  const selectedFrom = accounts.find((a) => a.id === fromId);
  const selectedTo = accounts.find((a) => a.id === toId);
  const fromInst = selectedFrom ? getInstrument(selectedFrom.currency) : undefined;
  const toInst = selectedTo ? getInstrument(selectedTo.currency) : undefined;
  const fromIsNonFiat = Boolean(selectedFrom && selectedFrom.currency !== ledger.base_currency && fromInst && fromInst.kind !== 'fiat');
  const toIsNonFiat = Boolean(selectedTo && selectedTo.currency !== ledger.base_currency && toInst && toInst.kind !== 'fiat');
  const isNativeMove = action === 'move' && (fromIsNonFiat !== toIsNonFiat);
  const nativeAcct = isNativeMove ? (toIsNonFiat ? selectedTo : selectedFrom) : undefined;
  const cashAcct = isNativeMove ? (toIsNonFiat ? selectedFrom : selectedTo) : undefined;
  const nativeInst = nativeAcct ? getInstrument(nativeAcct.currency) : undefined;
  const isBuyNative = isNativeMove && toIsNonFiat;

  const parsedQtyNum = Number(qtyInput.trim().replace(/,/g, ''));
  const parsedQtyMinor =
    nativeInst && Number.isFinite(parsedQtyNum) && parsedQtyNum > 0
      ? Math.round(parsedQtyNum * Math.pow(10, nativeInst.decimals))
      : 0;
  const parsedTotalRpMinor = parseHumanAmountToMinor(totalRpInput);
  const impliedUnitPriceMinor =
    isNativeMove && parsedQtyNum > 0 && parsedTotalRpMinor > 0
      ? Math.round(parsedTotalRpMinor / parsedQtyNum)
      : 0;

  const activeCurrency =
    (selectedFrom && selectedFrom.currency !== ledger.base_currency ? selectedFrom.currency : null) ||
    (selectedTo && selectedTo.currency !== ledger.base_currency ? selectedTo.currency : null) ||
    ledger.base_currency;
  const needsFX = !isNativeMove && activeCurrency !== ledger.base_currency;
  const parsedMinor = parseHumanAmountToMinor(amountInput);

  const handleParseNatural = async () => {
    if (!naturalText.trim()) return;
    setParsingAI(true);
    setError('');
    setAiNote('');
    try {
      const res = await api.parseNaturalEntry(naturalText.trim());
      if (['spend', 'income', 'move', 'split', 'sync'].includes(res.ux_action)) {
        setAction(res.ux_action as ActionKind);
      }
      if (res.amount_minor > 0) {
        setAmountInput(String(Math.round(res.amount_minor / 100)));
      }
      if (res.merchant) {
        setMerchant(res.merchant);
        setDescription(res.merchant);
      }
      if (res.tx_date) setTxDate(res.tx_date);

      const acctHint = (res.account_hint || '').toLowerCase();
      if (acctHint) {
        const matchedFrom = accounts.find((a) => a.name.toLowerCase().includes(acctHint));
        if (matchedFrom) setFromId(matchedFrom.id);
      }
      const catHint = (res.category_hint || '').toLowerCase();
      if (catHint) {
        const matchedTo = accounts.find((a) => a.account_type === 'expense' && a.name.toLowerCase().includes(catHint));
        if (matchedTo) setToId(matchedTo.id);
      }
      setAiNote(res.used_ai ? 'Parsed with your connected AI model' : 'Parsed locally (configure BYOK AI in Settings for richer extraction)');
    } catch (e) {
      setError(e instanceof Error ? e.message : 'Could not parse text');
    } finally {
      setParsingAI(false);
    }
  };

  const addChipAmount = (deltaMajor: number) => {
    if (isNativeMove) {
      const currentMajor = Math.round(parsedTotalRpMinor / 100);
      setTotalRpInput(String(currentMajor + deltaMajor));
      return;
    }
    const currentMajor = Math.round(parsedMinor / 100);
    setAmountInput(String(currentMajor + deltaMajor));
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    if (!fromId || !toId) {
      setError('Select both source and destination accounts.');
      return;
    }
    if (fromId === toId) {
      setError('Source and destination accounts must be different.');
      return;
    }

    let payload: RecordActionPayload;
    if (isNativeMove && nativeAcct && cashAcct && nativeInst) {
      if (parsedQtyMinor <= 0) {
        setError(`Enter a positive ${nativeInst.unit_label} quantity.`);
        return;
      }
      if (parsedTotalRpMinor <= 0) {
        setError(`Enter a total ${ledger.base_currency} value greater than 0.`);
        return;
      }
      const defaultTitle = `${isBuyNative ? 'Buy' : 'Sell'} ${nativeAcct.currency}`;
      const nativeSignedQty = isBuyNative ? parsedQtyMinor : -parsedQtyMinor;
      const nativeSignedBase = isBuyNative ? parsedTotalRpMinor : -parsedTotalRpMinor;
      const cashSignedBase = -nativeSignedBase;
      payload = {
        tx_date: txDate,
        ux_action: 'move',
        merchant: merchant.trim() || description.trim() || defaultTitle,
        description: description.trim() || merchant.trim() || defaultTitle,
        idempotency_key: `gf-ui-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
        lines: [
          {
            account_id: nativeAcct.id,
            amount_minor: nativeSignedQty,
            currency: nativeAcct.currency,
            fx_rate_micros: 1_000_000,
            base_amount_minor: nativeSignedBase,
          },
          {
            account_id: cashAcct.id,
            amount_minor: cashSignedBase,
            currency: cashAcct.currency,
            fx_rate_micros: 1_000_000,
            base_amount_minor: cashSignedBase,
          },
        ],
      };
    } else {
      if (parsedMinor <= 0) {
        setError('Enter an amount greater than 0.');
        return;
      }
      const fxMicros = needsFX ? Math.round(Number(fxRateInput || '1') * 1_000_000) : 1_000_000;
      payload = {
        tx_date: txDate,
        ux_action: action,
        amount_minor: parsedMinor,
        currency: activeCurrency,
        fx_rate_micros: fxMicros,
        from_account_id: fromId,
        to_account_id: toId,
        merchant: merchant.trim() || description.trim() || action.toUpperCase(),
        description: description.trim() || merchant.trim() || action.toUpperCase(),
        idempotency_key: `gf-ui-${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
      };
    }
    if (goalId) {
      payload.goal_id = goalId;
    }

    setSubmitting(true);
    try {
      if (editingEntry) {
        await api.updateEntry(ledger.id, editingEntry.id, {
          tx_date: payload.tx_date,
          ux_action: payload.ux_action,
          merchant: payload.merchant,
          description: payload.description,
          goal_id: goalId,
          amount_minor: payload.amount_minor,
          currency: payload.currency,
          fx_rate_micros: payload.fx_rate_micros,
          from_account_id: payload.from_account_id,
          to_account_id: payload.to_account_id,
          lines: payload.lines,
        });
        resetAndClose(false);
        return;
      }
      if (!isOnline) {
        await enqueueOutbox(ledger.id, payload);
        resetAndClose(true);
        return;
      }
      await api.recordAction(ledger.id, payload);
      resetAndClose(false);
    } catch (err) {
      if (!editingEntry && (err instanceof TypeError || !navigator.onLine)) {
        await enqueueOutbox(ledger.id, payload);
        resetAndClose(true);
        return;
      }
      setError(err instanceof Error ? err.message : 'Failed to save entry');
    } finally {
      setSubmitting(false);
    }
  };

  const resetAndClose = (queuedOffline: boolean) => {
    setAmountInput('');
    setQtyInput('');
    setTotalRpInput('');
    setMerchant('');
    setDescription('');
    setGoalId('');
    setNaturalText('');
    setAiNote('');
    onSuccess(queuedOffline);
    onClose();
  };

  const fromLabel =
    action === 'income' ? 'Income Source' : action === 'sync' ? 'Counterpart Account' : 'Paid From';
  const toLabel =
    action === 'spend'
      ? 'Category'
      : action === 'income'
        ? 'Deposit Into'
        : action === 'split'
          ? 'Receivable / Friend'
          : 'Destination Account';

  return (
    <div className="fixed inset-0 z-50 flex items-end md:items-center justify-center bg-slate-950/60 backdrop-blur-xs">
      <div className="absolute inset-0" onClick={onClose} />
      <div className="relative w-full md:max-w-lg bg-white dark:bg-slate-900 rounded-t-3xl md:rounded-3xl shadow-2xl border border-slate-200 dark:border-slate-800 max-h-[92vh] overflow-y-auto animate-sheet safe-bottom">
        <div className="sticky top-0 bg-white/95 dark:bg-slate-900/95 backdrop-blur-sm px-5 pt-3 pb-3 border-b border-slate-100 dark:border-slate-800 flex items-center justify-between">
          <div>
            <div className="w-10 h-1 bg-slate-300 dark:bg-slate-700 rounded-full mx-auto mb-2 md:hidden" />
            <h2 className="text-lg font-bold text-slate-900 dark:text-white">{editingEntry ? 'Edit Entry' : 'Quick Entry'}</h2>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              {editingEntry ? 'Update any field of this transaction' : `${ledger.name} (${ledger.kind})`}
            </p>
          </div>
          <button
            onClick={onClose}
            aria-label="Close Quick Entry"
            className="p-2 rounded-full text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="p-5 space-y-4">
          <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 p-3 border border-slate-200/80 dark:border-slate-700/70">
            <label className="text-[11px] font-semibold uppercase tracking-wider text-slate-500 dark:text-slate-400 flex items-center gap-1.5 mb-1.5">
              <Sparkles className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
              Natural Text Entry
            </label>
            <div className="flex gap-2">
              <input
                type="text"
                value={naturalText}
                onChange={(e) => setNaturalText(e.target.value)}
                placeholder='e.g. "ramen 120k bca cc"'
                className="flex-1 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 rounded-xl px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
              <button
                type="button"
                onClick={handleParseNatural}
                disabled={parsingAI || !naturalText.trim()}
                className="px-3.5 py-2 rounded-xl bg-slate-900 dark:bg-emerald-600 text-white text-xs font-semibold disabled:opacity-50 cursor-pointer"
              >
                {parsingAI ? '...' : 'Parse'}
              </button>
            </div>
            {aiNote && <div className="text-[11px] text-emerald-700 dark:text-emerald-400 mt-1.5">{aiNote}</div>}
          </div>

          <div>
            <div className="grid grid-cols-5 gap-1 p-1 rounded-2xl bg-slate-100 dark:bg-slate-800">
              {ACTION_TABS.map((t) => (
                <button
                  key={t.key}
                  type="button"
                  onClick={() => setAction(t.key)}
                  className={`py-2 rounded-xl text-xs font-semibold transition cursor-pointer ${
                    action === t.key
                      ? 'bg-white dark:bg-slate-900 text-emerald-700 dark:text-emerald-400 shadow-xs'
                      : 'text-slate-600 dark:text-slate-400 hover:text-slate-900 dark:hover:text-slate-200'
                  }`}
                >
                  {t.label}
                </button>
              ))}
            </div>
            <p className="text-[11px] text-slate-500 dark:text-slate-400 mt-1.5 px-1">
              {ACTION_TABS.find((t) => t.key === action)?.hint}
            </p>
          </div>

          {isNativeMove && nativeInst && nativeAcct ? (
            <div className="space-y-3 rounded-2xl bg-violet-50/70 dark:bg-violet-950/25 border border-violet-200 dark:border-violet-900 p-3.5">
              <div className="flex items-center justify-between text-[11px] font-semibold uppercase tracking-wider text-violet-700 dark:text-violet-300">
                <span>
                  {isBuyNative ? 'Buy' : 'Sell'} {nativeAcct.name} ({nativeAcct.currency})
                </span>
                {parsedQtyMinor > 0 && (
                  <span className="tabular-nums">
                    {formatQuantity(parsedQtyMinor, nativeAcct.currency, nativeInst.unit_label, nativeInst.decimals)}
                  </span>
                )}
              </div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
                <div>
                  <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">
                    Quantity ({nativeInst.unit_label})
                  </label>
                  <input
                    type="text"
                    inputMode="decimal"
                    value={qtyInput}
                    onChange={(e) => setQtyInput(e.target.value)}
                    placeholder={nativeInst.decimals === 0 ? 'e.g. 5' : 'e.g. 0.5'}
                    className="w-full text-xl font-bold tabular-nums px-3.5 py-2.5 rounded-xl bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-violet-500"
                    required
                  />
                </div>
                <div>
                  <div className="flex items-baseline justify-between mb-1">
                    <label className="text-xs font-semibold text-slate-600 dark:text-slate-300">
                      Total Value ({ledger.base_currency})
                    </label>
                    {parsedTotalRpMinor > 0 && (
                      <span className="text-[11px] font-semibold text-emerald-600 dark:text-emerald-400 tabular-nums">
                        {formatMinor(parsedTotalRpMinor, ledger.base_currency)}
                      </span>
                    )}
                  </div>
                  <input
                    type="text"
                    inputMode="decimal"
                    value={totalRpInput}
                    onChange={(e) => setTotalRpInput(e.target.value)}
                    placeholder="e.g. 2.85jt or 500k"
                    className="w-full text-xl font-bold tabular-nums px-3.5 py-2.5 rounded-xl bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-violet-500"
                    required
                  />
                </div>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {[100_000, 500_000, 1_000_000, 5_000_000].map((v) => (
                  <button
                    key={v}
                    type="button"
                    onClick={() => addChipAmount(v)}
                    className="px-2.5 py-1 rounded-lg bg-white dark:bg-slate-900 hover:bg-violet-100 dark:hover:bg-violet-900/50 border border-slate-200 dark:border-slate-700 text-xs font-medium text-slate-700 dark:text-slate-200 tabular-nums cursor-pointer"
                  >
                    +{v >= 1_000_000 ? `${v / 1_000_000}jt` : `${v / 1_000}k`}
                  </button>
                ))}
              </div>
              {impliedUnitPriceMinor > 0 && (
                <div className="text-xs text-violet-800 dark:text-violet-300 font-semibold tabular-nums">
                  Implied price: {formatMinor(impliedUnitPriceMinor, ledger.base_currency)} / {nativeInst.unit_label}
                </div>
              )}
            </div>
          ) : (
            <div>
              <div className="flex items-baseline justify-between mb-1">
                <label className="text-xs font-semibold text-slate-600 dark:text-slate-300">
                  Amount ({activeCurrency})
                </label>
                {parsedMinor > 0 && (
                  <span className="text-xs font-semibold text-emerald-600 dark:text-emerald-400 tabular-nums">
                    {formatMinor(parsedMinor, activeCurrency)}
                  </span>
                )}
              </div>
              <input
                type="text"
                inputMode="decimal"
                value={amountInput}
                onChange={(e) => setAmountInput(e.target.value)}
                placeholder="e.g. 120k or 2.5jt"
                className="w-full text-2xl font-bold tabular-nums px-4 py-3 rounded-2xl bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
                required
              />
              {activeCurrency === 'IDR' && (
                <div className="flex flex-wrap gap-1.5 mt-2">
                  {[50_000, 100_000, 250_000, 500_000, 1_000_000].map((v) => (
                    <button
                      key={v}
                      type="button"
                      onClick={() => addChipAmount(v)}
                      className="px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-emerald-50 dark:hover:bg-emerald-950/50 text-xs font-medium text-slate-700 dark:text-slate-200 tabular-nums cursor-pointer"
                    >
                      +{v >= 1_000_000 ? `${v / 1_000_000}jt` : `${v / 1_000}k`}
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">{fromLabel}</label>
              <select
                value={fromId}
                onChange={(e) => setFromId(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              >
                {fromOptions.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name} ({a.currency})
                  </option>
                ))}
              </select>
            </div>
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">{toLabel}</label>
              <select
                value={toId}
                onChange={(e) => setToId(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              >
                {toOptions.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.name} ({a.currency})
                  </option>
                ))}
              </select>
            </div>
          </div>

          {goals.length > 0 && (
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">
                Goal Bucket (optional)
              </label>
              <select
                value={goalId}
                onChange={(e) => setGoalId(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              >
                <option value="">None (not linked to a goal)</option>
                {goals.map((g) => (
                  <option key={g.id} value={g.id}>
                    {g.name}
                  </option>
                ))}
              </select>
            </div>
          )}

          {needsFX && (
            <div className="rounded-xl bg-sky-50 dark:bg-sky-950/40 border border-sky-200 dark:border-sky-800 p-3">
              <label className="block text-xs font-semibold text-sky-900 dark:text-sky-200 mb-1">
                FX Rate (1 {activeCurrency} = ? {ledger.base_currency})
              </label>
              <input
                type="number"
                step="0.01"
                value={fxRateInput}
                onChange={(e) => setFxRateInput(e.target.value)}
                className="w-full rounded-lg px-3 py-2 text-sm tabular-nums bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-sky-200 dark:border-sky-800"
              />
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">Merchant / Title</label>
              <input
                type="text"
                value={merchant}
                onChange={(e) => setMerchant(e.target.value)}
                placeholder="e.g. Kopi Kenangan"
                className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
            </div>
            <div>
              <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">Date</label>
              <input
                type="date"
                value={txDate}
                onChange={(e) => setTxDate(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
              />
            </div>
          </div>

          <div>
            <label className="block text-xs font-semibold text-slate-600 dark:text-slate-300 mb-1">Notes (optional)</label>
            <input
              type="text"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              placeholder="Short memo"
              className="w-full rounded-xl px-3 py-2 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-400 dark:placeholder:text-slate-500 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-500"
            />
          </div>

          {!isOnline && (
            <div className="flex items-center gap-2 text-xs text-amber-800 dark:text-amber-300 bg-amber-50 dark:bg-amber-950/50 p-3 rounded-xl">
              <WifiOff className="w-4 h-4 shrink-0" />
              <span>You are offline. This entry will be saved to your Offline Outbox and synced automatically when online.</span>
            </div>
          )}

          {error && (
            <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl">
              {error}
            </div>
          )}

          <button
            type="submit"
            disabled={submitting}
            className="w-full py-3.5 rounded-2xl bg-emerald-600 hover:bg-emerald-700 active:scale-[0.99] text-white font-semibold text-sm shadow-sm flex items-center justify-center gap-2 disabled:opacity-50 transition cursor-pointer"
          >
            <CheckCircle2 className="w-4 h-4" />
            <span>{submitting ? 'Saving...' : editingEntry ? 'Save Changes' : isOnline ? 'Record Entry' : 'Queue Offline'}</span>
          </button>
        </form>
      </div>
    </div>
  );
}
