import React, { useEffect, useMemo, useState } from 'react';
import { Sliders, Sparkles, KeyRound, Trash2, Copy, Check, LogOut, Terminal, Plug } from 'lucide-react';
import { api, type Account, type AIConfig, type APIKeyItem, type Ledger, type User } from '../lib/api';
import { parseHumanAmountToMinor } from '../lib/format';
import { Button, Card, Input, Select } from '../components/ui';

interface SettingsPageProps {
  user: User;
  ledgers: Ledger[];
  activeLedger: Ledger;
  accounts: Account[];
  onRefreshAll: () => void;
  onLogout: () => void;
  onOpenConnections?: () => void;
}

export function SettingsPage({ user, ledgers, activeLedger, accounts, onRefreshAll, onLogout, onOpenConnections }: SettingsPageProps) {
  // Caps editor
  const [ledgerName, setLedgerName] = useState(activeLedger.name);
  const [weeklyCap, setWeeklyCap] = useState(String(Math.round(activeLedger.weekly_allowance_minor / 100)));
  const [monthlyCap, setMonthlyCap] = useState(String(Math.round(activeLedger.monthly_expense_cap_minor / 100)));
  const [selectedWeeklyCatIds, setSelectedWeeklyCatIds] = useState<string[]>([]);
  const [capMsg, setCapMsg] = useState('');

  const expenseCategories = useMemo(
    () =>
      accounts
        .filter((a) => a.account_type === 'expense' && a.subtype !== 'family_transfer' && !a.is_archived)
        .sort((a, b) => a.name.localeCompare(b.name)),
    [accounts],
  );

  // Outbound BYOK AI
  const [aiProvider, setAiProvider] = useState<'openai' | 'gemini' | 'anthropic' | 'ollama'>('openai');
  const [aiModel, setAiModel] = useState('gpt-4o-mini');
  const [aiBaseUrl, setAiBaseUrl] = useState('');
  const [aiKey, setAiKey] = useState('');
  const [existingAI, setExistingAI] = useState<AIConfig | null>(null);
  const [aiMsg, setAiMsg] = useState('');

  // Inbound API Keys & MCP
  const [keys, setKeys] = useState<APIKeyItem[]>([]);
  const [keyName, setKeyName] = useState('Claude / External AI');
  const [allowWrite, setAllowWrite] = useState(false);
  const [selectedKeyLedgerIds, setSelectedKeyLedgerIds] = useState<string[]>(() => ledgers.map((l) => l.id));
  const [newlyCreatedKey, setNewlyCreatedKey] = useState('');
  const [copiedKey, setCopiedKey] = useState(false);
  const [keyMsg, setKeyMsg] = useState('');

  useEffect(() => {
    setSelectedKeyLedgerIds((prev) => {
      const valid = prev.filter((id) => ledgers.some((l) => l.id === id));
      return valid.length > 0 ? valid : ledgers.map((l) => l.id);
    });
  }, [ledgers]);

  useEffect(() => {
    setLedgerName(activeLedger.name);
    setWeeklyCap(String(Math.round(activeLedger.weekly_allowance_minor / 100)));
    setMonthlyCap(String(Math.round(activeLedger.monthly_expense_cap_minor / 100)));
  }, [activeLedger]);

  useEffect(() => {
    setSelectedWeeklyCatIds(
      expenseCategories
        .filter((c) => c.include_in_weekly_allowance !== false)
        .map((c) => c.id),
    );
  }, [expenseCategories]);

  useEffect(() => {
    api
      .getAIConfig()
      .then((res) => {
        if (res.config) {
          setExistingAI(res.config);
          setAiProvider(res.config.provider);
          setAiModel(res.config.model);
          setAiBaseUrl(res.config.base_url || '');
        }
      })
      .catch(() => {});
    api.listAPIKeys().then((res) => setKeys(res.api_keys || [])).catch(() => {});
  }, []);

  const handleSaveCaps = async (e: React.FormEvent) => {
    e.preventDefault();
    setCapMsg('');
    try {
      await api.updateLedger(activeLedger.id, {
        name: ledgerName.trim(),
        weekly_allowance_minor: parseHumanAmountToMinor(weeklyCap),
        monthly_expense_cap_minor: parseHumanAmountToMinor(monthlyCap),
        weekly_category_ids: expenseCategories.length > 0 ? selectedWeeklyCatIds : undefined,
      });
      setCapMsg('Ledger caps saved.');
      onRefreshAll();
    } catch (err) {
      setCapMsg(err instanceof Error ? err.message : 'Failed to update ledger');
    }
  };

  const toggleWeeklyCategory = (id: string) => {
    setSelectedWeeklyCatIds((prev) =>
      prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id],
    );
  };

  const handleSaveAI = async (e: React.FormEvent) => {
    e.preventDefault();
    setAiMsg('');
    try {
      const res = await api.saveAIConfig({
        provider: aiProvider,
        model: aiModel.trim(),
        base_url: aiBaseUrl.trim(),
        api_key: aiKey.trim(),
      });
      setExistingAI(res.config);
      setAiKey('');
      setAiMsg('BYOK AI provider encrypted and saved.');
    } catch (err) {
      setAiMsg(err instanceof Error ? err.message : 'Failed to save AI config');
    }
  };

  const handleDeleteAI = async () => {
    await api.deleteAIConfig();
    setExistingAI(null);
    setAiMsg('BYOK AI provider disconnected.');
  };

  const handleCreateKey = async (e: React.FormEvent) => {
    e.preventDefault();
    setKeyMsg('');
    if (selectedKeyLedgerIds.length === 0) {
      setKeyMsg('Select at least one ledger for this API key.');
      return;
    }
    try {
      const scopes = allowWrite ? ['read', 'write'] : ['read'];
      const res = await api.createAPIKey({
        name: keyName.trim() || 'External AI',
        scopes,
        allowed_ledger_ids: selectedKeyLedgerIds,
      });
      setNewlyCreatedKey(res.api_key);
      const list = await api.listAPIKeys();
      setKeys(list.api_keys || []);
    } catch (err) {
      setKeyMsg(err instanceof Error ? err.message : 'Failed to generate API key');
    }
  };

  const handleRevokeKey = async (id: string) => {
    await api.revokeAPIKey(id);
    setKeys((prev) => prev.filter((k) => k.id !== id));
  };

  const mcpSnippet = JSON.stringify(
    {
      mcpServers: {
        getfinance: {
          url: `${window.location.origin}/mcp`,
          headers: {
            Authorization: `Bearer ${newlyCreatedKey || 'gf_live_YOUR_API_KEY'}`,
          },
        },
      },
    },
    null,
    2,
  );

  const copyStr = (s: string) => {
    navigator.clipboard.writeText(s).catch(() => {});
    setCopiedKey(true);
    setTimeout(() => setCopiedKey(false), 1800);
  };

  const isCapError = capMsg !== '' && capMsg !== 'Ledger caps saved.';
  const isAiError =
    aiMsg !== '' &&
    aiMsg !== 'BYOK AI provider encrypted and saved.' &&
    aiMsg !== 'BYOK AI provider disconnected.';

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Settings &amp; External AI</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Signed in as {user.name} ({user.email})
          </p>
        </div>
        <Button variant="danger" size="sm" onClick={onLogout}>
          <LogOut className="w-3.5 h-3.5" />
          <span>Sign Out</span>
        </Button>
      </div>

      {onOpenConnections && (
        <Card className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <Plug className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
              <h2 className="text-sm font-bold text-slate-900 dark:text-white">External Connections (Gmail)</h2>
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Connect read-only Gmail IMAP App Password or OAuth2 per ledger for the In-App AI Agent.
            </p>
          </div>
          <Button variant="primary" size="sm" onClick={onOpenConnections} className="shrink-0">
            <Plug className="w-3.5 h-3.5" />
            <span>Manage Connections</span>
          </Button>
        </Card>
      )}

      {/* Ledger Guardrail Caps */}
      <Card as="form" onSubmit={handleSaveCaps} className="space-y-4">
        <div className="flex items-center gap-2">
          <Sliders className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">
            Guardrail Caps for &ldquo;{activeLedger.name}&rdquo;
          </h2>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
          <div>
            <label htmlFor="settings-ledger-name" className="block text-muted mb-1">Ledger Name</label>
            <Input
              id="settings-ledger-name"
              type="text"
              value={ledgerName}
              onChange={(e) => setLedgerName(e.target.value)}
            />
          </div>
          <div>
            <label htmlFor="settings-weekly-cap" className="block text-muted mb-1">Weekly Safe Allowance (IDR)</label>
            <Input
              id="settings-weekly-cap"
              type="text"
              value={weeklyCap}
              onChange={(e) => setWeeklyCap(e.target.value)}
              className="tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="settings-monthly-cap" className="block text-muted mb-1">Monthly Expense Cap (IDR)</label>
            <Input
              id="settings-monthly-cap"
              type="text"
              value={monthlyCap}
              onChange={(e) => setMonthlyCap(e.target.value)}
              className="tabular-nums font-semibold"
            />
          </div>
        </div>

        {expenseCategories.length > 0 && (
          <div className="space-y-2 pt-1 border-t border-slate-100 dark:border-slate-800">
            <div className="flex items-center justify-between gap-2">
              <div>
                <div className="text-xs font-semibold text-slate-800 dark:text-slate-200">
                  Categories Counted in Weekly Allowance ({selectedWeeklyCatIds.length} of {expenseCategories.length})
                </div>
                <p className="text-[11px] text-slate-500 dark:text-slate-400">
                  Unchecked categories (e.g. bills, family support, subscriptions) only count toward your Monthly Expense Cap.
                </p>
              </div>
              {activeLedger.role === 'owner' && (
                <button
                  type="button"
                  onClick={() =>
                    setSelectedWeeklyCatIds(
                      selectedWeeklyCatIds.length === expenseCategories.length
                        ? []
                        : expenseCategories.map((c) => c.id),
                    )
                  }
                  className="text-[11px] font-semibold text-emerald-600 dark:text-emerald-400 hover:underline shrink-0 cursor-pointer"
                >
                  {selectedWeeklyCatIds.length === expenseCategories.length ? 'Unselect all' : 'Select all'}
                </button>
              )}
            </div>
            <div className="flex flex-wrap gap-2">
              {expenseCategories.map((cat) => {
                const included = selectedWeeklyCatIds.includes(cat.id);
                return (
                  <button
                    key={cat.id}
                    type="button"
                    disabled={activeLedger.role !== 'owner'}
                    aria-pressed={included}
                    onClick={() => toggleWeeklyCategory(cat.id)}
                    className={`inline-flex items-center gap-1.5 px-3 py-1.5 rounded-full text-xs font-semibold border transition cursor-pointer disabled:cursor-default ${
                      included
                        ? 'bg-emerald-50 dark:bg-emerald-950/60 border-emerald-300 dark:border-emerald-700 text-emerald-800 dark:text-emerald-200'
                        : 'bg-slate-50 dark:bg-slate-800/70 border-slate-200 dark:border-slate-700 text-slate-500 dark:text-slate-400'
                    }`}
                  >
                    {included && <Check className="w-3 h-3 text-emerald-600 dark:text-emerald-400" />}
                    <span>{cat.name}</span>
                  </button>
                );
              })}
            </div>
          </div>
        )}

        {activeLedger.role === 'owner' && (
          <Button type="submit" variant="primary" size="sm">
            Save Guardrail Caps
          </Button>
        )}
        {capMsg && (
          <div
            role={isCapError ? 'alert' : 'status'}
            className={`text-xs ${isCapError ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-700 dark:text-emerald-400'}`}
          >
            {capMsg}
          </div>
        )}
      </Card>

      {/* Outbound BYOK AI Adapter */}
      <Card as="form" onSubmit={handleSaveAI} className="space-y-4">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Sparkles className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Outbound BYOK AI Model</h2>
          </div>
          {existingAI && (
            <span className="text-[11px] font-semibold px-2.5 py-0.5 rounded-full bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300">
              Connected: {existingAI.provider} / {existingAI.model}
            </span>
          )}
        </div>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          Bring your own OpenAI, Gemini, Anthropic, or local Ollama model for natural-text Quick Entry, AI-enriched Affordability advice, and fallback statement parsing. Keys are encrypted at rest with AES-256-GCM.
        </p>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3 text-xs">
          <div>
            <label htmlFor="settings-ai-provider" className="block text-muted mb-1">Provider</label>
            <Select
              id="settings-ai-provider"
              value={aiProvider}
              onChange={(e) => {
                const p = e.target.value as 'openai' | 'gemini' | 'anthropic' | 'ollama';
                setAiProvider(p);
                if (p === 'openai') setAiModel('gpt-4o-mini');
                if (p === 'gemini') setAiModel('gemini-2.5-flash');
                if (p === 'anthropic') setAiModel('claude-3-5-haiku-latest');
                if (p === 'ollama') setAiModel('llama3.2');
              }}
            >
              <option value="openai">OpenAI (or OpenAI-compatible)</option>
              <option value="gemini">Google Gemini</option>
              <option value="anthropic">Anthropic Claude</option>
              <option value="ollama">Ollama (Self-Hosted)</option>
            </Select>
          </div>
          <div>
            <label htmlFor="settings-ai-model" className="block text-muted mb-1">Model Name</label>
            <Input
              id="settings-ai-model"
              type="text"
              required
              value={aiModel}
              onChange={(e) => setAiModel(e.target.value)}
            />
          </div>
          <div>
            <label htmlFor="settings-ai-key" className="block text-muted mb-1">
              API Key {existingAI?.has_api_key ? '(leave blank to keep)' : ''}
            </label>
            <Input
              id="settings-ai-key"
              type="password"
              value={aiKey}
              onChange={(e) => setAiKey(e.target.value)}
              placeholder={aiProvider === 'ollama' ? 'Optional for Ollama' : 'sk-... / AIza...'}
            />
          </div>
          <div>
            <label htmlFor="settings-ai-base-url" className="block text-muted mb-1">Custom Base URL (optional)</label>
            <Input
              id="settings-ai-base-url"
              type="url"
              value={aiBaseUrl}
              onChange={(e) => setAiBaseUrl(e.target.value)}
              placeholder="e.g. http://localhost:11434"
            />
          </div>
        </div>

        <div className="flex gap-2">
          <Button type="submit" variant="primary" size="sm">
            Save AI Provider
          </Button>
          {existingAI && (
            <Button type="button" variant="neutral" size="sm" onClick={handleDeleteAI} className="text-rose-600 dark:text-rose-400">
              Disconnect
            </Button>
          )}
        </div>
        {aiMsg && (
          <div
            role={isAiError ? 'alert' : 'status'}
            className={`text-xs ${isAiError ? 'text-rose-600 dark:text-rose-400' : 'text-emerald-700 dark:text-emerald-400'}`}
          >
            {aiMsg}
          </div>
        )}
      </Card>

      {/* Inbound Scoped API Keys + MCP Server */}
      <Card className="space-y-4">
        <div className="flex items-center gap-2">
          <KeyRound className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">Inbound External AI &amp; MCP Access</h2>
        </div>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          Connect Claude Desktop, Antigravity, ChatGPT, or custom bots directly to your ledgers via <code className="text-emerald-600 dark:text-emerald-400">/mcp</code> or REST API using scoped Bearer keys.
        </p>

        <form onSubmit={handleCreateKey} className="space-y-3 text-xs">
          <div className="flex flex-col sm:flex-row gap-2.5 items-stretch sm:items-center">
            <Input
              type="text"
              aria-label="API key label"
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              placeholder="Key label (e.g. Claude Desktop)"
              className="sm:w-auto flex-1"
            />
            <label className="inline-flex items-center gap-1.5 px-2 text-slate-700 dark:text-slate-200 cursor-pointer">
              <input
                type="checkbox"
                checked={allowWrite}
                onChange={(e) => setAllowWrite(e.target.checked)}
                className="rounded accent-emerald-600"
              />
              <span>Allow write (log_expense)</span>
            </label>
            <Button type="submit" variant="secondary" size="sm">
              Generate API Key
            </Button>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-[11px] font-semibold text-slate-500 dark:text-slate-400">Allowed Ledgers:</span>
            {ledgers.map((l) => {
              const checked = selectedKeyLedgerIds.includes(l.id);
              return (
                <label
                  key={l.id}
                  className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 text-slate-700 dark:text-slate-200 cursor-pointer"
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() =>
                      setSelectedKeyLedgerIds((prev) =>
                        checked ? prev.filter((id) => id !== l.id) : [...prev, l.id],
                      )
                    }
                    className="rounded accent-emerald-600"
                  />
                  <span>{l.name}</span>
                </label>
              );
            })}
          </div>
        </form>

        {newlyCreatedKey && (
          <div className="rounded-2xl bg-emerald-50 dark:bg-emerald-950/50 border border-emerald-200 dark:border-emerald-800 p-3.5 space-y-2">
            <div className="text-xs font-bold text-emerald-800 dark:text-emerald-300">
              Copy this key now. It will not be shown again:
            </div>
            <div className="flex items-center justify-between gap-2 bg-white dark:bg-slate-900 p-2.5 rounded-xl border border-emerald-200 dark:border-emerald-800">
              <code className="text-xs break-all text-slate-900 dark:text-emerald-300">{newlyCreatedKey}</code>
              <Button
                type="button"
                variant="neutral"
                size="sm"
                onClick={() => copyStr(newlyCreatedKey)}
                className="shrink-0 min-h-10 sm:min-h-9 px-3"
              >
                {copiedKey ? <Check className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                {copiedKey ? 'Copied' : 'Copy'}
              </Button>
            </div>
          </div>
        )}

        {keyMsg && (
          <div role="alert" className="text-xs text-rose-600 dark:text-rose-400">
            {keyMsg}
          </div>
        )}

        {keys.length > 0 && (
          <div className="divide-y divide-slate-100 dark:divide-slate-800">
            {keys.map((k) => (
              <div key={k.id} className="py-2.5 flex items-center justify-between gap-2 text-xs">
                <div>
                  <div className="font-semibold text-slate-900 dark:text-white">
                    {k.name}{' '}
                    <code className="ml-1 text-[11px] text-muted">{k.key_prefix}...</code>
                  </div>
                  <div className="text-[11px] text-slate-500 dark:text-slate-400">Scopes: {k.scopes.join(', ')}</div>
                </div>
                <button
                  type="button"
                  onClick={() => handleRevokeKey(k.id)}
                  className="min-h-11 min-w-11 flex items-center justify-center rounded-lg text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/60 cursor-pointer"
                  aria-label="Revoke API key"
                >
                  <Trash2 className="w-4 h-4" />
                </button>
              </div>
            ))}
          </div>
        )}

        {/* MCP Client Config Snippet */}
        <div className="rounded-2xl bg-slate-950 text-slate-200 p-4 space-y-2">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span className="flex items-center gap-1.5 font-semibold text-slate-200">
              <Terminal className="w-3.5 h-3.5 text-emerald-400" />
              MCP Client Configuration
            </span>
            <button
              type="button"
              onClick={() => copyStr(mcpSnippet)}
              className="text-emerald-400 hover:underline font-semibold cursor-pointer"
            >
              Copy JSON
            </button>
          </div>
          <pre className="text-[11px] overflow-x-auto leading-relaxed">{mcpSnippet}</pre>
        </div>
      </Card>
    </div>
  );
}
