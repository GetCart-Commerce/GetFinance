package ledger

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

type UpdateAccountInput struct {
	Name                     *string `json:"name,omitempty"`
	Subtype                  *string `json:"subtype,omitempty"`
	MonthlyBudgetMinor       *int64  `json:"monthly_budget_minor,omitempty"`
	IncludeInWeeklyAllowance *bool   `json:"include_in_weekly_allowance,omitempty"`
}

// UpdateAccount updates editable metadata (name, subtype, monthly budget, weekly allowance inclusion) on an account in the ledger.
func (s *Service) UpdateAccount(ctx context.Context, ledgerID, accountID uuid.UUID, in UpdateAccountInput) (Account, error) {
	var cur Account
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.ledger_id, a.name, a.account_type, a.subtype, a.currency, a.monthly_budget_minor, a.include_in_weekly_allowance, a.sort_order, a.is_archived,
		       COALESCE(SUM(jl.amount_minor), 0), COALESCE(SUM(jl.base_amount_minor), 0)
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		WHERE a.id = $1 AND a.ledger_id = $2
		GROUP BY a.id
	`, accountID, ledgerID).Scan(
		&cur.ID, &cur.LedgerID, &cur.Name, &cur.AccountType, &cur.Subtype, &cur.Currency,
		&cur.MonthlyBudgetMinor, &cur.IncludeInWeeklyAllowance, &cur.SortOrder, &cur.IsArchived, &cur.BalanceMinor, &cur.BaseBalanceMinor,
	)
	if err != nil {
		return Account{}, ErrNotFound
	}

	name := cur.Name
	if in.Name != nil {
		name = strings.TrimSpace(*in.Name)
		if name == "" {
			return Account{}, errors.New("account name cannot be empty")
		}
	}
	subtype := cur.Subtype
	if in.Subtype != nil && strings.TrimSpace(*in.Subtype) != "" {
		subtype = strings.TrimSpace(*in.Subtype)
	}
	budget := cur.MonthlyBudgetMinor
	if in.MonthlyBudgetMinor != nil {
		budget = *in.MonthlyBudgetMinor
	}
	includeWeekly := cur.IncludeInWeeklyAllowance
	if in.IncludeInWeeklyAllowance != nil {
		includeWeekly = *in.IncludeInWeeklyAllowance
	}

	_, err = s.pool.Exec(ctx, `
		UPDATE accounts
		SET name = $1, subtype = $2, monthly_budget_minor = $3, include_in_weekly_allowance = $4
		WHERE id = $5 AND ledger_id = $6
	`, name, subtype, budget, includeWeekly, accountID, ledgerID)
	if err != nil {
		return Account{}, err
	}
	cur.Name = name
	cur.Subtype = subtype
	cur.MonthlyBudgetMinor = budget
	cur.IncludeInWeeklyAllowance = includeWeekly
	return cur, nil
}

func (s *Service) ensureOpeningAccount(ctx context.Context, ledgerID uuid.UUID, baseCurrency string) (uuid.UUID, error) {
	var id uuid.UUID
	err := s.pool.QueryRow(ctx, `
		SELECT id FROM accounts
		WHERE ledger_id = $1 AND account_type = 'equity' AND subtype = 'opening'
		ORDER BY created_at ASC LIMIT 1
	`, ledgerID).Scan(&id)
	if err == nil {
		return id, nil
	}
	err = s.pool.QueryRow(ctx, `
		INSERT INTO accounts (ledger_id, name, account_type, subtype, currency)
		VALUES ($1, 'Opening Balance / Valuation', 'equity', 'opening', $2)
		ON CONFLICT (ledger_id, name, account_type) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, ledgerID, baseCurrency).Scan(&id)
	return id, err
}

