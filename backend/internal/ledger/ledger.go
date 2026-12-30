package ledger

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
)

const FXScale = int64(1_000_000)

var (
	ErrForbidden      = errors.New("forbidden")
	ErrNotFound       = errors.New("not found")
	ErrUnbalanced     = errors.New("journal entry base amounts must sum to zero")
	ErrInvalidAction  = errors.New("invalid action")
	ErrInvalidAccount = errors.New("account does not belong to ledger")
	ErrInviteInvalid  = errors.New("invite invalid or expired")
)

type Ledger struct {
	ID                     uuid.UUID `json:"id"`
	Name                   string    `json:"name"`
	Kind                   string    `json:"kind"` // personal | family
	BaseCurrency           string    `json:"base_currency"`
	MonthlyExpenseCapMinor int64     `json:"monthly_expense_cap_minor"`
	WeeklyAllowanceMinor   int64     `json:"weekly_allowance_minor"`
	Role                   string    `json:"role"` // caller's role
	CreatedAt              time.Time `json:"created_at"`
}

type Member struct {
	UserID   uuid.UUID `json:"user_id"`
	Email    string    `json:"email"`
	Name     string    `json:"name"`
	Role     string    `json:"role"`
	JoinedAt time.Time `json:"joined_at"`
}

type Account struct {
	ID                       uuid.UUID `json:"id"`
	LedgerID                 uuid.UUID `json:"ledger_id"`
	Name                     string    `json:"name"`
	AccountType              string    `json:"account_type"`
	Subtype                  string    `json:"subtype"`
	Currency                 string    `json:"currency"`
	MonthlyBudgetMinor       int64     `json:"monthly_budget_minor"`
	IncludeInWeeklyAllowance bool      `json:"include_in_weekly_allowance"`
	SortOrder                int       `json:"sort_order"`
	IsArchived               bool      `json:"is_archived"`
	BalanceMinor             int64     `json:"balance_minor"`      // native currency signed sum
	BaseBalanceMinor         int64     `json:"base_balance_minor"` // base currency signed sum
}

type JournalLineInput struct {
	AccountID       uuid.UUID `json:"account_id"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	FXRateMicros    int64     `json:"fx_rate_micros"`
	BaseAmountMinor int64     `json:"base_amount_minor"`
}

type RecordActionInput struct {
	TxDate         string             `json:"tx_date"`   // YYYY-MM-DD
	UXAction       string             `json:"ux_action"` // spend | income | move | split | sync | pass_through
	AmountMinor    int64              `json:"amount_minor"`
	Currency       string             `json:"currency"`
	FXRateMicros   int64              `json:"fx_rate_micros"` // defaults to 1_000_000
	FromAccountID  uuid.UUID          `json:"from_account_id"`
	ToAccountID    uuid.UUID          `json:"to_account_id"`
	Description    string             `json:"description"`
	Merchant       string             `json:"merchant"`
	PaidByUserID   *uuid.UUID         `json:"paid_by_user_id"`
	Source         string             `json:"source"`
	SourceFile     string             `json:"source_file"`
	DedupHash      string             `json:"dedup_hash"`
	IdempotencyKey string             `json:"idempotency_key"`
	Notes          string             `json:"notes"`
	GoalID         *uuid.UUID         `json:"goal_id,omitempty"`
	Lines          []JournalLineInput `json:"lines,omitempty"` // optional explicit balanced multi-line entry
}

type JournalLine struct {
	ID              uuid.UUID `json:"id"`
	AccountID       uuid.UUID `json:"account_id"`
	AccountName     string    `json:"account_name"`
	AccountType     string    `json:"account_type"`
	AmountMinor     int64     `json:"amount_minor"`
	Currency        string    `json:"currency"`
	FXRateMicros    int64     `json:"fx_rate_micros"`
	BaseAmountMinor int64     `json:"base_amount_minor"`
}

type JournalEntry struct {
	ID             uuid.UUID     `json:"id"`
	LedgerID       uuid.UUID     `json:"ledger_id"`
	TxDate         string        `json:"tx_date"`
	UXAction       string        `json:"ux_action"`
	Description    string        `json:"description"`
	Merchant       string        `json:"merchant"`
	PaidByUserID   *uuid.UUID    `json:"paid_by_user_id,omitempty"`
	PaidByName     string        `json:"paid_by_name,omitempty"`
	Source         string        `json:"source"`
	SourceFile     string        `json:"source_file,omitempty"`
	DedupHash      string        `json:"dedup_hash,omitempty"`
	IdempotencyKey string        `json:"idempotency_key,omitempty"`
	Notes          string        `json:"notes,omitempty"`
	GoalID         *uuid.UUID    `json:"goal_id,omitempty"`
	GoalName       string        `json:"goal_name,omitempty"`
	CreatedAt      time.Time     `json:"created_at"`
	Lines          []JournalLine `json:"lines"`
}

type CategorySpend struct {
	AccountID                uuid.UUID `json:"account_id"`
	Name                     string    `json:"name"`
	SpentMinor               int64     `json:"spent_minor"`
	MonthlyBudgetMinor       int64     `json:"monthly_budget_minor"`
	IncludeInWeeklyAllowance bool      `json:"include_in_weekly_allowance"`
}

type MemberContribution struct {
	UserID           uuid.UUID `json:"user_id"`
	Name             string    `json:"name"`
	ContributedMinor int64     `json:"contributed_minor"`
	SpentMinor       int64     `json:"spent_minor"`
}

type Summary struct {
	Ledger                   Ledger               `json:"ledger"`
	Month                    string               `json:"month"`
	TotalAssetsMinor         int64                `json:"total_assets_minor"`
	LiquidCashMinor          int64                `json:"liquid_cash_minor"`
	InvestmentAssetsMinor    int64                `json:"investment_assets_minor"`
	ReceivablesMinor         int64                `json:"receivables_minor"`
	TotalLiabilitiesMinor    int64                `json:"total_liabilities_minor"` // positive debt owed
	NetWorthMinor            int64                `json:"net_worth_minor"`
	MonthlyIncomeMinor       int64                `json:"monthly_income_minor"`
	MonthlyExpenseMinor      int64                `json:"monthly_expense_minor"`
	MonthlySurplusMinor      int64                `json:"monthly_surplus_minor"`
	WeeklySpentMinor         int64                `json:"weekly_spent_minor"`
	WeeklyExcludedSpentMinor int64                `json:"weekly_excluded_spent_minor"`
	WeeklyRemainingMinor     int64                `json:"weekly_remaining_minor"`
	MonthlyRemainingMinor    int64                `json:"monthly_remaining_minor"`
	Accounts                 []Account            `json:"accounts"`
	CategorySpends           []CategorySpend      `json:"category_spends"`
	MemberContributions      []MemberContribution `json:"member_contributions,omitempty"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func roleRank(role string) int {
	switch role {
	case "owner":
		return 3
	case "editor":
		return 2
	case "viewer":
		return 1
	default:
		return 0
	}
}

func (s *Service) RequireRole(ctx context.Context, ledgerID, userID uuid.UUID, minRole string) (string, error) {
	var role string
	err := s.pool.QueryRow(ctx, `
		SELECT role FROM ledger_members WHERE ledger_id = $1 AND user_id = $2
	`, ledgerID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrForbidden
	}
	if err != nil {
		return "", err
	}
	if roleRank(role) < roleRank(minRole) {
		return role, ErrForbidden
	}
	return role, nil
}

// ProvisionPersonalLedger creates an isolated Personal Ledger with practical starter Accounts, Goals, and Planner Profile.
func (s *Service) ProvisionPersonalLedger(ctx context.Context, tx pgx.Tx, user auth.User) error {
	var ledgerID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO ledgers (name, kind, base_currency, monthly_expense_cap_minor, weekly_allowance_minor, created_by)
		VALUES ($1, 'personal', 'IDR', 1000000000, 100000000, $2)
		RETURNING id
	`, "Personal", user.ID).Scan(&ledgerID)
	if err != nil {
		return fmt.Errorf("create personal ledger: %w", err)
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger_members (ledger_id, user_id, role) VALUES ($1, $2, 'owner')
	`, ledgerID, user.ID); err != nil {
		return fmt.Errorf("add ledger owner: %w", err)
	}
	return s.seedDefaultAccountsAndGoals(ctx, tx, ledgerID, "personal")
}

