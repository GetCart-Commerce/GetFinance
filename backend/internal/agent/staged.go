package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
)

var ErrStagedNotFound = errors.New("staged entry not found")

type StagedEntry struct {
	ID                 uuid.UUID      `json:"id"`
	LedgerID           uuid.UUID      `json:"ledger_id"`
	UserID             uuid.UUID      `json:"user_id"`
	ConversationID     *uuid.UUID     `json:"conversation_id,omitempty"`
	ScheduleRunID      *uuid.UUID     `json:"schedule_run_id,omitempty"`
	Status             string         `json:"status"` // pending | approved | rejected
	TxDate             string         `json:"tx_date"`
	UXAction           string         `json:"ux_action"`
	AmountMinor        int64          `json:"amount_minor"`
	Currency           string         `json:"currency"`
	FXRateMicros       int64          `json:"fx_rate_micros"`
	FromAccountID      uuid.UUID      `json:"from_account_id"`
	FromAccountName    string         `json:"from_account_name"`
	FromAccountType    string         `json:"from_account_type"`
	ToAccountID        uuid.UUID      `json:"to_account_id"`
	ToAccountName      string         `json:"to_account_name"`
	ToAccountType      string         `json:"to_account_type"`
	Merchant           string         `json:"merchant"`
	Description        string         `json:"description"`
	Notes              string         `json:"notes,omitempty"`
	IdempotencyKey     string         `json:"idempotency_key"`
	SourceConnectionID *uuid.UUID     `json:"source_connection_id,omitempty"`
	SourceMetadata     map[string]any `json:"source_metadata,omitempty"`
	CommittedEntryID   *uuid.UUID     `json:"committed_entry_id,omitempty"`
	ReviewedBy         *uuid.UUID     `json:"reviewed_by,omitempty"`
	ReviewedAt         *time.Time     `json:"reviewed_at,omitempty"`
	CreatedAt          time.Time      `json:"created_at"`
}

type StageTransactionInput struct {
	TxDate             string         `json:"tx_date"`
	UXAction           string         `json:"ux_action"`
	AmountIDR          float64        `json:"amount_idr"`
	AmountMinor        int64          `json:"amount_minor"`
	Currency           string         `json:"currency"`
	FXRateMicros       int64          `json:"fx_rate_micros"`
	FromAccount        string         `json:"from_account"`
	ToAccount          string         `json:"to_account"`
	Merchant           string         `json:"merchant"`
	Description        string         `json:"description"`
	Notes              string         `json:"notes"`
	IdempotencyKey     string         `json:"idempotency_key"`
	SourceMessageID    string         `json:"source_message_id"`
	SourceConnectionID *uuid.UUID     `json:"source_connection_id,omitempty"`
	SourceMetadata     map[string]any `json:"source_metadata,omitempty"`
}

type StageBatchResult struct {
	StagedCount       int           `json:"staged_count"`
	SkippedDuplicates int           `json:"skipped_duplicates"`
	Errors            []string      `json:"errors,omitempty"`
	StagedEntries     []StagedEntry `json:"staged_entries,omitempty"`
}

type ApproveAllResult struct {
	ApprovedCount int                   `json:"approved_count"`
	Entries       []ledger.JournalEntry `json:"entries"`
}

func resolveAccount(accts []ledger.Account, ref string) (ledger.Account, bool) {
	trimmed := strings.TrimSpace(ref)
	if trimmed == "" {
		return ledger.Account{}, false
	}
	if uid, err := uuid.Parse(trimmed); err == nil {
		for _, a := range accts {
			if a.ID == uid {
				return a, true
			}
		}
	}
	for _, a := range accts {
		if strings.EqualFold(a.Name, trimmed) {
			return a, true
		}
	}
	return ledger.Account{}, false
}

