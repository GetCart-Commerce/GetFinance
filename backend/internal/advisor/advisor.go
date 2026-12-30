package advisor

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
)

type CheckRequest struct {
	AmountMinor       int64      `json:"amount_minor"`
	CategoryAccountID *uuid.UUID `json:"category_account_id,omitempty"`
	ItemName          string     `json:"item_name"`
}

type CheckResult struct {
	Verdict               string   `json:"verdict"` // approve | caution | block
	Headline              string   `json:"headline"`
	Reasons               []string `json:"reasons"`
	AmountMinor           int64    `json:"amount_minor"`
	CountsTowardWeekly    bool     `json:"counts_toward_weekly"`
	WeeklyRemainingAfter  int64    `json:"weekly_remaining_after_minor"`
	MonthlyRemainingAfter int64    `json:"monthly_remaining_after_minor"`
	CategoryRemaining     *int64   `json:"category_remaining_after_minor,omitempty"`
	LiquidRunwayMonths    float64  `json:"liquid_runway_months"`
	GoalDelayDays         float64  `json:"goal_delay_days"`
	EmergencyAtRisk       bool     `json:"emergency_at_risk"`
}

type Goal struct {
	ID               uuid.UUID   `json:"id"`
	LedgerID         uuid.UUID   `json:"ledger_id"`
	Name             string      `json:"name"`
	BucketKind       string      `json:"bucket_kind"`
	TargetMinor      int64       `json:"target_minor"`
	TargetDate       *string     `json:"target_date,omitempty"`
	FundedMinor      int64       `json:"funded_minor"`
	RemainingMinor   int64       `json:"remaining_minor"`
	PercentFunded    float64     `json:"percent_funded"`
	ExpectedYieldBps int         `json:"expected_yield_bps"`
	RiskTier         string      `json:"risk_tier"`
	VehicleNote        string      `json:"vehicle_note"`
	LinkedAccountIDs   []uuid.UUID `json:"linked_account_ids"`
	TaggedEntriesCount int         `json:"tagged_entries_count"`
}

type PlannerProfile struct {
	LedgerID            uuid.UUID `json:"ledger_id"`
	CurrentSalaryMinor  int64     `json:"current_salary_minor"`
	TargetSalaryMinor   int64     `json:"target_salary_minor"`
	SideIncomeMinor     int64     `json:"side_income_minor"`
	PartnerIncomeMinor  int64     `json:"partner_income_minor"`
	ExpenseCapMinor     int64     `json:"expense_cap_minor"`
	GoalSplitPct        int       `json:"goal_split_pct"`
	ParallelSplitPct    int       `json:"parallel_split_pct"`
	HousePriceMinor     int64     `json:"house_price_minor"`
	HouseDPPct          int       `json:"house_dp_pct"`
	HouseClosingPct     int       `json:"house_closing_pct"`
	WeddingTargetMinor  int64     `json:"wedding_target_minor"`
	TargetHorizonMonths int       `json:"target_horizon_months"`
	MaxDSRPct           int       `json:"max_dsr_pct"`
}

type ScenarioProjection struct {
	Name                   string  `json:"name"`
	NetMonthlyIncomeMinor  int64   `json:"net_monthly_income_minor"`
	MonthlySurplusMinor    int64   `json:"monthly_surplus_minor"`
	MonthlyToGoalsMinor    int64   `json:"monthly_to_goals_minor"`
	MonthlyToParallelMinor int64   `json:"monthly_to_parallel_minor"`
	MonthsToFundGoals      float64 `json:"months_to_fund_goals"` // -1 if unfundable
	ParallelWealthAtTarget int64   `json:"parallel_wealth_at_horizon_minor"`
}

type KPRStressRow struct {
	Label                  string  `json:"label"`
	LoanMinor              int64   `json:"loan_minor"`
	AnnualRatePct          float64 `json:"annual_rate_pct"`
	TenorYears             int     `json:"tenor_years"`
	MonthlyInstallment     int64   `json:"monthly_installment_minor"`
	MinRequiredIncomeMinor int64   `json:"min_required_income_minor"`
	DSRPct                 float64 `json:"dsr_pct"`
	Status                 string  `json:"status"` // PASS | FAIL
}

