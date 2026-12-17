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
	Name               *string `json:"name,omitempty"`
	Subtype            *string `json:"subtype,omitempty"`
	MonthlyBudgetMinor *int64  `json:"monthly_budget_minor,omitempty"`
}

// UpdateAccount updates editable metadata (name, subtype, monthly budget) on an account in the ledger.
func (s *Service) UpdateAccount(ctx context.Context, ledgerID, accountID uuid.UUID, in UpdateAccountInput) (Account, error) {
	var cur Account
	err := s.pool.QueryRow(ctx, `
		SELECT a.id, a.ledger_id, a.name, a.account_type, a.subtype, a.currency, a.monthly_budget_minor, a.is_archived,
		       COALESCE(SUM(jl.amount_minor), 0), COALESCE(SUM(jl.base_amount_minor), 0)
		FROM accounts a
		LEFT JOIN journal_lines jl ON jl.account_id = a.id
		WHERE a.id = $1 AND a.ledger_id = $2
		GROUP BY a.id
	`, accountID, ledgerID).Scan(
		&cur.ID, &cur.LedgerID, &cur.Name, &cur.AccountType, &cur.Subtype, &cur.Currency,
		&cur.MonthlyBudgetMinor, &cur.IsArchived, &cur.BalanceMinor, &cur.BaseBalanceMinor,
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

	_, err = s.pool.Exec(ctx, `
		UPDATE accounts
		SET name = $1, subtype = $2, monthly_budget_minor = $3
		WHERE id = $4 AND ledger_id = $5
	`, name, subtype, budget, accountID, ledgerID)
	if err != nil {
		return Account{}, err
	}
	cur.Name = name
	cur.Subtype = subtype
	cur.MonthlyBudgetMinor = budget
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
	TxDate        *string    `json:"tx_date,omitempty"`
	Merchant      *string    `json:"merchant,omitempty"`
	Description   *string    `json:"description,omitempty"`
	Notes         *string    `json:"notes,omitempty"`
	GoalID        *string    `json:"goal_id,omitempty"`
	AmountMinor   *int64     `json:"amount_minor,omitempty"`
	FromAccountID *uuid.UUID `json:"from_account_id,omitempty"`
	ToAccountID   *uuid.UUID `json:"to_account_id,omitempty"`
}

// UpdateEntry edits a journal entry's metadata and (for standard 2-line same-currency entries)
// its amount and accounts atomically while preserving zero-sum double-entry balance.
func (s *Service) UpdateEntry(ctx context.Context, ledgerID, entryID uuid.UUID, in UpdateEntryInput) (JournalEntry, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return JournalEntry{}, err
	}
	defer tx.Rollback(ctx)

	var curDate, curMerchant, curDesc, curNotes, baseCur string
	var curGoalID *uuid.UUID
	err = tx.QueryRow(ctx, `
		SELECT je.tx_date::text, je.merchant, je.description, je.notes, je.goal_id, l.base_currency
		FROM journal_entries je
		JOIN ledgers l ON l.id = je.ledger_id
		WHERE je.id = $1 AND je.ledger_id = $2
	`, entryID, ledgerID).Scan(&curDate, &curMerchant, &curDesc, &curNotes, &curGoalID, &baseCur)
	if err != nil {
		return JournalEntry{}, ErrNotFound
	}

	if in.TxDate != nil && strings.TrimSpace(*in.TxDate) != "" {
		curDate = strings.TrimSpace(*in.TxDate)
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
		SET tx_date = $1, merchant = $2, description = $3, notes = $4, goal_id = $5
		WHERE id = $6 AND ledger_id = $7
	`, curDate, curMerchant, curDesc, curNotes, curGoalID, entryID, ledgerID); err != nil {
		return JournalEntry{}, err
	}

	if in.AmountMinor != nil || in.FromAccountID != nil || in.ToAccountID != nil {
		type lineRow struct {
			id        uuid.UUID
			accountID uuid.UUID
			amount    int64
			currency  string
		}
		rows, err := tx.Query(ctx, `
			SELECT id, account_id, amount_minor, currency
			FROM journal_lines WHERE entry_id = $1
			ORDER BY id ASC
		`, entryID)
		if err != nil {
			return JournalEntry{}, err
		}
		var lines []lineRow
		for rows.Next() {
			var lr lineRow
			if err := rows.Scan(&lr.id, &lr.accountID, &lr.amount, &lr.currency); err != nil {
				rows.Close()
				return JournalEntry{}, err
			}
			lines = append(lines, lr)
		}
		rows.Close()
		if len(lines) != 2 || lines[0].currency != baseCur || lines[1].currency != baseCur {
			return JournalEntry{}, errors.New("amount and account edits are supported on 2-line base-currency entries; delete and recreate multi-line or foreign-currency entries")
		}
		posIdx, negIdx := 0, 1
		if lines[0].amount < 0 {
			posIdx, negIdx = 1, 0
		}
		amt := lines[posIdx].amount
		if in.AmountMinor != nil {
			if *in.AmountMinor <= 0 {
				return JournalEntry{}, errors.New("amount_minor must be positive")
			}
			amt = *in.AmountMinor
		}
		toID := lines[posIdx].accountID
		fromID := lines[negIdx].accountID
		if in.ToAccountID != nil && *in.ToAccountID != uuid.Nil {
			toID = *in.ToAccountID
		}
		if in.FromAccountID != nil && *in.FromAccountID != uuid.Nil {
			fromID = *in.FromAccountID
		}
		// Verify both accounts belong to this ledger
		for _, aid := range []uuid.UUID{toID, fromID} {
			var ok bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM accounts WHERE id = $1 AND ledger_id = $2)`, aid, ledgerID).Scan(&ok); err != nil || !ok {
				return JournalEntry{}, errors.New("account does not belong to this ledger")
			}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE journal_lines SET account_id = $1, amount_minor = $2, base_amount_minor = $2 WHERE id = $3
		`, toID, amt, lines[posIdx].id); err != nil {
			return JournalEntry{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE journal_lines SET account_id = $1, amount_minor = $2, base_amount_minor = $2 WHERE id = $3
		`, fromID, -amt, lines[negIdx].id); err != nil {
			return JournalEntry{}, err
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

