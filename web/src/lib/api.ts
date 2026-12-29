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
  include_in_weekly_allowance?: boolean;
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
  include_in_weekly_allowance: boolean;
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
  weekly_excluded_spent_minor?: number;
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
  counts_toward_weekly?: boolean;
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

export interface ConnectorFieldMeta {
  key: string;
  label: string;
  type: 'text' | 'password' | 'email';
  placeholder?: string;
  required: boolean;
  default?: string;
  help?: string;
}

export interface ConnectorAuthMethodMeta {
  auth_type: 'app_password' | 'oauth2' | 'api_key';
  label: string;
  description: string;
  recommended: boolean;
  available: boolean;
  unavailable_reason?: string;
  scopes?: string[];
  fields?: ConnectorFieldMeta[];
}

export interface ConnectorProviderMeta {
  id: string;
  display_name: string;
  description: string;
  status: 'active' | 'coming_soon';
  auth_type: string;
  auth_methods?: ConnectorAuthMethodMeta[];
  capabilities?: string[];
  tools?: string[];
}

export interface ConnectionItem {
  id: string;
  user_id: string;
  ledger_id: string;
  provider: string;
  auth_type: 'app_password' | 'oauth2' | 'api_key';
  status: 'connected' | 'expired' | 'error' | 'disconnected';
  account_label: string;
  scopes: string[];
  config: Record<string, unknown>;
  token_expires_at?: string;
  last_synced_at?: string;
  last_error?: string;
  created_at: string;
  updated_at: string;
}

export interface AgentConversation {
  id: string;
  ledger_id: string;
  user_id: string;
  title: string;
  created_at: string;
  updated_at: string;
}

export interface AgentToolStep {
  step: number;
  name: string;
  arguments: string;
  result?: string;
  error?: string;
  duration_ms: number;
}

export interface AgentMessageRecord {
  id: string;
  conversation_id: string;
  role: 'user' | 'assistant' | 'tool';
  content: string;
  tool_steps?: AgentToolStep[];
  created_at: string;
}

export interface AgentChatResponse {
  conversation_id: string;
  reply: string;
  tool_steps: AgentToolStep[];
  entries_created: number;
  entries_staged: number;
}

export interface StagedEntry {
  id: string;
  ledger_id: string;
  user_id: string;
  conversation_id?: string;
  schedule_run_id?: string;
  status: 'pending' | 'approved' | 'rejected';
  tx_date: string;
  ux_action: 'spend' | 'income' | 'move' | 'split' | 'sync' | 'pass_through';
  amount_minor: number;
  currency: string;
  fx_rate_micros: number;
  from_account_id: string;
  from_account_name: string;
  from_account_type: string;
  to_account_id: string;
  to_account_name: string;
  to_account_type: string;
  merchant: string;
  description: string;
  notes?: string;
  idempotency_key: string;
  committed_entry_id?: string;
  created_at: string;
}

export interface AgentSchedule {
  id: string;
  ledger_id: string;
  created_by_user_id: string;
  name: string;
  description: string;
  cron_expr: string;
  timezone: string;
  status: 'active' | 'paused';
  prompt_template: string;
  allowed_connection_ids: string[];
  config: Record<string, unknown>;
  state: Record<string, unknown>;
  last_cursor_at?: string;
  last_run_at?: string;
  next_run_at: string;
  created_at: string;
  updated_at: string;
}

export interface AgentScheduleRun {
  id: string;
  schedule_id: string;
  status: 'running' | 'success' | 'failed';
  cursor_from?: string;
  cursor_to?: string;
  summary: string;
  tool_calls_count: number;
  entries_created: number;
  entries_staged: number;
  error_message?: string;
  started_at: string;
  finished_at?: string;
}

export class ApiError extends Error {
  status: number;
  constructor(message: string, status: number) {
    super(message);
    this.status = status;
  }
}