func (s *Service) seedDefaultAccountsAndGoals(ctx context.Context, tx pgx.Tx, ledgerID uuid.UUID, kind string) error {
	type acctSeed struct {
		name, typ, sub, cur string
		budget              int64
		includeInWeekly     bool
	}
	seeds := []acctSeed{
		// Liquid & Cash Assets
		{"Bank Checking", "asset", "checking", "IDR", 0, true},
		{"Payroll Account", "asset", "checking", "IDR", 0, true},
		{"E-Wallet", "asset", "ewallet", "IDR", 0, true},
		{"Cash", "asset", "cash", "IDR", 0, true},
		{"USD Savings", "asset", "fx_cash", "USD", 0, true},
		// Goal & Investment Assets
		{"Emergency Fund (RDPU)", "asset", "rdpu", "IDR", 0, true},
		{"Wedding Fund (RDPU)", "asset", "rdpu", "IDR", 0, true},
		{"House DP & Closing (SBN)", "asset", "sbn", "IDR", 0, true},
		{"Parallel Portfolio (RDPT/Index)", "asset", "rdpt", "IDR", 0, true},
		{"Gold Holdings", "asset", "gold", "IDR", 0, true},
		// Liabilities & Receivables & Equity
		{"Credit Card", "liability", "credit_card", "IDR", 0, true},
		{"Partner / Friend Splits", "receivable", "partner_split", "IDR", 0, true},
		{"Opening Balance / Valuation", "equity", "opening", "IDR", 0, true},
		{"Pass-Through Clearing", "equity", "pass_through", "IDR", 0, true},
		// Income
		{"Salary", "income", "salary", "IDR", 0, true},
		{"Side / Freelance Income", "income", "freelance", "IDR", 0, true},
		{"Cashback & Interest", "income", "interest", "IDR", 0, true},
		// Simplified Expense Categories (8 core buckets: discretionary included in weekly allowance, fixed/recurring excluded by default)
		{"Food & Dining", "expense", "category", "IDR", 200000000, true},
		{"Transport & Fuel", "expense", "category", "IDR", 150000000, true},
		{"Shopping & Retail", "expense", "category", "IDR", 100000000, true},
		{"Bills & Utilities", "expense", "category", "IDR", 100000000, false},
		{"Family Support & Insurance", "expense", "category", "IDR", 200000000, false},
		{"Subscriptions & Tech", "expense", "category", "IDR", 50000000, false},
		{"Health & Grooming", "expense", "category", "IDR", 50000000, true},
		{"Entertainment & Misc", "expense", "category", "IDR", 50000000, true},
	}

	if kind == "family" {
		seeds = append(seeds, acctSeed{"Member Contributions", "income", "contribution", "IDR", 0, true})
	}

	idsByName := make(map[string]uuid.UUID, len(seeds))
	for _, a := range seeds {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `
			INSERT INTO accounts (ledger_id, name, account_type, subtype, currency, monthly_budget_minor, include_in_weekly_allowance)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
			ON CONFLICT (ledger_id, name, account_type) DO UPDATE SET subtype = EXCLUDED.subtype
			RETURNING id
		`, ledgerID, a.name, a.typ, a.sub, a.cur, a.budget, a.includeInWeekly).Scan(&id)
		if err != nil {
			return fmt.Errorf("seed account %s: %w", a.name, err)
		}
		idsByName[a.name] = id
	}

	if _, err := tx.Exec(ctx, `INSERT INTO planner_profiles (ledger_id) VALUES ($1) ON CONFLICT DO NOTHING`, ledgerID); err != nil {
		return fmt.Errorf("seed planner profile: %w", err)
	}

	if kind == "personal" {
		goalSeeds := []struct {
			name, kind, risk, vehicle string
			target                    int64
			yieldBps                  int
			acctNames                 []string
		}{
			{"Emergency Fund (6x Expenses)", "emergency", "low", "IDR Money Market Fund (RDPU, T+2)", 6000000000, 500, []string{"Emergency Fund (RDPU)"}},
			{"Wedding Fund", "wedding", "low", "IDR RDPU / Short-Term Deposito", 20000000000, 500, []string{"Wedding Fund (RDPU)"}},
			{"House DP + Closing (Rp 1.0B)", "house_dp", "low", "Retail SBN (ORI/SR/SBR/ST) + RDPU", 27000000000, 580, []string{"House DP & Closing (SBN)"}},
			{"Parallel Portfolio (Low-Mod Risk)", "parallel_portfolio", "low_moderate", "75% RDPT Bond Fund + 25% Broad Index / Gold", 10000000000, 750, []string{"Parallel Portfolio (RDPT/Index)", "Gold Holdings"}},
		}
		for _, g := range goalSeeds {
			linked := make([]uuid.UUID, 0, len(g.acctNames))
			for _, n := range g.acctNames {
				if id, ok := idsByName[n]; ok {
					linked = append(linked, id)
				}
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO goals (ledger_id, name, bucket_kind, target_minor, expected_yield_bps, risk_tier, vehicle_note, linked_account_ids)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			`, ledgerID, g.name, g.kind, g.target, g.yieldBps, g.risk, g.vehicle, linked); err != nil {
				return fmt.Errorf("seed goal %s: %w", g.name, err)
			}
		}
	}
	return nil
}

func (s *Service) ListUserLedgers(ctx context.Context, userID uuid.UUID) ([]Ledger, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT l.id, l.name, l.kind, l.base_currency, l.monthly_expense_cap_minor, l.weekly_allowance_minor, m.role, l.created_at
		FROM ledgers l
		JOIN ledger_members m ON m.ledger_id = l.id
		WHERE m.user_id = $1
		ORDER BY (l.kind = 'personal') DESC, l.created_at ASC
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Ledger, 0)
	for rows.Next() {
		var l Ledger
		if err := rows.Scan(&l.ID, &l.Name, &l.Kind, &l.BaseCurrency, &l.MonthlyExpenseCapMinor, &l.WeeklyAllowanceMinor, &l.Role, &l.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *Service) UpdateLedgerCaps(ctx context.Context, ledgerID uuid.UUID, weeklyMinor, monthlyMinor int64, name string, weeklyCategoryIDs *[]uuid.UUID) (Ledger, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Ledger{}, err
	}
	defer tx.Rollback(ctx)

	var l Ledger
	err = tx.QueryRow(ctx, `
		UPDATE ledgers
		SET weekly_allowance_minor = CASE WHEN $2 > 0 THEN $2 ELSE weekly_allowance_minor END,
		    monthly_expense_cap_minor = CASE WHEN $3 > 0 THEN $3 ELSE monthly_expense_cap_minor END,
		    name = CASE WHEN $4 <> '' THEN $4 ELSE name END
		WHERE id = $1
		RETURNING id, name, kind, base_currency, monthly_expense_cap_minor, weekly_allowance_minor, created_at
	`, ledgerID, weeklyMinor, monthlyMinor, strings.TrimSpace(name)).Scan(
		&l.ID, &l.Name, &l.Kind, &l.BaseCurrency, &l.MonthlyExpenseCapMinor, &l.WeeklyAllowanceMinor, &l.CreatedAt,
	)
	if err != nil {
		return Ledger{}, err
	}

	if weeklyCategoryIDs != nil {
		ids := *weeklyCategoryIDs
		if ids == nil {
			ids = []uuid.UUID{}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE accounts
			SET include_in_weekly_allowance = (id = ANY($2))
			WHERE ledger_id = $1
			  AND account_type = 'expense'
			  AND subtype <> 'family_transfer'
			  AND is_archived = FALSE
		`, ledgerID, ids); err != nil {
			return Ledger{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Ledger{}, err
	}
	return l, nil
}

func (s *Service) CreateFamilyWallet(ctx context.Context, ownerID uuid.UUID, name, baseCurrency string, weeklyMinor, monthlyMinor int64) (Ledger, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Ledger{}, errors.New("family wallet name is required")
	}
	if baseCurrency == "" {
		baseCurrency = "IDR"
	}
	if weeklyMinor <= 0 {
		weeklyMinor = 150000000
	}
	if monthlyMinor <= 0 {
		monthlyMinor = 600000000
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Ledger{}, err
	}
	defer tx.Rollback(ctx)

	var l Ledger
	err = tx.QueryRow(ctx, `
		INSERT INTO ledgers (name, kind, base_currency, monthly_expense_cap_minor, weekly_allowance_minor, created_by)
		VALUES ($1, 'family', $2, $3, $4, $5)
		RETURNING id, name, kind, base_currency, monthly_expense_cap_minor, weekly_allowance_minor, created_at
	`, name, strings.ToUpper(baseCurrency), monthlyMinor, weeklyMinor, ownerID).Scan(
		&l.ID, &l.Name, &l.Kind, &l.BaseCurrency, &l.MonthlyExpenseCapMinor, &l.WeeklyAllowanceMinor, &l.CreatedAt,
	)
	if err != nil {
		return Ledger{}, err
	}
	l.Role = "owner"

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger_members (ledger_id, user_id, role) VALUES ($1, $2, 'owner')
	`, l.ID, ownerID); err != nil {
		return Ledger{}, err
	}
	if err := s.seedDefaultAccountsAndGoals(ctx, tx, l.ID, "family"); err != nil {
		return Ledger{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Ledger{}, err
	}
	return l, nil
}

func (s *Service) CreateInvite(ctx context.Context, ledgerID, creatorID uuid.UUID, role, invitedEmail string) (string, error) {
	if role != "owner" && role != "editor" && role != "viewer" {
		return "", errors.New("invalid role")
	}
	var kind string
	if err := s.pool.QueryRow(ctx, `SELECT kind FROM ledgers WHERE id = $1`, ledgerID).Scan(&kind); err != nil {
		return "", err
	}
	if kind != "family" {
		return "", errors.New("cannot invite members to a personal ledger")
	}
	rawToken, err := auth.RandomToken(24)
	if err != nil {
		return "", err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO ledger_invites (ledger_id, token_hash, role, invited_email, created_by, expires_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, NOW() + INTERVAL '7 days')
	`, ledgerID, auth.HashToken(rawToken), role, strings.ToLower(strings.TrimSpace(invitedEmail)), creatorID)
	return rawToken, err
}

