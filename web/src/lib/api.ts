export interface User {
  id: string;
  email: string;
  name: string;
  created_at: string;
}

export interface Ledger {
  id: string;
  name: string;
  kind: 'personal' | 'family';
  base_currency: string;
  monthly_expense_cap_minor: number;
  weekly_allowance_minor: number;
  role: 'owner' | 'editor' | 'viewer';
  created_at: string;
}

export interface Account {
  id: string;
  ledger_id: string;
  name: string;
  account_type: 'asset' | 'liability' | 'receivable' | 'equity' | 'income' | 'expense';
  subtype: string;
  currency: string;
  monthly_budget_minor: number;
  sort_order?: number;
  is_archived: boolean;
  balance_minor: number;
  base_balance_minor: number;
}

export interface Instrument {
  code: string;
  name: string;
  kind: string;
  unit_label: string;
  decimals: number;
  custom: boolean;
}

export interface Holding {
  account_id: string;
  name: string;
  code: string;
  kind: string;
  unit_label: string;
  decimals: number;
  quantity_minor: number;
  quantity: string;
  price_micros: number;
  price_date?: string;
  price_stale: boolean;
  book_value_minor: number;
  market_value_minor: number;
}

export interface JournalLine {
  id: string;
  account_id: string;
  account_name: string;
  account_type: string;
  amount_minor: number;
  currency: string;
  fx_rate_micros: number;
  base_amount_minor: number;
}

export interface JournalEntry {
  id: string;
  ledger_id: string;
  tx_date: string;
  ux_action: 'spend' | 'income' | 'move' | 'split' | 'sync' | 'pass_through';
  description: string;
  merchant: string;
  paid_by_user_id?: string;
  paid_by_name?: string;
  source: string;
  notes?: string;
  goal_id?: string | null;
  goal_name?: string;
  created_at: string;
  lines: JournalLine[];
}

export interface CategorySpend {
  account_id: string;
  name: string;
  spent_minor: number;
  monthly_budget_minor: number;
}

export interface MemberContribution {
  user_id: string;
  name: string;
  contributed_minor: number;
  spent_minor: number;
}

export interface LedgerSummary {
  ledger: Ledger;
  month: string;
  total_assets_minor: number;
  liquid_cash_minor: number;
  investment_assets_minor: number;
  receivables_minor: number;
  total_liabilities_minor: number;
  net_worth_minor: number;
  monthly_income_minor: number;
  monthly_expense_minor: number;
  monthly_surplus_minor: number;
  weekly_spent_minor: number;
  weekly_remaining_minor: number;
  monthly_remaining_minor: number;
  accounts: Account[];
  category_spends: CategorySpend[];
  member_contributions?: MemberContribution[];
}

export interface CheckResult {
  verdict: 'approve' | 'caution' | 'block';
  headline: string;
  reasons: string[];
  amount_minor: number;
  weekly_remaining_after_minor: number;
  monthly_remaining_after_minor: number;
  category_remaining_after_minor?: number;
  liquid_runway_months: number;
  goal_delay_days: number;
  emergency_at_risk: boolean;
}

export interface Goal {
  id: string;
  ledger_id: string;
  name: string;
  bucket_kind: string;
  target_minor: number;
  target_date?: string;
  funded_minor: number;
  remaining_minor: number;
  percent_funded: number;
  expected_yield_bps: number;
  risk_tier: string;
  vehicle_note: string;
  linked_account_ids: string[];
  tagged_entries_count?: number;
}

export interface PlannerProfile {
  ledger_id: string;
  current_salary_minor: number;
  target_salary_minor: number;
  side_income_minor: number;
  partner_income_minor: number;
  expense_cap_minor: number;
  goal_split_pct: number;
  parallel_split_pct: number;
  house_price_minor: number;
  house_dp_pct: number;
  house_closing_pct: number;
  wedding_target_minor: number;
  target_horizon_months: number;
  max_dsr_pct: number;
}

export interface GoalsOverview {
  goals: Goal[];
  profile: PlannerProfile;
  total_near_term_goal_target_minor: number;
  total_near_term_goal_funded_minor: number;
  parallel_portfolio_funded_minor: number;
  scenarios: {
    name: string;
    net_monthly_income_minor: number;
    monthly_surplus_minor: number;
    monthly_to_goals_minor: number;
    monthly_to_parallel_minor: number;
    months_to_fund_goals: number;
    parallel_wealth_at_horizon_minor: number;
  }[];
  kpr_stress_test: {
    label: string;
    loan_minor: number;
    annual_rate_pct: number;
    tenor_years: number;
    monthly_installment_minor: number;
    min_required_income_minor: number;
    dsr_pct: number;
    status: 'PASS' | 'FAIL';
  }[];
}