// ReconcileAccount posts a balanced 'sync' journal entry against Opening Balance / Valuation
// so the account's native balance matches targetMinor exactly, without touching income or expense.
func (s *Service) ReconcileAccount(
	ctx context.Context,
	ledgerID, actorUserID, accountID uuid.UUID,
	targetMinor int64,
	priceMicros *int64,
	date, note string,
) (*JournalEntry, error) {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	if strings.TrimSpace(note) == "" {
		note = "Balance adjustment"
	}

	var baseCurrency string
	if err := s.pool.QueryRow(ctx, `SELECT base_currency FROM ledgers WHERE id = $1`, ledgerID).Scan(&baseCurrency); err != nil {
		return nil, ErrNotFound
	}

	var acctName, acctCur string
	var curBal, curBase int64
	err := s.pool.QueryRow(ctx, `
		SELECT a.name, a.currency,
		       COALESCE(SUM(jl.amount_minor), 0),
		       COALESCE(SUM(jl.base_amount_minor), 0)
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		WHERE a.id = $1 AND a.ledger_id = $2
		GROUP BY a.id
	`, accountID, ledgerID).Scan(&acctName, &acctCur, &curBal, &curBase)
	if err != nil {
		return nil, ErrNotFound
	}

	deltaMinor := targetMinor - curBal
	var targetBase int64
	fx := int64(FXScale)

	if acctCur == baseCurrency {
		targetBase = targetMinor
	} else if targetMinor == 0 {
		targetBase = 0
	} else {
		inst := Instrument{Code: acctCur, UnitLabel: acctCur, Decimals: 2}
		if cm, err := s.customInstruments(ctx, ledgerID); err == nil {
			if ci, ok := cm[acctCur]; ok {
				inst = ci
			} else if si, ok := systemInstrument(acctCur); ok {
				inst = si
			}
		} else if si, ok := systemInstrument(acctCur); ok {
			inst = si
		}
		var pm int64
		hasPrice := false
		if priceMicros != nil && *priceMicros >= 0 {
			pm = *priceMicros
			hasPrice = true
		} else {
			if err := s.pool.QueryRow(ctx, `
				SELECT price_micros FROM prices
				WHERE ledger_id = $1 AND code = $2
				ORDER BY price_date DESC, created_at DESC LIMIT 1
			`, ledgerID, acctCur).Scan(&pm); err == nil {
				hasPrice = true
			}
		}
		if hasPrice {
			targetBase = QuantityToValueMinor(targetMinor, inst.Decimals, pm)
			if pm > 0 {
				fx = pm
			}
		} else if curBal != 0 {
			targetBase = (targetMinor * curBase) / curBal
		} else {
			return nil, fmt.Errorf("no price set for %s; provide price_micros or set a price first", acctCur)
		}
	}

	deltaBase := targetBase - curBase
	if deltaMinor == 0 && deltaBase == 0 {
		return nil, nil
	}

	openingID, err := s.ensureOpeningAccount(ctx, ledgerID, baseCurrency)
	if err != nil {
		return nil, err
	}

	entry, err := s.RecordAction(ctx, ledgerID, actorUserID, RecordActionInput{
		TxDate:      date,
		UXAction:    "sync",
		Currency:    baseCurrency,
		Merchant:    "Adjust " + acctName,
		Description: note,
		Source:      "manual",
		Notes:       "[RECONCILE] direct balance adjustment",
		Lines: []JournalLineInput{
			{
				AccountID:       accountID,
				AmountMinor:     deltaMinor,
				Currency:        acctCur,
				FXRateMicros:    fx,
				BaseAmountMinor: deltaBase,
			},
			{
				AccountID:       openingID,
				AmountMinor:     -deltaBase,
				Currency:        baseCurrency,
				FXRateMicros:    FXScale,
				BaseAmountMinor: -deltaBase,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return &entry, nil
}

type UpdateEntryInput struct {
	TxDate        *string            `json:"tx_date,omitempty"`
	UXAction      *string            `json:"ux_action,omitempty"`
	Merchant      *string            `json:"merchant,omitempty"`
	Description   *string            `json:"description,omitempty"`
	Notes         *string            `json:"notes,omitempty"`
	GoalID        *string            `json:"goal_id,omitempty"`
	AmountMinor   *int64             `json:"amount_minor,omitempty"`
	Currency      *string            `json:"currency,omitempty"`
	FXRateMicros  *int64             `json:"fx_rate_micros,omitempty"`
	FromAccountID *uuid.UUID         `json:"from_account_id,omitempty"`
	ToAccountID   *uuid.UUID         `json:"to_account_id,omitempty"`
	Lines         []JournalLineInput `json:"lines,omitempty"`
}

// UpdateEntry edits a journal entry's metadata, action type, and lines atomically
// while preserving strict zero-sum double-entry balance.
func (s *Service) UpdateEntry(ctx context.Context, ledgerID, entryID uuid.UUID, in UpdateEntryInput) (JournalEntry, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, err
	}
	defer tx.Rollback(ctx)

	var curDate, curAction, curMerchant, curDesc, curNotes, baseCur string
	var curGoalID *uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT je.tx_date::text, je.ux_action, je.merchant, je.description, je.notes, je.goal_id, l.base_currency
		FROM journal_entries je
		JOIN ledgers l ON l.id = je.ledger_id
		WHERE je.id = $1 AND je.ledger_id = $2
	`, entryID, ledgerID).Scan(&curDate, &curAction, &curMerchant, &curDesc, &curNotes, &curGoalID, &baseCur)
	if err != nil {
		return JournalEntry{}, ErrNotFound
	}

	if in.TxDate != nil && strings.TrimSpace(*in.TxDate) != "" {
		if _, err := time.Parse("2006-01-02", strings.TrimSpace(*in.TxDate)); err != nil {
			return JournalEntry{}, fmt.Errorf("invalid tx_date (expected YYYY-MM-DD): %w", err)
		}
		curDate = strings.TrimSpace(*in.TxDate)
	}
	if in.UXAction != nil && strings.TrimSpace(*in.UXAction) != "" {
		a := strings.TrimSpace(*in.UXAction)
		switch a {
		case "spend", "income", "move", "split", "sync", "pass_through":
			curAction = a
		default:
			return JournalEntry{}, errors.New("invalid ux_action")
		}
	}
	if in.Merchant != nil {
		curMerchant = strings.TrimSpace(*in.Merchant)
	}
	if in.Description != nil {
		curDesc = strings.TrimSpace(*in.Description)
	}
	if in.Notes != nil {
		curNotes = strings.TrimSpace(*in.Notes)
	}
	if in.GoalID != nil {
		rawG := strings.TrimSpace(*in.GoalID)
		if rawG == "" {
			curGoalID = nil
		} else {
			parsedG, err := uuid.Parse(rawG)
			if err != nil {
				return JournalEntry{}, errors.New("invalid goal_id")
			}
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM goals WHERE id = $1 AND ledger_id = $2)`, parsedG, ledgerID).Scan(&ok); err != nil || !ok {
				return JournalEntry{}, errors.New("goal does not belong to this ledger")
			}
			curGoalID = &parsedG
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE journal_entries
		SET tx_date = $1, ux_action = $2, merchant = $3, description = $4, notes = $5, goal_id = $6
		WHERE id = $7 AND ledger_id = $8
	`, curDate, curAction, curMerchant, curDesc, curNotes, curGoalID, entryID, ledgerID); err != nil {
		return JournalEntry{}, err
	}

	var newLines []JournalLineInput
	if len(in.Lines) > 0 {
		newLines = make([]JournalLineInput, len(in.Lines))
		copy(newLines, in.Lines)
	} else if in.AmountMinor != nil || in.FromAccountID != nil || in.ToAccountID != nil || in.Currency != nil || in.FXRateMicros != nil {
		type lineRow struct {
			accountID uuid.UUID
			amount    int64
			currency  string
			fx        int64
		}
		rows, err := tx.Query(ctx, `
			SELECT account_id, amount_minor, currency, fx_rate_micros
			FROM journal_lines WHERE entry_id = $1
			ORDER BY base_amount_minor DESC
		`, entryID)
		if err != nil {
			return JournalEntry{}, err
		}
		var existing []lineRow
		for rows.Next() {
			var lr lineRow
			if err := rows.Scan(&lr.accountID, &lr.amount, &lr.currency, &lr.fx); err != nil {
				rows.Close()
				return JournalEntry{}, err
			}
			existing = append(existing, lr)
		}
		rows.Close()

		var toID, fromID uuid.UUID
		var amt int64
		cur := baseCur
		fx := int64(FXScale)
		if len(existing) >= 2 {
			toID = existing[0].accountID
			fromID = existing[len(existing)-1].accountID
			amt = existing[0].amount
			if amt < 0 {
				amt = -amt
			}
			if existing[0].currency != "" {
				cur = existing[0].currency
			}
			if existing[0].fx > 0 {
				fx = existing[0].fx
			}
		}
		if in.ToAccountID != nil && *in.ToAccountID != uuid.Nil {
			toID = *in.ToAccountID
		}
		if in.FromAccountID != nil && *in.FromAccountID != uuid.Nil {
			fromID = *in.FromAccountID
		}
		if in.AmountMinor != nil {
			amt = *in.AmountMinor
		}
		if in.Currency != nil && strings.TrimSpace(*in.Currency) != "" {
			cur = strings.ToUpper(strings.TrimSpace(*in.Currency))
		}
		if in.FXRateMicros != nil && *in.FXRateMicros > 0 {
			fx = *in.FXRateMicros
		}
		if toID == uuid.Nil || fromID == uuid.Nil {
			return JournalEntry{}, errors.New("from_account_id and to_account_id are required")
		}
		if toID == fromID {
			return JournalEntry{}, errors.New("from_account_id and to_account_id must differ")
		}
		if amt <= 0 {
			return JournalEntry{}, errors.New("amount_minor must be positive")
		}
		if cur == baseCur {
			fx = FXScale
		}
		baseAmt := computeBaseMinor(amt, fx)
		// Determine currencies of each account so cross-currency 2-line entries balance cleanly
		var toCur, fromCur string
		if err := tx.QueryRow(ctx, `SELECT currency FROM accounts WHERE id = $1 AND ledger_id = $2`, toID, ledgerID).Scan(&toCur); err != nil {
			return JournalEntry{}, errors.New("to_account_id does not belong to this ledger")
		}
		if err := tx.QueryRow(ctx, `SELECT currency FROM accounts WHERE id = $1 AND ledger_id = $2`, fromID, ledgerID).Scan(&fromCur); err != nil {
			return JournalEntry{}, errors.New("from_account_id does not belong to this ledger")
		}
		toAmt, toFX := amt, fx
		fromAmt, fromFX := -amt, fx
		if toCur == baseCur && fromCur != baseCur {
			toAmt = baseAmt
			toFX = FXScale
		} else if fromCur == baseCur && toCur != baseCur {
			fromAmt = -baseAmt
			fromFX = FXScale
		}
		newLines = []JournalLineInput{
			{AccountID: toID, AmountMinor: toAmt, Currency: toCur, FXRateMicros: toFX, BaseAmountMinor: baseAmt},
			{AccountID: fromID, AmountMinor: fromAmt, Currency: fromCur, FXRateMicros: fromFX, BaseAmountMinor: -baseAmt},
		}
	}

	if len(newLines) > 0 {
		if len(newLines) < 2 {
			return JournalEntry{}, ErrUnbalanced
		}
		var baseSum int64
		for i := range newLines {
			if newLines[i].FXRateMicros <= 0 {
				newLines[i].FXRateMicros = FXScale
			}
			if newLines[i].Currency == "" {
				newLines[i].Currency = baseCur
			}
			if newLines[i].BaseAmountMinor == 0 && newLines[i].AmountMinor != 0 {
				newLines[i].BaseAmountMinor = computeBaseMinor(newLines[i].AmountMinor, newLines[i].FXRateMicros)
			}
			baseSum += newLines[i].BaseAmountMinor
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE id = $1 AND ledger_id = $2)`, newLines[i].AccountID, ledgerID).Scan(&ok); err != nil || !ok {
				return JournalEntry{}, errors.New("account does not belong to this ledger")
			}
		}
		if baseSum != 0 {
			return JournalEntry{}, fmt.Errorf("%w (sum=%d)", ErrUnbalanced, baseSum)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM journal_lines WHERE entry_id = $1`, entryID); err != nil {
			return JournalEntry{}, err
		}
		for _, l := range newLines {
			if _, err := tx.Exec(ctx, `
				INSERT INTO journal_lines (entry_id, account_id, amount_minor, currency, fx_rate_micros, base_amount_minor)
				VALUES ($1, $2, $3, $4, $5, $6)
			`, entryID, l.AccountID, l.AmountMinor, l.Currency, l.FXRateMicros, l.BaseAmountMinor); err != nil {
				return JournalEntry{}, err
			}
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return JournalEntry{}, err
	}
	return s.GetJournalEntry(ctx, ledgerID, entryID)
}

// DeleteEntry permanently removes a journal entry and its lines from the ledger.
func (s *Service) DeleteEntry(ctx context.Context, ledgerID, entryID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM journal_entries WHERE id = $1 AND ledger_id = $2`, entryID, ledgerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ReorderAccounts persists a 1-based custom sort_order for the given accounts in the ledger.
func (s *Service) ReorderAccounts(ctx context.Context, ledgerID uuid.UUID, accountIDs []uuid.UUID) error {
	if len(accountIDs) == 0 {
		return errors.New("account_ids cannot be empty")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	for i, aid := range accountIDs {
		if _, err := tx.Exec(ctx, `
			UPDATE accounts SET sort_order = $1 WHERE id = $2 AND ledger_id = $3
		`, i+1, aid, ledgerID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