func (s *Service) AcceptInvite(ctx context.Context, userID uuid.UUID, rawToken string) (Ledger, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Ledger{}, err
	}
	defer tx.Rollback(ctx)

	var inviteID, ledgerID uuid.UUID
	var role string
	var invitedEmail *string
	err = tx.QueryRow(ctx, `
		SELECT id, ledger_id, role, invited_email
		FROM ledger_invites
		WHERE token_hash = $1 AND expires_at > NOW() AND accepted_at IS NULL
		FOR UPDATE
	`, auth.HashToken(rawToken)).Scan(&inviteID, &ledgerID, &role, &invitedEmail)
	if errors.Is(err, pgx.ErrNoRows) {
		return Ledger{}, ErrInviteInvalid
	}
	if err != nil {
		return Ledger{}, err
	}
	if invitedEmail != nil && strings.TrimSpace(*invitedEmail) != "" {
		var userEmail string
		if err := tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&userEmail); err != nil {
			return Ledger{}, err
		}
		if !strings.EqualFold(strings.TrimSpace(userEmail), strings.TrimSpace(*invitedEmail)) {
			return Ledger{}, ErrForbidden
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO ledger_members (ledger_id, user_id, role)
		VALUES ($1, $2, $3)
		ON CONFLICT (ledger_id, user_id) DO UPDATE
		SET role = CASE WHEN ledger_members.role = 'owner' THEN 'owner' ELSE EXCLUDED.role END
	`, ledgerID, userID, role); err != nil {
		return Ledger{}, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE ledger_invites SET accepted_by = $1, accepted_at = NOW() WHERE id = $2
	`, userID, inviteID); err != nil {
		return Ledger{}, err
	}

	var l Ledger
	err = tx.QueryRow(ctx, `
		SELECT id, name, kind, base_currency, monthly_expense_cap_minor, weekly_allowance_minor, created_at
		FROM ledgers WHERE id = $1
	`, ledgerID).Scan(&l.ID, &l.Name, &l.Kind, &l.BaseCurrency, &l.MonthlyExpenseCapMinor, &l.WeeklyAllowanceMinor, &l.CreatedAt)
	if err != nil {
		return Ledger{}, err
	}
	l.Role = role
	if err := tx.Commit(ctx); err != nil {
		return Ledger{}, err
	}
	return l, nil
}

