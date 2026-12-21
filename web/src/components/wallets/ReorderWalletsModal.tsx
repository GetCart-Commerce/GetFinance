import React, { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, GripVertical, X } from 'lucide-react';
import { api, type Account } from '../../lib/api';
import { formatMinor } from '../../lib/format';
import { ModalSheet } from '../ModalSheet';

interface ReorderWalletsModalProps {
  open: boolean;
  ledgerId: string;
  currency: string;
  accounts: Account[];
  onClose: () => void;
  onSaved: () => void;
}

export function ReorderWalletsModal({
  open,
  ledgerId,
  currency,
  accounts,
  onClose,
  onSaved,
}: ReorderWalletsModalProps) {
  const [reorderIds, setReorderIds] = useState<string[]>([]);
  const [dragIdx, setDragIdx] = useState<number | null>(null);
  const [reorderBusy, setReorderBusy] = useState(false);
  const [reorderErr, setReorderErr] = useState('');

  useEffect(() => {
    if (!open) return;
    const wallets = accounts.filter((a) => a.account_type === 'asset' || a.account_type === 'liability');
    setReorderIds(wallets.map((a) => a.id));
    setReorderErr('');
    setDragIdx(null);
  }, [open, accounts]);

  const moveReorderItem = (from: number, to: number) => {
    if (to < 0 || to >= reorderIds.length || from === to) return;
    setReorderIds((prev) => {
      const next = [...prev];
      const [item] = next.splice(from, 1);
      next.splice(to, 0, item);
      return next;
    });
  };

  const handleSaveOrder = async () => {
    if (reorderIds.length === 0) return;
    setReorderBusy(true);
    setReorderErr('');
    try {
      await api.reorderAccounts(ledgerId, reorderIds);
      setDragIdx(null);
      onClose();
      onSaved();
    } catch (err) {
      setReorderErr(err instanceof Error ? err.message : 'Failed to save wallet order');
    } finally {
      setReorderBusy(false);
    }
  };

  const handleClose = () => {
    setDragIdx(null);
    onClose();
  };

  return (
    <ModalSheet
      open={open}
      onClose={handleClose}
      titleId="reorder-wallets-modal-title"
      maxWidthClass="sm:max-w-lg"
      panelClassName="flex flex-col max-h-[85vh]"
    >
      <div className="p-5 flex flex-col gap-4 overflow-hidden">
        <div className="flex items-center justify-between gap-2">
          <div>
            <h3 id="reorder-wallets-modal-title" className="text-base font-bold text-slate-900 dark:text-white">
              Customize Wallet &amp; &quot;Pay From&quot; Order
            </h3>
            <p className="text-xs text-slate-600 dark:text-slate-400">
              Drag handle or tap arrows to reorder. The top wallet becomes your default &quot;Pay From&quot; option in Quick Entry.
            </p>
          </div>
          <button
            type="button"
            onClick={handleClose}
            aria-label="Close reorder modal"
            className="min-h-11 min-w-11 flex items-center justify-center rounded-xl hover:bg-slate-100 dark:hover:bg-slate-800 text-slate-600 dark:text-slate-300 cursor-pointer shrink-0"
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <div className="overflow-y-auto divide-y divide-slate-100 dark:divide-slate-800 border border-slate-200 dark:border-slate-800 rounded-2xl">
          {reorderIds.map((id, idx) => {
            const a = accounts.find((x) => x.id === id);
            if (!a) return null;
            return (
              <div
                key={id}
                data-reorder-idx={idx}
                className={`px-3 py-2 flex items-center justify-between gap-2 bg-white dark:bg-slate-900 select-none ${
                  dragIdx === idx ? 'opacity-70 bg-emerald-50/70 dark:bg-emerald-950/40' : ''
                }`}
              >
                <div className="flex items-center gap-2 min-w-0">
                  <span
                    role="presentation"
                    onPointerDown={(e) => {
                      e.currentTarget.setPointerCapture(e.pointerId);
                      setDragIdx(idx);
                    }}
                    onPointerMove={(e) => {
                      if (dragIdx === null) return;
                      const hit = document.elementFromPoint(e.clientX, e.clientY)?.closest<HTMLElement>('[data-reorder-idx]');
                      if (!hit) return;
                      const targetIdx = Number(hit.dataset.reorderIdx);
                      if (Number.isInteger(targetIdx) && targetIdx !== dragIdx) {
                        moveReorderItem(dragIdx, targetIdx);
                        setDragIdx(targetIdx);
                      }
                    }}
                    onPointerUp={() => setDragIdx(null)}
                    onPointerCancel={() => setDragIdx(null)}
                    onLostPointerCapture={() => setDragIdx(null)}
                    className="min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-500 dark:text-slate-400 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-grab active:cursor-grabbing touch-none shrink-0"
                    title="Drag to reorder"
                  >
                    <GripVertical className="w-4 h-4" />
                  </span>
                  <span className="w-6 text-center text-[11px] font-bold tabular-nums text-slate-600 dark:text-slate-400">
                    #{idx + 1}
                  </span>
                  <div className="min-w-0">
                    <div className="text-sm font-semibold text-slate-900 dark:text-white truncate">{a.name}</div>
                    <div className="text-[11px] text-slate-600 dark:text-slate-400 uppercase">
                      {a.currency} &middot; {a.subtype} &middot;{' '}
                      {formatMinor(a.account_type === 'liability' ? -a.base_balance_minor : a.base_balance_minor, currency)}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-1 shrink-0">
                  <button
                    type="button"
                    disabled={idx === 0}
                    onClick={() => moveReorderItem(idx, idx - 1)}
                    aria-label={`Move ${a.name} up`}
                    className="min-h-11 min-w-11 flex items-center justify-center rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 disabled:opacity-30 cursor-pointer disabled:cursor-not-allowed"
                  >
                    <ArrowUp className="w-4 h-4" />
                  </button>
                  <button
                    type="button"
                    disabled={idx === reorderIds.length - 1}
                    onClick={() => moveReorderItem(idx, idx + 1)}
                    aria-label={`Move ${a.name} down`}
                    className="min-h-11 min-w-11 flex items-center justify-center rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 disabled:opacity-30 cursor-pointer disabled:cursor-not-allowed"
                  >
                    <ArrowDown className="w-4 h-4" />
                  </button>
                </div>
              </div>
            );
          })}
        </div>

        {reorderErr && (
          <div role="alert" className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
            {reorderErr}
          </div>
        )}

        <div className="flex justify-end gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
          <button
            type="button"
            onClick={handleClose}
            className="px-4 min-h-11 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
          >
            Cancel
          </button>
          <button
            type="button"
            disabled={reorderBusy}
            onClick={handleSaveOrder}
            className="px-4 min-h-11 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
          >
            {reorderBusy ? 'Saving...' : 'Save Order'}
          </button>
        </div>
      </div>
    </ModalSheet>
  );
}
