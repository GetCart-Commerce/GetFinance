import React, { useEffect, useState } from 'react';
import { ShieldCheck, Users, Sparkles, ArrowRight } from 'lucide-react';
import { api, type Ledger, type User } from '../lib/api';

interface AuthPageProps {
  pendingInviteToken?: string | null;
  onAuthenticated: (user: User, ledgers: Ledger[]) => void;
}

export function AuthPage({ pendingInviteToken, onAuthenticated }: AuthPageProps) {
  const [mode, setMode] = useState<'login' | 'register'>('register');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [googleEnabled, setGoogleEnabled] = useState(false);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    api.authProviders().then((p) => setGoogleEnabled(Boolean(p.google_oauth))).catch(() => {});
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    setError('');
    setLoading(true);
    try {
      const res =
        mode === 'register'
          ? await api.register({ email: email.trim(), name: name.trim(), password })
          : await api.login({ email: email.trim(), password });
      onAuthenticated(res.user, res.ledgers);
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Authentication failed');
    } finally {
      setLoading(false);
    }
  };

  return (
    <div className="min-h-screen bg-slate-50 dark:bg-slate-950 text-slate-900 dark:text-slate-100 flex flex-col justify-center px-4 py-10 safe-top safe-bottom">
      <div className="w-full max-w-md mx-auto space-y-6">
        <div className="text-center space-y-2">
          <img src="/icon.svg" alt="GetFinance" className="w-14 h-14 mx-auto rounded-2xl shadow-md" />
          <h1 className="text-2xl font-extrabold tracking-tight text-slate-900 dark:text-white">GetFinance</h1>
          <p className="text-sm text-slate-600 dark:text-slate-400 text-pretty">
            Simple personal &amp; family double-entry finance with pre-spend&nbsp;guardrails.
          </p>
        </div>

        {pendingInviteToken && (
          <div className="rounded-2xl bg-emerald-50 dark:bg-emerald-950/50 border border-emerald-200 dark:border-emerald-800 p-3.5 text-xs text-emerald-800 dark:text-emerald-300 flex items-center gap-2.5">
            <Users className="w-4 h-4 shrink-0" />
            <span>You have a Family Wallet invite link. Sign in or create an account to join automatically.</span>
          </div>
        )}

        <div className="bg-white dark:bg-slate-900 rounded-3xl border border-slate-200 dark:border-slate-800 shadow-sm p-6 space-y-5">
          <div className="grid grid-cols-2 p-1 rounded-2xl bg-slate-100 dark:bg-slate-800">
            <button
              type="button"
              onClick={() => {
                setMode('register');
                setError('');
              }}
              className={`py-2 rounded-xl text-sm font-semibold transition cursor-pointer ${
                mode === 'register'
                  ? 'bg-white dark:bg-slate-900 text-slate-900 dark:text-white shadow-xs'
                  : 'text-slate-600 dark:text-slate-300'
              }`}
            >
              Create Account
            </button>
            <button
              type="button"
              onClick={() => {
                setMode('login');
                setError('');
              }}
              className={`py-2 rounded-xl text-sm font-semibold transition cursor-pointer ${
                mode === 'login'
                  ? 'bg-white dark:bg-slate-900 text-slate-900 dark:text-white shadow-xs'
                  : 'text-slate-600 dark:text-slate-300'
              }`}
            >
              Sign In
            </button>
          </div>

          <form onSubmit={handleSubmit} className="space-y-3.5">
            {mode === 'register' && (
              <div>
                <label htmlFor="auth-name" className="block text-xs font-semibold text-slate-700 dark:text-slate-300 mb-1">Full Name</label>
                <input
                  id="auth-name"
                  type="text"
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="e.g. Budi Santoso"
                  className="w-full rounded-xl px-3.5 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-600"
                />
              </div>
            )}
            <div>
              <label htmlFor="auth-email" className="block text-xs font-semibold text-slate-700 dark:text-slate-300 mb-1">Email</label>
              <input
                id="auth-email"
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="you@example.com"
                className="w-full rounded-xl px-3.5 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-600"
              />
            </div>
            <div>
              <label htmlFor="auth-password" className="block text-xs font-semibold text-slate-700 dark:text-slate-300 mb-1">Password</label>
              <input
                id="auth-password"
                type="password"
                required
                minLength={8}
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="At least 8 characters"
                className="w-full rounded-xl px-3.5 py-2.5 text-sm bg-slate-50 dark:bg-slate-800 text-slate-900 dark:text-slate-100 placeholder:text-slate-600 dark:placeholder:text-slate-400 border border-slate-200 dark:border-slate-700 focus:outline-none focus:ring-2 focus:ring-emerald-600"
              />
            </div>

            {error && (
              <div role="alert" className="text-xs text-rose-700 dark:text-rose-300 bg-rose-50 dark:bg-rose-950/60 p-3 rounded-xl">
                {error}
              </div>
            )}

            <button
              type="submit"
              disabled={loading}
              className="w-full py-3 rounded-2xl bg-emerald-700 hover:bg-emerald-800 active:scale-[0.99] text-white font-semibold text-sm shadow-sm flex items-center justify-center gap-2 disabled:opacity-50 transition cursor-pointer"
            >
              <span>{loading ? 'Please wait...' : mode === 'register' ? 'Create My Personal Ledger' : 'Sign In'}</span>
              <ArrowRight className="w-4 h-4" />
            </button>
          </form>

          {googleEnabled && (
            <>
              <div className="relative flex items-center justify-center">
                <div className="border-t border-slate-200 dark:border-slate-800 w-full" />
                <span className="bg-white dark:bg-slate-900 px-3 text-xs text-slate-600 dark:text-slate-400">or</span>
                <div className="border-t border-slate-200 dark:border-slate-800 w-full" />
              </div>
              <a
                href="/api/v1/auth/google/start"
                className="w-full py-2.5 rounded-2xl border border-slate-200 dark:border-slate-700 hover:bg-slate-50 dark:hover:bg-slate-800 text-sm font-semibold text-slate-700 dark:text-slate-200 flex items-center justify-center gap-2 transition"
              >
                Continue with Google
              </a>
            </>
          )}
        </div>

        <div className="grid grid-cols-3 gap-2 text-center text-[11px] text-slate-500 dark:text-slate-400">
          <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200/70 dark:border-slate-800 p-2.5">
            <ShieldCheck className="w-4 h-4 mx-auto text-emerald-600 dark:text-emerald-400 mb-1" />
            Isolated Ledgers
          </div>
          <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200/70 dark:border-slate-800 p-2.5">
            <Users className="w-4 h-4 mx-auto text-emerald-600 dark:text-emerald-400 mb-1" />
            Family Wallets
          </div>
          <div className="rounded-2xl bg-white dark:bg-slate-900 border border-slate-200/70 dark:border-slate-800 p-2.5">
            <Sparkles className="w-4 h-4 mx-auto text-emerald-600 dark:text-emerald-400 mb-1" />
            BYOK AI &amp; MCP
          </div>
        </div>
      </div>
    </div>
  );
}
