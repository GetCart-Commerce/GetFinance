package agent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ai"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/db"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

type mockGmailProvider struct{}

func (m *mockGmailProvider) Metadata() connectors.ProviderMeta {
	return connectors.ProviderMeta{
		ID:          "gmail",
		DisplayName: "Gmail",
		Status:      "active",
		AuthType:    "app_password",
		Tools:       []string{"gmail_search_emails", "gmail_read_email"},
	}
}
func (m *mockGmailProvider) Tools() []connectors.ToolDef {
	return connectors.NewGmailProvider(connectors.GmailConfig{}).Tools()
}
func (m *mockGmailProvider) TestConnection(_ context.Context, _ connectors.Credentials) error {
	return nil
}
func (m *mockGmailProvider) RefreshIfNeeded(_ context.Context, _ connectors.Credentials) (*connectors.RefreshedCreds, error) {
	return nil, nil
}
func (m *mockGmailProvider) ExecuteTool(_ context.Context, _ connectors.Credentials, toolName string, args json.RawMessage) (any, error) {
	switch toolName {
	case "gmail_search_emails":
		return map[string]any{
			"count": 2,
			"emails": []connectors.EmailSummary{
				{MessageID: "uid-101", Date: "2026-12-16T05:00:00Z", From: "bca@bca.co.id", Subject: "QRIS Kopi Kenangan Rp 45.000"},
				{MessageID: "uid-102", Date: "2026-12-16T09:00:00Z", From: "gopay@gopay.co.id", Subject: "GoFood Bakmi GM Rp 85.000"},
			},
		}, nil
	case "gmail_read_emails":
		var a struct {
			MessageIDs []string `json:"message_ids"`
		}
		_ = json.Unmarshal(args, &a)
		var emails []connectors.EmailDetail
		for _, id := range a.MessageIDs {
			if id == "uid-101" {
				emails = append(emails, connectors.EmailDetail{MessageID: "uid-101", Date: "2026-12-16T05:00:00Z", Subject: "QRIS Kopi Kenangan", BodyText: "Berhasil bayar Rp 45.000 di Kopi Kenangan dari Bank Checking"})
			} else {
				emails = append(emails, connectors.EmailDetail{MessageID: id, Date: "2026-12-16T09:00:00Z", Subject: "GoFood Bakmi GM", BodyText: "GoPay Rp 85.000 di Bakmi GM"})
			}
		}
		return map[string]any{"emails": emails, "count": len(emails)}, nil
	case "gmail_read_email":
		var a struct {
			MessageID string `json:"message_id"`
		}
		_ = json.Unmarshal(args, &a)
		if a.MessageID == "uid-101" {
			return connectors.EmailDetail{MessageID: "uid-101", Date: "2026-12-16T05:00:00Z", Subject: "QRIS Kopi Kenangan", BodyText: "Berhasil bayar Rp 45.000 di Kopi Kenangan dari Bank Checking"}, nil
		}
		return connectors.EmailDetail{MessageID: "uid-102", Date: "2026-12-16T09:00:00Z", Subject: "GoFood Bakmi GM", BodyText: "GoPay Rp 85.000 di Bakmi GM"}, nil
	default:
		return nil, fmt.Errorf("unknown tool %s", toolName)
	}
}

type scriptedLLM struct {
	fn func(step int, msgs []ai.ChatMessage, tools []ai.ToolSpec) ai.ToolCompletion
	i  int
}

func (s *scriptedLLM) CompleteWithTools(_ context.Context, _ uuid.UUID, _ string, msgs []ai.ChatMessage, tools []ai.ToolSpec) (ai.ToolCompletion, error) {
	s.i++
	return s.fn(s.i, msgs, tools), nil
}

