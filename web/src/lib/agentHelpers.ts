import type { ConnectorProviderMeta } from './api';

export function partitionCatalog(providers: ConnectorProviderMeta[]): {
  active: ConnectorProviderMeta[];
  upcoming: ConnectorProviderMeta[];
} {
  const active: ConnectorProviderMeta[] = [];
  const upcoming: ConnectorProviderMeta[] = [];
  for (const p of providers) {
    if (p.status === 'active') active.push(p);
    else upcoming.push(p);
  }
  return { active, upcoming };
}

export function formatShortDateTime(iso?: string): string {
  if (!iso) return 'Never';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('en-GB', {
    day: '2-digit',
    month: 'short',
    hour: '2-digit',
    minute: '2-digit',
  });
}

export function formatWindowLabel(from?: string, to?: string): string {
  if (!from && !to) return 'Not run yet';
  return `${formatShortDateTime(from)} -> ${formatShortDateTime(to)}`;
}

export function connectionStatusTone(status: string): string {
  switch (status) {
    case 'connected':
      return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300';
    case 'expired':
      return 'bg-amber-100 text-amber-800 dark:bg-amber-950/70 dark:text-amber-300';
    case 'error':
      return 'bg-rose-100 text-rose-800 dark:bg-rose-950/70 dark:text-rose-300';
    default:
      return 'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-300';
  }
}

export function scheduleStatusTone(status: string): string {
  if (status === 'active') {
    return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-950/70 dark:text-emerald-300';
  }
  return 'bg-amber-100 text-amber-800 dark:bg-amber-950/70 dark:text-amber-300';
}