func (s *Service) ListMembers(ctx context.Context, ledgerID uuid.UUID) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT u.id, u.email, u.name, m.role, m.joined_at
		FROM ledger_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.ledger_id = $1
		ORDER BY m.joined_at ASC
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Member, 0)
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.Email, &m.Name, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Service) UpdateMemberRole(ctx context.Context, ledgerID, targetUserID uuid.UUID, role string) error {
	if role != "owner" && role != "editor" && role != "viewer" {
		return errors.New("invalid role")
	}
	tag, err := s.pool.Exec(ctx, `UPDATE ledger_members SET role = $3 WHERE ledger_id = $1 AND user_id = $2`, ledgerID, targetUserID, role)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) ListAccounts(ctx context.Context, ledgerID uuid.UUID) ([]Account, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT a.id, a.ledger_id, a.name, a.account_type, a.subtype, a.currency, a.monthly_budget_minor, a.include_in_weekly_allowance, a.sort_order, a.is_archived,
		       COALESCE(SUM(jl.amount_minor), 0) AS bal,
		       COALESCE(SUM(jl.base_amount_minor), 0) AS base_bal
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		WHERE a.ledger_id = $1 AND a.is_archived = FALSE
		GROUP BY a.id
		ORDER BY CASE WHEN a.sort_order > 0 THEN 0 ELSE 1 END, a.sort_order ASC, a.account_type, a.name
	`, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Account, 0)
	for rows.Next() {
		var a Account
		if err := rows.Scan(&a.ID, &a.LedgerID, &a.Name, &a.AccountType, &a.Subtype, &a.Currency, &a.MonthlyBudgetMinor, &a.IncludeInWeeklyAllowance, &a.SortOrder, &a.IsArchived, &a.BalanceMinor, &a.BaseBalanceMinor); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s *Service) CreateAccount(ctx context.Context, ledgerID uuid.UUID, name, accountType, subtype, currency string, monthlyBudgetMinor int64, includeInWeeklyAllowance *bool) (Account, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Account{}, errors.New("account name is required")
	}
	if currency == "" {
		currency = "IDR"
	}
	if subtype == "" {
		subtype = "general"
	}
	includeWeekly := true
	if includeInWeeklyAllowance != nil {
		includeWeekly = *includeInWeeklyAllowance
	} else if subtype == "family_transfer" {
		includeWeekly = false
	}
	var a Account
	err := s.pool.QueryRow(ctx, `
		INSERT INTO accounts (ledger_id, name, account_type, subtype, currency, monthly_budget_minor, include_in_weekly_allowance)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, ledger_id, name, account_type, subtype, currency, monthly_budget_minor, include_in_weekly_allowance, sort_order, is_archived
	`, ledgerID, name, accountType, subtype, strings.ToUpper(currency), monthlyBudgetMinor, includeWeekly).Scan(
		&a.ID, &a.LedgerID, &a.Name, &a.AccountType, &a.Subtype, &a.Currency, &a.MonthlyBudgetMinor, &a.IncludeInWeeklyAllowance, &a.SortOrder, &a.IsArchived,
	)
	return a, err
}

func computeBaseMinor(amountMinor, fxRateMicros int64) int64 {
	if fxRateMicros <= 0 {
		fxRateMicros = FXScale
	}
	// Overflow-safe exact integer rounding to nearest minor unit via math/big
	prod := new(big.Int).Mul(big.NewInt(amountMinor), big.NewInt(fxRateMicros))
	half := big.NewInt(FXScale / 2)
	if prod.Sign() >= 0 {
		prod.Add(prod, half)
	} else {
		prod.Sub(prod, half)
	}
	return new(big.Int).Quo(prod, big.NewInt(FXScale)).Int64()
}

// RecordAction validates and commits a balanced double-entry Journal Entry atomically.
func (s *Service) RecordAction(ctx context.Context, ledgerID, actorUserID uuid.UUID, in RecordActionInput) (JournalEntry, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, err
	}
	defer tx.Rollback(ctx)

	entryID, err := s.recordActionInTx(ctx, tx, ledgerID, actorUserID, in)
	if err != nil {
		return JournalEntry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return JournalEntry{}, err
	}
	return s.GetJournalEntry(ctx, ledgerID, entryID)
}

func (s *Service) recordActionInTx(ctx context.Context, tx pgx.Tx, ledgerID, actorUserID uuid.UUID, in RecordActionInput) (uuid.UUID, error) {
	if in.TxDate == "" {
		in.TxDate = time.Now().Format("2006-01-02")
	}
	if _, err := time.Parse("2006-01-02", in.TxDate); err != nil {
		return uuid.Nil, fmt.Errorf("invalid tx_date (expected YYYY-MM-DD): %w", err)
	}
	if in.Source == "" {
		in.Source = "manual"
	}
	if in.PaidByUserID == nil {
		in.PaidByUserID = &actorUserID
	}

	// Idempotency check (for Offline Outbox & retries)
	if in.IdempotencyKey != "" {
		var existingID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM journal_entries WHERE ledger_id = $1 AND idempotency_key = $2
		`, ledgerID, in.IdempotencyKey).Scan(&existingID)
		if err == nil {
			return existingID, nil
		}
	}
	// Dedup hash check (for Statement Imports)
	if in.DedupHash != "" {
		var existingID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM journal_entries WHERE ledger_id = $1 AND dedup_hash = $2
		`, ledgerID, in.DedupHash).Scan(&existingID)
		if err == nil {
			return existingID, nil
		}
	}

	var ledgerBaseCurrency string
	if err := tx.QueryRow(ctx, `SELECT base_currency FROM ledgers WHERE id = $1`, ledgerID).Scan(&ledgerBaseCurrency); err != nil {
		return uuid.Nil, ErrNotFound
	}
	if ledgerBaseCurrency == "" {
		ledgerBaseCurrency = "IDR"
	}

	lines := in.Lines
	if len(lines) == 0 {
		if in.AmountMinor <= 0 {
			return uuid.Nil, errors.New("amount_minor must be positive")
		}
		if in.FromAccountID == uuid.Nil || in.ToAccountID == uuid.Nil {
			return uuid.Nil, errors.New("from_account_id and to_account_id are required")
		}
		if in.FromAccountID == in.ToAccountID {
			return uuid.Nil, errors.New("from_account_id and to_account_id must differ")
		}
		cur := strings.ToUpper(strings.TrimSpace(in.Currency))
		if cur == "" {
			cur = ledgerBaseCurrency
		}
		fx := in.FXRateMicros
		if fx <= 0 {
			fx = FXScale
		}
		baseAmt := computeBaseMinor(in.AmountMinor, fx)

		switch in.UXAction {
		case "spend", "income", "move", "split", "sync", "pass_through":
			lines = []JournalLineInput{
				{AccountID: in.ToAccountID, AmountMinor: in.AmountMinor, Currency: cur, FXRateMicros: fx, BaseAmountMinor: baseAmt},
				{AccountID: in.FromAccountID, AmountMinor: -in.AmountMinor, Currency: cur, FXRateMicros: fx, BaseAmountMinor: -baseAmt},
			}
		default:
			return uuid.Nil, ErrInvalidAction
		}
	}

	if len(lines) < 2 {
		return uuid.Nil, ErrUnbalanced
	}

	var baseSum int64
	for i := range lines {
		if lines[i].FXRateMicros <= 0 {
			lines[i].FXRateMicros = FXScale
		}
		if lines[i].Currency == "" {
			lines[i].Currency = ledgerBaseCurrency
		}
		if lines[i].BaseAmountMinor == 0 && lines[i].AmountMinor != 0 {
			lines[i].BaseAmountMinor = computeBaseMinor(lines[i].AmountMinor, lines[i].FXRateMicros)
		}
		baseSum += lines[i].BaseAmountMinor
	}
	if baseSum != 0 {
		return uuid.Nil, fmt.Errorf("%w (sum=%d)", ErrUnbalanced, baseSum)
	}

	// Verify EVERY account belongs to this exact ledger (prevents cross-ledger tampering)
	for i, l := range lines {
		var acctLedger uuid.UUID
		var acctCur string
		err := tx.QueryRow(ctx, `SELECT ledger_id, currency FROM accounts WHERE id = $1`, l.AccountID).Scan(&acctLedger, &acctCur)
		if err != nil || acctLedger != ledgerID {
			return uuid.Nil, ErrInvalidAccount
		}
		// If account's native currency is the ledger base currency while the line is foreign, store native base units on that leg
		if acctCur != l.Currency && acctCur == ledgerBaseCurrency {
			lines[i].Currency = acctCur
			lines[i].AmountMinor = l.BaseAmountMinor
			lines[i].FXRateMicros = FXScale
		}
	}

	var dedupPtr, idemPtr *string
	if in.DedupHash != "" {
		dedupPtr = &in.DedupHash
	}
	if in.IdempotencyKey != "" {
		idemPtr = &in.IdempotencyKey
	}

	var goalPtr *uuid.UUID
	if in.GoalID != nil && *in.GoalID != uuid.Nil {
		var ok bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM goals WHERE id = $1 AND ledger_id = $2)`, *in.GoalID, ledgerID).Scan(&ok); err != nil || !ok {
			return uuid.Nil, errors.New("goal does not belong to this ledger")
		}
		goalPtr = in.GoalID
	}

	var entryID uuid.UUID
	err := tx.QueryRow(ctx, `
		INSERT INTO journal_entries (
			ledger_id, tx_date, ux_action, description, merchant, paid_by_user_id,
			source, source_file, dedup_hash, idempotency_key, notes, goal_id, created_by
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		RETURNING id
	`, ledgerID, in.TxDate, in.UXAction, in.Description, in.Merchant, in.PaidByUserID,
		in.Source, in.SourceFile, dedupPtr, idemPtr, in.Notes, goalPtr, actorUserID).Scan(&entryID)
	if err != nil {
		return uuid.Nil, err
	}

	for _, l := range lines {
		if _, err := tx.Exec(ctx, `
			INSERT INTO journal_lines (entry_id, account_id, amount_minor, currency, fx_rate_micros, base_amount_minor)
			VALUES ($1, $2, $3, $4, $5, $6)
		`, entryID, l.AccountID, l.AmountMinor, l.Currency, l.FXRateMicros, l.BaseAmountMinor); err != nil {
			return uuid.Nil, err
		}
	}
	return entryID, nil
}

