import React, { useCallback, useEffect, useState } from 'react';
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
import { currentMonthISO } from './lib/format';
import { clearOfflineStorage, flushOutbox, listOutbox, loadReadCache, saveReadCache } from './lib/offline';
import { Layout, type TabKey } from './components/Layout';
import { QuickAddSheet } from './components/QuickAddSheet';
import { AffordabilitySheet } from './components/AffordabilitySheet';
import { AuthPage } from './pages/AuthPage';
import { HomePage } from './pages/HomePage';
import { ActivityPage } from './pages/ActivityPage';
import { GoalsPage } from './pages/GoalsPage';
import { WalletsPage } from './pages/WalletsPage';
import { SettingsPage } from './pages/SettingsPage';

export function App() {
  const [booting, setBooting] = useState(true);
  const [user, setUser] = useState<User | null>(null);
  const [ledgers, setLedgers] = useState<Ledger[]>([]);
  const [activeLedgerId, setActiveLedgerId] = useState<string>('');
  const [activeTab, setActiveTab] = useState<TabKey>('home');
  const [month, setMonth] = useState<string>(currentMonthISO());

  const [summary, setSummary] = useState<LedgerSummary | null>(null);
  const [accounts, setAccounts] = useState<Account[]>([]);
  const [entries, setEntries] = useState<JournalEntry[]>([]);
  const [goalsOverview, setGoalsOverview] = useState<GoalsOverview | null>(null);
  const [loadError, setLoadError] = useState<string>('');

  const [actionFilter, setActionFilter] = useState('');
  const [searchQuery, setSearchQuery] = useState('');

  const [quickAddOpen, setQuickAddOpen] = useState(false);
  const [affordabilityOpen, setAffordabilityOpen] = useState(false);

  const [isOnline, setIsOnline] = useState<boolean>(navigator.onLine);
  const [pendingOutboxCount, setPendingOutboxCount] = useState<number>(0);
  const [toast, setToast] = useState<string>('');
  const [pendingInvite, setPendingInvite] = useState<string | null>(() => {
    const params = new URLSearchParams(window.location.search);
    return params.get('invite');
  });

  const [dark, setDark] = useState<boolean>(() => {
    const saved = localStorage.getItem('gf_theme');
    if (saved === 'dark') return true;
    if (saved === 'light') return false;
    return window.matchMedia('(prefers-color-scheme: dark)').matches;
  });

  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark);
    localStorage.setItem('gf_theme', dark ? 'dark' : 'light');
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
    // Hydrate instantly from IndexedDB read cache if available
    const cached = await loadReadCache<{ user: User; ledgers: Ledger[] }>('me').catch(() => null);
    if (cached) {
      setUser(cached.user);
      setLedgers(cached.ledgers);
      if (cached.ledgers.length > 0) {
        const saved = localStorage.getItem('gf_active_ledger');
        const valid = cached.ledgers.find((l) => l.id === saved) || cached.ledgers[0];
        setActiveLedgerId(valid.id);
      }
      setBooting(false);
    }

    if (!navigator.onLine) {
      setBooting(false);
      return;
    }

    try {
      const me = await api.me();
      setUser(me.user);
      setLedgers(me.ledgers);
      if (me.ledgers.length > 0) {
        const saved = localStorage.getItem('gf_active_ledger');
        const valid = me.ledgers.find((l) => l.id === saved) || me.ledgers[0];
        setActiveLedgerId(valid.id);
      }
      await saveReadCache('me', me).catch(() => {});
    } catch {
      if (!cached) {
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

  // Auto-accept invite link once authenticated
  useEffect(() => {
    if (!user || !pendingInvite) return;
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
    const lid = activeLedger.id;
    const cacheKey = `ledger:${lid}:${month}`;
    setLoadError('');

    // Hydrate instantly from IndexedDB read cache first
    const cached = await loadReadCache<{
      summary: LedgerSummary;
      accounts: Account[];
      entries: JournalEntry[];
      goals: GoalsOverview;
    }>(cacheKey).catch(() => null);

    if (cached) {
      setSummary(cached.summary);
      setAccounts(cached.accounts);
      if (!actionFilter && !searchQuery) setEntries(cached.entries);
      setGoalsOverview(cached.goals);
    }

    if (!navigator.onLine) return;

    const [sumR, acctsR, entriesR, goalsR] = await Promise.allSettled([
      api.getSummary(lid, month),
      api.listAccounts(lid),
      api.listEntries(lid, { month, action: actionFilter || undefined, q: searchQuery || undefined }),
      api.getGoals(lid),
    ]);

    if (sumR.status === 'fulfilled') {
      setSummary(sumR.value);
    } else {
      const err = sumR.reason;
      if (err instanceof ApiError && err.status === 401) {
        setUser(null);
        setSummary(null);
        showToast('Session cookie was not accepted. Make sure you are on https://getfinance.powerup.id and sign in again.');
        return;
      }
      if (!cached) {
        setLoadError(err instanceof Error ? err.message : 'Failed to load ledger summary.');
      }
    }

    if (acctsR.status === 'fulfilled') setAccounts(acctsR.value.accounts || []);
    if (entriesR.status === 'fulfilled') setEntries(entriesR.value.entries || []);
    if (goalsR.status === 'fulfilled') setGoalsOverview(goalsR.value);

    if (
      !actionFilter &&
      !searchQuery &&
      sumR.status === 'fulfilled' &&
      acctsR.status === 'fulfilled' &&
      entriesR.status === 'fulfilled' &&
      goalsR.status === 'fulfilled'
    ) {
      await saveReadCache(cacheKey, {
        summary: sumR.value,
        accounts: acctsR.value.accounts || [],
        entries: entriesR.value.entries || [],
        goals: goalsR.value,
      }).catch(() => {});
    }
  }, [activeLedger, month, actionFilter, searchQuery, showToast]);

  useEffect(() => {
    loadLedgerData();
  }, [loadLedgerData]);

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
    localStorage.setItem('gf_active_ledger', id);
  };

  const handleRefreshAll = async () => {
    await loadSession();
    await loadLedgerData();
  };

  const handleLogout = async () => {
    await api.logout().catch(() => {});
    await clearOfflineStorage().catch(() => {});
    localStorage.removeItem('gf_active_ledger');
    setUser(null);
    setLedgers([]);
    setSummary(null);
    setAccounts([]);
    setEntries([]);
    setGoalsOverview(null);
    setActiveLedgerId('');
    setPendingOutboxCount(0);
  };

  if (booting) {
    return (
      <div className="min-h-screen bg-slate-50 dark:bg-slate-950 flex items-center justify-center">
        <div className="flex flex-col items-center gap-3">
          <img src="/icon.svg" alt="GetFinance" className="w-12 h-12 rounded-2xl animate-pulse" />
          <div className="text-xs font-semibold text-slate-400">Loading GetFinance...</div>
        </div>
      </div>
    );
  }

  if (!user || !activeLedger) {
    return (
      <AuthPage
        pendingInviteToken={pendingInvite}
        onAuthenticated={(u, ls) => {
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
            onChangeMonth={setMonth}
            onOpenAffordability={() => setAffordabilityOpen(true)}
            onOpenQuickAdd={() => setQuickAddOpen(true)}
            onGoActivity={() => setActiveTab('activity')}
          />
        )}

        {activeTab === 'activity' && (
          <ActivityPage
            ledger={activeLedger}
            entries={entries}
            month={month}
            actionFilter={actionFilter}
            query={searchQuery}
            onChangeMonth={setMonth}
            onChangeAction={setActionFilter}
            onChangeQuery={setSearchQuery}
          />
        )}

        {activeTab === 'goals' && (
          <GoalsPage ledger={activeLedger} overview={goalsOverview} onRefresh={loadLedgerData} />
        )}

        {activeTab === 'wallets' && (
          <WalletsPage
            ledgers={ledgers}
            activeLedger={activeLedger}
            accounts={accounts}
            onRefreshAll={handleRefreshAll}
            onSelectLedger={handleSelectLedger}
          />
        )}

        {activeTab === 'settings' && (
          <SettingsPage
            user={user}
            ledgers={ledgers}
            activeLedger={activeLedger}
            onRefreshAll={handleRefreshAll}
            onLogout={handleLogout}
          />
        )}
      </Layout>

      <QuickAddSheet
        open={quickAddOpen}
        onClose={() => setQuickAddOpen(false)}
        ledger={activeLedger}
        accounts={accounts}
        isOnline={isOnline}
        onSuccess={(queuedOffline) => {
          refreshOutboxCount();
          if (queuedOffline) {
            showToast('Saved to Offline Outbox. Will sync automatically when online.');
          } else {
            showToast('Entry recorded.');
            loadLedgerData();
          }
        }}
      />

      <AffordabilitySheet
        open={affordabilityOpen}
        onClose={() => setAffordabilityOpen(false)}
        ledger={activeLedger}
        month={month}
        accounts={accounts}
      />

      {toast && (
        <div className="fixed bottom-24 md:bottom-6 right-4 left-4 md:left-auto z-50 md:max-w-sm bg-slate-900 dark:bg-white text-white dark:text-slate-900 text-xs font-semibold px-4 py-3 rounded-2xl shadow-xl text-center md:text-left">
          {toast}
        </div>
      )}
    </>
  );
}
export default App;