func normalizeAmountAndCurrency(amountMinor int64, amountIDR float64, currency string, fxMicros int64) (int64, string, int64) {
	if amountMinor <= 0 && amountIDR > 0 {
		amountMinor = int64(math.Round(amountIDR * 100))
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" {
		cur = "IDR"
	}
	if fxMicros <= 0 {
		fxMicros = ledger.FXScale
	}
	return amountMinor, cur, fxMicros
}

func normalizeIdempotencyKey(key, sourceMsgID string) string {
	k := strings.TrimSpace(key)
	if k != "" {
		return k
	}
	if msg := strings.TrimSpace(sourceMsgID); msg != "" {
		if strings.HasPrefix(msg, "gmail:") {
			return msg
		}
		return "gmail:" + msg
	}
	return ""
}

func (s *Service) StageTransactions(
	ctx context.Context,
	ledgerID, userID uuid.UUID,
	conversationID, scheduleRunID *uuid.UUID,
	items []StageTransactionInput,
) (StageBatchResult, error) {
	if len(items) == 0 {
		return StageBatchResult{}, errors.New("transactions list cannot be empty")
	}
	accts, err := s.ledgerSvc.ListAccounts(ctx, ledgerID)
	if err != nil {
		return StageBatchResult{}, err
	}

	res := StageBatchResult{StagedEntries: make([]StagedEntry, 0, len(items))}
	for idx, it := range items {
		idem := normalizeIdempotencyKey(it.IdempotencyKey, it.SourceMessageID)
		if idem == "" {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: idempotency_key (e.g. gmail:<message_id>) is required", idx))
			continue
		}

		// Skip if already committed directly to journal_entries.
		var alreadyCommitted bool
		if err := s.pool.QueryRow(ctx, `
			SELECT EXISTS(SELECT 1 FROM journal_entries WHERE ledger_id = $1 AND idempotency_key = $2)
		`, ledgerID, idem).Scan(&alreadyCommitted); err != nil {
			return res, err
		}
		if alreadyCommitted {
			res.SkippedDuplicates++
			continue
		}

		fromAcct, ok := resolveAccount(accts, it.FromAccount)
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: unknown from_account %q", idx, it.FromAccount))
			continue
		}
		toAcct, ok := resolveAccount(accts, it.ToAccount)
		if !ok {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: unknown to_account %q", idx, it.ToAccount))
			continue
		}
		if fromAcct.ID == toAcct.ID {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: from_account and to_account must differ", idx))
			continue
		}

		amtMinor, cur, fxMicros := normalizeAmountAndCurrency(it.AmountMinor, it.AmountIDR, it.Currency, it.FXRateMicros)
		if amtMinor <= 0 {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: positive amount is required", idx))
			continue
		}
		action := strings.ToLower(strings.TrimSpace(it.UXAction))
		switch action {
		case "spend", "income", "move", "split", "sync", "pass_through":
		default:
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: invalid ux_action %q", idx, it.UXAction))
			continue
		}
		txDate := strings.TrimSpace(it.TxDate)
		if txDate == "" {
			txDate = time.Now().Format("2006-01-02")
		}
		if _, err := time.Parse("2006-01-02", txDate); err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("item %d: invalid tx_date %q", idx, txDate))
			continue
		}
		merchant := strings.TrimSpace(it.Merchant)
		desc := strings.TrimSpace(it.Description)
		if desc == "" {
			desc = merchant
		}
		if merchant == "" {
			merchant = desc
		}
		meta := it.SourceMetadata
		if meta == nil {
			meta = map[string]any{}
		}
		metaBytes, _ := json.Marshal(meta)

		var stagedID uuid.UUID
		err = s.pool.QueryRow(ctx, `
			INSERT INTO agent_staged_entries (
				ledger_id, user_id, conversation_id, schedule_run_id, status,
				tx_date, ux_action, amount_minor, currency, fx_rate_micros,
				from_account_id, to_account_id, merchant, description, notes,
				idempotency_key, source_connection_id, source_metadata_json
			) VALUES ($1,$2,$3,$4,'pending',$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)
			ON CONFLICT (ledger_id, idempotency_key) DO NOTHING
			RETURNING id
		`, ledgerID, userID, conversationID, scheduleRunID, txDate, action, amtMinor, cur, fxMicros,
			fromAcct.ID, toAcct.ID, merchant, desc, strings.TrimSpace(it.Notes), idem, it.SourceConnectionID, metaBytes,
		).Scan(&stagedID)
		if errors.Is(err, pgx.ErrNoRows) {
			res.SkippedDuplicates++
			continue
		}
		if err != nil {
			return res, err
		}

		res.StagedCount++
		if se, err := s.GetStagedEntry(ctx, ledgerID, stagedID); err == nil {
			res.StagedEntries = append(res.StagedEntries, se)
		}
	}
	return res, nil
}