export interface JournalLineInput {
  account_id: string;
  amount_minor: number;
  currency: string;
  fx_rate_micros: number;
  base_amount_minor: number;
}

export interface RecordActionPayload {
  tx_date: string;
  ux_action: 'spend' | 'income' | 'move' | 'split' | 'sync';
  amount_minor?: number;
  currency?: string;
  fx_rate_micros?: number;
  from_account_id?: string;
  to_account_id?: string;
  description: string;
  merchant: string;
  idempotency_key?: string;
  notes?: string;
  goal_id?: string;
  lines?: JournalLineInput[];
}

export interface ParsedStatement {
  file_name: string;
  bank_format: string;
  account: string;
  sub_account: string;
  period: string;
  currency: string;
  opening_minor: number;
  total_credit_minor: number;
  total_debit_minor: number;
  closing_minor: number;
  residual_minor: number;
  transactions: {
    date: string;
    merchant: string;
    credit_minor: number;
    debit_minor: number;
    is_excluded: boolean;
    exclusion_reason?: string;
    category_hint: string;
    ux_action: string;
    dedup_hash: string;
  }[];
}

export interface AIConfig {
  provider: 'openai' | 'gemini' | 'anthropic' | 'ollama';
  base_url: string;
  model: string;
  has_api_key: boolean;
}

export interface APIKeyItem {
  id: string;
  name: string;
  key_prefix: string;
  scopes: string[];
  allowed_ledger_ids: string[];
  last_used_at?: string;
  created_at: string;
}

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), 15_000);
  try {
    const res = await fetch(path, {
      credentials: 'include',
      ...init,
      signal: init?.signal || controller.signal,
      headers: {
        ...(init?.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
        ...(init?.headers || {}),
      },
    });
    const text = await res.text();
    let data: any = {};
    if (text) {
      try {
        data = JSON.parse(text);
      } catch {
        data = { error: text.slice(0, 200) };
      }
    }
    if (!res.ok) {
      throw new ApiError(data.error || `Request failed (${res.status})`, res.status);
    }
    return data as T;
  } catch (err) {
    if (err instanceof DOMException && err.name === 'AbortError') {
      throw new ApiError('Request timed out (15s). Check server or Cloudflare DNS connection.', 408);
    }
    throw err;
  } finally {
    clearTimeout(timeoutId);
  }
}

