import React, { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import {
  api,
  ApiError,
  type Account,
  type GoalsOverview,
  type JournalEntry,
  type Ledger,
  type LedgerSummary,
  type User,
} from './lib/api';
import { currentMonthISO, setInstruments } from './lib/format';
import { clearOfflineStorage, flushOutbox, listOutbox, loadReadCache, saveReadCache } from './lib/offline';
import { Layout, type TabKey } from './components/Layout';
import { AuthPage } from './pages/AuthPage';
import { HomePage } from './pages/HomePage';

// Lazy-load secondary tabs and bottom sheets so initial JS bundle stays small and parses fast on mobile
const ActivityPage = lazy(() => import('./pages/ActivityPage').then((m) => ({ default: m.ActivityPage })));
const GoalsPage = lazy(() => import('./pages/GoalsPage').then((m) => ({ default: m.GoalsPage })));
const WalletsPage = lazy(() => import('./pages/WalletsPage').then((m) => ({ default: m.WalletsPage })));
const AgentPage = lazy(() => import('./pages/AgentPage').then((m) => ({ default: m.AgentPage })));
const ConnectionsPage = lazy(() => import('./pages/ConnectionsPage').then((m) => ({ default: m.ConnectionsPage })));
const SettingsPage = lazy(() => import('./pages/SettingsPage').then((m) => ({ default: m.SettingsPage })));
const QuickAddSheet = lazy(() => import('./components/QuickAddSheet').then((m) => ({ default: m.QuickAddSheet })));
const AffordabilitySheet = lazy(() => import('./components/AffordabilitySheet').then((m) => ({ default: m.AffordabilitySheet })));

const TabFallback = (
  <div className="space-y-4 animate-pulse">
    <div className="h-28 rounded-3xl bg-slate-200 dark:bg-slate-800" />
    <div className="h-44 rounded-3xl bg-slate-200 dark:bg-slate-800" />
  </div>
);

export function App() {
  // Zero-wait boot: first-time/logged-out users see AuthPage on frame 1 instead of blocking on a spinner
  const [booting, setBooting] = useState<boolean>(() => localStorage.getItem('gf_has_session') === '1');
  const [user, setUser] = useState<User | null>(null);
  const [ledgers, setLedgers] = useState<Ledger[]>([]);
  const [activeLedgerId, setActiveLedgerId] = useState<string>('');
  const [activeTab, setActiveTab] = useState<TabKey>(() => {
    const t = new URLSearchParams(window.location.search).get('tab');
    if (t === 'connections' || t === 'agent' || t === 'settings' || t === 'activity' || t === 'goals' || t === 'wallets') {
      return t;
    }
    return 'home';
  });
  const [month, setMonth] = useState<string>(currentMonthISO());

  const [summary, setSummary] = useState<LedgerSummary | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [entries, setEntries] = useState<JournalEntry[]>([]);
  const [goalsOverview, setGoalsOverview] = useState<GoalsOverview | null>(null);
  const [loadError, setLoadError] = useState<string>('');

  const [actionFilter, setActionFilter] = useState('');
  const [searchQuery, setSearchQuery] = useState('');
  const [accountFilter, setAccountFilter] = useState('');
  const [goalFilter, setGoalFilter] = useState('');

  const [quickAddOpen, setQuickAddOpen] = useState(false);
  const [editingEntry, setEditingEntry] = useState<JournalEntry | null>(null);
  const [affordabilityOpen, setAffordabilityOpen] = useState(false);

  const [isOnline, setIsOnline] = useState<boolean>(navigator.onLine);
  const [pendingOutboxCount, setPendingOutboxCount] = useState<number>(0);
  const [toast, setToast] = useState<string>('');
  const [pendingInvite, setPendingInvite] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('invite');
  });

  const skipInitialLedgerFetch = useRef(false);

  const [dark, setDark] = useState<boolean>(() => {
    const saved = localStorage.getItem('gf_theme');
    if (saved === 'dark') return true;
    if (saved === 'light') return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('gf_theme', dark ? 'dark' : 'light');
    const color = dark ? '#090a0c' : '#f8fafc';
    document.querySelectorAll('meta[name="theme-color"]').forEach((el) => {
      el.setAttribute('content', color);
    });
  }, [dark]);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    setTimeout(() => {
      setToast((prev) => (prev === msg ? '' : prev));
    }, 3200);
  }, []);

  const refreshOutboxCount = useCallback(async () => {
    try {
      const items = await listOutbox();
      setPendingOutboxCount(items.length);
    } catch {
      // ignore IndexedDB errors in restricted environments
    }
  }, []);

  const loadSession = useCallback(async () => {
    const savedLedger = localStorage.getItem('gf_active_ledger') || undefined;
    const initMonth = currentMonthISO();

    // Hydrate instantly from IndexedDB read cache if available (non-blocking if absent)
    const cached = await loadReadCache<{ user: User; ledgers: Ledger[] }>('me').catch(() => null);
    if (cached) {
      setUser(cached.user);
      setLedgers(cached.ledgers);
      if (cached.ledgers.length > 0) {
        const valid = cached.ledgers.find((l) => l.id === savedLedger) || cached.ledgers[0];
        setActiveLedgerId(valid.id);
      }
      setBooting(false);
    }

    if (!navigator.onLine) {
      setBooting(false);
      return;
    }

    try {
      // Single-RTT bootstrap: returns user, ledgers, active summary (with accounts), and recent entries together
      const me = await api.me({ includeHome: true, month: initMonth, ledgerId: savedLedger });
      setUser(me.user);
      setLedgers(me.ledgers);
      localStorage.setItem('gf_has_session', '1');
      let chosenId = '';
      if (me.ledgers.length > 0) {
        const valid = me.ledgers.find((l) => l.id === savedLedger) || me.ledgers[0];
        chosenId = valid.id;
        setActiveLedgerId(valid.id);
      }
      if (me.summary) {
        skipInitialLedgerFetch.current = true;
        setSummary(me.summary);
        setAccounts(me.summary.accounts || []);
        if (me.entries) setEntries(me.entries);
        if (chosenId) {
          saveReadCache(`ledger:${chosenId}:${initMonth}`, {
            summary: me.summary,
            accounts: me.summary.accounts || [],
            entries: me.entries || [],
          }).catch(() => {});
        }
      }
      saveReadCache('me', { user: me.user, ledgers: me.ledgers }).catch(() => {});
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        localStorage.removeItem('gf_has_session');
        setUser(null);
      } else if (!cached) {
        setUser(null);
      }
    } finally {
      setBooting(false);
    }
  }, []);

  useEffect(() => {
    loadSession();
    refreshOutboxCount();
  }, [loadSession, refreshOutboxCount]);

  // Auto-accept invite link or show connected toast once authenticated
  useEffect(() => {
    if (!user) return;
    const params = new URLSearchParams(window.location.search);
    const connectedProvider = params.get('connected');
    if (connectedProvider) {
      window.history.replaceState({}, '', window.location.pathname);
      showToast(`Connected ${connectedProvider} successfully.`);
    }
    if (!pendingInvite) return;
    const tok = pendingInvite;
    setPendingInvite(null);
    window.history.replaceState({}, '', window.location.pathname);
    api
      .acceptInvite(tok)
      .then((joined) => {
        showToast(`Joined Family Wallet "${joined.name}"`);
        loadSession().then(() => setActiveLedgerId(joined.id));
      })
      .catch((err) => {
        showToast(err instanceof Error ? err.message : 'Invite could not be accepted');
      });
  }, [user, pendingInvite, loadSession, showToast]);

  const activeLedger = ledgers.find((l) => l.id === activeLedgerId) || ledgers[0] || null;

  const loadLedgerData = useCallback(async () => {
    if (!activeLedger) return;
    if (skipInitialLedgerFetch.current && !actionFilter && !searchQuery && !accountFilter) {
      skipInitialLedgerFetch.current = false;
      return;
    }
    const lid = activeLedger.id;
    const cacheKey = `ledger:${lid}:${month}`;
    setLoadError('');

    const cached = await loadReadCache<{
      summary: LedgerSummary;
      accounts: Account[];
      entries: JournalEntry[];
    }>(cacheKey).catch(() => null);

    if (cached) {
      setSummary(cached.summary);
      setAccounts(cached.accounts);
      if (!actionFilter && !searchQuery && !accountFilter && !goalFilter) setEntries(cached.entries);
    }

    if (!navigator.onLine) return;

    // summary already contains accounts, cutting redundant API calls in half
    const [sumR, entriesR] = await Promise.allSettled([
      api.getSummary(lid, month),
      api.listEntries(lid, {
        month: goalFilter ? undefined : month,
        action: actionFilter || undefined,
        q: searchQuery || undefined,
        account_id: accountFilter || undefined,
        goal_id: goalFilter || undefined,
      }),
    ]);

    if (sumR.status === 'fulfilled') {
      setSummary(sumR.value);
      setAccounts(sumR.value.accounts || []);
    } else {
      const err = sumR.reason;
      if (err instanceof ApiError && err.status === 401) {
        localStorage.removeItem('gf_has_session');
        setUser(null);
        setSummary(null);
        showToast('Session expired. Please sign in again.');
        return;
      }
      if (!cached) {
        setLoadError(err instanceof Error ? err.message : 'Failed to load ledger summary.');
      }
    }

    if (entriesR.status === 'fulfilled') setEntries(entriesR.value.entries || []);

    if (!actionFilter && !searchQuery && !accountFilter && !goalFilter && sumR.status === 'fulfilled' && entriesR.status === 'fulfilled') {
      saveReadCache(cacheKey, {
        summary: sumR.value,
        accounts: sumR.value.accounts || [],
        entries: entriesR.value.entries || [],
      }).catch(() => {});
    }
  }, [activeLedger, month, actionFilter, searchQuery, accountFilter, goalFilter, showToast]);

  useEffect(() => {
    loadLedgerData();
  }, [loadLedgerData]);

  useEffect(() => {
    if (!activeLedger || !navigator.onLine) return;
    api.instruments(activeLedger.id).then((r) => setInstruments(r.instruments || [])).catch(() => {});
  }, [activeLedger]);

  // Fetch Goals & KPR Stress Test whenever activeLedger changes so QuickAdd and Activity have goals ready
  const loadGoals = useCallback(async () => {
    if (!activeLedger) return;
    const gKey = `goals:${activeLedger.id}`;
    const cached = await loadReadCache<GoalsOverview>(gKey).catch(() => null);
    if (cached) setGoalsOverview(cached);
    if (!navigator.onLine) return;
    try {
      const g = await api.getGoals(activeLedger.id);
      setGoalsOverview(g);
      saveReadCache(gKey, g).catch(() => {});
    } catch {
      // keep cached goals if offline
    }
  }, [activeLedger]);

  useEffect(() => {
    if (activeLedger) {
      loadGoals();
    }
  }, [activeLedger, loadGoals]);

  const handleFlushOutbox = useCallback(async () => {
    if (!navigator.onLine) {
      showToast('Still offline. Queued entries will sync when back online.');
      return;
    }
    const res = await flushOutbox((lid, payload) => api.recordAction(lid, payload));
    await refreshOutboxCount();
    if (res.synced > 0) {
      showToast(`Synced ${res.synced} offline entr${res.synced === 1 ? 'y' : 'ies'}.`);
      loadLedgerData();
    }
  }, [refreshOutboxCount, showToast, loadLedgerData]);

  useEffect(() => {
    const onOnline = () => {
      setIsOnline(true);
      handleFlushOutbox();
    };
    const onOffline = () => setIsOnline(false);
    window.addEventListener('online', onOnline);
    window.addEventListener('offline', onOffline);
    return () => {
      window.removeEventListener('online', onOnline);
      window.removeEventListener('offline', onOffline);
    };
  }, [handleFlushOutbox]);

  const handleSelectLedger = (id: string) => {
    setActiveLedgerId(id);
    setAccountFilter('');
    setGoalsOverview(null);
    localStorage.setItem('gf_active_ledger', id);
  };

  const handleRefreshAll = async () => {
    await loadSession();
    await loadLedgerData();
    if (activeTab === 'goals') await loadGoals();
  };

  const handleLogout = async () => {
    await api.logout().catch(() => {});
    await clearOfflineStorage().catch(() => {});
    localStorage.removeItem('gf_active_ledger');
    localStorage.removeItem('gf_has_session');
    setUser(null);
    setLedgers([]);
    setSummary(null);
    setAccounts([]);
    setEntries([]);
    setGoalsOverview(null);
    setActiveLedgerId('');
    setAccountFilter('');
    setPendingOutboxCount(0);
  };

  if (booting) {
    return (
      <div className="min-h-screen bg-slate-50 dark:bg-slate-950 flex items-center justify-center">
        <div className="flex flex-col items-center gap-3">
          <img src="/icon.svg" alt="GetFinance" className="w-12 h-12 rounded-2xl animate-pulse" />
          <div className="text-xs font-semibold text-muted">Loading GetFinance...</div>
        </div>
      </div>
    );
  }

  if (!user || !activeLedger) {
    return (
      <AuthPage
        pendingInviteToken={pendingInvite}
        onAuthenticated={(u, ls) => {
          localStorage.setItem('gf_has_session', '1');
          setUser(u);
          setLedgers(ls);
          saveReadCache('me', { user: u, ledgers: ls }).catch(() => {});
          if (ls.length > 0) {
            setActiveLedgerId(ls[0].id);
            localStorage.setItem('gf_active_ledger', ls[0].id);
          }
        }}
      />
    );
  }

  return (
    <>
      <Layout
        user={user}
        ledgers={ledgers}
        activeLedger={activeLedger}
        onSelectLedger={handleSelectLedger}
        activeTab={activeTab}
        onSelectTab={setActiveTab}
        onOpenQuickAdd={() => setQuickAddOpen(true)}
        onOpenAffordability={() => setAffordabilityOpen(true)}
        isOnline={isOnline}
        pendingOutboxCount={pendingOutboxCount}
        onFlushOutbox={handleFlushOutbox}
        dark={dark}
        onToggleDark={() => setDark((v) => !v)}
      >
        {activeTab === 'home' && (
          <HomePage
            summary={summary}
            recentEntries={entries}
            month={month}
            loadError={loadError}
            onRetry={loadLedgerData}
            onRefreshAll={handleRefreshAll}
            onChangeMonth={setMonth}
            onOpenAffordability={() => setAffordabilityOpen(true)}
            onOpenQuickAdd={() => setQuickAddOpen(true)}
            onGoActivity={() => setActiveTab('activity')}
            onGoWallets={() => setActiveTab('wallets')}
          />
        )}

        {activeTab === 'activity' && (
          <Suspense fallback={TabFallback}>
            <ActivityPage
              ledger={activeLedger}
              accounts={accounts}
              goals={goalsOverview?.goals || []}
              entries={entries}
              month={month}
              actionFilter={actionFilter}
              accountFilter={accountFilter}
              goalFilter={goalFilter}
              query={searchQuery}
              onChangeMonth={setMonth}
              onChangeAction={setActionFilter}
              onChangeAccountFilter={setAccountFilter}
              onChangeGoalFilter={setGoalFilter}
              onChangeQuery={setSearchQuery}
              onEditEntry={(entry) => {
                setEditingEntry(entry);
                setQuickAddOpen(true);
              }}
              onRefreshAll={() => {
                loadLedgerData();
                loadGoals();
              }}
            />
          </Suspense>
        )}

        {activeTab === 'goals' && (
          <Suspense fallback={TabFallback}>
            <GoalsPage
              ledger={activeLedger}
              accounts={accounts}
              overview={goalsOverview}
              onRefresh={loadGoals}
              onSelectGoal={(goalId) => {
                setAccountFilter('');
                setGoalFilter(goalId);
                setActiveTab('activity');
              }}
            />
          </Suspense>
        )}

        {activeTab === 'wallets' && (
          <Suspense fallback={TabFallback}>
            <WalletsPage
              ledgers={ledgers}
              activeLedger={activeLedger}
              accounts={accounts}
              onRefreshAll={handleRefreshAll}
              onSelectLedger={handleSelectLedger}
              onInspectAccount={(accountId) => {
                setGoalFilter('');
                setAccountFilter(accountId);
                setActiveTab('activity');
              }}
            />
          </Suspense>
        )}

        {activeTab === 'agent' && (
          <Suspense fallback={TabFallback}>
            <AgentPage
              activeLedger={activeLedger}
              onOpenConnections={() => setActiveTab('connections')}
              onOpenSettings={() => setActiveTab('settings')}
              onRefreshLedger={() => {
                loadLedgerData();
                loadGoals();
              }}
              onNotify={showToast}
            />
          </Suspense>
        )}

        {activeTab === 'connections' && (
          <Suspense fallback={TabFallback}>
            <ConnectionsPage
              activeLedger={activeLedger}
              onOpenAgent={() => setActiveTab('agent')}
              onNotify={showToast}
            />
          </Suspense>
        )}

        {activeTab === 'settings' && (
          <Suspense fallback={TabFallback}>
            <SettingsPage
              user={user}
              ledgers={ledgers}
              activeLedger={activeLedger}
              accounts={accounts}
              onRefreshAll={handleRefreshAll}
              onLogout={handleLogout}
              onOpenConnections={() => setActiveTab('connections')}
            />
          </Suspense>
        )}
      </Layout>

      {quickAddOpen && (
        <Suspense fallback={null}>
          <QuickAddSheet
            open={quickAddOpen}
            onClose={() => {
              setQuickAddOpen(false);
              setEditingEntry(null);
            }}
            ledger={activeLedger}
            accounts={accounts}
            goals={goalsOverview?.goals || []}
            editingEntry={editingEntry}
            isOnline={isOnline}
            onSuccess={(queuedOffline) => {
              refreshOutboxCount();
              if (queuedOffline) {
                showToast('Saved to Offline Outbox. Will sync automatically when online.');
              } else {
                showToast(editingEntry ? 'Entry updated.' : 'Entry recorded.');
                loadLedgerData();
                loadGoals();
              }
            }}
          />
        </Suspense>
      )}

      {affordabilityOpen && (
        <Suspense fallback={null}>
          <AffordabilitySheet
            open={affordabilityOpen}
            onClose={() => setAffordabilityOpen(false)}
            ledger={activeLedger}
            month={month}
            accounts={accounts}
          />
        </Suspense>
      )}

      {toast && (
        <div
          role="status"
          aria-live="polite"
          className="fixed bottom-24 md:bottom-6 right-4 left-4 md:left-auto z-50 md:max-w-sm bg-slate-900 dark:bg-white text-white dark:text-slate-900 text-xs font-semibold px-4 py-3 rounded-2xl shadow-xl text-center md:text-left"
        >
          {toast}
        </div>
      )}
    </>
  );
}
export default App;
