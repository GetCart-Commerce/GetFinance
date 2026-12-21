import React, { useEffect, useMemo, useState } from 'react';
import { Check, Copy, Users } from 'lucide-react';
import { api, type Ledger } from '../../lib/api';
import { parseHumanAmountToMinor, todayISO } from '../../lib/format';
import { Button, Card, Input, Select } from '../ui';

const LIQUID_SUBTYPES = new Set(['checking', 'cash', 'ewallet', 'fx_cash']);

interface FamilyWalletsSectionProps {
  ledgers: Ledger[];
  activeLedger: Ledger;
  onRefreshAll: () => void;
  onSelectLedger: (id: string) => void;
}

export function FamilyWalletsSection({
  ledgers,
  activeLedger,
  onRefreshAll,
  onSelectLedger,
}: FamilyWalletsSectionProps) {
  // Family wallet state
  const [familyName, setFamilyName] = useState('');
  const [familyWeekly, setFamilyWeekly] = useState('1.5jt');
  const [familyMonthly, setFamilyMonthly] = useState('8jt');
  const [inviteRole, setInviteRole] = useState('editor');
  const [inviteEmail, setInviteEmail] = useState('');
  const [generatedInvite, setGeneratedInvite] = useState<{ token: string; invite_url: string } | null>(null);
  const [copiedInvite, setCopiedInvite] = useState(false);
  const [acceptToken, setAcceptToken] = useState('');
  const [members, setMembers] = useState<{ user_id: string; email: string; name: string; role: string }[]>([]);
  const [familyMsg, setFamilyMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  // Personal -> Family transfer state
  const personalLedger = useMemo(() => ledgers.find((l) => l.kind === 'personal'), [ledgers]);
  const familyLedgers = useMemo(() => ledgers.filter((l) => l.kind === 'family'), [ledgers]);
  const [txFamilyId, setTxFamilyId] = useState('');
  const [txAmount, setTxAmount] = useState('');
  const [txDesc, setTxDesc] = useState('Monthly family contribution');
  const [txMsg, setTxMsg] = useState<{ kind: 'ok' | 'err'; text: string } | null>(null);

  useEffect(() => {
    if (familyLedgers.length > 0 && !txFamilyId) {
      setTxFamilyId(familyLedgers[0].id);
    }
  }, [familyLedgers, txFamilyId]);

  useEffect(() => {
    api
      .listMembers(activeLedger.id)
      .then((r) => setMembers(r.members || []))
      .catch(() => {});
  }, [activeLedger.id]);

  const copyText = (txt: string) => {
    navigator.clipboard.writeText(txt).catch(() => {});
    setCopiedInvite(true);
    setTimeout(() => setCopiedInvite(false), 1800);
  };

  const handleCreateFamily = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg(null);
    if (!familyName.trim()) return;
    try {
      const created = await api.createFamilyWallet({
        name: familyName.trim(),
        base_currency: 'IDR',
        weekly_allowance_minor: parseHumanAmountToMinor(familyWeekly) || 1_500_000_00,
        monthly_expense_cap_minor: parseHumanAmountToMinor(familyMonthly) || 8_000_000_00,
      });
      setFamilyName('');
      setFamilyMsg({ kind: 'ok', text: `Family Wallet "${created.name}" created.` });
      onRefreshAll();
      onSelectLedger(created.id);
    } catch (err) {
      setFamilyMsg({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Failed to create family wallet',
      });
    }
  };

  const handleGenerateInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg(null);
    try {
      const res = await api.createInvite(activeLedger.id, {
        role: inviteRole,
        invited_email: inviteEmail.trim() || undefined,
      });
      setGeneratedInvite({ token: res.token, invite_url: res.invite_url });
      setInviteEmail('');
    } catch (err) {
      setFamilyMsg({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Failed to create invite',
      });
    }
  };

  const handleAcceptInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg(null);
    if (!acceptToken.trim()) return;
    try {
      let tok = acceptToken.trim();
      if (tok.includes('invite=')) {
        const u = new URL(tok);
        tok = u.searchParams.get('invite') || tok;
      }
      const joined = await api.acceptInvite(tok);
      setAcceptToken('');
      setFamilyMsg({ kind: 'ok', text: `Joined Family Wallet "${joined.name}".` });
      onRefreshAll();
      onSelectLedger(joined.id);
    } catch (err) {
      setFamilyMsg({
        kind: 'err',
        text: err instanceof Error ? err.message : 'Invalid invite token',
      });
    }
  };

  const handleTransferToFamily = async (e: React.FormEvent) => {
    e.preventDefault();
    setTxMsg(null);
    if (!personalLedger || !txFamilyId) return;
    const amt = parseHumanAmountToMinor(txAmount);
    if (amt <= 0) {
      setTxMsg({ kind: 'err', text: 'Enter an amount greater than 0.' });
      return;
    }
    try {
      const [pAccts, fAccts] = await Promise.all([
        api.listAccounts(personalLedger.id),
        api.listAccounts(txFamilyId),
      ]);
      const pCash =
        pAccts.accounts.find((a) => a.account_type === 'asset' && LIQUID_SUBTYPES.has(a.subtype)) ||
        pAccts.accounts.find((a) => a.account_type === 'asset');
      const fCash =
        fAccts.accounts.find((a) => a.account_type === 'asset' && LIQUID_SUBTYPES.has(a.subtype)) ||
        fAccts.accounts.find((a) => a.account_type === 'asset');
      if (!pCash || !fCash) {
        setTxMsg({ kind: 'err', text: 'Could not find cash accounts on both ledgers.' });
        return;
      }
      await api.transferPersonalToFamily({
        personal_ledger_id: personalLedger.id,
        personal_asset_account_id: pCash.id,
        family_ledger_id: txFamilyId,
        family_asset_account_id: fCash.id,
        amount_minor: amt,
        tx_date: todayISO(),
        description: txDesc.trim() || 'Family Wallet contribution',
      });
      setTxAmount('');
      setTxMsg({ kind: 'ok', text: 'Transfer recorded cleanly on both Personal and Family ledgers.' });
      onRefreshAll();
    } catch (err) {
      setTxMsg({ kind: 'err', text: err instanceof Error ? err.message : 'Transfer failed' });
    }
  };

  return (
    <Card className="space-y-5">
      <div className="flex items-center gap-2">
        <Users className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
        <h2 className="text-sm font-bold text-ink">Shared Family Wallets</h2>
      </div>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
        {/* Create Family Wallet */}
        <form
          onSubmit={handleCreateFamily}
          className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3"
        >
          <div className="text-xs font-bold text-ink">Create New Family Wallet</div>
          <Input
            type="text"
            required
            aria-label="Family wallet name"
            value={familyName}
            onChange={(e) => setFamilyName(e.target.value)}
            placeholder="e.g. Rumah Tangga Kita"
            className="!bg-surface py-2 text-xs"
          />
          <div className="grid grid-cols-2 gap-2">
            <Input
              type="text"
              aria-label="Weekly spending cap"
              value={familyWeekly}
              onChange={(e) => setFamilyWeekly(e.target.value)}
              placeholder="Weekly cap (1.5jt)"
              className="!bg-surface py-2 text-xs"
            />
            <Input
              type="text"
              aria-label="Monthly expense cap"
              value={familyMonthly}
              onChange={(e) => setFamilyMonthly(e.target.value)}
              placeholder="Monthly cap (8jt)"
              className="!bg-surface py-2 text-xs"
            />
          </div>
          <Button type="submit" variant="primary" size="md" className="w-full">
            Create Family Wallet
          </Button>
        </form>

        {/* Join via Invite Link / Token */}
        <form
          onSubmit={handleAcceptInvite}
          className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3"
        >
          <div className="text-xs font-bold text-ink">Join an Existing Family Wallet</div>
          <Input
            type="text"
            aria-label="Invite link or token"
            value={acceptToken}
            onChange={(e) => setAcceptToken(e.target.value)}
            placeholder="Paste invite link or token"
            className="!bg-surface py-2 text-xs"
          />
          <Button type="submit" variant="secondary" size="md" className="w-full">
            Accept Invite
          </Button>
        </form>
      </div>

      {/* Invite Members to Active Family Wallet */}
      {activeLedger.kind === 'family' && activeLedger.role === 'owner' && (
        <form
          onSubmit={handleGenerateInvite}
          className="rounded-2xl border border-emerald-200 dark:border-emerald-900 bg-emerald-50/60 dark:bg-emerald-950/30 p-4 space-y-3"
        >
          <div className="text-xs font-bold text-ink">
            Invite Partner / Member to &ldquo;{activeLedger.name}&rdquo;
          </div>
          <div className="flex flex-col sm:flex-row gap-2">
            <Input
              type="email"
              aria-label="Optional invitee email"
              value={inviteEmail}
              onChange={(e) => setInviteEmail(e.target.value)}
              placeholder="Optional email lock"
              className="flex-1 !bg-surface py-2 text-xs"
            />
            <Select
              aria-label="Member role"
              value={inviteRole}
              onChange={(e) => setInviteRole(e.target.value)}
              className="sm:w-auto !bg-surface py-2 text-xs"
            >
              <option value="editor">Editor (Can log &amp; view)</option>
              <option value="viewer">Viewer (Read only)</option>
              <option value="owner">Owner (Full admin)</option>
            </Select>
            <Button type="submit" variant="primary" size="md" className="shrink-0">
              Generate Link
            </Button>
          </div>
          {generatedInvite && (
            <div className="rounded-xl bg-surface p-3 border border-slate-200 dark:border-slate-700 flex items-center justify-between gap-2 text-xs">
              <code className="truncate text-emerald-700 dark:text-emerald-400">
                {generatedInvite.invite_url}
              </code>
              <Button
                variant="neutral"
                size="sm"
                onClick={() => copyText(generatedInvite.invite_url)}
                className="shrink-0"
              >
                {copiedInvite ? (
                  <Check className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                ) : (
                  <Copy className="w-3.5 h-3.5" />
                )}
                {copiedInvite ? 'Copied' : 'Copy'}
              </Button>
            </div>
          )}
        </form>
      )}

      {/* Active Ledger Members List */}
      {members.length > 0 && (
        <div className="space-y-2">
          <div className="text-xs font-semibold uppercase tracking-wider text-muted">
            Members of {activeLedger.name}
          </div>
          <div className="flex flex-wrap gap-2">
            {members.map((m) => (
              <div
                key={m.user_id}
                className="px-3 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 text-xs flex items-center gap-2"
              >
                <span className="font-semibold text-slate-800 dark:text-slate-100">{m.name}</span>
                <span className="text-xs uppercase px-1.5 py-0.5 rounded bg-surface text-muted">
                  {m.role}
                </span>
              </div>
            ))}
          </div>
        </div>
      )}

      {/* Personal -> Family Contribution Transfer */}
      {personalLedger && familyLedgers.length > 0 && (
        <form
          onSubmit={handleTransferToFamily}
          className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3"
        >
          <div className="text-xs font-bold text-ink">
            Contribute from Personal Ledger to Family Wallet
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
            <Select
              aria-label="Target family wallet"
              value={txFamilyId}
              onChange={(e) => setTxFamilyId(e.target.value)}
              className="!bg-surface py-2 text-xs"
            >
              {familyLedgers.map((fl) => (
                <option key={fl.id} value={fl.id}>
                  {fl.name}
                </option>
              ))}
            </Select>
            <Input
              type="text"
              aria-label="Contribution amount"
              value={txAmount}
              onChange={(e) => setTxAmount(e.target.value)}
              placeholder="Amount (e.g. 5jt)"
              className="!bg-surface py-2 text-xs tabular-nums"
            />
            <Input
              type="text"
              aria-label="Contribution memo"
              value={txDesc}
              onChange={(e) => setTxDesc(e.target.value)}
              placeholder="Memo"
              className="!bg-surface py-2 text-xs"
            />
          </div>
          <Button type="submit" variant="primary" size="md">
            Record Dual-Ledger Contribution
          </Button>
          {txMsg && (
            <div
              role={txMsg.kind === 'err' ? 'alert' : 'status'}
              className={
                txMsg.kind === 'err'
                  ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl'
                  : 'text-xs text-emerald-700 dark:text-emerald-400'
              }
            >
              {txMsg.text}
            </div>
          )}
        </form>
      )}

      {familyMsg && (
        <div
          role={familyMsg.kind === 'err' ? 'alert' : 'status'}
          className={
            familyMsg.kind === 'err'
              ? 'text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl'
              : 'text-xs text-emerald-700 dark:text-emerald-400'
          }
        >
          {familyMsg.text}
        </div>
      )}
    </Card>
  );
}