type GoalsOverview struct {
	Goals            []Goal               `json:"goals"`
	Profile          PlannerProfile       `json:"profile"`
	TotalGoalTarget  int64                `json:"total_near_term_goal_target_minor"`
	TotalGoalFunded  int64                `json:"total_near_term_goal_funded_minor"`
	ParallelFunded   int64                `json:"parallel_portfolio_funded_minor"`
	Scenarios        []ScenarioProjection `json:"scenarios"`
	KPRStressTest    []KPRStressRow       `json:"kpr_stress_test"`
}

type Service struct {
	pool   *pgxpool.Pool
	ledger *ledger.Service
}

func NewService(pool *pgxpool.Pool, ledgerSvc *ledger.Service) *Service {
	return &Service{pool: pool, ledger: ledgerSvc}
}

// CheckAffordability runs pure deterministic accounting guardrails in <10ms with zero LLM dependency.
func (s *Service) CheckAffordability(ctx context.Context, ledgerID, userID uuid.UUID, month string, req CheckRequest) (CheckResult, error) {
	if req.AmountMinor <= 0 {
		return CheckResult{}, fmt.Errorf("amount_minor must be positive")
	}
	sum, err := s.ledger.GetSummary(ctx, ledgerID, userID, month)
	if err != nil {
		return CheckResult{}, err
	}

	countsTowardWeekly := true
	categoryName := ""
	var catOver bool
	var categoryRemaining *int64
	if req.CategoryAccountID != nil {
		for _, cs := range sum.CategorySpends {
			if cs.AccountID == *req.CategoryAccountID {
				categoryName = cs.Name
				countsTowardWeekly = cs.IncludeInWeeklyAllowance
				if cs.MonthlyBudgetMinor > 0 {
					rem := cs.MonthlyBudgetMinor - cs.SpentMinor - req.AmountMinor
					categoryRemaining = &rem
					if rem < 0 {
						catOver = true
					}
				}
				break
			}
		}
	}

	weeklyAfter := sum.WeeklyRemainingMinor
	if countsTowardWeekly {
		weeklyAfter = sum.WeeklyRemainingMinor - req.AmountMinor
	}

	res := CheckResult{
		AmountMinor:           req.AmountMinor,
		CountsTowardWeekly:    countsTowardWeekly,
		WeeklyRemainingAfter:  weeklyAfter,
		MonthlyRemainingAfter: sum.MonthlyRemainingMinor - req.AmountMinor,
		CategoryRemaining:     categoryRemaining,
		Reasons:               make([]string, 0),
	}

	netLiquidAfter := sum.LiquidCashMinor - sum.TotalLiabilitiesMinor - req.AmountMinor
	capBase := sum.Ledger.MonthlyExpenseCapMinor
	if capBase <= 0 {
		capBase = 1000000000
	}
	res.LiquidRunwayMonths = math.Round((float64(netLiquidAfter)/float64(capBase))*100) / 100
	if res.LiquidRunwayMonths < 1.0 {
		res.EmergencyAtRisk = true
	}

	// Calculate goal delay days based on positive monthly surplus or target daily saving rate (~Rp 300k/day baseline)
	dailySave := float64(sum.MonthlySurplusMinor) / 30.0
	if dailySave < 10000000 { // fallback Rp 100k/day if currently in deficit
		dailySave = 10000000
	}
	res.GoalDelayDays = math.Round((float64(req.AmountMinor)/dailySave)*10) / 10

	weeklyOver := countsTowardWeekly && res.WeeklyRemainingAfter < 0

	switch {
	case res.MonthlyRemainingAfter < 0 || (weeklyOver && res.EmergencyAtRisk):
		res.Verdict = "block"
		res.Headline = "Do not buy right now."
	case weeklyOver || catOver || res.EmergencyAtRisk:
		res.Verdict = "caution"
		res.Headline = "Wait until next week or trim another category."
	default:
		res.Verdict = "approve"
		res.Headline = "Safe to buy within your current caps."
	}

	if !countsTowardWeekly {
		if categoryName != "" {
			res.Reasons = append(res.Reasons, fmt.Sprintf("Category %q is excluded from Weekly Allowance (counted in Monthly Cap only).", categoryName))
		} else {
			res.Reasons = append(res.Reasons, "Selected category is excluded from Weekly Allowance (counted in Monthly Cap only).")
		}
	} else if res.WeeklyRemainingAfter < 0 {
		res.Reasons = append(res.Reasons, fmt.Sprintf("Exceeds Weekly Allowance by Rp %s.", formatIDR(abs64(res.WeeklyRemainingAfter))))
	} else {
		res.Reasons = append(res.Reasons, fmt.Sprintf("Leaves Rp %s in your Weekly Allowance.", formatIDR(res.WeeklyRemainingAfter)))
	}
	if res.MonthlyRemainingAfter < 0 {
		res.Reasons = append(res.Reasons, fmt.Sprintf("Breaks your Monthly Cap by Rp %s.", formatIDR(abs64(res.MonthlyRemainingAfter))))
	}
	if catOver && res.CategoryRemaining != nil {
		res.Reasons = append(res.Reasons, fmt.Sprintf("Exceeds category budget by Rp %s.", formatIDR(abs64(*res.CategoryRemaining))))
	}
	if res.EmergencyAtRisk {
		res.Reasons = append(res.Reasons, fmt.Sprintf("Liquid cash net of CC drops to %.2f months of expenses (below 1.0 month floor).", res.LiquidRunwayMonths))
	}
	res.Reasons = append(res.Reasons, fmt.Sprintf("Delays near-term goals by ~%.1f days.", res.GoalDelayDays))

	return res, nil
}

