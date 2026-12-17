import type { Account, JournalEntry } from './api';

export type GroupByMode = 'none' | 'category' | 'account' | 'date' | 'action';
export type SortByMode = 'date_desc' | 'date_asc' | 'amount_desc' | 'amount_asc';
export type BudgetStatusFilter = 'all' | 'over' | 'near' | 'has_budget' | 'unbudgeted';

export interface ActivityFilters {
  accountId: string;
  categoryId: string;
  budgetStatus: BudgetStatusFilter;
  source: string;
  minAmountMinor: number;
  maxAmountMinor: number;
  dateFrom: string;
  dateTo: string;
  sortBy: SortByMode;
}

export const DEFAULT_ACTIVITY_FILTERS: ActivityFilters = {
  accountId: '',
  categoryId: '',
  budgetStatus: 'all',
  source: '',
  minAmountMinor: 0,
  maxAmountMinor: 0,
  dateFrom: '',
  dateTo: '',
  sortBy: 'date_desc',
};

export interface ActivityGroup {
  key: string;
  label: string;
  sublabel?: string;
  entries: JournalEntry[];
  totalMinor: number;
  spendMinor: number;
  incomeMinor: number;
  budgetMinor?: number;
  budgetPct?: number;
}

export function entryTotalMinor(entry: JournalEntry): number {
  return entry.lines
    .filter((l) => l.base_amount_minor > 0)
    .reduce((sum, l) => sum + l.base_amount_minor, 0);
}

/** Find the primary category (expense or income) line of an entry, if any. */
export function primaryCategoryLine(entry: JournalEntry) {
  return (
    entry.lines.find((l) => l.account_type === 'expense') ||
    entry.lines.find((l) => l.account_type === 'income') ||
    null
  );
}

/** Find the primary wallet/account (asset or liability) line of an entry, if any. */
export function primaryAccountLine(entry: JournalEntry) {
  if (entry.ux_action === 'spend') {
    return (
      entry.lines.find((l) => (l.account_type === 'asset' || l.account_type === 'liability') && l.base_amount_minor < 0) ||
      entry.lines.find((l) => l.account_type === 'asset' || l.account_type === 'liability') ||
      null
    );
  }
  if (entry.ux_action === 'income') {
    return (
      entry.lines.find((l) => (l.account_type === 'asset' || l.account_type === 'liability') && l.base_amount_minor > 0) ||
      entry.lines.find((l) => l.account_type === 'asset' || l.account_type === 'liability') ||
      null
    );
  }
  return entry.lines.find((l) => l.account_type === 'asset' || l.account_type === 'liability') || null;
}

export function computeCategorySpendMap(entries: JournalEntry[]): Map<string, number> {
  const spend = new Map<string, number>();
  for (const e of entries) {
    for (const l of e.lines) {
      if (l.account_type === 'expense' && l.base_amount_minor > 0) {
        spend.set(l.account_id, (spend.get(l.account_id) || 0) + l.base_amount_minor);
      }
    }
  }
  return spend;
}

export function filterAndSortEntries(
  entries: JournalEntry[],
  accounts: Account[],
  filters: ActivityFilters,
): JournalEntry[] {
  const acctById = new Map(accounts.map((a) => [a.id, a]));
  const catSpend = computeCategorySpendMap(entries);

  const filtered = entries.filter((e) => {
    if (filters.accountId) {
      if (!e.lines.some((l) => l.account_id === filters.accountId)) return false;
    }
    if (filters.categoryId) {
      if (!e.lines.some((l) => l.account_id === filters.categoryId)) return false;
    }
    if (filters.source && e.source !== filters.source) {
      return false;
    }
    if (filters.dateFrom && e.tx_date < filters.dateFrom) {
      return false;
    }
    if (filters.dateTo && e.tx_date > filters.dateTo) {
      return false;
    }
    const amt = entryTotalMinor(e);
    if (filters.minAmountMinor > 0 && amt < filters.minAmountMinor) {
      return false;
    }
    if (filters.maxAmountMinor > 0 && amt > filters.maxAmountMinor) {
      return false;
    }
    if (filters.budgetStatus !== 'all') {
      const cat = primaryCategoryLine(e);
      if (!cat || cat.account_type !== 'expense') return false;
      const acct = acctById.get(cat.account_id);
      const cap = acct?.monthly_budget_minor ?? 0;
      const spent = catSpend.get(cat.account_id) ?? 0;
      if (filters.budgetStatus === 'has_budget' && cap <= 0) return false;
      if (filters.budgetStatus === 'unbudgeted' && cap > 0) return false;
      if (filters.budgetStatus === 'over' && !(cap > 0 && spent > cap)) return false;
      if (filters.budgetStatus === 'near' && !(cap > 0 && spent >= cap * 0.8 && spent <= cap)) return false;
    }
    return true;
  });

  const sorted = [...filtered];
  sorted.sort((a, b) => {
    switch (filters.sortBy) {
      case 'date_asc':
        return a.tx_date.localeCompare(b.tx_date) || a.created_at.localeCompare(b.created_at);
      case 'amount_desc':
        return entryTotalMinor(b) - entryTotalMinor(a);
      case 'amount_asc':
        return entryTotalMinor(a) - entryTotalMinor(b);
      case 'date_desc':
      default:
        return b.tx_date.localeCompare(a.tx_date) || b.created_at.localeCompare(a.created_at);
    }
  });
  return sorted;
}

