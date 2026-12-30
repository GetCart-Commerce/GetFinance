import React, { useEffect, useState } from 'react';
import {
  Home,
  ReceiptText,
  Plus,
  Target,
  Wallet,
  Settings,
  Sun,
  Moon,
  WifiOff,
  CloudUpload,
  ChevronDown,
  ShieldCheck,
  Users,
  User as UserIcon,
  Download,
  X,
  Bot,
  Plug,
} from 'lucide-react';
import type { Ledger, User } from '../lib/api';

export type TabKey = 'home' | 'activity' | 'goals' | 'wallets' | 'agent' | 'connections' | 'settings';

interface BeforeInstallPromptEvent extends Event {
  prompt: () => Promise<void>;
  userChoice: Promise<{ outcome: 'accepted' | 'dismissed' }>;
}

interface LayoutProps {
  user: User;
  ledgers: Ledger[];
  activeLedger: Ledger;
  onSelectLedger: (ledgerId: string) => void;
  activeTab: TabKey;
  onSelectTab: (tab: TabKey) => void;
  onOpenQuickAdd: () => void;
  onOpenAffordability: () => void;
  isOnline: boolean;
  pendingOutboxCount: number;
  onFlushOutbox: () => void;
  dark: boolean;
  onToggleDark: () => void;
  children: React.ReactNode;
}