// Financial math primitives (independent standard formulas, tested against worked examples)
func CalcPMT(principal float64, annualRate float64, years int) float64 {
	n := float64(years * 12)
	r := annualRate / 12.0
	if r == 0 {
		return principal / n
	}
	pow := math.Pow(1+r, n)
	return principal * (r * pow) / (pow - 1)
}

func CalcFV(annualRate float64, months int, monthlyContrib float64, presentValue float64) float64 {
	r := annualRate / 12.0
	if r == 0 {
		return presentValue + monthlyContrib*float64(months)
	}
	pow := math.Pow(1+r, float64(months))
	return presentValue*pow + monthlyContrib*((pow-1)/r)
}

func CalcNPER(annualRate float64, monthlyContrib float64, presentValue float64, targetFutureValue float64) float64 {
	if presentValue >= targetFutureValue {
		return 0
	}
	if monthlyContrib <= 0 {
		return -1
	}
	r := annualRate / 12.0
	if r == 0 {
		return (targetFutureValue - presentValue) / monthlyContrib
	}
	num := monthlyContrib + targetFutureValue*r
	den := monthlyContrib + presentValue*r
	if den <= 0 || num/den <= 0 {
		return -1
	}
	return math.Round((math.Log(num/den)/math.Log(1+r))*10) / 10
}

