import React, { useEffect, useMemo, useState } from 'react';
import {
  Landmark,
  CreditCard,
  TrendingUp,
  Users,
  Plus,
  Upload,
  CheckCircle2,
  AlertTriangle,
  Copy,
  Check,
  ArrowRightLeft,
  FileText,
  Pencil,
  Archive,
  X,
  ChevronDown,
  ChevronUp,
  Tag,
  ArrowUpDown,
  ArrowUp,
  ArrowDown,
  GripVertical,
  Banknote,
} from 'lucide-react';
import { api, type Account, type Holding, type Instrument, type Ledger, type ParsedStatement } from '../lib/api';
import { formatMinor, formatQuantity, getInstrument, parseHumanAmountToMinor, setInstruments as registerInstruments, todayISO } from '../lib/format';
import { ModalSheet } from '../components/ModalSheet';

interface WalletsPageProps {
  ledgers: Ledger[];
  activeLedger: Ledger;
  accounts: Account[];
  onRefreshAll: () => void;
  onSelectLedger: (id: string) => void;
  onInspectAccount?: (accountId: string) => void;
}

export function WalletsPage({ ledgers, activeLedger, accounts, onRefreshAll, onSelectLedger, onInspectAccount }: WalletsPageProps) {
  const ccy = activeLedger.base_currency || 'IDR';

  // Add account state
  const [showAddAccount, setShowAddAccount] = useState(false);
  const [acctName, setAcctName] = useState('');
  const [acctType, setAcctType] = useState('asset');
  const [acctSubtype, setAcctSubtype] = useState('cash');
  const [acctCurrency, setAcctCurrency] = useState('IDR');
  const [acctBudget, setAcctBudget] = useState('');
  const [acctMsg, setAcctMsg] = useState('');

  // Holdings (native-unit assets)
  const [instruments, setInstrumentList] = useState<Instrument[]>([]);
  const [holdings, setHoldings] = useState<Holding[]>([]);
  const [priceEdit, setPriceEdit] = useState<string | null>(null);
  const [priceInput, setPriceInput] = useState('');
  const [holdMsg, setHoldMsg] = useState('');
  const [showCustom, setShowCustom] = useState(false);
  const [custCode, setCustCode] = useState('');
  const [custName, setCustName] = useState('');
  const [custKind, setCustKind] = useState('other');
  const [custUnit, setCustUnit] = useState('');
  const [custDecimals, setCustDecimals] = useState('2');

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
  const [familyMsg, setFamilyMsg] = useState('');

  // Personal -> Family transfer state
  const personalLedger = useMemo(() => ledgers.find((l) => l.kind === 'personal'), [ledgers]);
  const familyLedgers = useMemo(() => ledgers.filter((l) => l.kind === 'family'), [ledgers]);
  const [txFamilyId, setTxFamilyId] = useState('');
  const [txAmount, setTxAmount] = useState('');
  const [txDesc, setTxDesc] = useState('Monthly family contribution');
  const [txMsg, setTxMsg] = useState('');

  // Statement importer state
  const [useAiFallback, setUseAiFallback] = useState(false);
  const [previewStmts, setPreviewStmts] = useState<ParsedStatement[] | null>(null);
  const [importBusy, setImportBusy] = useState(false);
  const [importMsg, setImportMsg] = useState('');
  const [importError, setImportError] = useState('');
  const [importHistory, setImportHistory] = useState<any[]>([]);

  useEffect(() => {
    if (familyLedgers.length > 0 && !txFamilyId) {
      setTxFamilyId(familyLedgers[0].id);
    }
  }, [familyLedgers, txFamilyId]);

  useEffect(() => {
    api.listMembers(activeLedger.id).then((r) => setMembers(r.members || [])).catch(() => {});
    api.listImports(activeLedger.id).then((r) => setImportHistory(r.imports || [])).catch(() => {});
  }, [activeLedger.id]);

  const loadHoldings = React.useCallback(() => {
    api.instruments(activeLedger.id).then((r) => {
      registerInstruments(r.instruments || []);
      setInstrumentList(r.instruments || []);
    }).catch(() => {});
    api.holdings(activeLedger.id).then((r) => setHoldings(r.holdings || [])).catch(() => {});
  }, [activeLedger.id]);

  useEffect(() => {
    loadHoldings();
  }, [loadHoldings, accounts]);

  const nativeCodes = useMemo(
    () => new Set(instruments.filter((i) => i.kind !== 'fiat').map((i) => i.code)),
    [instruments],
  );

  const handleSetPrice = async (code: string) => {
    setHoldMsg('');
    const rp = Number(priceInput.replace(/\./g, '').replace(',', '.'));
    if (!Number.isFinite(rp) || rp < 0) {
      setHoldMsg('Enter the price in Rp per 1 unit.');
      return;
    }
    try {
      await api.setPrice(activeLedger.id, { code, price_micros: Math.round(rp * 1_000_000), date: todayISO() });
      setPriceEdit(null);
      setPriceInput('');
      setHoldMsg(`Price for ${code} updated.`);
      loadHoldings();
      onRefreshAll();
    } catch (err) {
      setHoldMsg(err instanceof Error ? err.message : 'Failed to update price');
    }
  };

  const handleAddCustom = async (e: React.FormEvent) => {
    e.preventDefault();
    setHoldMsg('');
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
      setHoldMsg('Instrument added. Create an account with this currency code to hold it.');
      loadHoldings();
    } catch (err) {
      setHoldMsg(err instanceof Error ? err.message : 'Failed to add instrument');
    }
  };

  const [showEmpty, setShowEmpty] = useState(false);
  const [editingAcct, setEditingAcct] = useState<Account | null>(null);
  const [editName, setEditName] = useState('');
  const [editSubtype, setEditSubtype] = useState('');
  const [editBalance, setEditBalance] = useState('');
  const [editNote, setEditNote] = useState('');
  const [editBusy, setEditBusy] = useState(false);
  const [editErr, setEditErr] = useState('');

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
    const inst = getInstrument(a.currency);
    const decimals = inst?.decimals ?? 2;
    const rawVal = a.account_type === 'liability' ? -a.balance_minor : a.balance_minor;
    const major = rawVal / Math.pow(10, decimals);
    setEditingAcct(a);
    setEditName(a.name);
    setEditSubtype(a.subtype);
    setEditBalance(decimals === 0 ? String(Math.round(major)) : String(Number(major.toFixed(decimals))));
    setEditNote('');
    setEditErr('');
  };

  const handleSaveEdit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!editingAcct) return;
    setEditBusy(true);
    setEditErr('');
    try {
      const nameTrim = editName.trim();
      if (!nameTrim) throw new Error('Account name is required');
      if (nameTrim !== editingAcct.name || editSubtype !== editingAcct.subtype) {
        await api.updateAccount(activeLedger.id, editingAcct.id, {
          name: nameTrim,
          subtype: editSubtype,
        });
      }
      const inst = getInstrument(editingAcct.currency);
      const decimals = inst?.decimals ?? 2;
      const cleaned = editBalance.trim().replace(/,/g, '');
      const parsed = Number(cleaned);
      if (!Number.isFinite(parsed)) {
        throw new Error('Enter a valid number for current balance');
      }
      const signedMajor = editingAcct.account_type === 'liability' ? -parsed : parsed;
      const targetMinor = Math.round(signedMajor * Math.pow(10, decimals));
      if (targetMinor !== editingAcct.balance_minor) {
        await api.reconcileAccount(activeLedger.id, editingAcct.id, {
          target_minor: targetMinor,
          date: todayISO(),
          note: editNote.trim() || 'Direct balance update',
        });
      }
      setEditingAcct(null);
      loadHoldings();
      onRefreshAll();
    } catch (err) {
      setEditErr(err instanceof Error ? err.message : 'Failed to save changes');
    } finally {
      setEditBusy(false);
    }
  };

  const handleArchiveEdit = async () => {
    if (!editingAcct) return;
    setEditBusy(true);
    setEditErr('');
    try {
      await api.archiveAccount(activeLedger.id, editingAcct.id);
      setEditingAcct(null);
      loadHoldings();
      onRefreshAll();
    } catch (err) {
      setEditErr(err instanceof Error ? err.message : 'Failed to archive account');
    } finally {
      setEditBusy(false);
    }
  };

  const LIQUID_SUBTYPES = new Set(['checking', 'cash', 'ewallet', 'fx_cash']);

  const groupedAccounts = useMemo(() => {
    const isNative = (a: Account) => nativeCodes.has(a.currency);
    const liquid = accounts.filter((a) => a.account_type === 'asset' && !isNative(a) && LIQUID_SUBTYPES.has(a.subtype));
    const invest = accounts.filter((a) => a.account_type === 'asset' && !isNative(a) && !LIQUID_SUBTYPES.has(a.subtype));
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

  // Collapsible Expense Categories & Monthly Budgets editor
  const [showExpenseBudgets, setShowExpenseBudgets] = useState(false);
  const [expEditId, setExpEditId] = useState<string | null>(null);
  const [expEditName, setExpEditName] = useState('');
  const [expEditCap, setExpEditCap] = useState('');
  const [expBusy, setExpBusy] = useState(false);
  const [expErr, setExpErr] = useState('');

  const startEditExpense = (a: Account) => {
    setExpEditId(a.id);
    setExpEditName(a.name);
    setExpEditCap(a.monthly_budget_minor > 0 ? String(Math.round(a.monthly_budget_minor / 100)) : '');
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
      const capMinor = expEditCap.trim() === '' || expEditCap.trim() === '0' ? 0 : parseHumanAmountToMinor(expEditCap);
      await api.updateAccount(activeLedger.id, a.id, {
        name: trimmed,
        monthly_budget_minor: capMinor,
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

  const handleAddAccount = async (e: React.FormEvent) => {
    e.preventDefault();
    setAcctMsg('');
    try {
      await api.createAccount(activeLedger.id, {
        name: acctName.trim(),
        account_type: acctType,
        subtype: acctSubtype,
        currency: acctCurrency,
        monthly_budget_minor: acctBudget ? parseHumanAmountToMinor(acctBudget) : 0,
      });
      setAcctName('');
      setAcctBudget('');
      setShowAddAccount(false);
      setAcctMsg('Account created.');
      if (acctType === 'income') setShowIncomeSources(true);
      if (acctType === 'expense') setShowExpenseBudgets(true);
      onRefreshAll();
    } catch (err) {
      setAcctMsg(err instanceof Error ? err.message : 'Failed to create account');
    }
  };

  const handleCreateFamily = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg('');
    if (!familyName.trim()) return;
    try {
      const created = await api.createFamilyWallet({
        name: familyName.trim(),
        base_currency: 'IDR',
        weekly_allowance_minor: parseHumanAmountToMinor(familyWeekly) || 1_500_000_00,
        monthly_expense_cap_minor: parseHumanAmountToMinor(familyMonthly) || 8_000_000_00,
      });
      setFamilyName('');
      setFamilyMsg(`Family Wallet "${created.name}" created.`);
      onRefreshAll();
      onSelectLedger(created.id);
    } catch (err) {
      setFamilyMsg(err instanceof Error ? err.message : 'Failed to create family wallet');
    }
  };

  const handleGenerateInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg('');
    try {
      const res = await api.createInvite(activeLedger.id, { role: inviteRole, invited_email: inviteEmail.trim() || undefined });
      setGeneratedInvite({ token: res.token, invite_url: res.invite_url });
      setInviteEmail('');
    } catch (err) {
      setFamilyMsg(err instanceof Error ? err.message : 'Failed to create invite');
    }
  };

  const handleAcceptInvite = async (e: React.FormEvent) => {
    e.preventDefault();
    setFamilyMsg('');
    if (!acceptToken.trim()) return;
    try {
      let tok = acceptToken.trim();
      if (tok.includes('invite=')) {
        const u = new URL(tok);
        tok = u.searchParams.get('invite') || tok;
      }
      const joined = await api.acceptInvite(tok);
      setAcceptToken('');
      setFamilyMsg(`Joined Family Wallet "${joined.name}".`);
      onRefreshAll();
      onSelectLedger(joined.id);
    } catch (err) {
      setFamilyMsg(err instanceof Error ? err.message : 'Invalid invite token');
    }
  };

  const handleTransferToFamily = async (e: React.FormEvent) => {
    e.preventDefault();
    setTxMsg('');
    if (!personalLedger || !txFamilyId) return;
    const amt = parseHumanAmountToMinor(txAmount);
    if (amt <= 0) {
      setTxMsg('Enter an amount greater than 0.');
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
        setTxMsg('Could not find cash accounts on both ledgers.');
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
      setTxMsg('Transfer recorded cleanly on both Personal and Family ledgers.');
      onRefreshAll();
    } catch (err) {
      setTxMsg(err instanceof Error ? err.message : 'Transfer failed');
    }
  };

  const handleFileChange = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    if (!file) return;
    setImportBusy(true);
    setImportError('');
    setImportMsg('');
    setPreviewStmts(null);
    try {
      const res = await api.previewImport(activeLedger.id, file, useAiFallback);
      setPreviewStmts(res.statements || []);
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Failed to parse statement');
    } finally {
      setImportBusy(false);
      e.target.value = '';
    }
  };

  const handleCommitImport = async () => {
    if (!previewStmts || previewStmts.length === 0) return;
    setImportBusy(true);
    setImportError('');
    try {
      const res = await api.commitImport(activeLedger.id, previewStmts);
      setImportMsg(
        `Committed ${res.committed_entries} entries (${res.skipped_duplicates} duplicates skipped, ${res.excluded_logged} non-economic items audited).`,
      );
      setPreviewStmts(null);
      onRefreshAll();
      api.listImports(activeLedger.id).then((r) => setImportHistory(r.imports || [])).catch(() => {});
    } catch (err) {
      setImportError(err instanceof Error ? err.message : 'Commit failed');
    } finally {
      setImportBusy(false);
    }
  };

  const copyText = (txt: string) => {
    navigator.clipboard.writeText(txt).catch(() => {});
    setCopiedInvite(true);
    setTimeout(() => setCopiedInvite(false), 1800);
  };

  // Customizable wallet & "Pay From" order
  const [showReorder, setShowReorder] = useState(false);
  const [reorderIds, setReorderIds] = useState<string[]>([]);
  const [dragIdx, setDragIdx] = useState<number | null>(null);
  const [reorderBusy, setReorderBusy] = useState(false);
  const [reorderErr, setReorderErr] = useState('');

  const openReorder = () => {
    const wallets = accounts.filter((a) => a.account_type === 'asset' || a.account_type === 'liability');
    setReorderIds(wallets.map((a) => a.id));
    setReorderErr('');
    setDragIdx(null);
    setShowReorder(true);
  };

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
      await api.reorderAccounts(activeLedger.id, reorderIds);
      setShowReorder(false);
      loadHoldings();
      onRefreshAll();
    } catch (err) {
      setReorderErr(err instanceof Error ? err.message : 'Failed to save wallet order');
    } finally {
      setReorderBusy(false);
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
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Wallets &amp; Imports</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400">
            Accounts, Shared Family Wallets, and zero-residual PDF/CSV statement ingestion
          </p>
        </div>
        {activeLedger.role !== 'viewer' && (
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={openReorder}
              className="inline-flex items-center gap-1.5 px-3 py-2 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
            >
              <ArrowUpDown className="w-3.5 h-3.5" />
              <span>Reorder</span>
            </button>
            <button
              type="button"
              onClick={() => setShowAddAccount((v) => !v)}
              className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-slate-900 dark:bg-emerald-700 text-white text-xs font-semibold cursor-pointer"
            >
              <Plus className="w-3.5 h-3.5" />
              <span>Add Account</span>
            </button>
          </div>
        )}
      </div>

      {/* Add Account Collapsible Form */}
      {showAddAccount && (
        <form
          onSubmit={handleAddAccount}
          className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3"
        >
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">New Account in {activeLedger.name}</h2>
          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3 text-xs">
            <input
              type="text"
              required
              value={acctName}
              onChange={(e) => setAcctName(e.target.value)}
              placeholder="Account Name (e.g. Bibit RDPT)"
              className="rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
            <select
              value={acctType}
              onChange={(e) => {
                setAcctType(e.target.value);
                if (e.target.value === 'liability') setAcctSubtype('credit_card');
                else if (e.target.value === 'asset') setAcctSubtype('cash');
                else setAcctSubtype('general');
              }}
              className="rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
            >
              <option value="asset">Asset (Cash / Investment)</option>
              <option value="liability">Liability (Credit Card / Loan)</option>
              <option value="receivable">Receivable (Friend Split)</option>
              <option value="expense">Expense Category</option>
              <option value="income">Income Source</option>
            </select>
            <select
              value={acctSubtype}
              onChange={(e) => setAcctSubtype(e.target.value)}
              className="rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
            >
              <option value="cash">Liquid Cash / Bank</option>
              <option value="investment">Investment / RDPU / RDPT</option>
              <option value="credit_card">Credit Card</option>
              <option value="general">General</option>
            </select>
            <select
              value={acctCurrency}
              onChange={(e) => setAcctCurrency(e.target.value)}
              className="rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
            >
              {instruments.length === 0 && <option value="IDR">IDR</option>}
              {['fiat', 'crypto', 'metal', 'stock_idx', 'stock_foreign', 'fund', 'bond', 'other'].map((k) => {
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
              })}
            </select>
          </div>
          {acctType === 'expense' && (
            <input
              type="text"
              value={acctBudget}
              onChange={(e) => setAcctBudget(e.target.value)}
              placeholder="Monthly category cap (optional, e.g. 2jt)"
              className="rounded-xl px-3 py-2 text-xs bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
          )}
          <div className="flex gap-2">
            <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
              Save Account
            </button>
            <button
              type="button"
              onClick={() => setShowAddAccount(false)}
              className="px-4 py-2 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold cursor-pointer"
            >
              Cancel
            </button>
          </div>
          {acctMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{acctMsg}</div>}
        </form>
      )}

      {/* 1. Liquid Cash & Bank (Top Priority) */}
      {(() => {
        const allLiquid = hasCustomOrder
          ? [...groupedAccounts.liquid]
          : [...groupedAccounts.liquid].sort((a, b) => b.base_balance_minor - a.base_balance_minor);
        const visibleLiquid = showEmpty ? allLiquid : allLiquid.filter((a) => a.balance_minor !== 0 || a.base_balance_minor !== 0);
        const hiddenLiquidCount = allLiquid.length - visibleLiquid.length;
        const liquidTotal = allLiquid.reduce((s, a) => s + a.base_balance_minor, 0);
        return (
          <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <Landmark className="w-4 h-4 text-sky-600 dark:text-sky-400" />
                <h2 className="text-sm font-bold text-slate-900 dark:text-white">Liquid Cash &amp; Bank</h2>
              </div>
              <div className="flex items-center gap-3">
                {hiddenLiquidCount > 0 && (
                  <button
                    type="button"
                    onClick={() => setShowEmpty((v) => !v)}
                    className="text-[11px] font-semibold text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200 cursor-pointer"
                  >
                    {showEmpty ? 'Hide empty' : `Show ${hiddenLiquidCount} empty`}
                  </button>
                )}
                <span className="text-sm font-extrabold tabular-nums text-slate-900 dark:text-white">
                  {formatMinor(liquidTotal, ccy)}
                </span>
              </div>
            </div>
            {visibleLiquid.length === 0 ? (
              <div className="text-xs text-slate-400">No liquid accounts yet.</div>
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
                            className="text-left text-sm font-semibold text-slate-900 dark:text-white hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                            title="View transactions for this account"
                          >
                            {a.name}
                          </button>
                          <div className="text-[11px] text-slate-400 uppercase">{a.currency} &middot; {a.subtype}</div>
                        </div>
                        <div className="flex items-center gap-2.5 shrink-0">
                          <div className="text-right tabular-nums">
                            <div className={`text-sm font-bold ${a.balance_minor < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-slate-900 dark:text-white'}`}>
                              {formatMinor(a.balance_minor, a.currency)}
                            </div>
                            {a.currency !== ccy && (
                              <div className="text-[11px] text-slate-400">
                                {formatMinor(a.base_balance_minor, ccy)}
                              </div>
                            )}
                          </div>
                          {activeLedger.role !== 'viewer' && (
                            <button
                              type="button"
                              onClick={() => openEdit(a)}
                              title="Edit account or balance"
                              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-[11px] font-semibold cursor-pointer"
                            >
                              <Pencil className="w-3 h-3" />
                              <span>Edit</span>
                            </button>
                          )}
                        </div>
                      </div>
                      {a.currency !== ccy && h && (
                        <div className="flex items-center justify-between gap-2 text-[11px] text-slate-400">
                          <span>
                            {h.price_micros > 0
                              ? `@ ${formatMinor(Math.round(h.price_micros / 10_000), ccy)} per ${h.unit_label}${h.price_date ? ` on ${h.price_date}` : ''}`
                              : 'No FX rate set'}
                          </span>
                          {activeLedger.role !== 'viewer' && (
                            priceEdit === h.code ? (
                              <span className="flex items-center gap-1">
                                <input
                                  autoFocus
                                  inputMode="decimal"
                                  value={priceInput}
                                  onChange={(e) => setPriceInput(e.target.value)}
                                  placeholder={`Rp per ${h.unit_label}`}
                                  className="w-28 rounded-lg px-2 py-1 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-xs"
                                />
                                <button type="button" onClick={() => handleSetPrice(h.code)} className="px-2 py-1 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer">Save</button>
                                <button type="button" onClick={() => setPriceEdit(null)} className="px-2 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer">Cancel</button>
                              </span>
                            ) : (
                              <button
                                type="button"
                                onClick={() => { setPriceEdit(h.code); setPriceInput(''); }}
                                className="font-semibold text-emerald-700 dark:text-emerald-400 cursor-pointer"
                              >
                                Update rate
                              </button>
                            )
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        );
      })()}

      {/* 2. Holdings in native units (Stocks, Crypto, Metals) */}
      {(() => {
        const sortedHoldings = hasCustomOrder
          ? [...nonFiatHoldings]
          : [...nonFiatHoldings].sort((a, b) => b.market_value_minor - a.market_value_minor);
        const holdingsTotal = sortedHoldings.reduce((s, h) => s + h.market_value_minor, 0);
        return (
          <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <TrendingUp className="w-4 h-4 text-violet-600 dark:text-violet-400" />
                <h2 className="text-sm font-bold text-slate-900 dark:text-white">Holdings (Stocks, Crypto, Gold)</h2>
              </div>
              <div className="flex items-center gap-3">
                {activeLedger.role !== 'viewer' && (
                  <button
                    type="button"
                    onClick={() => setShowCustom((v) => !v)}
                    className="text-[11px] font-semibold text-emerald-700 dark:text-emerald-400 cursor-pointer"
                  >
                    + Custom instrument
                  </button>
                )}
                <span className="text-sm font-extrabold tabular-nums text-slate-900 dark:text-white">
                  {formatMinor(holdingsTotal, ccy)}
                </span>
              </div>
            </div>
            {showCustom && (
              <form onSubmit={handleAddCustom} className="grid grid-cols-2 sm:grid-cols-5 gap-2 text-xs">
                <input required value={custCode} onChange={(e) => setCustCode(e.target.value)} placeholder="Code (e.g. PLTN)" className="rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700" />
                <input required value={custName} onChange={(e) => setCustName(e.target.value)} placeholder="Name" className="rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700" />
                <select value={custKind} onChange={(e) => setCustKind(e.target.value)} className="rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700">
                  {['crypto', 'metal', 'stock_idx', 'stock_foreign', 'fund', 'bond', 'other'].map((k) => (
                    <option key={k} value={k}>{k.replace('_', ' ')}</option>
                  ))}
                </select>
                <input value={custUnit} onChange={(e) => setCustUnit(e.target.value)} placeholder="Unit (lot, gr, unit)" className="rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700" />
                <input type="number" min={0} max={8} value={custDecimals} onChange={(e) => setCustDecimals(e.target.value)} placeholder="Decimals" className="rounded-xl px-3 py-2 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700" />
                <button type="submit" className="col-span-2 sm:col-span-5 px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer">Save instrument</button>
              </form>
            )}
            {holdMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{holdMsg}</div>}
            {sortedHoldings.length === 0 ? (
              <div className="text-xs text-slate-400">No holdings yet. Create an account whose currency is a stock, crypto, or metal.</div>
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
                            className="text-left text-sm font-semibold text-slate-900 dark:text-white hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline cursor-pointer"
                            title="View transactions for this holding"
                          >
                            {h.name}
                          </button>
                          <div className="text-[11px] text-slate-400 uppercase">{h.kind.replace('_', ' ')}</div>
                        </div>
                        <div className="flex items-center gap-2.5">
                          <div className="text-right tabular-nums">
                            <div className="text-sm font-bold text-slate-900 dark:text-white">
                              {formatQuantity(h.quantity_minor, h.code, h.unit_label, h.decimals)}
                            </div>
                            <div className="text-[11px] text-slate-500 dark:text-slate-400">
                              {formatMinor(h.market_value_minor, ccy)}
                            </div>
                          </div>
                          {activeLedger.role !== 'viewer' && acctObj && (
                            <button
                              type="button"
                              onClick={() => openEdit(acctObj)}
                              title="Edit quantity or name"
                              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-[11px] font-semibold cursor-pointer"
                            >
                              <Pencil className="w-3 h-3" />
                              <span>Edit</span>
                            </button>
                          )}
                        </div>
                      </div>
                      <div className="flex items-center justify-between gap-2 text-[11px] text-slate-400">
                        <span>
                          {h.price_micros > 0
                            ? `@ ${formatMinor(Math.round(h.price_micros / 10_000), ccy)} per ${h.unit_label}${h.price_date ? ` on ${h.price_date}` : ''}`
                            : 'No price set (valued at cost)'}
                          {h.price_stale && h.price_micros > 0 && (
                            <span className="ml-1 px-1.5 py-0.5 rounded bg-amber-100 dark:bg-amber-950 text-amber-700 dark:text-amber-300">stale</span>
                          )}
                        </span>
                        {activeLedger.role !== 'viewer' && (
                          priceEdit === h.code ? (
                            <span className="flex items-center gap-1">
                              <input
                                autoFocus
                                inputMode="decimal"
                                value={priceInput}
                                onChange={(e) => setPriceInput(e.target.value)}
                                placeholder={`Rp per ${h.unit_label}`}
                                className="w-28 rounded-lg px-2 py-1 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 text-xs"
                              />
                              <button type="button" onClick={() => handleSetPrice(h.code)} className="px-2 py-1 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer">Save</button>
                              <button type="button" onClick={() => setPriceEdit(null)} className="px-2 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 cursor-pointer">Cancel</button>
                            </span>
                          ) : (
                            <button
                              type="button"
                              onClick={() => { setPriceEdit(h.code); setPriceInput(''); }}
                              className="font-semibold text-emerald-700 dark:text-emerald-400 cursor-pointer"
                            >
                              Update price
                            </button>
                          )
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        );
      })()}

      {/* 3. Other Investments, Liabilities & Receivables */}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
        {[
          { title: 'Credit Cards & Liabilities', icon: CreditCard, color: 'text-rose-500 dark:text-rose-400', list: groupedAccounts.debt },
          { title: 'Other Investments & Goal Buckets', icon: TrendingUp, color: 'text-violet-600 dark:text-violet-400', list: groupedAccounts.invest },
          { title: 'Receivables (Split Bills)', icon: ArrowRightLeft, color: 'text-amber-500 dark:text-amber-400', list: groupedAccounts.recv },
        ].map((grp) => {
          const Icon = grp.icon;
          const visible = showEmpty ? grp.list : grp.list.filter((a) => a.balance_minor !== 0 || a.base_balance_minor !== 0);
          const hiddenCount = grp.list.length - visible.length;
          return (
            <div key={grp.title} className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5">
              <div className="flex items-center justify-between gap-2 mb-3">
                <div className="flex items-center gap-2">
                  <Icon className={`w-4 h-4 ${grp.color}`} />
                  <h2 className="text-sm font-bold text-slate-900 dark:text-white">{grp.title}</h2>
                </div>
                {hiddenCount > 0 && (
                  <button
                    type="button"
                    onClick={() => setShowEmpty((v) => !v)}
                    className="text-[11px] font-semibold text-slate-500 hover:text-slate-700 dark:text-slate-400 dark:hover:text-slate-200 cursor-pointer"
                  >
                    {showEmpty ? 'Hide empty' : `Show ${hiddenCount} empty`}
                  </button>
                )}
              </div>
              {visible.length === 0 ? (
                <div className="text-xs text-slate-400">No active accounts in this group.</div>
              ) : (
                <div className="divide-y divide-slate-100 dark:divide-slate-800">
                  {visible.map((a) => (
                    <div key={a.id} className="py-2.5 flex items-center justify-between gap-2">
                      <div className="min-w-0">
                        <button
                          type="button"
                          onClick={() => onInspectAccount?.(a.id)}
                          className="text-left text-sm font-semibold text-slate-900 dark:text-white hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                          title="View transactions for this account"
                        >
                          {a.name}
                        </button>
                        <div className="text-[11px] text-slate-400 uppercase">{a.currency} &middot; {a.subtype}</div>
                      </div>
                      <div className="flex items-center gap-2.5 shrink-0">
                        <div className="text-right tabular-nums">
                          <div className={`text-sm font-bold ${a.account_type === 'liability' && a.balance_minor < 0 ? 'text-rose-600 dark:text-rose-400' : 'text-slate-900 dark:text-white'}`}>
                            {formatMinor(a.account_type === 'liability' ? -a.balance_minor : a.balance_minor, a.currency)}
                          </div>
                          {a.currency !== ccy && (
                            <div className="text-[11px] text-slate-400">
                              {formatMinor(a.account_type === 'liability' ? -a.base_balance_minor : a.base_balance_minor, ccy)}
                            </div>
                          )}
                        </div>
                        {activeLedger.role !== 'viewer' && (
                          <button
                            type="button"
                            onClick={() => openEdit(a)}
                            title="Edit account or balance"
                            className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-[11px] font-semibold cursor-pointer"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </button>
                        )}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          );
        })}
      </div>

      {/* 4. Collapsible Expense Categories & Monthly Budgets */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3">
        <button
          type="button"
          onClick={() => setShowExpenseBudgets((v) => !v)}
          className="w-full flex items-center justify-between gap-2 text-left cursor-pointer"
        >
          <div className="flex items-center gap-2">
            <Tag className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <div>
              <h2 className="text-sm font-bold text-slate-900 dark:text-white">
                Expense Categories &amp; Monthly Budgets ({groupedAccounts.expense.length})
              </h2>
              <p className="text-[11px] text-slate-400">
                Rename categories, adjust monthly spending caps, or archive unused ones
              </p>
            </div>
          </div>
          {showExpenseBudgets ? (
            <ChevronUp className="w-4 h-4 text-slate-400 shrink-0" />
          ) : (
            <ChevronDown className="w-4 h-4 text-slate-400 shrink-0" />
          )}
        </button>

        {showExpenseBudgets && (
          <div className="pt-2 border-t border-slate-100 dark:border-slate-800 space-y-2">
            {expErr && (
              <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
                {expErr}
              </div>
            )}
            {groupedAccounts.expense.length === 0 ? (
              <div className="text-xs text-slate-400">No expense categories yet.</div>
            ) : (
              <div className="divide-y divide-slate-100 dark:divide-slate-800">
                {groupedAccounts.expense.map((cat) => {
                  const isEditingCat = expEditId === cat.id;
                  const canArchive = cat.balance_minor === 0 && cat.base_balance_minor === 0;
                  return (
                    <div key={cat.id} className="py-2.5 space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <button
                            type="button"
                            onClick={() => onInspectAccount?.(cat.id)}
                            className="text-left text-sm font-semibold text-slate-900 dark:text-white hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                            title="View transactions in this category"
                          >
                            {cat.name}
                          </button>
                          <div className="text-[11px] text-slate-400 tabular-nums">
                            {cat.monthly_budget_minor > 0
                              ? `Cap: ${formatMinor(cat.monthly_budget_minor, ccy)} / mo`
                              : 'No monthly cap'}
                          </div>
                        </div>
                        {activeLedger.role !== 'viewer' && !isEditingCat && (
                          <button
                            type="button"
                            onClick={() => startEditExpense(cat)}
                            className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-[11px] font-semibold cursor-pointer shrink-0"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </button>
                        )}
                      </div>

                      {isEditingCat && (
                        <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/80 p-3 space-y-2.5 text-xs">
                          <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                            <div>
                              <label className="block text-[11px] font-semibold text-slate-500 dark:text-slate-400 mb-1">
                                Category Name
                              </label>
                              <input
                                type="text"
                                value={expEditName}
                                onChange={(e) => setExpEditName(e.target.value)}
                                className="w-full rounded-xl px-3 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
                              />
                            </div>
                            <div>
                              <label className="block text-[11px] font-semibold text-slate-500 dark:text-slate-400 mb-1">
                                Monthly Budget Cap ({ccy}, 0 for none)
                              </label>
                              <input
                                type="text"
                                inputMode="decimal"
                                value={expEditCap}
                                onChange={(e) => setExpEditCap(e.target.value)}
                                placeholder="e.g. 2jt or 500k"
                                className="w-full rounded-xl px-3 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
                              />
                            </div>
                          </div>
                          <div className="flex items-center justify-between gap-2">
                            <button
                              type="button"
                              disabled={expBusy || !canArchive}
                              onClick={() => handleArchiveExpense(cat)}
                              title={canArchive ? 'Archive this unused category' : 'Categories with existing entries cannot be archived'}
                              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-rose-50 dark:bg-rose-950/40 hover:bg-rose-100 dark:hover:bg-rose-900/60 text-rose-600 dark:text-rose-400 font-semibold disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
                            >
                              <Archive className="w-3 h-3" />
                              <span>Archive</span>
                            </button>
                            <div className="flex gap-2">
                              <button
                                type="button"
                                onClick={() => setExpEditId(null)}
                                className="px-3 py-1.5 rounded-lg bg-slate-200 dark:bg-slate-700 hover:bg-slate-300 dark:hover:bg-slate-600 text-slate-700 dark:text-slate-200 font-semibold cursor-pointer"
                              >
                                Cancel
                              </button>
                              <button
                                type="button"
                                disabled={expBusy}
                                onClick={() => handleSaveExpense(cat)}
                                className="px-3 py-1.5 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer disabled:opacity-50"
                              >
                                {expBusy ? 'Saving...' : 'Save'}
                              </button>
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
      </div>

      {/* 5. Collapsible Income Sources */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-3">
        <button
          type="button"
          onClick={() => setShowIncomeSources((v) => !v)}
          className="w-full flex items-center justify-between gap-2 text-left cursor-pointer"
        >
          <div className="flex items-center gap-2">
            <Banknote className="w-4 h-4 text-teal-600 dark:text-teal-400" />
            <div>
              <h2 className="text-sm font-bold text-slate-900 dark:text-white">
                Income Sources ({groupedAccounts.income.length})
              </h2>
              <p className="text-[11px] text-slate-400">
                View, rename, or archive income sources
              </p>
            </div>
          </div>
          {showIncomeSources ? (
            <ChevronUp className="w-4 h-4 text-slate-400 shrink-0" />
          ) : (
            <ChevronDown className="w-4 h-4 text-slate-400 shrink-0" />
          )}
        </button>

        {showIncomeSources && (
          <div className="pt-2 border-t border-slate-100 dark:border-slate-800 space-y-2">
            {incErr && (
              <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-2.5 rounded-xl">
                {incErr}
              </div>
            )}
            {groupedAccounts.income.length === 0 ? (
              <div className="text-xs text-slate-400">No income sources yet.</div>
            ) : (
              <div className="divide-y divide-slate-100 dark:divide-slate-800">
                {groupedAccounts.income.map((src) => {
                  const isEditingSrc = incEditId === src.id;
                  const canArchive = src.balance_minor === 0 && src.base_balance_minor === 0;
                  return (
                    <div key={src.id} className="py-2.5 space-y-2">
                      <div className="flex items-center justify-between gap-2">
                        <div className="min-w-0">
                          <button
                            type="button"
                            onClick={() => onInspectAccount?.(src.id)}
                            className="text-left text-sm font-semibold text-slate-900 dark:text-white hover:text-emerald-600 dark:hover:text-emerald-400 hover:underline truncate block max-w-full cursor-pointer"
                            title="View transactions for this income source"
                          >
                            {src.name}
                          </button>
                          <div className="text-[11px] text-slate-400 uppercase">
                            {src.currency} &middot; {src.subtype}
                          </div>
                        </div>
                        {activeLedger.role !== 'viewer' && !isEditingSrc && (
                          <button
                            type="button"
                            onClick={() => startEditIncome(src)}
                            className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-[11px] font-semibold cursor-pointer shrink-0"
                          >
                            <Pencil className="w-3 h-3" />
                            <span>Edit</span>
                          </button>
                        )}
                      </div>

                      {isEditingSrc && (
                        <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/80 p-3 space-y-2.5 text-xs">
                          <div>
                            <label className="block text-[11px] font-semibold text-slate-500 dark:text-slate-400 mb-1">
                              Income Source Name
                            </label>
                            <input
                              type="text"
                              value={incEditName}
                              onChange={(e) => setIncEditName(e.target.value)}
                              className="w-full rounded-xl px-3 py-2 bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
                            />
                          </div>
                          <div className="flex items-center justify-between gap-2">
                            <button
                              type="button"
                              disabled={incBusy || !canArchive}
                              onClick={() => handleArchiveIncome(src)}
                              title={canArchive ? 'Archive this unused income source' : 'Income sources with existing entries cannot be archived'}
                              className="inline-flex items-center gap-1 px-2.5 py-1.5 rounded-lg bg-rose-50 dark:bg-rose-950/40 hover:bg-rose-100 dark:hover:bg-rose-900/60 text-rose-600 dark:text-rose-400 font-semibold disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
                            >
                              <Archive className="w-3 h-3" />
                              <span>Archive</span>
                            </button>
                            <div className="flex gap-2">
                              <button
                                type="button"
                                onClick={() => setIncEditId(null)}
                                className="px-3 py-1.5 rounded-lg bg-slate-200 dark:bg-slate-700 hover:bg-slate-300 dark:hover:bg-slate-600 text-slate-700 dark:text-slate-200 font-semibold cursor-pointer"
                              >
                                Cancel
                              </button>
                              <button
                                type="button"
                                disabled={incBusy}
                                onClick={() => handleSaveIncome(src)}
                                className="px-3 py-1.5 rounded-lg bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer disabled:opacity-50"
                              >
                                {incBusy ? 'Saving...' : 'Save'}
                              </button>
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
      </div>

      {/* Edit Account / Direct Balance Reconciliation Modal */}
      <ModalSheet
        open={Boolean(editingAcct)}
        onClose={() => setEditingAcct(null)}
        titleId="edit-account-modal-title"
        maxWidthClass="sm:max-w-md"
      >
        {editingAcct && (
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
                onClick={() => setEditingAcct(null)}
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
                  Current {editingAcct.account_type === 'liability' ? 'Owed Balance' : 'Balance / Quantity'} ({getInstrument(editingAcct.currency)?.unit_label || editingAcct.currency})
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
                disabled={editBusy || editingAcct.balance_minor !== 0 || editingAcct.base_balance_minor !== 0}
                onClick={handleArchiveEdit}
                title={editingAcct.balance_minor === 0 ? 'Archive this unused account' : 'Set balance to 0 and save first to archive'}
                className="inline-flex items-center gap-1.5 px-3 min-h-11 rounded-xl text-xs font-semibold text-rose-700 dark:text-rose-400 bg-rose-50 dark:bg-rose-950/40 hover:bg-rose-100 dark:hover:bg-rose-900/60 disabled:opacity-40 cursor-pointer disabled:cursor-not-allowed"
              >
                <Archive className="w-3.5 h-3.5" />
                <span>Archive</span>
              </button>
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => setEditingAcct(null)}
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

      {/* Customize Wallet & "Pay From" Order Modal */}
      <ModalSheet
        open={showReorder}
        onClose={() => {
          setDragIdx(null);
          setShowReorder(false);
        }}
        titleId="reorder-wallets-modal-title"
        maxWidthClass="sm:max-w-lg"
        panelClassName="flex flex-col max-h-[85vh]"
      >
        <div className="p-5 flex flex-col gap-4 overflow-hidden">
          <div className="flex items-center justify-between gap-2">
            <div>
              <h3 id="reorder-wallets-modal-title" className="text-base font-bold text-slate-900 dark:text-white">Customize Wallet &amp; &quot;Pay From&quot; Order</h3>
              <p className="text-xs text-slate-600 dark:text-slate-400">
                Drag handle or tap arrows to reorder. The top wallet becomes your default &quot;Pay From&quot; option in Quick Entry.
              </p>
            </div>
            <button
              type="button"
              onClick={() => {
                setDragIdx(null);
                setShowReorder(false);
              }}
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
                        {formatMinor(a.account_type === 'liability' ? -a.base_balance_minor : a.base_balance_minor, ccy)}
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
              onClick={() => {
                setDragIdx(null);
                setShowReorder(false);
              }}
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

      {/* Bank Statement PDF & CSV Importer */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2">
              <Upload className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
              <h2 className="text-sm font-bold text-slate-900 dark:text-white">Bank Statement Importer (PDF / CSV)</h2>
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400 mt-0.5">
              Deterministic parsers for BCA CC, BCA Tahapan (+ Pokets &amp; USD Valas), CIMB Payroll, CIMB OCTO Pay, and CSV.
            </p>
          </div>
          <label className="inline-flex items-center gap-2 px-4 py-2.5 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer self-start sm:self-auto">
            <Upload className="w-3.5 h-3.5" />
            <span>{importBusy ? 'Parsing...' : 'Upload PDF or CSV'}</span>
            <input type="file" accept=".pdf,.csv" onChange={handleFileChange} className="hidden" disabled={importBusy} />
          </label>
        </div>

        <label className="inline-flex items-center gap-2 text-xs text-slate-600 dark:text-slate-300 cursor-pointer">
          <input
            type="checkbox"
            checked={useAiFallback}
            onChange={(e) => setUseAiFallback(e.target.checked)}
            className="rounded accent-emerald-600"
          />
          <span>Allow BYOK AI fallback if PDF bank format is unrecognized</span>
        </label>

        {importError && (
          <div className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl">
            {importError}
          </div>
        )}
        {importMsg && (
          <div className="text-xs text-emerald-800 dark:text-emerald-300 bg-emerald-50 dark:bg-emerald-950/50 p-3 rounded-xl">
            {importMsg}
          </div>
        )}

        {/* Preview Table */}
        {previewStmts && previewStmts.length > 0 && (
          <div className="rounded-2xl border border-slate-200 dark:border-slate-700 bg-slate-50 dark:bg-slate-800/50 p-4 space-y-3">
            <div className="flex items-center justify-between gap-2">
              <div className="text-xs font-bold text-slate-900 dark:text-white">
                Preview: {previewStmts.length} statement section(s) ready
              </div>
              <button
                onClick={handleCommitImport}
                disabled={importBusy}
                className="px-4 py-2 rounded-xl bg-slate-900 dark:bg-emerald-700 text-white text-xs font-semibold cursor-pointer disabled:opacity-50"
              >
                {importBusy ? 'Committing...' : 'Commit to Ledger'}
              </button>
            </div>
            <div className="space-y-2">
              {previewStmts.map((st, idx) => {
                const econCount = st.transactions.filter((t) => !t.is_excluded).length;
                const exclCount = st.transactions.filter((t) => t.is_excluded).length;
                const balanced = st.residual_minor === 0;
                return (
                  <div
                    key={idx}
                    className="rounded-xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-3 flex flex-wrap items-center justify-between gap-2 text-xs"
                  >
                    <div>
                      <div className="font-bold text-slate-900 dark:text-white">
                        {st.account} {st.sub_account ? `(${st.sub_account})` : ''} &middot; {st.period}
                      </div>
                      <div className="text-slate-500 dark:text-slate-400 tabular-nums mt-0.5">
                        {econCount} economic &middot; {exclCount} excluded &middot; Closing {formatMinor(st.closing_minor, st.currency)}
                      </div>
                    </div>
                    <span
                      className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full font-bold tabular-nums ${
                        balanced
                          ? 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300'
                          : 'bg-amber-100 text-amber-800 dark:bg-amber-950/70 dark:text-amber-300'
                      }`}
                    >
                      {balanced ? <CheckCircle2 className="w-3.5 h-3.5" /> : <AlertTriangle className="w-3.5 h-3.5" />}
                      Residual: {formatMinor(st.residual_minor, st.currency)}
                    </span>
                  </div>
                );
              })}
            </div>
          </div>
        )}

        {/* Past Imports Audit Log */}
        {importHistory.length > 0 && (
          <div className="pt-2 border-t border-slate-100 dark:border-slate-800">
            <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 mb-2">
              Recent Statement Imports
            </div>
            <div className="space-y-1.5">
              {importHistory.slice(0, 5).map((imp) => (
                <div key={imp.id} className="flex items-center justify-between text-xs py-1">
                  <div className="flex items-center gap-2 min-w-0">
                    <FileText className="w-3.5 h-3.5 text-slate-400 shrink-0" />
                    <span className="truncate font-medium text-slate-700 dark:text-slate-200">
                      {imp.account_label} {imp.sub_account ? `(${imp.sub_account})` : ''} &middot; {imp.period}
                    </span>
                  </div>
                  <span className="text-emerald-600 dark:text-emerald-400 tabular-nums shrink-0 font-semibold">
                    {imp.economic_count} tx &middot; Res {formatMinor(imp.residual_minor, imp.currency)}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}
      </div>

      {/* Shared Family Wallets Management */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-5">
        <div className="flex items-center gap-2">
          <Users className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">Shared Family Wallets</h2>
        </div>

        <div className="grid grid-cols-1 lg:grid-cols-2 gap-4">
          {/* Create Family Wallet */}
          <form onSubmit={handleCreateFamily} className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3">
            <div className="text-xs font-bold text-slate-900 dark:text-white">Create New Family Wallet</div>
            <input
              type="text"
              required
              value={familyName}
              onChange={(e) => setFamilyName(e.target.value)}
              placeholder="e.g. Rumah Tangga Kita"
              className="w-full rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
            <div className="grid grid-cols-2 gap-2">
              <input
                type="text"
                value={familyWeekly}
                onChange={(e) => setFamilyWeekly(e.target.value)}
                placeholder="Weekly cap (1.5jt)"
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
              <input
                type="text"
                value={familyMonthly}
                onChange={(e) => setFamilyMonthly(e.target.value)}
                placeholder="Monthly cap (8jt)"
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
            </div>
            <button type="submit" className="w-full py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
              Create Family Wallet
            </button>
          </form>

          {/* Join via Invite Link / Token */}
          <form onSubmit={handleAcceptInvite} className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3">
            <div className="text-xs font-bold text-slate-900 dark:text-white">Join an Existing Family Wallet</div>
            <input
              type="text"
              value={acceptToken}
              onChange={(e) => setAcceptToken(e.target.value)}
              placeholder="Paste invite link or token"
              className="w-full rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
            <button type="submit" className="w-full py-2 rounded-xl bg-slate-900 dark:bg-slate-700 hover:bg-slate-800 dark:hover:bg-slate-600 text-white text-xs font-semibold cursor-pointer">
              Accept Invite
            </button>
          </form>
        </div>

        {/* Invite Members to Active Family Wallet */}
        {activeLedger.kind === 'family' && activeLedger.role === 'owner' && (
          <form onSubmit={handleGenerateInvite} className="rounded-2xl border border-emerald-200 dark:border-emerald-900 bg-emerald-50/60 dark:bg-emerald-950/30 p-4 space-y-3">
            <div className="text-xs font-bold text-slate-900 dark:text-white">
              Invite Partner / Member to &ldquo;{activeLedger.name}&rdquo;
            </div>
            <div className="flex flex-col sm:flex-row gap-2">
              <input
                type="email"
                value={inviteEmail}
                onChange={(e) => setInviteEmail(e.target.value)}
                placeholder="Optional email lock"
                className="flex-1 rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
              <select
                value={inviteRole}
                onChange={(e) => setInviteRole(e.target.value)}
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                <option value="editor">Editor (Can log &amp; view)</option>
                <option value="viewer">Viewer (Read only)</option>
                <option value="owner">Owner (Full admin)</option>
              </select>
              <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
                Generate Link
              </button>
            </div>
            {generatedInvite && (
              <div className="rounded-xl bg-white dark:bg-slate-900 p-3 border border-slate-200 dark:border-slate-700 flex items-center justify-between gap-2 text-xs">
                <code className="truncate text-emerald-700 dark:text-emerald-400">{generatedInvite.invite_url}</code>
                <button
                  type="button"
                  onClick={() => copyText(generatedInvite.invite_url)}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 font-semibold shrink-0 cursor-pointer"
                >
                  {copiedInvite ? <Check className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                  {copiedInvite ? 'Copied' : 'Copy'}
                </button>
              </div>
            )}
          </form>
        )}

        {/* Active Ledger Members List */}
        {members.length > 0 && (
          <div className="space-y-2">
            <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
              Members of {activeLedger.name}
            </div>
            <div className="flex flex-wrap gap-2">
              {members.map((m) => (
                <div
                  key={m.user_id}
                  className="px-3 py-1.5 rounded-xl bg-slate-100 dark:bg-slate-800 text-xs flex items-center gap-2"
                >
                  <span className="font-semibold text-slate-800 dark:text-slate-100">{m.name}</span>
                  <span className="text-[10px] uppercase px-1.5 py-0.5 rounded bg-white dark:bg-slate-900 text-slate-600 dark:text-slate-300">
                    {m.role}
                  </span>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Personal -> Family Contribution Transfer */}
        {personalLedger && familyLedgers.length > 0 && (
          <form onSubmit={handleTransferToFamily} className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 p-4 space-y-3">
            <div className="text-xs font-bold text-slate-900 dark:text-white">
              Contribute from Personal Ledger to Family Wallet
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-2">
              <select
                value={txFamilyId}
                onChange={(e) => setTxFamilyId(e.target.value)}
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
              >
                {familyLedgers.map((fl) => (
                  <option key={fl.id} value={fl.id}>
                    {fl.name}
                  </option>
                ))}
              </select>
              <input
                type="text"
                value={txAmount}
                onChange={(e) => setTxAmount(e.target.value)}
                placeholder="Amount (e.g. 5jt)"
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums"
              />
              <input
                type="text"
                value={txDesc}
                onChange={(e) => setTxDesc(e.target.value)}
                placeholder="Memo"
                className="rounded-xl px-3 py-2 text-xs bg-white dark:bg-slate-900 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
              />
            </div>
            <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
              Record Dual-Ledger Contribution
            </button>
            {txMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{txMsg}</div>}
          </form>
        )}

        {familyMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{familyMsg}</div>}
      </div>
    </div>
  );
}