export function Layout({
  user,
  ledgers,
  activeLedger,
  onSelectLedger,
  activeTab,
  onSelectTab,
  onOpenQuickAdd,
  onOpenAffordability,
  isOnline,
  pendingOutboxCount,
  onFlushOutbox,
  dark,
  onToggleDark,
  children,
}: LayoutProps) {
  const [ledgerMenuOpen, setLedgerMenuOpen] = useState(false);
  const [installPrompt, setInstallPrompt] = useState<BeforeInstallPromptEvent | null>(null);
  const [showInstallHint, setShowInstallHint] = useState(false);
  const [isIOSHint, setIsIOSHint] = useState(false);

  useEffect(() => {
    const isStandalone =
      window.matchMedia('(display-mode: standalone)').matches ||
      (window.navigator as unknown as { standalone?: boolean }).standalone === true;

    const dismissed = localStorage.getItem('gf_install_dismissed') === '1';

    const handler = (e: Event) => {
      e.preventDefault();
      setInstallPrompt(e as BeforeInstallPromptEvent);
      if (!dismissed && !isStandalone) setShowInstallHint(true);
    };
    window.addEventListener('beforeinstallprompt', handler);

    const ua = navigator.userAgent.toLowerCase();
    const isIOS = /iphone|ipad|ipod/.test(ua);
    if (isIOS && !isStandalone && !dismissed) {
      setIsIOSHint(true);
      setShowInstallHint(true);
    }

    return () => window.removeEventListener('beforeinstallprompt', handler);
  }, []);

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inField =
        target && (target.tagName === 'INPUT' || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT' || target.isContentEditable);
      if (inField || e.metaKey || e.ctrlKey || e.altKey || document.querySelector('[role="dialog"]')) return;
      if (e.key === 'n' || e.key === 'N') {
        e.preventDefault();
        onOpenQuickAdd();
      } else if (e.key === 'k' || e.key === 'K') {
        e.preventDefault();
        onOpenAffordability();
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [onOpenQuickAdd, onOpenAffordability]);

  const handleInstall = async () => {
    if (!installPrompt) return;
    await installPrompt.prompt();
    await installPrompt.userChoice;
    setInstallPrompt(null);
    setShowInstallHint(false);
  };

  const dismissInstall = () => {
    localStorage.setItem('gf_install_dismissed', '1');
    setShowInstallHint(false);
  };

  const navItems: { key: TabKey; label: string; icon: React.ComponentType<{ className?: string }> }[] = [
    { key: 'home', label: 'Home', icon: Home },
    { key: 'activity', label: 'Activity', icon: ReceiptText },
    { key: 'goals', label: 'Goals', icon: Target },
    { key: 'wallets', label: 'Wallets', icon: Wallet },
  ];

  return (
    <div className="min-h-screen bg-slate-50 text-slate-900 dark:bg-transparent dark:text-slate-100 flex flex-col md:flex-row">
      {/* Desktop / Tablet Sidebar Rail */}
      <aside className="hidden md:flex md:flex-col md:w-64 md:fixed md:inset-y-0 border-r border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 z-30">
        <div className="h-16 px-5 flex items-center justify-between border-b border-slate-200 dark:border-slate-800">
          <div className="flex items-center gap-2.5">
            <img src="/icon.svg" alt="GetFinance" className="w-8 h-8 rounded-xl shadow-sm" />
            <div>
              <div className="font-bold tracking-tight text-slate-900 dark:text-white leading-none">GetFinance</div>
              <div className="text-[11px] text-slate-500 dark:text-slate-400 mt-0.5">Double-Entry Ledger</div>
            </div>
          </div>
          <button
            type="button"
            onClick={onToggleDark}
            aria-label="Toggle color theme"
            className="min-h-10 min-w-10 flex items-center justify-center rounded-lg text-slate-500 hover:bg-slate-100 dark:hover:bg-slate-800 dark:text-slate-400 transition cursor-pointer"
          >
            {dark ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
          </button>
        </div>

        {/* Ledger Switcher in Sidebar */}
        <div className="p-3 border-b border-slate-100 dark:border-slate-800/80">
          <div className="text-[11px] font-semibold uppercase tracking-wider text-muted px-2 mb-1.5">Active Ledger</div>
          <div className="space-y-1">
            {ledgers.map((l) => {
              const selected = l.id === activeLedger.id;
              return (
                <button
                  key={l.id}
                  onClick={() => onSelectLedger(l.id)}
                  className={`w-full flex items-center justify-between px-3 py-2 rounded-xl text-left text-sm font-medium transition ${
                    selected
                      ? 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300 ring-1 ring-emerald-500/30'
                      : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
                  }`}
                >
                  <span className="flex items-center gap-2 truncate">
                    {l.kind === 'family' ? <Users className="w-4 h-4 shrink-0" /> : <UserIcon className="w-4 h-4 shrink-0" />}
                    <span className="truncate">{l.name}</span>
                  </span>
                  <span className="text-[10px] uppercase px-1.5 py-0.5 rounded bg-slate-200/70 dark:bg-slate-800 text-slate-600 dark:text-slate-300">
                    {l.kind}
                  </span>
                </button>
              );
            })}
          </div>
        </div>

        {/* Desktop Primary Actions */}
        <div className="p-3 space-y-2">
          <button
            onClick={onOpenQuickAdd}
            className="w-full flex items-center justify-center gap-2 bg-emerald-700 hover:bg-emerald-800 active:scale-[0.99] text-white font-semibold py-2.5 px-4 rounded-xl shadow-sm transition cursor-pointer"
          >
            <Plus className="w-4 h-4" />
            <span>Quick Entry</span>
            <kbd className="ml-auto text-[10px] bg-emerald-700/80 px-1.5 py-0.5 rounded">N</kbd>
          </button>
          <button
            onClick={onOpenAffordability}
            className="w-full flex items-center justify-center gap-2 bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-slate-800 dark:text-slate-100 font-medium py-2 px-4 rounded-xl text-sm transition cursor-pointer"
          >
            <ShieldCheck className="w-4 h-4 text-emerald-600 dark:text-emerald-400" />
            <span>Can I Buy This?</span>
            <kbd className="ml-auto text-[10px] bg-slate-200 dark:bg-slate-700 text-slate-600 dark:text-slate-300 px-1.5 py-0.5 rounded">K</kbd>
          </button>
        </div>

        {/* Desktop Nav Links */}
        <nav aria-label="Primary navigation" className="flex-1 px-3 py-2 space-y-1">
          {navItems.map((item) => {
            const Icon = item.icon;
            const active = activeTab === item.key;
            return (
              <button
                key={item.key}
                type="button"
                aria-current={active ? 'page' : undefined}
                onClick={() => onSelectTab(item.key)}
                className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition cursor-pointer ${
                  active
                    ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-sm'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
                }`}
              >
                <Icon className="w-4 h-4" />
                <span>{item.label}</span>
              </button>
            );
          })}
          <button
            type="button"
            aria-current={activeTab === 'agent' ? 'page' : undefined}
            onClick={() => onSelectTab('agent')}
            className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition cursor-pointer ${
              activeTab === 'agent'
                ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-sm'
                : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Bot className="w-4 h-4" />
            <span>AI Agent</span>
          </button>
          <button
            type="button"
            aria-current={activeTab === 'connections' ? 'page' : undefined}
            onClick={() => onSelectTab('connections')}
            className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition cursor-pointer ${
              activeTab === 'connections'
                ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-sm'
                : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Plug className="w-4 h-4" />
            <span>Connections</span>
          </button>
          <button
            type="button"
            aria-current={activeTab === 'settings' ? 'page' : undefined}
            onClick={() => onSelectTab('settings')}
            className={`w-full flex items-center gap-3 px-3 py-2.5 rounded-xl text-sm font-medium transition cursor-pointer ${
              activeTab === 'settings'
                ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900 shadow-sm'
                : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
            }`}
          >
            <Settings className="w-4 h-4" />
            <span>Settings &amp; AI</span>
          </button>
        </nav>

        <div className="p-4 border-t border-slate-200 dark:border-slate-800 text-xs text-slate-500 dark:text-slate-400">
          <div className="font-medium text-slate-700 dark:text-slate-200 truncate">{user.name}</div>
          <div className="truncate">{user.email}</div>
        </div>
      </aside>

      {/* Main Content Area */}
      <div className="flex-1 md:pl-64 flex flex-col min-h-screen">
        {/* Mobile Sticky Top Bar */}
        <header className="sticky top-0 z-20 safe-top bg-white/85 dark:bg-[#121318]/75 backdrop-blur-xl border-b border-slate-200/80 dark:border-slate-800">
          <div className="max-w-5xl mx-auto px-4 h-14 flex items-center justify-between gap-2">
            {/* Mobile Ledger Switcher Pill */}
            <div className="relative md:hidden">
              <button
                type="button"
                aria-expanded={ledgerMenuOpen}
                aria-haspopup="menu"
                onClick={() => setLedgerMenuOpen((v) => !v)}
                className="flex items-center gap-2 px-3 min-h-11 rounded-full bg-slate-100 hover:bg-slate-200 dark:bg-slate-800 dark:hover:bg-slate-700 text-sm font-semibold text-slate-800 dark:text-slate-100 active:scale-[0.98] transition cursor-pointer"
              >
                {activeLedger.kind === 'family' ? (
                  <Users className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                ) : (
                  <UserIcon className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                )}
                <span className="max-w-[140px] truncate">{activeLedger.name}</span>
                <ChevronDown className="w-3.5 h-3.5 text-slate-400" />
              </button>
              {ledgerMenuOpen && (
                <>
                  <div className="fixed inset-0 z-30" onClick={() => setLedgerMenuOpen(false)} />
                  <div className="absolute left-0 mt-2 w-60 rounded-2xl bg-white dark:bg-slate-900 shadow-xl border border-slate-200 dark:border-slate-800 p-1.5 z-40">
                    {ledgers.map((l) => (
                      <button
                        key={l.id}
                        onClick={() => {
                          onSelectLedger(l.id);
                          setLedgerMenuOpen(false);
                        }}
                        className={`w-full flex items-center justify-between px-3 py-2.5 rounded-xl text-sm font-medium ${
                          l.id === activeLedger.id
                            ? 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300'
                            : 'text-slate-700 dark:text-slate-200 hover:bg-slate-100 dark:hover:bg-slate-800'
                        }`}
                      >
                        <span className="truncate">{l.name}</span>
                        <span className="text-[10px] uppercase px-1.5 py-0.5 rounded bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300">
                          {l.kind}
                        </span>
                      </button>
                    ))}
                  </div>
                </>
              )}
            </div>

            {/* Desktop Page Header Context */}
            <div className="hidden md:flex items-center gap-2 text-sm">
              <span className="font-semibold text-slate-900 dark:text-white">{activeLedger.name}</span>
              <span className="text-xs px-2 py-0.5 rounded-full bg-slate-100 dark:bg-slate-800 text-slate-600 dark:text-slate-300 uppercase font-medium">
                {activeLedger.kind} &middot; {activeLedger.role}
              </span>
            </div>

            {/* Right Status & Quick Controls */}
            <div className="flex items-center gap-1.5">
              {!isOnline && (
                <span className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-medium bg-amber-100 text-amber-800 dark:bg-amber-950/70 dark:text-amber-300">
                  <WifiOff className="w-3.5 h-3.5" />
                  Offline
                </span>
              )}
              {pendingOutboxCount > 0 && (
                <button
                  onClick={onFlushOutbox}
                  className="inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-xs font-semibold bg-sky-100 text-sky-800 dark:bg-sky-950/70 dark:text-sky-300 hover:opacity-90"
                  title="Sync queued offline entries"
                >
                  <CloudUpload className="w-3.5 h-3.5" />
                  <span>{pendingOutboxCount} queued</span>
                </button>
              )}
              <button
                type="button"
                onClick={onToggleDark}
                aria-label="Toggle color theme"
                className="md:hidden min-h-11 min-w-11 flex items-center justify-center rounded-xl text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800 cursor-pointer"
              >
                {dark ? <Sun className="w-4 h-4" /> : <Moon className="w-4 h-4" />}
              </button>
              <button
                type="button"
                onClick={() => onSelectTab('agent')}
                aria-label="AI Agent"
                aria-current={activeTab === 'agent' ? 'page' : undefined}
                className={`md:hidden min-h-11 min-w-11 flex items-center justify-center rounded-xl transition cursor-pointer ${
                  activeTab === 'agent'
                    ? 'bg-emerald-700 text-white'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
                }`}
              >
                <Bot className="w-4 h-4" />
              </button>
              <button
                type="button"
                onClick={() => onSelectTab('connections')}
                aria-label="Connections"
                aria-current={activeTab === 'connections' ? 'page' : undefined}
                className={`md:hidden min-h-11 min-w-11 flex items-center justify-center rounded-xl transition cursor-pointer ${
                  activeTab === 'connections'
                    ? 'bg-emerald-700 text-white'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
                }`}
              >
                <Plug className="w-4 h-4" />
              </button>
              <button
                type="button"
                onClick={() => onSelectTab('settings')}
                aria-label="Settings and AI"
                aria-current={activeTab === 'settings' ? 'page' : undefined}
                className={`md:hidden min-h-11 min-w-11 flex items-center justify-center rounded-xl transition cursor-pointer ${
                  activeTab === 'settings'
                    ? 'bg-slate-900 text-white dark:bg-white dark:text-slate-900'
                    : 'text-slate-600 dark:text-slate-300 hover:bg-slate-100 dark:hover:bg-slate-800'
                }`}
              >
                <Settings className="w-4 h-4" />
              </button>
            </div>
          </div>
        </header>

        {/* Optional PWA Install Banner */}
        {showInstallHint && (
          <div className="bg-emerald-700 text-white px-4 py-2 text-xs sm:text-sm">
            <div className="max-w-5xl mx-auto flex items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <Download className="w-4 h-4 shrink-0" />
                {isIOSHint ? (
                  <span>Install GetFinance: tap Share, then Add to Home Screen for native fullscreen mode.</span>
                ) : (
                  <span>Install GetFinance on your home screen for instant offline access.</span>
                )}
              </div>
              <div className="flex items-center gap-2 shrink-0">
                {installPrompt && (
                  <button
                    type="button"
                    onClick={handleInstall}
                    className="px-3 min-h-11 rounded-lg bg-white text-emerald-800 font-semibold text-xs hover:bg-emerald-50 cursor-pointer"
                  >
                    Install
                  </button>
                )}
                <button
                  type="button"
                  onClick={dismissInstall}
                  aria-label="Dismiss install hint"
                  className="min-h-11 min-w-11 flex items-center justify-center hover:bg-emerald-800 rounded-lg cursor-pointer"
                >
                  <X className="w-4 h-4" />
                </button>
              </div>
            </div>
          </div>
        )}

        {/* Main Scroll Container */}
        <main className="flex-1 max-w-5xl w-full mx-auto px-4 pt-4 pb-28 md:pb-10">
          {children}
        </main>

        {/* Mobile Floating Liquid Glass Bottom Dock */}
        <div className="md:hidden fixed inset-x-0 bottom-0 z-30 pointer-events-none px-3 pb-[max(env(safe-area-inset-bottom,0px),0.75rem)]">
          <nav
            aria-label="Mobile navigation"
            className="pointer-events-auto max-w-md mx-auto gf-liquid-dock rounded-full px-2 py-1.5"
          >
            <div className="grid grid-cols-5 items-center">
              {navItems.slice(0, 2).map((item) => {
                const Icon = item.icon;
                const active = activeTab === item.key;
                return (
                  <button
                    key={item.key}
                    type="button"
                    aria-current={active ? 'page' : undefined}
                    onClick={() => onSelectTab(item.key)}
                    className={`min-h-11 flex flex-col items-center justify-center gap-0.5 rounded-full py-1 text-[11px] font-medium transition cursor-pointer ${
                      active
                        ? 'text-emerald-700 dark:text-emerald-400 font-semibold'
                        : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'
                    }`}
                  >
                    <Icon className="w-5 h-5" />
                    <span>{item.label}</span>
                  </button>
                );
              })}

              {/* Center Circular Liquid Glass + Action */}
              <div className="flex justify-center">
                <button
                  type="button"
                  onClick={onOpenQuickAdd}
                  aria-label="Quick Add Entry"
                  className="w-12 h-12 rounded-full gf-liquid-fab active:scale-95 text-white flex items-center justify-center transition cursor-pointer"
                >
                  <Plus className="w-6 h-6 stroke-[2.5]" />
                </button>
              </div>

              {navItems.slice(2, 4).map((item) => {
                const Icon = item.icon;
                const active = activeTab === item.key;
                return (
                  <button
                    key={item.key}
                    type="button"
                    aria-current={active ? 'page' : undefined}
                    onClick={() => onSelectTab(item.key)}
                    className={`min-h-11 flex flex-col items-center justify-center gap-0.5 rounded-full py-1 text-[11px] font-medium transition cursor-pointer ${
                      active
                        ? 'text-emerald-700 dark:text-emerald-400 font-semibold'
                        : 'text-slate-600 dark:text-slate-300 hover:text-slate-900 dark:hover:text-white'
                    }`}
                  >
                    <Icon className="w-5 h-5" />
                    <span>{item.label}</span>
                  </button>
                );
              })}
            </div>
          </nav>
        </div>
      </div>
    </div>
  );
}