export function groupEntries(
  entries: JournalEntry[],
  accounts: Account[],
  mode: GroupByMode,
): ActivityGroup[] {
  if (mode === 'none') return [];
  const acctById = new Map(accounts.map((a) => [a.id, a]));
  const map = new Map<string, ActivityGroup>();

  for (const e of entries) {
    let key = 'other';
    let label = 'Other';
    let sublabel: string | undefined;
    let budgetMinor: number | undefined;

    if (mode === 'category') {
      const cat = primaryCategoryLine(e);
      if (cat) {
        key = cat.account_id;
        label = cat.account_name;
        const acct = acctById.get(cat.account_id);
        sublabel = cat.account_type === 'expense' ? 'Expense category' : 'Income source';
        if (cat.account_type === 'expense' && acct && acct.monthly_budget_minor > 0) {
          budgetMinor = acct.monthly_budget_minor;
        }
      } else {
        key = `__action_${e.ux_action}`;
        label = e.ux_action === 'move' ? 'Transfers & Moves' : e.ux_action === 'sync' ? 'Balance Adjustments & Sync' : 'Other Non-Category';
        sublabel = 'Not counted in category budgets';
      }
    } else if (mode === 'account') {
      const acctLine = primaryAccountLine(e);
      if (acctLine) {
        key = acctLine.account_id;
        label = acctLine.account_name;
        const acct = acctById.get(acctLine.account_id);
        sublabel = acct ? `${acct.currency} · ${acct.subtype}` : acctLine.account_type;
      } else {
        key = '__no_account';
        label = 'Other Accounts';
      }
    } else if (mode === 'date') {
      key = e.tx_date;
      label = e.tx_date;
    } else if (mode === 'action') {
      key = e.ux_action || 'other';
      label = key.charAt(0).toUpperCase() + key.slice(1);
    }

    let grp = map.get(key);
    if (!grp) {
      grp = {
        key,
        label,
        sublabel,
        entries: [],
        totalMinor: 0,
        spendMinor: 0,
        incomeMinor: 0,
        budgetMinor,
      };
      map.set(key, grp);
    }
    const amt = entryTotalMinor(e);
    grp.entries.push(e);
    grp.totalMinor += amt;
    if (e.ux_action === 'spend') grp.spendMinor += amt;
    if (e.ux_action === 'income') grp.incomeMinor += amt;
  }

  const groups = Array.from(map.values()).map((g) => {
    if (g.budgetMinor && g.budgetMinor > 0) {
      g.budgetPct = Math.round((g.spendMinor / g.budgetMinor) * 100);
    }
    return g;
  });

  if (mode === 'date') {
    groups.sort((a, b) => b.key.localeCompare(a.key));
  } else {
    groups.sort((a, b) => b.totalMinor - a.totalMinor);
  }
  return groups;
}

export function countActiveFilters(filters: ActivityFilters): number {
  let n = 0;
  if (filters.accountId) n++;
  if (filters.categoryId) n++;
  if (filters.budgetStatus !== 'all') n++;
  if (filters.source) n++;
  if (filters.minAmountMinor > 0) n++;
  if (filters.maxAmountMinor > 0) n++;
  if (filters.dateFrom) n++;
  if (filters.dateTo) n++;
  if (filters.sortBy !== 'date_desc') n++;
  return n;
}