async function request<T>(path: string, init?: RequestInit & { timeoutMs?: number }): Promise<T> {
  const { timeoutMs = 15_000, ...fetchInit } = init || {};
  const controller = new AbortController();
  const timeoutId = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetch(path, {
      credentials: 'include',
      ...fetchInit,
      signal: fetchInit.signal || controller.signal,
      headers: {
        ...(fetchInit.body instanceof FormData ? {} : { 'Content-Type': 'application/json' }),
        ...(fetchInit.headers || {}),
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
      throw new ApiError(`Request timed out (${Math.round(timeoutMs / 1000)}s). Check server connection.`, 408);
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
  updateLedger: (
    ledgerId: string,
    body: {
      name?: string;
      weekly_allowance_minor?: number;
      monthly_expense_cap_minor?: number;
      weekly_category_ids?: string[];
    },
  ) =>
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
  updateAccount: (
    ledgerId: string,
    accountId: string,
    body: { name?: string; subtype?: string; monthly_budget_minor?: number; include_in_weekly_allowance?: boolean },
  ) =>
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
  createAccount: (
    ledgerId: string,
    body: {
      name: string;
      account_type: string;
      subtype: string;
      currency: string;
      monthly_budget_minor?: number;
      include_in_weekly_allowance?: boolean;
    },
  ) =>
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

  connectorsCatalog: (ledgerId: string) =>
    request<{ providers: ConnectorProviderMeta[] }>(`/api/v1/ledgers/${ledgerId}/connectors/catalog`),
  listConnections: (ledgerId: string) =>
    request<{ connections: ConnectionItem[] }>(`/api/v1/ledgers/${ledgerId}/connections`),
  createConnection: (
    ledgerId: string,
    body: {
      provider: string;
      auth_type: string;
      account_label?: string;
      credentials?: Record<string, string>;
      test_on_save?: boolean;
    },
  ) =>
    request<{ connection?: ConnectionItem; auth_url?: string; provider?: string }>(`/api/v1/ledgers/${ledgerId}/connections`, {
      method: 'POST',
      body: JSON.stringify(body),
      timeoutMs: 30_000,
    }),
  testConnection: (ledgerId: string, connId: string) =>
    request<{ connection: ConnectionItem }>(`/api/v1/ledgers/${ledgerId}/connections/${connId}/test`, {
      method: 'POST',
      timeoutMs: 30_000,
    }),
  deleteConnection: (ledgerId: string, connId: string) =>
    request<{ deleted: boolean }>(`/api/v1/ledgers/${ledgerId}/connections/${connId}`, { method: 'DELETE' }),

  listAgentConversations: (ledgerId: string) =>
    request<{ conversations: AgentConversation[] }>(`/api/v1/ledgers/${ledgerId}/agent/conversations`),
  getAgentConversation: (ledgerId: string, convId: string) =>
    request<{ conversation: AgentConversation; messages: AgentMessageRecord[] }>(
      `/api/v1/ledgers/${ledgerId}/agent/conversations/${convId}`,
    ),
  deleteAgentConversation: (ledgerId: string, convId: string) =>
    request<{ deleted: boolean }>(`/api/v1/ledgers/${ledgerId}/agent/conversations/${convId}`, { method: 'DELETE' }),
  agentChat: (ledgerId: string, body: { conversation_id?: string; message: string; mode?: 'review_queue' | 'auto_post' }) =>
    request<AgentChatResponse>(`/api/v1/ledgers/${ledgerId}/agent/chat`, {
      method: 'POST',
      body: JSON.stringify(body),
      timeoutMs: 95_000,
    }),

  listStagedEntries: (ledgerId: string, status = 'pending') =>
    request<{ staged_entries: StagedEntry[] }>(
      `/api/v1/ledgers/${ledgerId}/agent/staged?status=${encodeURIComponent(status)}`,
    ),
  approveStagedEntry: (ledgerId: string, stagedId: string) =>
    request<{ staged_entry: StagedEntry; entry: JournalEntry }>(
      `/api/v1/ledgers/${ledgerId}/agent/staged/${stagedId}/approve`,
      { method: 'POST' },
    ),
  approveAllStagedEntries: (ledgerId: string) =>
    request<{ approved_count: number; entries: JournalEntry[] }>(
      `/api/v1/ledgers/${ledgerId}/agent/staged/approve-all`,
      { method: 'POST' },
    ),
  rejectStagedEntry: (ledgerId: string, stagedId: string) =>
    request<{ staged_entry: StagedEntry }>(`/api/v1/ledgers/${ledgerId}/agent/staged/${stagedId}/reject`, {
      method: 'POST',
    }),

  listSchedules: (ledgerId: string) =>
    request<{ schedules: AgentSchedule[] }>(`/api/v1/ledgers/${ledgerId}/schedules`),
  listScheduleRuns: (ledgerId: string, scheduleId: string) =>
    request<{ runs: AgentScheduleRun[] }>(`/api/v1/ledgers/${ledgerId}/schedules/${scheduleId}/runs`),
  stopSchedule: (ledgerId: string, scheduleId: string) =>
    request<{ schedule: AgentSchedule }>(`/api/v1/ledgers/${ledgerId}/schedules/${scheduleId}/stop`, { method: 'POST' }),
  deleteSchedule: (ledgerId: string, scheduleId: string) =>
    request<{ deleted: boolean }>(`/api/v1/ledgers/${ledgerId}/schedules/${scheduleId}`, { method: 'DELETE' }),
};