func (s *Service) GetGoalsOverview(ctx context.Context, ledgerID uuid.UUID) (GoalsOverview, error) {
	accts, err := s.ledger.ListAccounts(ctx, ledgerID)
	if err != nil {
		return GoalsOverview{}, err
	}
	balByID := make(map[uuid.UUID]int64, len(accts))
	for _, a := range accts {
		balByID[a.ID] = a.BaseBalanceMinor
	}

	gRows, err := s.pool.Query(ctx, `
		SELECT id, ledger_id, name, bucket_kind, target_minor, target_date, expected_yield_bps, risk_tier, vehicle_note, linked_account_ids
		FROM goals
		WHERE ledger_id = $1
		ORDER BY created_at ASC
	`, ledgerID)
	if err != nil {
		return GoalsOverview{}, err
	}
	defer gRows.Close()

	// Load goal-tagged transactions to compute tagged count and non-overlapping contributions
	type taggedEntry struct {
		goalID     uuid.UUID
		uxAction   string
		amount     int64
		accountIDs []uuid.UUID
	}
	taggedByGoal := make(map[uuid.UUID][]taggedEntry)
	tRows, err := s.pool.Query(ctx, `
		SELECT je.goal_id, je.ux_action,
		       COALESCE(SUM(CASE WHEN jl.base_amount_minor > 0 THEN jl.base_amount_minor ELSE 0 END), 0) AS amt,
		       COALESCE(ARRAY_AGG(jl.account_id), '{}') AS accts
		FROM journal_entries je
		JOIN journal_lines jl ON jl.entry_id = je.id
		WHERE je.ledger_id = $1 AND je.goal_id IS NOT NULL
		GROUP BY je.id, je.goal_id, je.ux_action
	`, ledgerID)
	if err != nil {
		return GoalsOverview{}, err
	}
	for tRows.Next() {
		var te taggedEntry
		if err := tRows.Scan(&te.goalID, &te.uxAction, &te.amount, &te.accountIDs); err != nil {
			tRows.Close()
			return GoalsOverview{}, err
		}
		taggedByGoal[te.goalID] = append(taggedByGoal[te.goalID], te)
	}
	tRows.Close()

	var ov GoalsOverview
	for gRows.Next() {
		var g Goal
		var targetDate *time.Time
		if err := gRows.Scan(&g.ID, &g.LedgerID, &g.Name, &g.BucketKind, &g.TargetMinor, &targetDate, &g.ExpectedYieldBps, &g.RiskTier, &g.VehicleNote, &g.LinkedAccountIDs); err != nil {
			return GoalsOverview{}, err
		}
		if targetDate != nil {
			formatted := targetDate.Format("2006-01-02")
			g.TargetDate = &formatted
		}
		activeLinked := make([]uuid.UUID, 0, len(g.LinkedAccountIDs))
		linkedSet := make(map[uuid.UUID]bool, len(g.LinkedAccountIDs))
		for _, aid := range g.LinkedAccountIDs {
			if bal, ok := balByID[aid]; ok {
				activeLinked = append(activeLinked, aid)
				linkedSet[aid] = true
				g.FundedMinor += bal
			}
		}
		g.LinkedAccountIDs = activeLinked
		tagged := taggedByGoal[g.ID]
		for _, te := range tagged {
			touchesLinked := false
			for _, aid := range te.accountIDs {
				if linkedSet[aid] {
					touchesLinked = true
					break
				}
			}
			if touchesLinked {
				continue
			}
			if te.uxAction == "spend" {
				g.FundedMinor -= te.amount
			} else {
				g.FundedMinor += te.amount
			}
		}
		var txCount int
		_ = s.pool.QueryRow(ctx, `
			SELECT COUNT(DISTINCT je.id)
			FROM journal_entries je
			LEFT JOIN journal_lines jl ON jl.entry_id = je.id
			WHERE je.ledger_id = $1
			  AND (je.goal_id = $2 OR jl.account_id = ANY($3))
		`, ledgerID, g.ID, activeLinked).Scan(&txCount)
		g.TaggedEntriesCount = txCount
		if g.TargetMinor > g.FundedMinor {
			g.RemainingMinor = g.TargetMinor - g.FundedMinor
		}
		if g.TargetMinor > 0 {
			g.PercentFunded = math.Round((float64(g.FundedMinor)/float64(g.TargetMinor))*1000) / 10
		}
		if g.BucketKind == "wedding" || g.BucketKind == "house_dp" || g.BucketKind == "house_closing" {
			ov.TotalGoalTarget += g.TargetMinor
			ov.TotalGoalFunded += g.FundedMinor
		}
		if g.BucketKind == "parallel_portfolio" {
			ov.ParallelFunded += g.FundedMinor
		}
		ov.Goals = append(ov.Goals, g)
	}

	// Ensure planner profile exists
	_, _ = s.pool.Exec(ctx, `INSERT INTO planner_profiles (ledger_id) VALUES ($1) ON CONFLICT DO NOTHING`, ledgerID)
	var p PlannerProfile
	err = s.pool.QueryRow(ctx, `
		SELECT ledger_id, current_salary_minor, target_salary_minor, side_income_minor, partner_income_minor,
		       expense_cap_minor, goal_split_pct, parallel_split_pct, house_price_minor, house_dp_pct,
		       house_closing_pct, wedding_target_minor, target_horizon_months, max_dsr_pct
		FROM planner_profiles WHERE ledger_id = $1
	`, ledgerID).Scan(
		&p.LedgerID, &p.CurrentSalaryMinor, &p.TargetSalaryMinor, &p.SideIncomeMinor, &p.PartnerIncomeMinor,
		&p.ExpenseCapMinor, &p.GoalSplitPct, &p.ParallelSplitPct, &p.HousePriceMinor, &p.HouseDPPct,
		&p.HouseClosingPct, &p.WeddingTargetMinor, &p.TargetHorizonMonths, &p.MaxDSRPct,
	)
	if err != nil {
		return GoalsOverview{}, err
	}
	ov.Profile = p

	// Total near-term cash target from profile (Wedding + House DP + House Closing)
	houseCash := (p.HousePriceMinor * int64(p.HouseDPPct+p.HouseClosingPct)) / 100
	profileCashTarget := p.WeddingTargetMinor + houseCash
	if ov.TotalGoalTarget == 0 {
		ov.TotalGoalTarget = profileCashTarget
	}

	scenarioInputs := []struct {
		name   string
		income int64
	}{
		{"Current Local Income (Post-Cuts)", p.CurrentSalaryMinor + 60000000},
		{"Target Salary Raise Only", p.TargetSalaryMinor + 60000000},
		{"Target Salary + Side/Upwork", p.TargetSalaryMinor + p.SideIncomeMinor + 60000000},
		{"Target Salary + Side + Partner", p.TargetSalaryMinor + p.SideIncomeMinor + p.PartnerIncomeMinor + 60000000},
	}

	for _, sc := range scenarioInputs {
		surplus := sc.income - p.ExpenseCapMinor
		if surplus < 0 {
			surplus = 0
		}
		toGoals := (surplus * int64(p.GoalSplitPct)) / 100
		toParallel := (surplus * int64(p.ParallelSplitPct)) / 100
		months := CalcNPER(0.055, float64(toGoals), float64(ov.TotalGoalFunded), float64(profileCashTarget))
		fvParallel := int64(math.Round(CalcFV(0.075, p.TargetHorizonMonths, float64(toParallel), float64(ov.ParallelFunded))))
		ov.Scenarios = append(ov.Scenarios, ScenarioProjection{
			Name:                   sc.name,
			NetMonthlyIncomeMinor:  sc.income,
			MonthlySurplusMinor:    surplus,
			MonthlyToGoalsMinor:    toGoals,
			MonthlyToParallelMinor: toParallel,
			MonthsToFundGoals:      months,
			ParallelWealthAtTarget: fvParallel,
		})
	}

	// KPR Stress Test against Scenario 3 income (Target Salary + Side) or Scenario 4 if partner > 0
	refIncome := ov.Scenarios[2].NetMonthlyIncomeMinor
	if p.PartnerIncomeMinor > 0 {
		refIncome = ov.Scenarios[3].NetMonthlyIncomeMinor
	}
	loanMinor := (p.HousePriceMinor * int64(100-p.HouseDPPct)) / 100
	dsrCap := float64(p.MaxDSRPct) / 100.0
	if dsrCap <= 0 {
		dsrCap = 0.35
	}

	kprTiers := []struct {
		label string
		rate  float64
		years int
	}{
		{"Promo Fixed (20-Yr)", 5.5, 20},
		{"Mid Step-Up (20-Yr)", 7.5, 20},
		{"Typical Floating (20-Yr)", 9.5, 20},
		{"Stress Floating (20-Yr)", 11.0, 20},
		{"Promo Fixed (15-Yr)", 5.5, 15},
		{"Mid Step-Up (15-Yr)", 7.5, 15},
		{"Typical Floating (15-Yr)", 9.5, 15},
		{"Stress Floating (15-Yr)", 11.0, 15},
	}
	for _, t := range kprTiers {
		pmt := int64(math.Round(CalcPMT(float64(loanMinor), t.rate/100.0, t.years)))
		minReq := int64(math.Round(float64(pmt) / dsrCap))
		dsr := 0.0
		if refIncome > 0 {
			dsr = math.Round((float64(pmt)/float64(refIncome))*1000) / 10
		}
		status := "FAIL"
		if refIncome >= minReq {
			status = "PASS"
		}
		ov.KPRStressTest = append(ov.KPRStressTest, KPRStressRow{
			Label:                  t.label,
			LoanMinor:              loanMinor,
			AnnualRatePct:          t.rate,
			TenorYears:             t.years,
			MonthlyInstallment:     pmt,
			MinRequiredIncomeMinor: minReq,
			DSRPct:                 dsr,
			Status:                 status,
		})
	}

	return ov, nil
}

