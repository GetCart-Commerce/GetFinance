import React, { useCallback, useEffect, useState } from 'react';
import {
  Mail,
  FileText,
  HardDrive,
  Plug,
  CheckCircle2,
  AlertTriangle,
  RefreshCw,
  Trash2,
  Plus,
  ShieldCheck,
  Sparkles,
  X,
} from 'lucide-react';
import {
  api,
  type ConnectionItem,
  type ConnectorAuthMethodMeta,
  type ConnectorProviderMeta,
  type Ledger,
} from '../lib/api';
import { connectionStatusTone, formatShortDateTime, partitionCatalog } from '../lib/agentHelpers';
import { ModalSheet } from '../components/ModalSheet';

interface ConnectionsPageProps {
  activeLedger: Ledger;
  onOpenAgent: () => void;
  onNotify: (msg: string) => void;
}

function providerIcon(id: string) {
  switch (id) {
    case 'gmail':
      return Mail;
    case 'google_docs':
      return FileText;
    case 'gdrive':
      return HardDrive;
    default:
      return Plug;
  }
}

export function ConnectionsPage({ activeLedger, onOpenAgent, onNotify }: ConnectionsPageProps) {
  const [catalog, setCatalog] = useState<ConnectorProviderMeta[]>([]);
  const [connections, setConnections] = useState<ConnectionItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState('');
  const [testingId, setTestingId] = useState('');
  const [deletingId, setDeletingId] = useState('');

  // Modal state
  const [modalProvider, setModalProvider] = useState<ConnectorProviderMeta | null>(null);
  const [selectedAuth, setSelectedAuth] = useState<'app_password' | 'oauth2' | 'api_key'>('app_password');
  const [fieldValues, setFieldValues] = useState<Record<string, string>>({});
  const [testOnSave, setTestOnSave] = useState(true);
  const [saving, setSaving] = useState(false);
  const [modalError, setModalError] = useState('');

  const canEdit = activeLedger.role === 'owner' || activeLedger.role === 'editor';

  const loadData = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      const [catRes, connRes] = await Promise.all([
        api.connectorsCatalog(activeLedger.id),
        api.listConnections(activeLedger.id),
      ]);
      setCatalog(catRes.providers || []);
      setConnections(connRes.connections || []);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load connections');
    } finally {
      setLoading(false);
    }
  }, [activeLedger.id]);

  useEffect(() => {
    loadData();
  }, [loadData]);

  const openConnectModal = (prov: ConnectorProviderMeta) => {
    const methods = prov.auth_methods || [];
    const defaultMethod = methods.find((m) => m.recommended && m.available) || methods[0];
    const authType = (defaultMethod?.auth_type || 'app_password') as 'app_password' | 'oauth2' | 'api_key';
    const defaults: Record<string, string> = {};
    for (const f of defaultMethod?.fields || []) {
      defaults[f.key] = f.default || '';
    }
    setModalProvider(prov);
    setSelectedAuth(authType);
    setFieldValues(defaults);
    setTestOnSave(true);
    setModalError('');
  };

  const handleSelectAuthMethod = (m: ConnectorAuthMethodMeta) => {
    setSelectedAuth(m.auth_type);
    const defaults: Record<string, string> = {};
    for (const f of m.fields || []) {
      defaults[f.key] = fieldValues[f.key] || f.default || '';
    }
    setFieldValues(defaults);
    setModalError('');
  };

  const handleConnectSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!modalProvider) return;
    setSaving(true);
    setModalError('');
    try {
      if (selectedAuth === 'oauth2') {
        const res = await api.createConnection(activeLedger.id, {
          provider: modalProvider.id,
          auth_type: 'oauth2',
        });
        if (res.auth_url) {
          window.location.href = res.auth_url;
          return;
        }
        throw new Error('Missing OAuth redirect URL');
      }

      const res = await api.createConnection(activeLedger.id, {
        provider: modalProvider.id,
        auth_type: selectedAuth,
        account_label: (fieldValues.email || '').trim(),
        credentials: fieldValues,
        test_on_save: testOnSave,
      });
      if (res.connection) {
        onNotify(`Connected ${res.connection.account_label}`);
      }
      setModalProvider(null);
      await loadData();
    } catch (err) {
      setModalError(err instanceof Error ? err.message : 'Failed to connect');
    } finally {
      setSaving(false);
    }
  };

  const handleTest = async (conn: ConnectionItem) => {
    setTestingId(conn.id);
    try {
      const res = await api.testConnection(activeLedger.id, conn.id);
      setConnections((prev) => prev.map((c) => (c.id === conn.id ? res.connection : c)));
      onNotify(`${conn.account_label} verified (${res.connection.status}).`);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Connection test failed');
      await loadData();
    } finally {
      setTestingId('');
    }
  };

  const handleDelete = async (conn: ConnectionItem) => {
    setDeletingId(conn.id);
    try {
      await api.deleteConnection(activeLedger.id, conn.id);
      setConnections((prev) => prev.filter((c) => c.id !== conn.id));
      onNotify(`Disconnected ${conn.account_label}`);
    } catch (err) {
      onNotify(err instanceof Error ? err.message : 'Failed to disconnect');
    } finally {
      setDeletingId('');
    }
  };

  const { active, upcoming } = partitionCatalog(catalog);
  const currentMethod = modalProvider?.auth_methods?.find((m) => m.auth_type === selectedAuth);

  return (
    <div className="space-y-6">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-extrabold tracking-tight text-slate-900 dark:text-white">Connections</h1>
          <p className="text-xs text-slate-500 dark:text-slate-400 text-pretty">
            Per-user integrations scoped to &ldquo;{activeLedger.name}&rdquo; with AES-256-GCM encrypted credentials.
          </p>
        </div>
        <button
          onClick={onOpenAgent}
          className="inline-flex items-center justify-center gap-1.5 px-4 py-2 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold shadow-sm transition cursor-pointer"
        >
          <Sparkles className="w-3.5 h-3.5" />
          <span>Open AI Agent</span>
        </button>
      </div>

      {error && (
        <div className="rounded-2xl bg-rose-50 dark:bg-rose-950/60 border border-rose-200 dark:border-rose-800 px-4 py-3 text-xs text-rose-700 dark:text-rose-300">
          {error}
        </div>
      )}

      {/* Connected Services */}
      <section className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <Plug className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <h2 className="text-sm font-bold text-slate-900 dark:text-white">Connected Services</h2>
          </div>
          <span className="text-[11px] font-semibold px-2.5 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300">
            {connections.length} active
          </span>
        </div>

        {loading ? (
          <div className="h-20 rounded-2xl bg-slate-100 dark:bg-slate-800 animate-pulse" />
        ) : connections.length === 0 ? (
          <div className="rounded-2xl bg-slate-50 dark:bg-slate-800/60 border border-dashed border-slate-200 dark:border-slate-700 p-5 text-center space-y-1">
            <div className="text-xs font-semibold text-slate-700 dark:text-slate-200">No integrations connected yet</div>
            <p className="text-xs text-slate-500 dark:text-slate-400">
              Connect Gmail below so the AI Agent can read bank alerts and e-wallet receipts in read-only mode.
            </p>
          </div>
        ) : (
          <div className="space-y-3">
            {connections.map((conn) => {
              const Icon = providerIcon(conn.provider);
              return (
                <div
                  key={conn.id}
                  className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 border border-slate-200 dark:border-slate-700/80 p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
                >
                  <div className="flex items-start gap-3 min-w-0">
                    <div className="w-10 h-10 rounded-xl bg-emerald-100 dark:bg-emerald-950/70 text-emerald-700 dark:text-emerald-300 flex items-center justify-center shrink-0">
                      <Icon className="w-5 h-5" />
                    </div>
                    <div className="min-w-0 space-y-1">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="text-sm font-bold text-slate-900 dark:text-white truncate">
                          {conn.account_label}
                        </span>
                        <span className={`text-[10px] font-bold uppercase px-2 py-0.5 rounded-full ${connectionStatusTone(conn.status)}`}>
                          {conn.status}
                        </span>
                        <span className="text-[10px] font-semibold uppercase px-2 py-0.5 rounded-full bg-slate-200/80 dark:bg-slate-700 text-slate-700 dark:text-slate-200">
                          {conn.auth_type === 'app_password' ? 'IMAP App Password' : conn.auth_type}
                        </span>
                      </div>
                      <div className="text-[11px] text-slate-500 dark:text-slate-400">
                        Last synced: {formatShortDateTime(conn.last_synced_at)}
                      </div>
                      {conn.last_error && (
                        <div className="flex items-center gap-1 text-[11px] text-rose-600 dark:text-rose-400">
                          <AlertTriangle className="w-3.5 h-3.5 shrink-0" />
                          <span className="truncate">{conn.last_error}</span>
                        </div>
                      )}
                    </div>
                  </div>

                  {canEdit && (
                    <div className="flex items-center gap-2 shrink-0">
                      <button
                        onClick={() => handleTest(conn)}
                        disabled={testingId === conn.id}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800 text-xs font-semibold transition cursor-pointer disabled:opacity-60"
                      >
                        <RefreshCw className={`w-3.5 h-3.5 ${testingId === conn.id ? 'animate-spin' : ''}`} />
                        <span>{testingId === conn.id ? 'Testing...' : 'Test'}</span>
                      </button>
                      <button
                        onClick={() => handleDelete(conn)}
                        disabled={deletingId === conn.id}
                        className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-rose-50 dark:bg-rose-950/60 hover:bg-rose-100 dark:hover:bg-rose-950 text-rose-700 dark:text-rose-300 text-xs font-semibold transition cursor-pointer disabled:opacity-60"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                        <span>Disconnect</span>
                      </button>
                    </div>
                  )}
                </div>
              );
            })}
          </div>
        )}
      </section>

      {/* Available Connectors Catalog */}
      <section className="rounded-3xl bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 p-5 space-y-4">
        <div className="flex items-center justify-between gap-2">
          <h2 className="text-sm font-bold text-slate-900 dark:text-white">Available Connectors</h2>
          <span className="inline-flex items-center gap-1 text-[11px] text-emerald-700 dark:text-emerald-400 font-medium">
            <ShieldCheck className="w-3.5 h-3.5" />
            Read-only access by default
          </span>
        </div>

        <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
          {active.map((prov) => {
            const Icon = providerIcon(prov.id);
            return (
              <div
                key={prov.id}
                className="rounded-2xl bg-slate-50 dark:bg-slate-800/70 border border-emerald-500/30 dark:border-emerald-500/30 p-4 flex flex-col justify-between gap-4"
              >
                <div className="space-y-2.5">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex items-center gap-2.5">
                      <div className="w-9 h-9 rounded-xl bg-emerald-100 dark:bg-emerald-950/80 text-emerald-700 dark:text-emerald-300 flex items-center justify-center">
                        <Icon className="w-4 h-4" />
                      </div>
                      <div>
                        <div className="text-sm font-bold text-slate-900 dark:text-white">{prov.display_name}</div>
                        <span className="text-[10px] font-semibold uppercase px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300">
                          Active
                        </span>
                      </div>
                    </div>
                  </div>
                  <p className="text-xs text-slate-600 dark:text-slate-300 leading-relaxed">{prov.description}</p>
                  {prov.capabilities && prov.capabilities.length > 0 && (
                    <ul className="space-y-1 text-[11px] text-slate-500 dark:text-slate-400">
                      {prov.capabilities.map((cap) => (
                        <li key={cap} className="flex items-center gap-1.5">
                          <CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400 shrink-0" />
                          <span>{cap}</span>
                        </li>
                      ))}
                    </ul>
                  )}
                </div>
                {canEdit && (
                  <button
                    onClick={() => openConnectModal(prov)}
                    className="w-full inline-flex items-center justify-center gap-1.5 py-2.5 px-4 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white text-xs font-semibold transition cursor-pointer"
                  >
                    <Plus className="w-3.5 h-3.5" />
                    <span>Connect {prov.display_name}</span>
                  </button>
                )}
              </div>
            );
          })}

          {upcoming.map((prov) => {
            const Icon = providerIcon(prov.id);
            return (
              <div
                key={prov.id}
                className="rounded-2xl bg-slate-50/70 dark:bg-slate-800/40 border border-slate-200 dark:border-slate-800 p-4 flex flex-col justify-between gap-4 opacity-85"
              >
                <div className="space-y-2.5">
                  <div className="flex items-center gap-2.5">
                    <div className="w-9 h-9 rounded-xl bg-slate-200 dark:bg-slate-800 text-slate-600 dark:text-slate-300 flex items-center justify-center">
                      <Icon className="w-4 h-4" />
                    </div>
                    <div>
                      <div className="text-sm font-bold text-slate-900 dark:text-white">{prov.display_name}</div>
                      <span className="text-[10px] font-semibold uppercase px-2 py-0.5 rounded-full bg-slate-200 text-slate-700 dark:bg-slate-800 dark:text-slate-300">
                        Coming Soon
                      </span>
                    </div>
                  </div>
                  <p className="text-xs text-slate-500 dark:text-slate-400 leading-relaxed">{prov.description}</p>
                </div>
                <button
                  disabled
                  className="w-full py-2 px-4 rounded-xl bg-slate-200 dark:bg-slate-800 text-slate-500 dark:text-slate-400 text-xs font-semibold cursor-not-allowed"
                >
                  Upcoming Connector
                </button>
              </div>
            );
          })}
        </div>
      </section>

      {/* Connect Provider Modal */}
      <ModalSheet
        open={Boolean(modalProvider)}
        onClose={() => setModalProvider(null)}
        titleId="connect-provider-modal-title"
        maxWidthClass="sm:max-w-lg"
      >
        {modalProvider && (
          <div className="p-5 space-y-4">
            <div className="flex items-center justify-between gap-2">
              <div>
                <h3 id="connect-provider-modal-title" className="text-base font-bold text-slate-900 dark:text-white">
                  Connect {modalProvider.display_name}
                </h3>
                <p className="text-xs text-slate-600 dark:text-slate-400">
                  Credentials are encrypted with AES-256-GCM before storage.
                </p>
              </div>
              <button
                type="button"
                onClick={() => setModalProvider(null)}
                aria-label="Close modal"
                className="min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
              >
                <X className="w-5 h-5" />
              </button>
            </div>

            {/* Auth Method Switcher */}
            {modalProvider.auth_methods && modalProvider.auth_methods.length > 0 && (
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                {modalProvider.auth_methods.map((m) => {
                  const active = m.auth_type === selectedAuth;
                  return (
                    <button
                      key={m.auth_type}
                      type="button"
                      onClick={() => handleSelectAuthMethod(m)}
                      className={`text-left p-3 rounded-2xl border transition cursor-pointer ${
                        active
                          ? 'bg-emerald-50 dark:bg-emerald-950/50 border-emerald-500 text-emerald-900 dark:text-emerald-200'
                          : 'bg-slate-50 dark:bg-slate-800 border-slate-200 dark:border-slate-700 text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-700/70'
                      }`}
                    >
                      <div className="flex items-center justify-between gap-1">
                        <span className="text-xs font-bold">{m.label}</span>
                        {m.recommended && (
                          <span className="text-[10px] font-bold uppercase px-1.5 py-0.5 rounded bg-emerald-700 text-white">
                            Recommended
                          </span>
                        )}
                      </div>
                      <p className="text-[11px] text-slate-600 dark:text-slate-400 mt-1 leading-snug">{m.description}</p>
                    </button>
                  );
                })}
              </div>
            )}

            <form onSubmit={handleConnectSubmit} className="space-y-3 text-xs">
              {selectedAuth === 'oauth2' ? (
                currentMethod && !currentMethod.available ? (
                  <div className="rounded-2xl bg-amber-50 dark:bg-amber-950/50 border border-amber-200 dark:border-amber-800 p-3.5 text-amber-800 dark:text-amber-300">
                    {currentMethod.unavailable_reason || 'OAuth2 is not configured on this server. Use IMAP App Password instead.'}
                  </div>
                ) : (
                  <div className="rounded-2xl bg-slate-50 dark:bg-slate-800 border border-slate-200 dark:border-slate-700 p-3.5 text-slate-600 dark:text-slate-300">
                    You will be redirected to Google to grant read-only access (<code className="text-emerald-700 dark:text-emerald-400">gmail.readonly</code>).
                  </div>
                )
              ) : (
                <>
                  {(currentMethod?.fields || []).map((f) => {
                    const fieldId = `conn-field-${f.key}`;
                    return (
                      <div key={f.key}>
                        <label htmlFor={fieldId} className="block text-slate-700 dark:text-slate-300 font-medium mb-1">
                          {f.label} {f.required ? '*' : ''}
                        </label>
                        <input
                          id={fieldId}
                          type={f.type === 'password' ? 'password' : f.type === 'email' ? 'email' : 'text'}
                          required={f.required}
                          value={fieldValues[f.key] || ''}
                          onChange={(e) => setFieldValues((prev) => ({ ...prev, [f.key]: e.target.value }))}
                          placeholder={f.placeholder || ''}
                          className="w-full rounded-xl px-3 py-2.5 bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700"
                        />
                        {f.help && <p className="text-[11px] text-slate-600 dark:text-slate-400 mt-1">{f.help}</p>}
                      </div>
                    );
                  })}
                  <label className="inline-flex items-center gap-2 text-slate-700 dark:text-slate-200 cursor-pointer pt-1">
                    <input
                      type="checkbox"
                      checked={testOnSave}
                      onChange={(e) => setTestOnSave(e.target.checked)}
                      className="rounded accent-emerald-700"
                    />
                    <span>Verify read-only IMAP EXAMINE connection on save</span>
                  </label>
                </>
              )}

              {modalError && (
                <div role="alert" className="rounded-xl bg-rose-50 dark:bg-rose-950/60 border border-rose-200 dark:border-rose-800 px-3 py-2 text-rose-700 dark:text-rose-300">
                  {modalError}
                </div>
              )}

              <div className="flex items-center justify-end gap-2 pt-2">
                <button
                  type="button"
                  onClick={() => setModalProvider(null)}
                  className="px-4 min-h-11 rounded-xl bg-slate-100 dark:bg-slate-800 hover:bg-slate-200 dark:hover:bg-slate-700 text-slate-700 dark:text-slate-200 font-semibold cursor-pointer"
                >
                  Cancel
                </button>
                <button
                  type="submit"
                  disabled={saving || (selectedAuth === 'oauth2' && Boolean(currentMethod && !currentMethod.available))}
                  className="px-4 min-h-11 rounded-xl bg-emerald-700 hover:bg-emerald-800 text-white font-semibold cursor-pointer disabled:opacity-50 disabled:cursor-not-allowed"
                >
                  {saving ? 'Connecting...' : selectedAuth === 'oauth2' ? 'Continue with Google' : 'Save & Connect'}
                </button>
              </div>
            </form>
          </div>
        )}
      </ModalSheet>
    </div>
  );
}
