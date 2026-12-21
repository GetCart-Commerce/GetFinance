import React, { useEffect, useState } from 'react';
import { Archive, X } from 'lucide-react';
import { api, type Account } from '../../lib/api';
import { getInstrument, todayISO } from '../../lib/format';
import { ModalSheet } from '../ModalSheet';

interface EditAccountModalProps {
  account: Account | null;
  ledgerId: string;
  onClose: () => void;
  onSaved: () => void;
}

export function EditAccountModal({ account, ledgerId, onClose, onSaved }: EditAccountModalProps) {
  const [editName, setEditName] = useState('');
  const [editSubtype, setEditSubtype] = useState('');
  const [editBalance, setEditBalance] = useState('');
  const [editNote, setEditNote] = useState('');
  const [editBusy, setEditBusy] = useState(false);
  const [editErr, setEditErr] = useState('');

  useEffect(() => {
    if (!account) return;
    const inst = getInstrument(account.currency);
    const decimals = inst?.decimals ?? 2;
    const rawVal = account.account_type === 'liability' ? -account.balance_minor : account.balance_minor;
    const major = rawVal / Math.pow(10, decimals);
    setEditName(account.name);
    setEditSubtype(account.subtype);
    setEditBalance(decimals === 0 ? String(Math.round(major)) : String(Number(major.toFixed(decimals))));
    setEditNote('');
    setEditErr('');
  }, [account]);

  const handleSaveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!account) return;
    setEditBusy(true);
    setEditErr('');
    try {
      const nameTrim = editName.trim();
      if (!nameTrim) throw new Error('Account name is required');
      if (nameTrim !== account.name || editSubtype !== account.subtype) {
        await api.updateAccount(ledgerId, account.id, {
          name: nameTrim,
          subtype: editSubtype,
        });
      }
      const inst = getInstrument(account.currency);
      const decimals = inst?.decimals ?? 2;
      const cleaned = editBalance.trim().replace(/,/g, '');
      const parsed = Number(cleaned);
      if (!Number.isFinite(parsed)) {
        throw new Error('Enter a valid number for current balance');
      }
      const signedMajor = account.account_type === 'liability' ? -parsed : parsed;
      const targetMinor = Math.round(signedMajor * Math.pow(10, decimals));
      if (targetMinor !== account.balance_minor) {
        await api.reconcileAccount(ledgerId, account.id, {
          target_minor: targetMinor,
          date: todayISO(),
          note: editNote.trim() || 'Direct balance update',
        });
      }
      onClose();
      onSaved();
    } catch (err) {
      setEditErr(err instanceof Error ? err.message : 'Failed to save changes');
    } finally {
      setEditBusy(false);
    }
  };

  const handleArchiveEdit = async () => {
    if (!account) return;
    setEditBusy(true);
    setEditErr('');
    try {
      await api.archiveAccount(ledgerId, account.id);
      onClose();
      onSaved();
    } catch (err) {
      setEditErr(err instanceof Error ? err.message : 'Failed to archive account');
    } finally {
      setEditBusy(false);
    }
  };

  return (
    <ModalSheet
      open={Boolean(account)}
      onClose={onClose}
      titleId="edit-account-modal-title"
      maxWidthClass="sm:max-w-md"
    >
      {account && (
        <form onSubmit={handleSaveEdit} className="p-5 space-y-4">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h3 id="edit-account-modal-title" className="text-base font-bold text-slate-900 dark:text-white">Edit Account</h3>
              <p className="text-xs text-slate-600 dark:text-slate-400">
                Update balance directly without creating a manual transaction
              </p>
            </div>
            <button
              type="button"
              onClick={onClose}
              aria-label="Close edit account modal"
              className="min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
            >
              <X className="w-5 h-5" />
            </button>
          </div>

          <div className="space-y-3 text-xs">
            <div>
              <label htmlFor="edit-acct-name" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Account Name</label>
              <input
                id="edit-acct-name"
                required
                value={editName}
                onChange={(e) => setEditName(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-sm"
              />
            </div>

            <div>
              <label htmlFor="edit-acct-balance" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">
                Current {account.account_type === 'liability' ? 'Owed Balance' : 'Balance / Quantity'} ({getInstrument(account.currency)?.unit_label || account.currency})
              </label>
              <input
                id="edit-acct-balance"
                required
                inputMode="decimal"
                value={editBalance}
                onChange={(e) => setEditBalance(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-base font-bold tabular-nums"
              />
              <p className="text-[11px] text-slate-600 dark:text-slate-400 mt-1">
                Any difference is automatically synced against Opening Balance / Valuation (does not affect monthly spending).
              </p>
            </div>

            <div>
              <label htmlFor="edit-acct-subtype" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Bucket / Subtype</label>
              <select
                id="edit-acct-subtype"
                value={editSubtype}
                onChange={(e) => setEditSubtype(e.target.value)}
                className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700 text-sm"
              >
                <option value="checking">Bank Checking (Liquid)</option>
                <option value="cash">Cash / RDN (Liquid)</option>
                <option value="ewallet">E-Wallet (Liquid)</option>
                <option value="fx_cash">Foreign Currency Cash (Liquid)</option>
                <option value="stocks">Stocks (Investment)</option>
                <option value="crypto">Crypto (Investment)</option>
                <option value="gold">Gold / Metal (Investment)</option>
                <option value="rdpu">RDPU (Investment)</option>
                <option value="rdpt">RDPT / Index (Investment)</option>
                <option value="sbn">SBN / Bonds (Investment)</option>
                <option value="credit_card">Credit Card (Liability)</option>
                <option value="general">General</option>
              </select>
            </div>

            <div>
              <label htmlFor="edit-acct-note" className="block font-semibold text-slate-700 dark:text-slate-300 mb-1">Note (optional)</label>
              <input
                id="edit-acct-note"
                value={editNote}
                onChange={(e) => setEditNote(e.target.value)}
                placeholder="e.g. Checked m-BCA balance"
                className="w-full rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
            </div>
          </div>

          {editErr && (
            <div role="alert" className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
              {editErr}
            </div>
          )}

          <div className="flex items-center justify-between gap-2 pt-2 border-t border-slate-100 dark:border-slate-800">
            <button
              type="button"
              disabled={editBusy || account.balance_minor !== 0 || account.base_balance_minor !== 0}
              onClick={handleArchiveEdit}
              title={account.balance_minor === 0 ? 'Archive this unused account' : 'Set balance to 0 and save first to archive'}
              className="inline-flex items-center gap-1.5 px-3 min-h-11 rounded-xl text-xs font-semibold text-rose-700 dark:text-rose-400 bg-rose-50 dark:bg-rose-950/40 hover:bg-rose-100 dark:hover:bg-rose-900/60 disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
            >
              <Archive className="w-3.5 h-3.5" />
              <span>Archive</span>
            </button>
            <div className="flex gap-2">
              <button
                type="button"
                onClick={onClose}
                className="px-4 min-h-11 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
              >
                Cancel
              </button>
              <button
                type="submit"
                disabled={editBusy}
                className="px-4 min-h-11 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
              >
                {editBusy ? 'Saving...' : 'Save Changes'}
              </button>
            </div>
          </div>
        </form>
      )}
    </ModalSheet>
  );
}
