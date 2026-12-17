import { describe, it, expect } from 'vitest';
import {
  DEFAULT_ACTIVITY_FILTERS,
  countActiveFilters,
  filterAndSortEntries,
  groupEntries,
} from './activityFilter';
import type { Account, JournalEntry } from './api';

const accounts: Account[] = [
  { id: 'bca', ledger_id: 'l1', name: 'BCA Checking', account_type: 'asset', subtype: 'checking', currency: 'IDR', monthly_budget_minor: 0, is_archived: false, balance_minor: 0, base_balance_minor: 0 },
  { id: 'cc', ledger_id: 'l1', name: 'Credit Card', account_type: 'liability', subtype: 'credit_card', currency: 'IDR', monthly_budget_minor: 0, is_archived: false, balance_minor: 0, base_balance_minor: 0 },
  { id: 'food', ledger_id: 'l1', name: 'Food & Dining', account_type: 'expense', subtype: 'general', currency: 'IDR', monthly_budget_minor: 100_000_00, is_archived: false, balance_minor: 0, base_balance_minor: 0 },
  { id: 'transport', ledger_id: 'l1', name: 'Transport', account_type: 'expense', subtype: 'general', currency: 'IDR', monthly_budget_minor: 500_000_00, is_archived: false, balance_minor: 0, base_balance_minor: 0 },
];

const entries: JournalEntry[] = [
  {
    id: 'e1', ledger_id: 'l1', tx_date: '2026-12-10', ux_action: 'spend', merchant: 'Ramen', description: 'Dinner', source: 'manual', created_at: '2026-12-10T10:00:00Z',
    lines: [
      { id: 'l1', account_id: 'food', account_name: 'Food & Dining', account_type: 'expense', amount_minor: 120_000_00, currency: 'IDR', fx_rate_micros: 1_000_000, base_amount_minor: 120_000_00 },
      { id: 'l2', account_id: 'cc', account_name: 'Credit Card', account_type: 'liability', amount_minor: -120_000_00, currency: 'IDR', fx_rate_micros: 1_000_000, base_amount_minor: -120_000_00 },
    ],
  },
  {
    id: 'e2', ledger_id: 'l1', tx_date: '2026-12-12', ux_action: 'spend', merchant: 'Grab', description: 'Ride', source: 'csv_import', created_at: '2026-12-12T10:00:00Z',
    lines: [
      { id: 'l3', account_id: 'transport', account_name: 'Transport', account_type: 'expense', amount_minor: 50_000_00, currency: 'IDR', fx_rate_micros: 1_000_000, base_amount_minor: 50_000_00 },
      { id: 'l4', account_id: 'bca', account_name: 'BCA Checking', account_type: 'asset', amount_minor: -50_000_00, currency: 'IDR', fx_rate_micros: 1_000_000, base_amount_minor: -50_000_00 },
    ],
  },
];

describe('activityFilter', () => {
  it('filters by over-budget category and amount range', () => {
    const over = filterAndSortEntries(entries, accounts, { ...DEFAULT_ACTIVITY_FILTERS, budgetStatus: 'over' });
    expect(over.map((e) => e.id)).toEqual(['e1']);

    const min100k = filterAndSortEntries(entries, accounts, { ...DEFAULT_ACTIVITY_FILTERS, minAmountMinor: 100_000_00 });
    expect(min100k.map((e) => e.id)).toEqual(['e1']);
    expect(countActiveFilters({ ...DEFAULT_ACTIVITY_FILTERS, budgetStatus: 'over', source: 'manual' })).toBe(2);
  });

  it('groups by category with budget percentage and by account', () => {
    const byCat = groupEntries(entries, accounts, 'category');
    expect(byCat[0].label).toBe('Food & Dining');
    expect(byCat[0].budgetMinor).toBe(100_000_00);
    expect(byCat[0].budgetPct).toBe(120);

    const byAcct = groupEntries(entries, accounts, 'account');
    expect(byAcct.map((g) => g.label)).toEqual(['Credit Card', 'BCA Checking']);
  });
});
