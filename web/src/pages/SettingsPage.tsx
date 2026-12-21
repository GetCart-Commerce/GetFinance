import React, { useEffect, useState } from 'react';
import { Sliders, Sparkles, KeyRound, Trash2, Copy, Check, LogOut, Terminal, Plug } from 'lucide-react';
import { api, type AIConfig, type APIKeyItem, type Ledger, type User } from '../lib/api';
import { parseHumanAmountToMinor } from '../lib/format';

interface SettingsPageProps {
  user: User;
  ledgers: Ledger[];
  activeLedger: Ledger;
  onRefreshAll: () => void;
  onLogout: () => void;
  onOpenConnections?: () => void;
}

export function SettingsPage({ user, ledgers, activeLedger, onRefreshAll, onLogout, onOpenConnections }: SettingsPageProps) {
  // Caps editor
  const [ledgerName, setLedgerName] = useState(activeLedger.name);
  const [weeklyCap, setWeeklyCap] = useState(String(Math.round(activeLedger.weekly_allowance_minor / 100)));
  const [monthlyCap, setMonthlyCap] = useState(String(Math.round(activeLedger.monthly_expense_cap_minor / 100)));
  const [capMsg, setCapMsg] = useState('');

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
      });
      setCapMsg('Ledger caps saved.');
      onRefreshAll();
    } catch (err) {
      setCapMsg(err instanceof Error ? err.message : 'Failed to update ledger');
    }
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

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-2">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Settings &amp; External AI</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Signed in as {user.name} ({user.email})
          </p>
        </div>
        <button
          onClick={onLogout}
          className="inline-flex items-center gap-1.5 px-3.5 py-2 rounded-xl bg-rose-50 dark:bg-rose-950/60 text-rose-700 dark:text-rose-300 text-xs font-semibold hover:opacity-90 cursor-pointer"
        >
          <LogOut className="w-3.5 h-3.5" />
          <span>Sign Out</span>
        </button>
      </div>

      {onOpenConnections && (
        <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
          <div className="space-y-1">
            <div className="flex items-center gap-2">
              <Plug className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
              <h2 className="text-sm font-bold text-slate-900 dark:text-white">External Connections (Gmail)</h2>
            </div>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Connect read-only Gmail IMAP App Password or OAuth2 per ledger for the In-App AI Agent.
            </p>
          </div>
          <button
            type="button"
            onClick={onOpenConnections}
            className="inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold shrink-0 cursor-pointer"
          >
            <Plug className="w-3.5 h-3.5" />
            <span>Manage Connections</span>
          </button>
        </div>
      )}

      {/* Ledger Guardrail Caps */}
      <form
        onSubmit={handleSaveCaps}
        className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4"
      >
        <div className="flex items-center gap-2">
          <Sliders className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">
            Guardrail Caps for &ldquo;{activeLedger.name}&rdquo;
          </h2>
        </div>
        <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 text-xs">
          <div>
            <label htmlFor="settings-ledger-name" className="block text-slate-600 dark:text-slate-400 mb-1">Ledger Name</label>
            <input
              id="settings-ledger-name"
              type="text"
              value={ledgerName}
              onChange={(e) => setLedgerName(e.target.value)}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
          </div>
          <div>
            <label htmlFor="settings-weekly-cap" className="block text-slate-600 dark:text-slate-400 mb-1">Weekly Safe Allowance (IDR)</label>
            <input
              id="settings-weekly-cap"
              type="text"
              value={weeklyCap}
              onChange={(e) => setWeeklyCap(e.target.value)}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
          <div>
            <label htmlFor="settings-monthly-cap" className="block text-slate-600 dark:text-slate-400 mb-1">Monthly Expense Cap (IDR)</label>
            <input
              id="settings-monthly-cap"
              type="text"
              value={monthlyCap}
              onChange={(e) => setMonthlyCap(e.target.value)}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 tabular-nums font-semibold"
            />
          </div>
        </div>
        {activeLedger.role === 'owner' && (
          <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
            Save Guardrail Caps
          </button>
        )}
        {capMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{capMsg}</div>}
      </form>

      {/* Outbound BYOK AI Adapter */}
      <form
        onSubmit={handleSaveAI}
        className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4"
      >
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
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Provider</label>
            <select
              value={aiProvider}
              onChange={(e) => {
                const p = e.target.value as 'openai' | 'gemini' | 'anthropic' | 'ollama';
                setAiProvider(p);
                if (p === 'openai') setAiModel('gpt-4o-mini');
                if (p === 'gemini') setAiModel('gemini-2.5-flash');
                if (p === 'anthropic') setAiModel('claude-3-5-haiku-latest');
                if (p === 'ollama') setAiModel('llama3.2');
              }}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 border border-slate-200 dark:border-slate-700"
            >
              <option value="openai">OpenAI (or OpenAI-compatible)</option>
              <option value="gemini">Google Gemini</option>
              <option value="anthropic">Anthropic Claude</option>
              <option value="ollama">Ollama (Self-Hosted)</option>
            </select>
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Model Name</label>
            <input
              type="text"
              required
              value={aiModel}
              onChange={(e) => setAiModel(e.target.value)}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">API Key {existingAI?.has_api_key ? '(leave blank to keep)' : ''}</label>
            <input
              type="password"
              value={aiKey}
              onChange={(e) => setAiKey(e.target.value)}
              placeholder={aiProvider === 'ollama' ? 'Optional for Ollama' : 'sk-... / AIza...'}
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
          </div>
          <div>
            <label className="block text-slate-500 dark:text-slate-400 mb-1">Custom Base URL (optional)</label>
            <input
              type="url"
              value={aiBaseUrl}
              onChange={(e) => setAiBaseUrl(e.target.value)}
              placeholder="e.g. http://localhost:11434"
              className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
            />
          </div>
        </div>

        <div className="flex gap-2">
          <button type="submit" className="px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold cursor-pointer">
            Save AI Provider
          </button>
          {existingAI && (
            <button
              type="button"
              onClick={handleDeleteAI}
              className="px-4 py-2 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-rose-600 dark:text-rose-400 text-xs font-semibold cursor-pointer"
            >
              Disconnect
            </button>
          )}
        </div>
        {aiMsg && <div className="text-xs text-emerald-700 dark:text-emerald-400">{aiMsg}</div>}
      </form>

      {/* Inbound Scoped API Keys + MCP Server */}
      <div className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4">
        <div className="flex items-center gap-2">
          <KeyRound className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">Inbound External AI &amp; MCP Access</h2>
        </div>
        <p className="text-xs text-slate-500 dark:text-slate-400">
          Connect Claude Desktop, Antigravity, ChatGPT, or custom bots directly to your ledgers via <code className="text-emerald-600 dark:text-emerald-400">/mcp</code> or REST API using scoped Bearer keys.
        </p>

        <form onSubmit={handleCreateKey} className="space-y-3 text-xs">
          <div className="flex flex-col sm:flex-row gap-2.5 items-stretch sm:items-center">
            <input
              type="text"
              value={keyName}
              onChange={(e) => setKeyName(e.target.value)}
              placeholder="Key label (e.g. Claude Desktop)"
              className="flex-1 rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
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
            <button type="submit" className="px-4 py-2.5 rounded-xl bg-slate-900 dark:bg-emerald-700 text-white font-semibold cursor-pointer">
              Generate API Key
            </button>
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
              <button
                type="button"
                onClick={() => copyStr(newlyCreatedKey)}
                className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 text-xs font-semibold shrink-0 cursor-pointer"
              >
                {copiedKey ? <Check className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" /> : <Copy className="w-3.5 h-3.5" />}
                {copiedKey ? 'Copied' : 'Copy'}
              </button>
            </div>
          </div>
        )}

        {keyMsg && <div className="text-xs text-rose-600 dark:text-rose-400">{keyMsg}</div>}

        {keys.length > 0 && (
          <div className="divide-y divide-slate-100 dark:divide-slate-800">
            {keys.map((k) => (
              <div key={k.id} className="py-2.5 flex items-center justify-between gap-2 text-xs">
                <div>
                  <div className="font-semibold text-slate-900 dark:text-white">
                    {k.name}{' '}
                    <code className="ml-1 text-[11px] text-slate-400">{k.key_prefix}...</code>
                  </div>
                  <div className="text-[11px] text-slate-500 dark:text-slate-400">Scopes: {k.scopes.join(', ')}</div>
                </div>
                <button
                  onClick={() => handleRevokeKey(k.id)}
                  className="p-2 rounded-lg text-rose-600 dark:text-rose-400 hover:bg-rose-50 dark:hover:bg-rose-950/60 cursor-pointer"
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
      </div>
    </div>
  );
}