func setupAgentDB(t *testing.T) (*pgxpool.Pool, *auth.Service, *ledger.Service) {
	t.Helper()
	ctx := context.Background()
	adminDSN := os.Getenv("TEST_DATABASE_URL")
	if adminDSN == "" {
		adminDSN = "postgres://getfinance:getfinance@localhost:5439/getfinance_test?sslmode=disable"
	}
	adminPool, err := db.Open(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	_, _ = adminPool.Exec(ctx, `CREATE DATABASE getfinance_test_agent`)
	adminPool.Close()

	pkgDSN := strings.Replace(adminDSN, "/getfinance_test", "/getfinance_test_agent", 1)
	pool, err := db.Open(ctx, pkgDSN)
	if err != nil {
		t.Fatalf("connect agent test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE users CASCADE`); err != nil {
		t.Fatalf("truncate failed: %v", err)
	}

	authSvc, err := auth.NewService(pool, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	return pool, authSvc, ledger.NewService(pool)
}

func TestAgentReviewQueueDeduplicationAndApproveReject(t *testing.T) {
	pool, authSvc, ledgerSvc := setupAgentDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "agent-rq@example.com", "Agent User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	reg := connectors.NewRegistry()
	reg.Register(&mockGmailProvider{})
	connSvc := connectors.NewService(pool, authSvc, reg)
	_, err = connSvc.CreateOrUpdateConnection(ctx, user.ID, lid, connectors.CreateConnectionInput{
		Provider:     "gmail",
		AuthType:     "app_password",
		AccountLabel: "user@gmail.com",
		Credentials:  connectors.Credentials{Email: "user@gmail.com", AppPassword: "1234 5678 1234 5678"},
	})
	if err != nil {
		t.Fatal(err)
	}

	llm := &scriptedLLM{
		fn: func(step int, _ []ai.ChatMessage, tools []ai.ToolSpec) ai.ToolCompletion {
			if step == 1 {
				// Confirm gmail_search_emails and gmail_read_emails are dynamically exposed
				foundSearch, foundBatch := false, false
				for _, td := range tools {
					if td.Name == "gmail_search_emails" {
						foundSearch = true
					}
					if td.Name == "gmail_read_emails" {
						foundBatch = true
					}
				}
				if !foundSearch || !foundBatch {
					t.Fatalf("expected gmail_search_emails and gmail_read_emails tools to be attached")
				}
				return ai.ToolCompletion{
					ToolCalls: []ai.ToolCall{{ID: "c1", Name: "gmail_search_emails", Arguments: json.RawMessage(`{"query":"BCA OR GoPay"}`)}},
				}
			}
			if step == 2 {
				return ai.ToolCompletion{
					ToolCalls: []ai.ToolCall{
						{ID: "c2", Name: "gmail_read_emails", Arguments: json.RawMessage(`{"message_ids":["uid-101","uid-102"]}`)},
					},
				}
			}
			if step == 3 {
				// Stage 2 items + duplicate of uid-101 in the same batch!
				return ai.ToolCompletion{
					ToolCalls: []ai.ToolCall{{
						ID:   "c4",
						Name: "stage_transactions",
						Arguments: json.RawMessage(`{"transactions":[
							{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":45000,"from_account":"Bank Checking","to_account":"Food & Dining","merchant":"Kopi Kenangan","idempotency_key":"gmail:uid-101"},
							{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":85000,"from_account":"E-Wallet","to_account":"Food & Dining","merchant":"Bakmi GM","idempotency_key":"gmail:uid-102"},
							{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":45000,"from_account":"Bank Checking","to_account":"Food & Dining","merchant":"Kopi Kenangan","idempotency_key":"gmail:uid-101"}
						]}`),
					}},
				}
			}
			return ai.ToolCompletion{Content: "Staged 2 transactions for review."}
		},
	}

	schedSvc := scheduler.NewService(pool, connSvc)
	agentSvc := agent.NewService(pool, ledgerSvc, llm, connSvc, schedSvc)

	resp, err := agentSvc.Chat(ctx, agent.ChatInput{
		LedgerID: lid,
		UserID:   user.ID,
		Message:  "Scrape my Gmail",
		Mode:     "review_queue",
	})
	if err != nil {
		t.Fatalf("Chat failed: %v", err)
	}
	if resp.EntriesStaged != 2 || resp.EntriesCreated != 0 {
		t.Fatalf("expected 2 staged / 0 created, got staged=%d created=%d", resp.EntriesStaged, resp.EntriesCreated)
	}

	staged, err := agentSvc.ListStagedEntries(ctx, lid, "pending")
	if err != nil || len(staged) != 2 {
		t.Fatalf("expected 2 pending staged entries, got %d (%v)", len(staged), err)
	}

	// Approve Kopi Kenangan, Reject Bakmi GM
	var kopiID, bakmiID uuid.UUID
	for _, st := range staged {
		if st.Merchant == "Kopi Kenangan" {
			kopiID = st.ID
		} else {
			bakmiID = st.ID
		}
	}
	if _, entry, err := agentSvc.ApproveStagedEntry(ctx, lid, user.ID, kopiID); err != nil {
		t.Fatalf("approve failed: %v", err)
	} else if entry.Source != "ai_agent" || entry.IdempotencyKey != "gmail:uid-101" {
		t.Fatalf("unexpected committed entry: %+v", entry)
	}

	if _, err := agentSvc.RejectStagedEntry(ctx, lid, user.ID, bakmiID); err != nil {
		t.Fatalf("reject failed: %v", err)
	}

	// Re-staging both must skip both (one approved in journal_entries, one rejected in agent_staged_entries)
	batchRes, err := agentSvc.StageTransactions(ctx, lid, user.ID, nil, nil, []agent.StageTransactionInput{
		{TxDate: "2026-12-16", UXAction: "spend", AmountIDR: 45000, FromAccount: "Bank Checking", ToAccount: "Food & Dining", Merchant: "Kopi Kenangan", IdempotencyKey: "gmail:uid-101"},
		{TxDate: "2026-12-16", UXAction: "spend", AmountIDR: 85000, FromAccount: "E-Wallet", ToAccount: "Food & Dining", Merchant: "Bakmi GM", IdempotencyKey: "gmail:uid-102"},
	})
	if err != nil || batchRes.StagedCount != 0 || batchRes.SkippedDuplicates != 2 {
		t.Fatalf("expected 0 staged and 2 duplicates skipped, got %+v (%v)", batchRes, err)
	}
}

func TestAgentAutoPostDedupAndMaxStepsGuardrail(t *testing.T) {
	pool, authSvc, ledgerSvc := setupAgentDB(t)
	ctx := context.Background()

	user, _, err := authSvc.RegisterUser(ctx, "agent-ap@example.com", "Auto User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}
	ledgers, _ := ledgerSvc.ListUserLedgers(ctx, user.ID)
	lid := ledgers[0].ID

	// 1. Auto-post mode commits once and deduplicates second call
	llm := &scriptedLLM{
		fn: func(step int, _ []ai.ChatMessage, _ []ai.ToolSpec) ai.ToolCompletion {
			if step == 1 {
				return ai.ToolCompletion{
					ToolCalls: []ai.ToolCall{
						{ID: "a1", Name: "record_transaction", Arguments: json.RawMessage(`{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":55000,"from_account":"Bank Checking","to_account":"Food & Dining","merchant":"Sate","idempotency_key":"gmail:uid-500"}`)},
						{ID: "a2", Name: "record_transaction", Arguments: json.RawMessage(`{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":55000,"from_account":"Bank Checking","to_account":"Food & Dining","merchant":"Sate","idempotency_key":"gmail:uid-500"}`)},
					},
				}
			}
			return ai.ToolCompletion{Content: "Auto-posted 1 transaction."}
		},
	}
	svc := agent.NewService(pool, ledgerSvc, llm, nil, nil)
	resp, err := svc.Chat(ctx, agent.ChatInput{
		LedgerID: lid,
		UserID:   user.ID,
		Message:  "Auto post Sate",
		Mode:     "auto_post",
	})
	if err != nil {
		t.Fatalf("auto_post Chat failed: %v", err)
	}
	if resp.EntriesCreated != 1 {
		t.Fatalf("expected 1 created entry (2nd deduplicated), got %d", resp.EntriesCreated)
	}

	// 2. Max 12-step guardrail prevents infinite loops, steers at step 10/11, and performs final text wrap-up
	sawSteering := false
	sawWrapUp := false
	loopLLM := &scriptedLLM{
		fn: func(step int, msgs []ai.ChatMessage, tools []ai.ToolSpec) ai.ToolCompletion {
			for _, m := range msgs {
				if m.Role == "user" && strings.Contains(m.Content, "[Step budget notice:") {
					sawSteering = true
				}
			}
			if len(tools) == 0 {
				sawWrapUp = true
				return ai.ToolCompletion{Content: "Wrapped up after 12 steps."}
			}
			return ai.ToolCompletion{
				ToolCalls: []ai.ToolCall{{ID: fmt.Sprintf("loop-%d", step), Name: "list_accounts", Arguments: json.RawMessage(`{}`)}},
			}
		},
	}
	loopSvc := agent.NewService(pool, ledgerSvc, loopLLM, nil, nil)
	loopResp, err := loopSvc.Chat(ctx, agent.ChatInput{
		LedgerID: lid,
		UserID:   user.ID,
		Message:  "Loop forever",
	})
	if err != nil {
		t.Fatalf("loop guardrail returned error: %v", err)
	}
	if len(loopResp.ToolSteps) != agent.MaxSteps {
		t.Fatalf("expected %d max steps, got %d", agent.MaxSteps, len(loopResp.ToolSteps))
	}
	if !sawSteering || !sawWrapUp || loopResp.Reply != "Wrapped up after 12 steps." {
		t.Fatalf("expected steering=%v wrapUp=%v reply=%q", sawSteering, sawWrapUp, loopResp.Reply)
	}
	_ = time.Now()
}