func (s *Service) GetStagedEntry(ctx context.Context, ledgerID, stagedID uuid.UUID) (StagedEntry, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT st.id, st.ledger_id, st.user_id, st.conversation_id, st.schedule_run_id, st.status,
		       st.tx_date, st.ux_action, st.amount_minor, st.currency, st.fx_rate_micros,
		       st.from_account_id, fa.name, fa.account_type,
		       st.to_account_id, ta.name, ta.account_type,
		       st.merchant, st.description, st.notes, st.idempotency_key,
		       st.source_connection_id, st.source_metadata_json, st.committed_entry_id,
		       st.reviewed_by, st.reviewed_at, st.created_at
		FROM agent_staged_entries st
		JOIN accounts fa ON fa.id = st.from_account_id
		JOIN accounts ta ON ta.id = st.to_account_id
		WHERE st.ledger_id = $1 AND st.id = $2
	`, ledgerID, stagedID)
	se, err := scanStagedEntry(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return StagedEntry{}, ErrStagedNotFound
	}
	return se, err
}

func (s *Service) ListStagedEntries(ctx context.Context, ledgerID uuid.UUID, status string) ([]StagedEntry, error) {
	query := `
		SELECT st.id, st.ledger_id, st.user_id, st.conversation_id, st.schedule_run_id, st.status,
		       st.tx_date, st.ux_action, st.amount_minor, st.currency, st.fx_rate_micros,
		       st.from_account_id, fa.name, fa.account_type,
		       st.to_account_id, ta.name, ta.account_type,
		       st.merchant, st.description, st.notes, st.idempotency_key,
		       st.source_connection_id, st.source_metadata_json, st.committed_entry_id,
		       st.reviewed_by, st.reviewed_at, st.created_at
		FROM agent_staged_entries st
		JOIN accounts fa ON fa.id = st.from_account_id
		JOIN accounts ta ON ta.id = st.to_account_id
		WHERE st.ledger_id = $1
	`
	args := []any{ledgerID}
	if st := strings.ToLower(strings.TrimSpace(status)); st != "" && st != "all" {
		query += ` AND st.status = $2`
		args = append(args, st)
	}
	query += ` ORDER BY (st.status = 'pending') DESC, st.tx_date DESC, st.created_at DESC LIMIT 200`

	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]StagedEntry, 0)
	for rows.Next() {
		se, err := scanStagedEntry(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, se)
	}
	return out, rows.Err()
}

func (s *Service) ApproveStagedEntry(ctx context.Context, ledgerID, reviewerUserID, stagedID uuid.UUID) (StagedEntry, ledger.JournalEntry, error) {
	se, err := s.GetStagedEntry(ctx, ledgerID, stagedID)
	if err != nil {
		return StagedEntry{}, ledger.JournalEntry{}, err
	}
	if se.Status != "pending" {
		return StagedEntry{}, ledger.JournalEntry{}, fmt.Errorf("staged entry is already %s", se.Status)
	}

	entry, err := s.ledgerSvc.RecordAction(ctx, ledgerID, reviewerUserID, ledger.RecordActionInput{
		TxDate:         se.TxDate,
		UXAction:       se.UXAction,
		AmountMinor:    se.AmountMinor,
		Currency:       se.Currency,
		FXRateMicros:   se.FXRateMicros,
		FromAccountID:  se.FromAccountID,
		ToAccountID:    se.ToAccountID,
		Merchant:       se.Merchant,
		Description:    se.Description,
		Notes:          se.Notes,
		IdempotencyKey: se.IdempotencyKey,
		Source:         "ai_agent",
	})
	if err != nil {
		return StagedEntry{}, ledger.JournalEntry{}, err
	}

	tag, err := s.pool.Exec(ctx, `
		UPDATE agent_staged_entries
		SET status = 'approved', committed_entry_id = $3, reviewed_by = $4, reviewed_at = NOW()
		WHERE id = $1 AND ledger_id = $2 AND status = 'pending'
	`, stagedID, ledgerID, entry.ID, reviewerUserID)
	if err != nil {
		return StagedEntry{}, ledger.JournalEntry{}, err
	}
	if tag.RowsAffected() == 0 {
		return StagedEntry{}, ledger.JournalEntry{}, errors.New("staged entry was modified concurrently")
	}

	updated, err := s.GetStagedEntry(ctx, ledgerID, stagedID)
	return updated, entry, err
}

func (s *Service) ApproveAllStagedEntries(ctx context.Context, ledgerID, reviewerUserID uuid.UUID) (ApproveAllResult, error) {
	pending, err := s.ListStagedEntries(ctx, ledgerID, "pending")
	if err != nil {
		return ApproveAllResult{}, err
	}
	res := ApproveAllResult{Entries: make([]ledger.JournalEntry, 0, len(pending))}
	for _, item := range pending {
		_, entry, err := s.ApproveStagedEntry(ctx, ledgerID, reviewerUserID, item.ID)
		if err != nil {
			return res, err
		}
		res.ApprovedCount++
		res.Entries = append(res.Entries, entry)
	}
	return res, nil
}

func (s *Service) RejectStagedEntry(ctx context.Context, ledgerID, reviewerUserID, stagedID uuid.UUID) (StagedEntry, error) {
	tag, err := s.pool.Exec(ctx, `
		UPDATE agent_staged_entries
		SET status = 'rejected', reviewed_by = $3, reviewed_at = NOW()
		WHERE id = $1 AND ledger_id = $2 AND status = 'pending'
	`, stagedID, ledgerID, reviewerUserID)
	if err != nil {
		return StagedEntry{}, err
	}
	if tag.RowsAffected() == 0 {
		if _, gErr := s.GetStagedEntry(ctx, ledgerID, stagedID); gErr != nil {
			return StagedEntry{}, gErr
		}
		return StagedEntry{}, errors.New("staged entry is not pending")
	}
	return s.GetStagedEntry(ctx, ledgerID, stagedID)
}

type stagedScanner interface {
	Scan(dest ...any) error
}

func scanStagedEntry(row stagedScanner) (StagedEntry, error) {
	var se StagedEntry
	var txDate time.Time
	var metaBytes []byte
	err := row.Scan(
		&se.ID, &se.LedgerID, &se.UserID, &se.ConversationID, &se.ScheduleRunID, &se.Status,
		&txDate, &se.UXAction, &se.AmountMinor, &se.Currency, &se.FXRateMicros,
		&se.FromAccountID, &se.FromAccountName, &se.FromAccountType,
		&se.ToAccountID, &se.ToAccountName, &se.ToAccountType,
		&se.Merchant, &se.Description, &se.Notes, &se.IdempotencyKey,
		&se.SourceConnectionID, &metaBytes, &se.CommittedEntryID,
		&se.ReviewedBy, &se.ReviewedAt, &se.CreatedAt,
	)
	if err != nil {
		return StagedEntry{}, err
	}
	se.TxDate = txDate.Format("2006-01-02")
	if len(metaBytes) > 0 {
		_ = json.Unmarshal(metaBytes, &se.SourceMetadata)
	}
	return se, nil
}