// TransferPersonalToFamily records a balanced outflow in the user's Personal Ledger and a matching contribution in the Family Wallet atomically.
func (s *Service) TransferPersonalToFamily(
	ctx context.Context,
	userID, personalLedgerID, personalAssetAccountID, familyLedgerID, familyAssetAccountID uuid.UUID,
	amountMinor int64,
	txDate, description string,
) (personalEntry JournalEntry, familyEntry JournalEntry, err error) {
	if amountMinor <= 0 {
		return JournalEntry{}, JournalEntry{}, errors.New("amount must be positive")
	}
	if _, err := s.RequireRole(ctx, personalLedgerID, userID, "editor"); err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	if _, err := s.RequireRole(ctx, familyLedgerID, userID, "editor"); err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	defer tx.Rollback(ctx)

	var pKind, pCur, fKind, fCur string
	if err := tx.QueryRow(ctx, `SELECT kind, base_currency FROM ledgers WHERE id = $1`, personalLedgerID).Scan(&pKind, &pCur); err != nil {
		return JournalEntry{}, JournalEntry{}, ErrNotFound
	}
	if err := tx.QueryRow(ctx, `SELECT kind, base_currency FROM ledgers WHERE id = $1`, familyLedgerID).Scan(&fKind, &fCur); err != nil {
		return JournalEntry{}, JournalEntry{}, ErrNotFound
	}
	if pKind != "personal" || fKind != "family" {
		return JournalEntry{}, JournalEntry{}, errors.New("source ledger must be personal and target ledger must be family")
	}
	if pCur != fCur {
		return JournalEntry{}, JournalEntry{}, errors.New("cross-currency personal-to-family transfer requires matching base currency")
	}

	var personalTargetID, familySourceID uuid.UUID
	err = tx.QueryRow(ctx, `
		INSERT INTO accounts (ledger_id, name, account_type, subtype, currency, include_in_weekly_allowance)
		VALUES ($1, 'Family Wallet Contribution', 'expense', 'family_transfer', $2, FALSE)
		ON CONFLICT (ledger_id, name, account_type) DO UPDATE SET subtype = EXCLUDED.subtype, include_in_weekly_allowance = FALSE
		RETURNING id
	`, personalLedgerID, pCur).Scan(&personalTargetID)
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO accounts (ledger_id, name, account_type, subtype, currency)
		VALUES ($1, 'Member Contributions', 'income', 'contribution', $2)
		ON CONFLICT (ledger_id, name, account_type) DO UPDATE SET subtype = EXCLUDED.subtype
		RETURNING id
	`, familyLedgerID, fCur).Scan(&familySourceID)
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}

	if description == "" {
		description = "Transfer to Family Wallet"
	}
	pEntryID, err := s.recordActionInTx(ctx, tx, personalLedgerID, userID, RecordActionInput{
		TxDate:        txDate,
		UXAction:      "move",
		AmountMinor:   amountMinor,
		Currency:      pCur,
		FromAccountID: personalAssetAccountID,
		ToAccountID:   personalTargetID,
		Description:   description,
		Merchant:      "Family Wallet",
		Source:        "family_transfer",
	})
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	fEntryID, err := s.recordActionInTx(ctx, tx, familyLedgerID, userID, RecordActionInput{
		TxDate:        txDate,
		UXAction:      "income",
		AmountMinor:   amountMinor,
		Currency:      fCur,
		FromAccountID: familySourceID,
		ToAccountID:   familyAssetAccountID,
		Description:   description,
		Merchant:      "Member Contribution",
		PaidByUserID:  &userID,
		Source:        "family_transfer",
	})
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	pEntry, err := s.GetJournalEntry(ctx, personalLedgerID, pEntryID)
	if err != nil {
		return JournalEntry{}, JournalEntry{}, err
	}
	fEntry, err := s.GetJournalEntry(ctx, familyLedgerID, fEntryID)
	return pEntry, fEntry, err
}

func (s *Service) GetJournalEntry(ctx context.Context, ledgerID, entryID uuid.UUID) (JournalEntry, error) {
	var e JournalEntry
	var txDate time.Time
	var paidName *string
	err := s.pool.QueryRow(ctx, `
		SELECT je.id, je.ledger_id, je.tx_date, je.ux_action, je.description, je.merchant,
		       je.paid_by_user_id, u.name, je.source, je.source_file,
		       COALESCE(je.dedup_hash,''), COALESCE(je.idempotency_key,''), je.notes,
		       je.goal_id, COALESCE(g.name,''), je.created_at
		FROM journal_entries je
		LEFT JOIN users u ON u.id = je.paid_by_user_id
		LEFT JOIN goals g ON g.id = je.goal_id
		WHERE je.ledger_id = $1 AND je.id = $2
	`, ledgerID, entryID).Scan(
		&e.ID, &e.LedgerID, &txDate, &e.UXAction, &e.Description, &e.Merchant,
		&e.PaidByUserID, &paidName, &e.Source, &e.SourceFile,
		&e.DedupHash, &e.IdempotencyKey, &e.Notes, &e.GoalID, &e.GoalName, &e.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return JournalEntry{}, ErrNotFound
	}
	if err != nil {
		return JournalEntry{}, err
	}
	e.TxDate = txDate.Format("2006-01-02")
	if paidName != nil {
		e.PaidByName = *paidName
	}

	rows, err := s.pool.Query(ctx, `
		SELECT jl.id, jl.account_id, a.name, a.account_type, jl.amount_minor, jl.currency, jl.fx_rate_micros, jl.base_amount_minor
		FROM journal_lines jl
		JOIN accounts a ON a.id = jl.account_id
		WHERE jl.entry_id = $1
		ORDER BY jl.base_amount_minor DESC
	`, entryID)
	if err != nil {
		return JournalEntry{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var l JournalLine
		if err := rows.Scan(&l.ID, &l.AccountID, &l.AccountName, &l.AccountType, &l.AmountMinor, &l.Currency, &l.FXRateMicros, &l.BaseAmountMinor); err != nil {
			return JournalEntry{}, err
		}
		e.Lines = append(e.Lines, l)
	}
	return e, rows.Err()
}

func (s *Service) ListJournalEntries(ctx context.Context, ledgerID uuid.UUID, month, action, search string, accountID, goalID *uuid.UUID, limit int) ([]JournalEntry, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	query := `
		SELECT je.id, je.ledger_id, je.tx_date, je.ux_action, je.description, je.merchant,
		       je.paid_by_user_id, u.name, je.source, je.source_file,
		       COALESCE(je.dedup_hash,''), COALESCE(je.idempotency_key,''), je.notes,
		       je.goal_id, COALESCE(g.name,''), je.created_at
		FROM journal_entries je
		LEFT JOIN users u ON u.id = je.paid_by_user_id
		LEFT JOIN goals g ON g.id = je.goal_id
		WHERE je.ledger_id = $1
	`
	args := []any{ledgerID}
	idx := 2
	if month != "" {
		query += fmt.Sprintf(" AND TO_CHAR(je.tx_date, 'YYYY-MM') = $%d", idx)
		args = append(args, month)
		idx++
	}
	if action != "" {
		query += fmt.Sprintf(" AND je.ux_action = $%d", idx)
		args = append(args, action)
		idx++
	}
	if search != "" {
		query += fmt.Sprintf(" AND (je.merchant ILIKE $%d OR je.description ILIKE $%d)", idx, idx)
		args = append(args, "%"+search+"%")
		idx++
	}
	if accountID != nil && *accountID != uuid.Nil {
		query += fmt.Sprintf(" AND EXISTS (SELECT 1 FROM journal_lines jl WHERE jl.entry_id = je.id AND jl.account_id = $%d)", idx)
		args = append(args, *accountID)
		idx++
	}
	if goalID != nil && *goalID != uuid.Nil {
		query += fmt.Sprintf(` AND (
			je.goal_id = $%d
			OR EXISTS (
				SELECT 1
				FROM journal_lines jl
				JOIN accounts a ON a.id = jl.account_id AND a.is_archived = FALSE
				JOIN goals g2 ON g2.id = $%d AND g2.ledger_id = $1
				WHERE jl.entry_id = je.id AND jl.account_id = ANY(g2.linked_account_ids)
			)
		)`, idx, idx)
		args = append(args, *goalID)
		idx++
	}
	query += fmt.Sprintf(" ORDER BY je.tx_date DESC, je.created_at DESC LIMIT $%d", idx)
	args = append(args, limit)

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	entries := make([]JournalEntry, 0)
	entryIDs := make([]uuid.UUID, 0)
	byID := make(map[uuid.UUID]int)
	for rows.Next() {
		var e JournalEntry
		var txDate time.Time
		var paidName *string
		if err := rows.Scan(
			&e.ID, &e.LedgerID, &txDate, &e.UXAction, &e.Description, &e.Merchant,
			&e.PaidByUserID, &paidName, &e.Source, &e.SourceFile,
			&e.DedupHash, &e.IdempotencyKey, &e.Notes, &e.GoalID, &e.GoalName, &e.CreatedAt,
		); err != nil {
			return nil, err
		}
		e.TxDate = txDate.Format("2006-01-02")
		if paidName != nil {
			e.PaidByName = *paidName
		}
		byID[e.ID] = len(entries)
		entries = append(entries, e)
		entryIDs = append(entryIDs, e.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(entryIDs) == 0 {
		return entries, nil
	}

	lRows, err := s.pool.Query(ctx, `
		SELECT jl.entry_id, jl.id, jl.account_id, a.name, a.account_type, jl.amount_minor, jl.currency, jl.fx_rate_micros, jl.base_amount_minor
		FROM journal_lines jl
		JOIN accounts a ON a.id = jl.account_id
		WHERE jl.entry_id = ANY($1)
		ORDER BY jl.base_amount_minor DESC
	`, entryIDs)
	if err != nil {
		return nil, err
	}
	defer lRows.Close()
	for lRows.Next() {
		var eid uuid.UUID
		var l JournalLine
		if err := lRows.Scan(&eid, &l.ID, &l.AccountID, &l.AccountName, &l.AccountType, &l.AmountMinor, &l.Currency, &l.FXRateMicros, &l.BaseAmountMinor); err != nil {
			return nil, err
		}
		if pos, ok := byID[eid]; ok {
			entries[pos].Lines = append(entries[pos].Lines, l)
		}
	}
	return entries, lRows.Err()
}

func (s *Service) GetSummary(ctx context.Context, ledgerID, userID uuid.UUID, month string) (Summary, error) {
	if month == "" {
		month = time.Now().Format("2006-01")
	}
	var sum Summary
	sum.Month = month
	err := s.pool.QueryRow(ctx, `
		SELECT l.id, l.name, l.kind, l.base_currency, l.monthly_expense_cap_minor, l.weekly_allowance_minor, m.role, l.created_at
		FROM ledgers l
		JOIN ledger_members m ON m.ledger_id = l.id
		WHERE l.id = $1 AND m.user_id = $2
	`, ledgerID, userID).Scan(
		&sum.Ledger.ID, &sum.Ledger.Name, &sum.Ledger.Kind, &sum.Ledger.BaseCurrency,
		&sum.Ledger.MonthlyExpenseCapMinor, &sum.Ledger.WeeklyAllowanceMinor, &sum.Ledger.Role, &sum.Ledger.CreatedAt,
	)
	if err != nil {
		return Summary{}, err
	}

	accts, err := s.ListAccounts(ctx, ledgerID)
	if err != nil {
		return Summary{}, err
	}
	sum.Accounts = accts

	for _, a := range accts {
		switch a.AccountType {
		case "asset":
			sum.TotalAssetsMinor += a.BaseBalanceMinor
			if a.Subtype == "checking" || a.Subtype == "cash" || a.Subtype == "ewallet" || a.Subtype == "fx_cash" {
				sum.LiquidCashMinor += a.BaseBalanceMinor
			} else {
				sum.InvestmentAssetsMinor += a.BaseBalanceMinor
			}
		case "receivable":
			sum.ReceivablesMinor += a.BaseBalanceMinor
		case "liability":
			// Liability credit balances are negative; debt owed is positive (-base)
			sum.TotalLiabilitiesMinor += -a.BaseBalanceMinor
		}
	}
	sum.NetWorthMinor = sum.TotalAssetsMinor + sum.ReceivablesMinor - sum.TotalLiabilitiesMinor

	// Monthly Income & Expense (pure economic P&L: ignores moves/CC payments/receivable splits!)
	err = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN a.account_type = 'income' THEN -jl.base_amount_minor ELSE 0 END), 0) AS inc,
			COALESCE(SUM(CASE WHEN a.account_type = 'expense' AND a.subtype <> 'family_transfer' THEN jl.base_amount_minor ELSE 0 END), 0) AS exp
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.ledger_id = $1 AND TO_CHAR(je.tx_date, 'YYYY-MM') = $2
	`, ledgerID, month).Scan(&sum.MonthlyIncomeMinor, &sum.MonthlyExpenseMinor)
	if err != nil {
		return Summary{}, err
	}
	sum.MonthlySurplusMinor = sum.MonthlyIncomeMinor - sum.MonthlyExpenseMinor
	sum.MonthlyRemainingMinor = sum.Ledger.MonthlyExpenseCapMinor - sum.MonthlyExpenseMinor

	// Current week (Monday..Sunday) discretionary/expense spend split into included vs excluded categories
	now := time.Now()
	offset := int(now.Weekday()) - 1
	if offset < 0 {
		offset = 6
	}
	weekStart := time.Date(now.Year(), now.Month(), now.Day()-offset, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	err = s.pool.QueryRow(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN a.include_in_weekly_allowance THEN jl.base_amount_minor ELSE 0 END), 0) AS included_spent,
			COALESCE(SUM(CASE WHEN NOT a.include_in_weekly_allowance THEN jl.base_amount_minor ELSE 0 END), 0) AS excluded_spent
		FROM journal_lines jl
		JOIN journal_entries je ON je.id = jl.entry_id
		JOIN accounts a ON a.id = jl.account_id
		WHERE je.ledger_id = $1
		  AND a.account_type = 'expense'
		  AND a.subtype <> 'family_transfer'
		  AND je.tx_date >= $2::date
		  AND je.tx_date < ($2::date + INTERVAL '7 days')
	`, ledgerID, weekStart).Scan(&sum.WeeklySpentMinor, &sum.WeeklyExcludedSpentMinor)
	if err != nil {
		return Summary{}, err
	}
	sum.WeeklyRemainingMinor = sum.Ledger.WeeklyAllowanceMinor - sum.WeeklySpentMinor

	// Category breakdown for month
	cRows, err := s.pool.Query(ctx, `
		SELECT a.id, a.name, COALESCE(SUM(CASE WHEN je.id IS NOT NULL THEN jl.base_amount_minor ELSE 0 END), 0) AS spent, a.monthly_budget_minor, a.include_in_weekly_allowance
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		LEFT JOIN journal_entries je ON je.id = jl.entry_id AND TO_CHAR(je.tx_date, 'YYYY-MM') = $2
		WHERE a.ledger_id = $1 AND a.account_type = 'expense' AND a.is_archived = FALSE
		GROUP BY a.id
		ORDER BY spent DESC, a.name ASC
	`, ledgerID, month)
	if err != nil {
		return Summary{}, err
	}
	defer cRows.Close()
	for cRows.Next() {
		var cs CategorySpend
		if err := cRows.Scan(&cs.AccountID, &cs.Name, &cs.SpentMinor, &cs.MonthlyBudgetMinor, &cs.IncludeInWeeklyAllowance); err != nil {
			return Summary{}, err
		}
		sum.CategorySpends = append(sum.CategorySpends, cs)
	}

	// Member contributions (especially valuable for Family Wallets)
	if sum.Ledger.Kind == "family" {
		mRows, err := s.pool.Query(ctx, `
			SELECT u.id, u.name,
			       COALESCE(SUM(CASE WHEN a.account_type = 'income' THEN -jl.base_amount_minor ELSE 0 END), 0) AS contributed,
			       COALESCE(SUM(CASE WHEN a.account_type = 'expense' THEN jl.base_amount_minor ELSE 0 END), 0) AS spent
			FROM ledger_members m
			JOIN users u ON u.id = m.user_id
			LEFT JOIN journal_entries je ON je.ledger_id = m.ledger_id AND je.paid_by_user_id = u.id AND TO_CHAR(je.tx_date, 'YYYY-MM') = $2
			LEFT JOIN journal_lines jl ON jl.entry_id = je.id
			LEFT JOIN accounts a ON a.id = jl.account_id
			WHERE m.ledger_id = $1
			GROUP BY u.id, u.name
			ORDER BY contributed DESC, spent DESC
		`, ledgerID, month)
		if err != nil {
			return Summary{}, err
		}
		defer mRows.Close()
		for mRows.Next() {
			var mc MemberContribution
			if err := mRows.Scan(&mc.UserID, &mc.Name, &mc.ContributedMinor, &mc.SpentMinor); err != nil {
				return Summary{}, err
			}
			sum.MemberContributions = append(sum.MemberContributions, mc)
		}
	}

	return sum, nil
}