export const api = {
  authProviders: () => request<{ email_password: boolean; google_oauth: boolean }>('/api/v1/auth/providers'),
  me: (opts?: { includeHome?: boolean; month?: string; ledgerId?: string }) => {
    const qs = new URLSearchParams();
    if (opts?.includeHome) qs.set('include_home', '1');
    if (opts?.month) qs.set('month', opts.month);
    if (opts?.ledgerId) qs.set('ledger_id', opts.ledgerId);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return request<{ user: User; ledgers: Ledger[]; summary?: LedgerSummary; entries?: JournalEntry[] }>(`/api/v1/auth/me${suffix}`);
  },
  register: (body: { email: string; name: string; password: string }) =>
    request<{ user: User; ledgers: Ledger[] }>('/api/v1/auth/register', { method: 'POST', body: JSON.stringify(body) }),
  login: (body: { email: string; password: string }) =>
    request<{ user: User; ledgers: Ledger[] }>('/api/v1/auth/login', { method: 'POST', body: JSON.stringify(body) }),
  logout: () => request<{ ok: boolean }>('/api/v1/auth/logout', { method: 'POST' }),

  listLedgers: () => request<{ ledgers: Ledger[] }>('/api/v1/ledgers'),
  createFamilyWallet: (body: { name: string; base_currency?: string; weekly_allowance_minor?: number; monthly_expense_cap_minor?: number }) =>
    request<Ledger>('/api/v1/ledgers/family', { method: 'POST', body: JSON.stringify(body) }),
  updateLedger: (ledgerId: string, body: { name?: string; weekly_allowance_minor?: number; monthly_expense_cap_minor?: number }) =>
    request<Ledger>(`/api/v1/ledgers/${ledgerId}`, { method: 'PATCH', body: JSON.stringify(body) }),
  listMembers: (ledgerId: string) =>
    request<{ members: { user_id: string; email: string; name: string; role: string; joined_at: string }[] }>(`/api/v1/ledgers/${ledgerId}/members`),
  createInvite: (ledgerId: string, body: { role: string; invited_email?: string }) =>
    request<{ token: string; invite_url: string; role: string }>(`/api/v1/ledgers/${ledgerId}/invites`, { method: 'POST', body: JSON.stringify(body) }),
  acceptInvite: (token: string) =>
    request<Ledger>('/api/v1/ledgers/invites/accept', { method: 'POST', body: JSON.stringify({ token }) }),
  transferPersonalToFamily: (body: {
    personal_ledger_id: string;
    personal_asset_account_id: string;
    family_ledger_id: string;
    family_asset_account_id: string;
    amount_minor: number;
    tx_date: string;
    description: string;
  }) => request('/api/v1/ledgers/transfer-to-family', { method: 'POST', body: JSON.stringify(body) }),

  getSummary: (ledgerId: string, month: string) =>
    request<LedgerSummary>(`/api/v1/ledgers/${ledgerId}/summary?month=${encodeURIComponent(month)}`),
  listAccounts: (ledgerId: string) =>
    request<{ accounts: Account[] }>(`/api/v1/ledgers/${ledgerId}/accounts`),
  instruments: (ledgerId: string) =>
    request<{ instruments: Instrument[] }>(`/api/v1/ledgers/${ledgerId}/instruments`),
  upsertInstrument: (ledgerId: string, body: { code: string; name: string; kind: string; unit_label: string; decimals: number }) =>
    request<Instrument>(`/api/v1/ledgers/${ledgerId}/instruments`, { method: 'POST', body: JSON.stringify(body) }),
  holdings: (ledgerId: string) =>
    request<{ holdings: Holding[] }>(`/api/v1/ledgers/${ledgerId}/holdings`),
  setPrice: (ledgerId: string, body: { code: string; price_micros: number; date?: string }) =>
    request<{ revaluation_entries: number }>(`/api/v1/ledgers/${ledgerId}/prices`, { method: 'POST', body: JSON.stringify(body) }),
  archiveAccount: (ledgerId: string, accountId: string) =>
    request<unknown>(`/api/v1/ledgers/${ledgerId}/accounts/${accountId}/archive`, { method: 'POST' }),
  reorderAccounts: (ledgerId: string, accountIds: string[]) =>
    request<{ reordered: number }>(`/api/v1/ledgers/${ledgerId}/accounts/order`, {
      method: 'PUT',
      body: JSON.stringify({ account_ids: accountIds }),
    }),
  updateAccount: (ledgerId: string, accountId: string, body: { name?: string; subtype?: string; monthly_budget_minor?: number }) =>
    request<Account>(`/api/v1/ledgers/${ledgerId}/accounts/${accountId}`, { method: 'PATCH', body: JSON.stringify(body) }),
  reconcileAccount: (
    ledgerId: string,
    accountId: string,
    body: { target_minor: number; price_micros?: number; date?: string; note?: string },
  ) =>
    request<{ entry: JournalEntry | null }>(`/api/v1/ledgers/${ledgerId}/accounts/${accountId}/reconcile`, {
      method: 'POST',
      body: JSON.stringify(body),
    }),
  createAccount: (ledgerId: string, body: { name: string; account_type: string; subtype: string; currency: string; monthly_budget_minor?: number }) =>
    request<Account>(`/api/v1/ledgers/${ledgerId}/accounts`, { method: 'POST', body: JSON.stringify(body) }),
  listEntries: (ledgerId: string, params?: { month?: string; action?: string; q?: string; account_id?: string; goal_id?: string }) => {
    const qs = new URLSearchParams();
    if (params?.month) qs.set('month', params.month);
    if (params?.action) qs.set('action', params.action);
    if (params?.q) qs.set('q', params.q);
    if (params?.account_id) qs.set('account_id', params.account_id);
    if (params?.goal_id) qs.set('goal_id', params.goal_id);
    return request<{ entries: JournalEntry[] }>(`/api/v1/ledgers/${ledgerId}/entries?${qs.toString()}`);
  },
  recordAction: (ledgerId: string, body: RecordActionPayload) =>
    request<JournalEntry>(`/api/v1/ledgers/${ledgerId}/entries`, { method: 'POST', body: JSON.stringify(body) }),
  updateEntry: (
    ledgerId: string,
    entryId: string,
    body: {
      tx_date?: string;
      ux_action?: 'spend' | 'income' | 'move' | 'split' | 'sync' | 'pass_through';
      merchant?: string;
      description?: string;
      notes?: string;
      goal_id?: string;
      amount_minor?: number;
      currency?: string;
      fx_rate_micros?: number;
      from_account_id?: string;
      to_account_id?: string;
      lines?: JournalLineInput[];
    },
  ) =>
    request<JournalEntry>(`/api/v1/ledgers/${ledgerId}/entries/${entryId}`, {
      method: 'PATCH',
      body: JSON.stringify(body),
    }),
  deleteEntry: (ledgerId: string, entryId: string) =>
    request<{ deleted: boolean }>(`/api/v1/ledgers/${ledgerId}/entries/${entryId}`, { method: 'DELETE' }),

  checkAffordability: (ledgerId: string, month: string, body: { amount_minor: number; item_name: string; category_account_id?: string }) =>
    request<CheckResult>(`/api/v1/ledgers/${ledgerId}/advisor/check?month=${encodeURIComponent(month)}`, { method: 'POST', body: JSON.stringify(body) }),
  askAdvisor: (ledgerId: string, month: string, body: { amount_minor: number; item_name: string; category_account_id?: string }) =>
    request<{ check: CheckResult; advice: string; used_ai: boolean }>(`/api/v1/ledgers/${ledgerId}/advisor/ask?month=${encodeURIComponent(month)}`, { method: 'POST', body: JSON.stringify(body) }),

  getGoals: (ledgerId: string) => request<GoalsOverview>(`/api/v1/ledgers/${ledgerId}/goals`),
  upsertGoal: (
    ledgerId: string,
    body: {
      id?: string;
      name: string;
      bucket_kind: string;
      target_minor: number;
      target_date?: string;
      expected_yield_bps?: number;
      risk_tier?: string;
      vehicle_note?: string;
      linked_account_ids?: string[];
    },
  ) =>
    request<Goal>(`/api/v1/ledgers/${ledgerId}/goals`, { method: 'POST', body: JSON.stringify(body) }),
  deleteGoal: (ledgerId: string, goalId: string) =>
    request<{ deleted: boolean }>(`/api/v1/ledgers/${ledgerId}/goals/${goalId}`, { method: 'DELETE' }),
  updatePlanner: (ledgerId: string, body: PlannerProfile) =>
    request<PlannerProfile>(`/api/v1/ledgers/${ledgerId}/planner`, { method: 'PUT', body: JSON.stringify(body) }),

  previewImport: (ledgerId: string, file: File, useAiFallback = false) => {
    const form = new FormData();
    form.append('file', file);
    if (useAiFallback) form.append('use_ai_fallback', 'true');
    return request<{ statements: ParsedStatement[] }>(`/api/v1/ledgers/${ledgerId}/imports/preview`, { method: 'POST', body: form });
  },
  commitImport: (ledgerId: string, statements: ParsedStatement[]) =>
    request<{ statement_imports_recorded: number; committed_entries: number; skipped_duplicates: number; excluded_logged: number }>(
      `/api/v1/ledgers/${ledgerId}/imports/commit`,
      { method: 'POST', body: JSON.stringify({ statements }) },
    ),
  listImports: (ledgerId: string) => request<{ imports: any[] }>(`/api/v1/ledgers/${ledgerId}/imports`),

  getAIConfig: () => request<{ config: AIConfig | null }>('/api/v1/ai/config'),
  saveAIConfig: (body: { provider: string; base_url: string; model: string; api_key: string }) =>
    request<{ config: AIConfig }>('/api/v1/ai/config', { method: 'PUT', body: JSON.stringify(body) }),
  deleteAIConfig: () => request<{ ok: boolean }>('/api/v1/ai/config', { method: 'DELETE' }),
  parseNaturalEntry: (text: string) =>
    request<{ ux_action: string; amount_minor: number; merchant: string; category_hint: string; account_hint: string; tx_date: string; used_ai: boolean }>(
      '/api/v1/ai/parse-entry',
      { method: 'POST', body: JSON.stringify({ text }) },
    ),

  listAPIKeys: () => request<{ api_keys: APIKeyItem[] }>('/api/v1/api-keys'),
  createAPIKey: (body: { name: string; scopes: string[]; allowed_ledger_ids: string[] }) =>
    request<{ id: string; api_key: string; key_prefix: string }>('/api/v1/api-keys', { method: 'POST', body: JSON.stringify(body) }),
  revokeAPIKey: (keyId: string) => request<{ ok: boolean }>(`/api/v1/api-keys/${keyId}`, { method: 'DELETE' }),
};
