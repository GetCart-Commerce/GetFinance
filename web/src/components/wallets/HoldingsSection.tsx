import React, { useState } from 'react';
import { Pencil, TrendingUp } from 'lucide-react';
import { api, type Account, type Holding, type Ledger } from '../../lib/api';
import { formatMinor, formatQuantity, todayISO } from '../../lib/format';
import { Button, Card, Input, Select } from '../ui';

interface HoldingsSectionProps {
  activeLedger: Ledger;
  accounts: Account[];
  nonFiatHoldings: Holding[];
  ccy: string;
  hasCustomOrder: boolean;
  onOpenEdit: (account: Account) => void;
  onInspectAccount?: (accountId: string) => void;
  onReload: () => void;
}

export function HoldingsSection({
  activeLedger,
  accounts,
  nonFiatHoldings,
  ccy,
  hasCustomOrder,
  onOpenEdit,
  onInspectAccount,
  onReload,
}: HoldingsSectionProps) {
  const [priceEdit, setPriceEdit] = useState<string | null>(null);
  const [priceInput, setPriceInput] = useState('');
  const [holdMsg, setHoldMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);
  const [showCustom, setShowCustom] = useState(false);
  const [custCode, setCustCode] = useState('');
  const [custName, setCustName] = useState('');
  const [custKind, setCustKind] = useState('other');
  const [custUnit, setCustUnit] = useState('');
  const [custDecimals, setCustDecimals] = useState('2');

  const handleSetPrice = async (code: string) => {
    setHoldMsg(null);
    const rp = Number(priceInput.replace(/\./g, '').replace(',', '.'));
    if (!Number.isFinite(rp) || rp < 0) {
      setHoldMsg({ kind: 'err', text: 'Enter the price in Rp per 1 unit.' });
      return;
    }
    try {
      await api.setPrice(activeLedger.id, {
        code,
        price_micros: Math.round(rp * 1_000_000),
        date: todayISO(),
      });
      setPriceEdit(null);
      setPriceInput('');
      setHoldMsg({ kind: 'ok', text: `Price for ${code} updated.` });
      onReload();
    } catch (err) {
      setHoldMsg({ kind: 'err', text: err instanceof Error ? err.message : 'Failed to update price' });
    }
  };

  const handleAddCustom = async (e: React.FormEvent) => {
    e.preventDefault();
    setHoldMsg(null);
    try {
      await api.upsertInstrument(activeLedger.id, {
        code: custCode.trim().toUpperCase(),
        name: custName.trim(),
        kind: custKind,
        unit_label: custUnit.trim() || custCode.trim().toUpperCase(),
        decimals: Number(custDecimals) || 0,
      });
      setCustCode('');
      setCustName('');
      setCustUnit('');
      setShowCustom(false);
      setHoldMsg({
        kind: 'ok',
        text: 'Instrument added. Create an account with this currency code to hold it.',
      });
      onReload();
    } catch (err) {
      setHoldMsg({ kind: 'err', text: err instanceof Error ? err.message : 'Failed to add instrument' });
    }
  };

  const sortedHoldings = hasCustomOrder
    ? [...nonFiatHoldings]
    : [...nonFiatHoldings].sort((a, b) => b.market_value_minor - a.market_value_minor);
  const holdingsTotal = sortedHoldings.reduce((s, h) => s + h.market_value_minor, 0);

  return (
    <Card className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <TrendingUp className="w-4 h-4 text-violet-600 dark:text-violet-400" />
          <h2 className="text-sm font-bold text-ink">Holdings (Stocks, Crypto, Gold)</h2>
        </div>
        <div className="flex items-center gap-2">
          {activeLedger.role !== 'viewer' && (
            <Button
              variant="ghost"
              size="sm"
              aria-expanded={showCustom}
              onClick={() => setShowCustom((v) => !v)}
              className="text-emerald-700 dark:text-emerald-400"
            >
              + Custom instrument
            </Button>
          )}
          <span className="text-sm font-extrabold tabular-nums text-ink">
            {formatMinor(holdingsTotal, ccy)}
          </span>
        </div>
      </div>

      {showCustom && (
        <form onSubmit={handleAddCustom} className="grid grid-cols-2 sm:grid-cols-5 gap-2 text-xs">
          <Input
            required
            aria-label="Instrument code"
            value={custCode}
            onChange={(e) => setCustCode(e.target.value)}
            placeholder="Code (e.g. PLTN)"
            className="py-2 text-xs"
          />
          <Input
            required
            aria-label="Instrument name"
            value={custName}
            onChange={(e) => setCustName(e.target.value)}
            placeholder="Name"
            className="py-2 text-xs"
          />
          <Select
            aria-label="Instrument kind"
            value={custKind}
            onChange={(e) => setCustKind(e.target.value)}
            className="py-2 text-xs"
          >
            {['crypto', 'metal', 'stock_idx', 'stock_foreign', 'fund', 'bond', 'other'].map((k) => (
              <option key={k} value={k}>
                {k.replace('_', ' ')}
              </option>
            ))}
          </Select>
          <Input
            aria-label="Unit label"
            value={custUnit}
            onChange={(e) => setCustUnit(e.target.value)}
            placeholder="Unit (lot, gr, unit)"
            className="py-2 text-xs"
          />
          <Input
            type="number"
            min={0}
            max={8}
            aria-label="Decimal places"
            value={custDecimals}
            onChange={(e) => setCustDecimals(e.target.value)}
            placeholder="Decimals"
            className="py-2 text-xs"
          />
          <Button type="submit" variant="primary" size="md" className="col-span-2 sm:col-span-5">
            Save instrument
          </Button>
        </form>
      )}

      {holdMsg && (
        <div
          role={holdMsg.kind === 'err' ? 'alert' : 'status'}
          className={
            holdMsg.kind === 'err'
              ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl'
              : 'text-xs text-emerald-700 dark:text-emerald-400'
          }
        >
          {holdMsg.text}
        </div>
      )}

      {sortedHoldings.length === 0 ? (
        <div className="text-xs text-muted">
          No holdings yet. Create an account whose currency is a stock, crypto, or metal.
        </div>
      ) : (
        <div className="divide-y divide-slate-100 dark:divide-slate-800">
          {sortedHoldings.map((h) => {
            const acctObj = accounts.find((a) => a.id === h.account_id);
            return (
              <div key={h.account_id} className="py-3 space-y-1">
                <div className="flex items-start justify-between gap-2">
                  <div>
                    <button
                      type="button"
                      onClick={() => onInspectAccount?.(h.account_id)}
                      className="text-left text-sm font-semibold text-ink hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline cursor-pointer"
                      title="View transactions for this holding"
                    >
                      {h.name}
                    </button>
                    <div className="text-xs text-muted uppercase">{h.kind.replace('_', ' ')}</div>
                  </div>
                  <div className="flex items-center gap-2.5">
                    <div className="text-right tabular-nums">
                      <div className="text-sm font-bold text-ink">
                        {formatQuantity(h.quantity_minor, h.code, h.unit_label, h.decimals)}
                      </div>
                      <div className="text-xs text-muted">
                        {formatMinor(h.market_value_minor, ccy)}
                      </div>
                    </div>
                    {activeLedger.role !== 'viewer' && acctObj && (
                      <Button
                        variant="neutral"
                        size="sm"
                        onClick={() => onOpenEdit(acctObj)}
                        title="Edit quantity or name"
                      >
                        <Pencil className="w-3 h-3" />
                        <span>Edit</span>
                      </Button>
                    )}
                  </div>
                </div>
                <div className="flex items-center justify-between gap-2 text-xs text-muted">
                  <span>
                    {h.price_micros > 0
                      ? `@ ${formatMinor(Math.round(h.price_micros / 10_000), ccy)} per ${h.unit_label}${h.price_date ? ` on ${h.price_date}` : ''}`
                      : 'No price set (valued at cost)'}
                    {h.price_stale && h.price_micros > 0 && (
                      <span className="ml-1 px-1.5 py-0.5 rounded bg-amber-100 dark:bg-amber-950 text-amber-700 dark:text-amber-300">
                        stale
                      </span>
                    )}
                  </span>
                  {activeLedger.role !== 'viewer' &&
                    (priceEdit === h.code ? (
                      <span className="flex items-center gap-1">
                        <Input
                          autoFocus
                          inputMode="decimal"
                          aria-label={`Price in Rp per ${h.unit_label} for ${h.code}`}
                          value={priceInput}
                          onChange={(e) => setPriceInput(e.target.value)}
                          placeholder={`Rp per ${h.unit_label}`}
                          className="!w-28 rounded-lg px-2 py-1.5 text-xs"
                        />
                        <Button variant="primary" size="sm" onClick={() => handleSetPrice(h.code)}>
                          Save
                        </Button>
                        <Button variant="neutral" size="sm" onClick={() => setPriceEdit(null)}>
                          Cancel
                        </Button>
                      </span>
                    ) : (
                      <Button
                        variant="ghost"
                        size="sm"
                        onClick={() => {
                          setPriceEdit(h.code);
                          setPriceInput('');
                        }}
                        className="text-emerald-700 dark:text-emerald-400"
                      >
                        Update price
                      </Button>
                    ))}
                </div>
              </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