func (s *Service) UpdatePlannerProfile(ctx context.Context, p PlannerProfile) (PlannerProfile, error) {
	if p.GoalSplitPct+p.ParallelSplitPct != 100 {
		return PlannerProfile{}, fmt.Errorf("goal_split_pct + parallel_split_pct must equal 100")
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO planner_profiles (
			ledger_id, current_salary_minor, target_salary_minor, side_income_minor, partner_income_minor,
			expense_cap_minor, goal_split_pct, parallel_split_pct, house_price_minor, house_dp_pct,
			house_closing_pct, wedding_target_minor, target_horizon_months, max_dsr_pct, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,NOW())
		ON CONFLICT (ledger_id) DO UPDATE SET
			current_salary_minor = EXCLUDED.current_salary_minor,
			target_salary_minor = EXCLUDED.target_salary_minor,
			side_income_minor = EXCLUDED.side_income_minor,
			partner_income_minor = EXCLUDED.partner_income_minor,
			expense_cap_minor = EXCLUDED.expense_cap_minor,
			goal_split_pct = EXCLUDED.goal_split_pct,
			parallel_split_pct = EXCLUDED.parallel_split_pct,
			house_price_minor = EXCLUDED.house_price_minor,
			house_dp_pct = EXCLUDED.house_dp_pct,
			house_closing_pct = EXCLUDED.house_closing_pct,
			wedding_target_minor = EXCLUDED.wedding_target_minor,
			target_horizon_months = EXCLUDED.target_horizon_months,
			max_dsr_pct = EXCLUDED.max_dsr_pct,
			updated_at = NOW()
	`, p.LedgerID, p.CurrentSalaryMinor, p.TargetSalaryMinor, p.SideIncomeMinor, p.PartnerIncomeMinor,
		p.ExpenseCapMinor, p.GoalSplitPct, p.ParallelSplitPct, p.HousePriceMinor, p.HouseDPPct,
		p.HouseClosingPct, p.WeddingTargetMinor, p.TargetHorizonMonths, p.MaxDSRPct)
	return p, err
}

func (s *Service) UpsertGoal(ctx context.Context, ledgerID uuid.UUID, g Goal) (Goal, error) {
	g.Name = strings.TrimSpace(g.Name)
	if g.Name == "" {
		return Goal{}, fmt.Errorf("goal name is required")
	}
	if g.TargetMinor < 0 {
		return Goal{}, fmt.Errorf("target_minor cannot be negative")
	}
	if g.BucketKind == "" {
		g.BucketKind = "custom"
	}
	if g.RiskTier == "" {
		g.RiskTier = "low"
	}
	if g.LinkedAccountIDs == nil {
		g.LinkedAccountIDs = []uuid.UUID{}
	}
	var targetDateArg *string
	if g.TargetDate != nil && strings.TrimSpace(*g.TargetDate) != "" {
		td := strings.TrimSpace(*g.TargetDate)
		if _, err := time.Parse("2006-01-02", td); err != nil {
			return Goal{}, fmt.Errorf("target_date must be YYYY-MM-DD")
		}
		targetDateArg = &td
	}
	g.TargetDate = targetDateArg

	if g.ID == uuid.Nil {
		err := s.pool.QueryRow(ctx, `
			INSERT INTO goals (ledger_id, name, bucket_kind, target_minor, target_date, expected_yield_bps, risk_tier, vehicle_note, linked_account_ids)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)
			RETURNING id
		`, ledgerID, g.Name, g.BucketKind, g.TargetMinor, targetDateArg, g.ExpectedYieldBps, g.RiskTier, g.VehicleNote, g.LinkedAccountIDs).Scan(&g.ID)
		g.LedgerID = ledgerID
		return g, err
	}
	cmd, err := s.pool.Exec(ctx, `
		UPDATE goals SET name=$3, bucket_kind=$4, target_minor=$5, target_date=$6, expected_yield_bps=$7, risk_tier=$8, vehicle_note=$9, linked_account_ids=$10
		WHERE id=$1 AND ledger_id=$2
	`, g.ID, ledgerID, g.Name, g.BucketKind, g.TargetMinor, targetDateArg, g.ExpectedYieldBps, g.RiskTier, g.VehicleNote, g.LinkedAccountIDs)
	if err != nil {
		return g, err
	}
	if cmd.RowsAffected() == 0 {
		return g, ledger.ErrNotFound
	}
	g.LedgerID = ledgerID
	return g, nil
}

func (s *Service) DeleteGoal(ctx context.Context, ledgerID, goalID uuid.UUID) error {
	cmd, err := s.pool.Exec(ctx, `DELETE FROM goals WHERE id = $1 AND ledger_id = $2`, goalID, ledgerID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return ledger.ErrNotFound
	}
	return nil
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func formatIDR(minor int64) string {
	rupiah := minor / 100
	s := fmt.Sprintf("%d", rupiah)
	n := len(s)
	if n <= 3 {
		return s
	}
	var out []byte
	rem := n % 3
	if rem > 0 {
		out = append(out, s[:rem]...)
	}
	for i := rem; i < n; i += 3 {
		if len(out) > 0 {
			out = append(out, ',')
		}
		out = append(out, s[i:i+3]...)
	}
	return string(out)
}
