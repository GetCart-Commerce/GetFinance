package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/advisor"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ai"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/db"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/httpapi"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/importer"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

const testDBURL = "postgres://getfinance:getfinance@localhost:5439/getfinance_test?sslmode=disable"

type testEnv struct {
	ts       *httptest.Server
	aiSvc    *ai.Service
	connSvc  *connectors.Service
	agentSvc *agent.Service
	schedSvc *scheduler.Service
}

func setupTestServer(t *testing.T) *testEnv {
	t.Helper()
	ctx := context.Background()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = testDBURL
	}
	pool, err := db.Open(ctx, dsn)
	if err != nil {
		t.Fatalf("failed to connect to test postgres (%s): %v", dsn, err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate failed: %v", err)
	}
	// Clean tables for deterministic isolated test run
	_, err = pool.Exec(ctx, `TRUNCATE users CASCADE`)
	if err != nil {
		t.Fatalf("truncate failed: %v", err)
	}

	authSvc, err := auth.NewService(pool, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatalf("auth init: %v", err)
	}
	ledgerSvc := ledger.NewService(pool)
	advisorSvc := advisor.NewService(pool, ledgerSvc)
	aiSvc := ai.NewService(pool, authSvc, ledgerSvc, advisorSvc)
	connReg := connectors.NewDefaultRegistry(connectors.RegistryConfig{})
	connSvc := connectors.NewService(pool, authSvc, connReg)
	schedSvc := scheduler.NewService(pool, connSvc)
	agentSvc := agent.NewService(pool, ledgerSvc, aiSvc, connSvc, schedSvc)
	schedSvc.SetRunner(agentSvc)

	srv := httpapi.NewServer(httpapi.Config{AppURL: "http://localhost"}, pool, authSvc, ledgerSvc, advisorSvc, aiSvc, connSvc, agentSvc, schedSvc)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return &testEnv{ts: ts, aiSvc: aiSvc, connSvc: connSvc, agentSvc: agentSvc, schedSvc: schedSvc}
}

func newClient(t *testing.T) *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar}
}

func doJSON(t *testing.T, c *http.Client, method, url string, body any, headers map[string]string) (*http.Response, []byte) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, r)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	return resp, raw
}

func findAcctID(accts []ledger.Account, name string) uuid.UUID {
	for _, a := range accts {
		if a.Name == name {
			return a.ID
		}
	}
	return uuid.Nil
}

func TestEndToEndGetFinanceHTTPSeam(t *testing.T) {
	env := setupTestServer(t)
	base := env.ts.URL

	// 1. Health check
	resp, _ := doJSON(t, newClient(t), "GET", base+"/healthz", nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 /healthz, got %d", resp.StatusCode)
	}

	// 2. Ticket 01: Register Alice & Bob; verify strict Personal Ledger isolation
	alice := newClient(t)
	bob := newClient(t)

	resp, raw := doJSON(t, alice, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "alice@example.com", "name": "Alice", "password": "strongpassword123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("alice register failed (%d): %s", resp.StatusCode, raw)
	}
	var aliceReg struct {
		User    auth.User       `json:"user"`
		Ledgers []ledger.Ledger `json:"ledgers"`
	}
	_ = json.Unmarshal(raw, &aliceReg)
	if len(aliceReg.Ledgers) != 1 || aliceReg.Ledgers[0].Kind != "personal" {
		t.Fatalf("expected 1 personal ledger for Alice, got %+v", aliceReg.Ledgers)
	}
	aliceLedgerID := aliceReg.Ledgers[0].ID

	resp, raw = doJSON(t, bob, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "bob@example.com", "name": "Bob", "password": "strongpassword123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("bob register failed (%d): %s", resp.StatusCode, raw)
	}

	// Bob MUST NOT access Alice's Personal Ledger
	resp, _ = doJSON(t, bob, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/summary", base, aliceLedgerID), nil, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 when Bob reads Alice personal ledger, got %d", resp.StatusCode)
	}

	// 3. Ticket 02: Multi-Currency Double-Entry Accounting & Idempotency
	_, raw = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/accounts", base, aliceLedgerID), nil, nil)
	var acctResp struct {
		Accounts []ledger.Account `json:"accounts"`
	}
	_ = json.Unmarshal(raw, &acctResp)
	accts := acctResp.Accounts

	checkingID := findAcctID(accts, "Bank Checking")
	ccID := findAcctID(accts, "Credit Card")
	foodID := findAcctID(accts, "Food & Dining")
	salaryID := findAcctID(accts, "Salary")
	receivableID := findAcctID(accts, "Partner / Friend Splits")
	usdAcctID := findAcctID(accts, "USD Savings")
	freelanceID := findAcctID(accts, "Side / Freelance Income")

	today := time.Now().Format("2006-01-02")
	month := today[:7]

	// 3a. Salary Income: Rp 10,000,000 into Bank Checking
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), map[string]any{
		"tx_date": today, "ux_action": "income", "amount_minor": 1000000000, "currency": "IDR",
		"from_account_id": salaryID, "to_account_id": checkingID, "merchant": "Acme Corp Payroll",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("salary failed (%d): %s", resp.StatusCode, raw)
	}

	// 3b. Spend Rp 250,000 Food on Credit Card with idempotency_key (and verify retry does not double-post)
	spendPayload := map[string]any{
		"tx_date": today, "ux_action": "spend", "amount_minor": 25000000, "currency": "IDR",
		"from_account_id": ccID, "to_account_id": foodID, "merchant": "Ramen", "idempotency_key": "offline-key-1",
	}
	resp, raw1 := doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), spendPayload, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("spend failed (%d): %s", resp.StatusCode, raw1)
	}
	resp, raw2 := doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), spendPayload, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("idempotent retry failed (%d): %s", resp.StatusCode, raw2)
	}
	var e1, e2 ledger.JournalEntry
	_ = json.Unmarshal(raw1, &e1)
	_ = json.Unmarshal(raw2, &e2)
	if e1.ID != e2.ID {
		t.Fatalf("idempotency violated: got two IDs %s vs %s", e1.ID, e2.ID)
	}

	// 3c. Pay Credit Card bill Rp 250,000 from Bank Checking -> MUST have Rp 0 Expense impact!
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), map[string]any{
		"tx_date": today, "ux_action": "move", "amount_minor": 25000000, "currency": "IDR",
		"from_account_id": checkingID, "to_account_id": ccID, "merchant": "Pay BCA CC",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("cc payment failed (%d): %s", resp.StatusCode, raw)
	}

	// 3d. Split / Paid for Partner Rp 500,000 on CC -> MUST have Rp 0 Expense impact!
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), map[string]any{
		"tx_date": today, "ux_action": "split", "amount_minor": 50000000, "currency": "IDR",
		"from_account_id": ccID, "to_account_id": receivableID, "merchant": "Partner CC Borrow",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("split failed (%d): %s", resp.StatusCode, raw)
	}

	// 3e. Multi-currency USD 1,000 freelance income @ FX Rp 16,500 (fx_rate_micros = 16500 * 1_000_000)
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), map[string]any{
		"tx_date": today, "ux_action": "income", "amount_minor": 100000, "currency": "USD",
		"fx_rate_micros": 16500000000, "from_account_id": freelanceID, "to_account_id": usdAcctID, "merchant": "Upwork",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("USD income failed (%d): %s", resp.StatusCode, raw)
	}

	// 3f. Reject unbalanced raw journal entry
	resp, _ = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, aliceLedgerID), map[string]any{
		"tx_date": today, "ux_action": "spend",
		"lines": []map[string]any{
			{"account_id": foodID, "amount_minor": 10000, "currency": "IDR", "fx_rate_micros": 1000000, "base_amount_minor": 10000},
			{"account_id": checkingID, "amount_minor": -5000, "currency": "IDR", "fx_rate_micros": 1000000, "base_amount_minor": -5000},
		},
	}, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for unbalanced entry, got %d", resp.StatusCode)
	}

	// Verify Alice Summary: Income = Rp 10.00M + Rp 16.5M = Rp 26.50M, Expense = Rp 250k ONLY (CC payment + Partner split excluded!), NetWorth = Rp 26.25M
	_, raw = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/summary?month=%s", base, aliceLedgerID, month), nil, nil)
	var sum ledger.Summary
	_ = json.Unmarshal(raw, &sum)
	if sum.MonthlyExpenseMinor != 25000000 {
		t.Fatalf("expected monthly expense 25000000 (Rp 250k), got %d", sum.MonthlyExpenseMinor)
	}
	if sum.MonthlyIncomeMinor != 2650000000 {
		t.Fatalf("expected monthly income 2650000000 (Rp 26.50M), got %d", sum.MonthlyIncomeMinor)
	}
	if sum.NetWorthMinor != 2625000000 {
		t.Fatalf("expected net worth 2625000000 (Rp 26.25M), got %d", sum.NetWorthMinor)
	}
	if sum.ReceivablesMinor != 50000000 || sum.TotalLiabilitiesMinor != 50000000 {
		t.Fatalf("expected receivables=50M & cc debt=50M minor, got rec=%d liab=%d", sum.ReceivablesMinor, sum.TotalLiabilitiesMinor)
	}

	// 4. Ticket 03: Shared Family Wallet + RBAC (viewer blocked from write, editor allowed, personal->family transfer)
	resp, raw = doJSON(t, alice, "POST", base+"/api/v1/ledgers/family", map[string]any{
		"name": "Shared Household", "base_currency": "IDR",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create family wallet failed (%d): %s", resp.StatusCode, raw)
	}
	var famLedger ledger.Ledger
	_ = json.Unmarshal(raw, &famLedger)

	// Invite Bob as viewer first
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/invites", base, famLedger.ID), map[string]string{"role": "viewer"}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create invite failed (%d): %s", resp.StatusCode, raw)
	}
	var inv struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(raw, &inv)

	resp, raw = doJSON(t, bob, "POST", base+"/api/v1/ledgers/invites/accept", map[string]string{"token": inv.Token}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("bob accept invite failed (%d): %s", resp.StatusCode, raw)
	}

	// Bob (viewer) can read family accounts, MUST get 403 on write
	_, raw = doJSON(t, bob, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/accounts", base, famLedger.ID), nil, nil)
	var famAcctsResp struct {
		Accounts []ledger.Account `json:"accounts"`
	}
	_ = json.Unmarshal(raw, &famAcctsResp)
	famCheckID := findAcctID(famAcctsResp.Accounts, "Bank Checking")
	famFoodID := findAcctID(famAcctsResp.Accounts, "Food & Dining")

	resp, _ = doJSON(t, bob, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, famLedger.ID), map[string]any{
		"tx_date": today, "ux_action": "spend", "amount_minor": 5000000,
		"from_account_id": famCheckID, "to_account_id": famFoodID, "merchant": "Groceries",
	}, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer write, got %d", resp.StatusCode)
	}

	// Alice transfers Rp 2,000,000 from Personal Checking -> Family Checking
	resp, raw = doJSON(t, alice, "POST", base+"/api/v1/ledgers/transfer-to-family", map[string]any{
		"personal_ledger_id": aliceLedgerID, "personal_asset_account_id": checkingID,
		"family_ledger_id": famLedger.ID, "family_asset_account_id": famCheckID,
		"amount_minor": 200000000, "tx_date": today, "description": "Dec household contribution",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("personal-to-family transfer failed (%d): %s", resp.StatusCode, raw)
	}

	// Verify Family summary shows Rp 2M contributed by Alice while Alice's personal accounts remain isolated
	_, raw = doJSON(t, bob, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/summary?month=%s", base, famLedger.ID, month), nil, nil)
	var famSum ledger.Summary
	_ = json.Unmarshal(raw, &famSum)
	if famSum.LiquidCashMinor != 200000000 || len(famSum.MemberContributions) == 0 {
		t.Fatalf("expected Rp 2M family cash & member contribution, got cash=%d contrib=%+v", famSum.LiquidCashMinor, famSum.MemberContributions)
	}

	// 5. Ticket 04: Deterministic Affordability Check (approve, caution, block)
	// Weekly allowance is Rp 1,000,000; Rp 250k spent -> Rp 750k left.
	// Rp 200k -> APPROVE
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/advisor/check?month=%s", base, aliceLedgerID, month), map[string]any{
		"amount_minor": 20000000, "item_name": "Dinner",
	}, nil)
	var chk advisor.CheckResult
	_ = json.Unmarshal(raw, &chk)
	if resp.StatusCode != 200 || chk.Verdict != "approve" {
		t.Fatalf("expected approve for Rp 200k, got %d %+v", resp.StatusCode, chk)
	}
	// Rp 900k -> CAUTION (exceeds weekly 750k remaining, still within monthly 9.65M remaining)
	_, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/advisor/check?month=%s", base, aliceLedgerID, month), map[string]any{
		"amount_minor": 90000000, "item_name": "Shoes",
	}, nil)
	_ = json.Unmarshal(raw, &chk)
	if chk.Verdict != "caution" {
		t.Fatalf("expected caution for Rp 900k, got %+v", chk)
	}
	// Rp 10,000,000 -> BLOCK (exceeds monthly cap Rp 9.9M)
	_, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/advisor/check?month=%s", base, aliceLedgerID, month), map[string]any{
		"amount_minor": 1000000000, "item_name": "Laptop",
	}, nil)
	_ = json.Unmarshal(raw, &chk)
	if chk.Verdict != "block" {
		t.Fatalf("expected block for Rp 10M, got %+v", chk)
	}

	// 6. Ticket 05: Goals, Parallel Portfolio & KPR Stress Test math (worked example check)
	resp, raw = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/goals", base, aliceLedgerID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("goals failed (%d): %s", resp.StatusCode, raw)
	}
	var gov advisor.GoalsOverview
	_ = json.Unmarshal(raw, &gov)
	if len(gov.Goals) != 4 || len(gov.KPRStressTest) != 8 {
		t.Fatalf("expected 4 starter goals & 8 KPR rows, got goals=%d kpr=%d", len(gov.Goals), len(gov.KPRStressTest))
	}
	// Worked example: Rp 800M loan (80% of Rp 1.0B) at 9.5% 20yr = Rp 7,457,049/mo -> PASS; 11.0% installment > 9.5%
	row95 := gov.KPRStressTest[2]
	if row95.MonthlyInstallment/100 != 7457049 || row95.Status != "PASS" {
		t.Fatalf("unexpected 9.5%% KPR row: %+v", row95)
	}
	row11 := gov.KPRStressTest[3]
	if row11.MonthlyInstallment <= row95.MonthlyInstallment {
		t.Fatalf("expected 11.0%% KPR installment > 9.5%% installment, got %+v vs %+v", row11, row95)
	}

	// 7. Ticket 06: Multipart Statement Preview + Commit + Re-import Idempotency
	samplePDF := os.Getenv("GETFINANCE_TEST_SAMPLE_PDF")
	var uploadName string
	var uploadBytes []byte
	if samplePDF != "" {
		if b, err := os.ReadFile(samplePDF); err == nil {
			uploadName = "statement.pdf"
			uploadBytes = b
		}
	}
	if len(uploadBytes) == 0 {
		uploadName = "sample_statement.csv"
		uploadBytes = []byte("date,description,amount\n2026-12-01,Kopi Kenangan,-45000\n2026-12-02,Client Invoice,3500000\n")
	}
	if len(uploadBytes) > 0 {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", uploadName)
		_, _ = fw.Write(uploadBytes)
		_ = mw.Close()

		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/v1/ledgers/%s/imports/preview", base, aliceLedgerID), &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, err := alice.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("PDF preview failed (%d): %s", resp.StatusCode, raw)
		}
		var prev struct {
			Statements []importer.ParsedStatement `json:"statements"`
		}
		_ = json.Unmarshal(raw, &prev)
		if len(prev.Statements) != 1 || prev.Statements[0].ResidualMinor != 0 {
			t.Fatalf("expected 1 reconciled statement, got %+v", prev.Statements)
		}

		// Commit first time
		resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/imports/commit", base, aliceLedgerID), prev, nil)
		if resp.StatusCode != 201 {
			t.Fatalf("commit failed (%d): %s", resp.StatusCode, raw)
		}
		var cr1 importer.CommitResult
		_ = json.Unmarshal(raw, &cr1)
		if cr1.CommittedEntries == 0 {
			t.Fatalf("expected committed entries > 0, got %+v", cr1)
		}

		// Commit second time -> MUST skip all duplicates!
		resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/imports/commit", base, aliceLedgerID), prev, nil)
		var cr2 importer.CommitResult
		_ = json.Unmarshal(raw, &cr2)
		if cr2.CommittedEntries != 0 || cr2.SkippedDuplicates != cr1.CommittedEntries {
			t.Fatalf("re-import not idempotent: first=%+v second=%+v", cr1, cr2)
		}
	}

	// 8. Ticket 07: Encrypted BYOK AI (stubbed HTTP server) + Scoped API Key + Inbound MCP Server
	stubLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{"message": map[string]string{"content": "Skip it. You already exceeded your weekly cap."}},
			},
		})
	}))
	defer stubLLM.Close()

	resp, raw = doJSON(t, alice, "PUT", base+"/api/v1/ai/config", map[string]string{
		"provider": "openai", "base_url": stubLLM.URL, "model": "gpt-4o-mini", "api_key": "sk-secret-test-key",
	}, nil)
	if resp.StatusCode != 200 || strings.Contains(string(raw), "sk-secret-test-key") {
		t.Fatalf("BYOK save failed or leaked secret (%d): %s", resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/advisor/ask?month=%s", base, aliceLedgerID, month), map[string]any{
		"amount_minor": 90000000, "item_name": "Sneakers",
	}, nil)
	var askOut struct {
		Advice string `json:"advice"`
		UsedAI bool   `json:"used_ai"`
	}
	_ = json.Unmarshal(raw, &askOut)
	if resp.StatusCode != 200 || !askOut.UsedAI || !strings.Contains(askOut.Advice, "Skip it") {
		t.Fatalf("expected BYOK advice from stub LLM, got %d %+v", resp.StatusCode, askOut)
	}

	// Create Scoped API Key restricted ONLY to Alice's Personal Ledger
	resp, raw = doJSON(t, alice, "POST", base+"/api/v1/api-keys", map[string]any{
		"name": "Claude Desktop MCP", "scopes": []string{"read", "write"}, "allowed_ledger_ids": []uuid.UUID{aliceLedgerID},
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create api key failed (%d): %s", resp.StatusCode, raw)
	}
	var keyOut struct {
		APIKey string `json:"api_key"`
	}
	_ = json.Unmarshal(raw, &keyOut)
	if !strings.HasPrefix(keyOut.APIKey, "gf_live_") {
		t.Fatalf("expected gf_live_ prefix, got %s", keyOut.APIKey)
	}

	// Call /mcp tools/list and tools/call check_affordability with API key
	mcpHeaders := map[string]string{"Authorization": "Bearer " + keyOut.APIKey}
	anonClient := &http.Client{}
	resp, raw = doJSON(t, anonClient, "POST", base+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/list",
	}, mcpHeaders)
	if resp.StatusCode != 200 || !strings.Contains(string(raw), "check_affordability") {
		t.Fatalf("MCP tools/list failed (%d): %s", resp.StatusCode, raw)
	}

	// Call MCP check_affordability on allowed Personal Ledger -> succeeds
	resp, raw = doJSON(t, anonClient, "POST", base+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name":      "check_affordability",
			"arguments": map[string]any{"ledger_id": aliceLedgerID.String(), "amount_idr": 150000, "item_name": "Coffee"},
		},
	}, mcpHeaders)
	if resp.StatusCode != 200 || strings.Contains(string(raw), `"error":`) {
		t.Fatalf("MCP check_affordability failed (%d): %s", resp.StatusCode, raw)
	}

	// Call MCP get_balance_sheet on Family Ledger (NOT in allowed_ledger_ids) -> MUST be denied!
	resp, raw = doJSON(t, anonClient, "POST", base+"/mcp", map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "get_balance_sheet",
			"arguments": map[string]any{"ledger_id": famLedger.ID.String()},
		},
	}, mcpHeaders)
	if !strings.Contains(string(raw), "not permitted") {
		t.Fatalf("expected MCP scope denial for disallowed ledger, got: %s", raw)
	}

	// Regression: Scoped API key MUST NOT mint new API keys, mutate BYOK AI config, or see disallowed ledgers
	resp, _ = doJSON(t, anonClient, "POST", base+"/api/v1/api-keys", map[string]any{
		"name": "Escalated Key", "scopes": []string{"read", "write"},
	}, mcpHeaders)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 blocking API key from minting new keys, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, anonClient, "GET", base+"/api/v1/ai/config", nil, mcpHeaders)
	if resp.StatusCode != 403 {
		t.Fatalf("expected 403 blocking API key from BYOK config, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, anonClient, "GET", base+"/api/v1/ledgers", nil, mcpHeaders)
	if resp.StatusCode != 200 || strings.Contains(string(raw), famLedger.ID.String()) {
		t.Fatalf("expected /api/v1/ledgers to filter out disallowed family ledger, got (%d): %s", resp.StatusCode, raw)
	}
}

func TestWeeklyAllowanceCategoryCustomization(t *testing.T) {
	env := setupTestServer(t)
	base := env.ts.URL
	user := newClient(t)

	resp, raw := doJSON(t, user, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "weekly@getfinance.test", "name": "Weekly Tester", "password": "password123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("register failed (%d): %s", resp.StatusCode, raw)
	}
	var regOut struct {
		Ledgers []ledger.Ledger `json:"ledgers"`
	}
	_ = json.Unmarshal(raw, &regOut)
	lid := regOut.Ledgers[0].ID

	// 1. Verify seeded default inclusion flags
	resp, raw = doJSON(t, user, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/accounts", base, lid), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list accounts failed (%d): %s", resp.StatusCode, raw)
	}
	var acctsOut struct {
		Accounts []ledger.Account `json:"accounts"`
	}
	_ = json.Unmarshal(raw, &acctsOut)
	byName := make(map[string]ledger.Account)
	for _, a := range acctsOut.Accounts {
		byName[a.Name] = a
	}

	for _, name := range []string{"Food & Dining", "Transport & Fuel", "Shopping & Retail", "Health & Grooming", "Entertainment & Misc"} {
		if !byName[name].IncludeInWeeklyAllowance {
			t.Fatalf("expected discretionary category %q to be included in weekly allowance by default", name)
		}
	}
	for _, name := range []string{"Bills & Utilities", "Family Support & Insurance", "Subscriptions & Tech"} {
		if byName[name].IncludeInWeeklyAllowance {
			t.Fatalf("expected recurring/fixed category %q to be excluded from weekly allowance by default", name)
		}
	}

	today := time.Now().Format("2006-01-02")
	month := time.Now().Format("2006-01")
	checkingID := byName["Bank Checking"].ID
	salaryID := byName["Salary"].ID
	foodID := byName["Food & Dining"].ID
	familySupportID := byName["Family Support & Insurance"].ID
	transportID := byName["Transport & Fuel"].ID

	// Fund Bank Checking with Rp 20M so liquid runway stays healthy
	resp, raw = doJSON(t, user, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, lid), map[string]any{
		"tx_date": today, "ux_action": "income", "amount_minor": 2000000000,
		"from_account_id": salaryID, "to_account_id": checkingID, "merchant": "Salary", "description": "Monthly salary",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("income failed (%d): %s", resp.StatusCode, raw)
	}

	// 2. Log Rp 1,000,000 in excluded Family Support & Insurance + Rp 5,000 in included Food & Dining
	resp, raw = doJSON(t, user, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, lid), map[string]any{
		"tx_date": today, "ux_action": "spend", "amount_minor": 100000000,
		"from_account_id": checkingID, "to_account_id": familySupportID,
		"merchant": "Example Insurance", "description": "Insurance premium",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("family support spend failed (%d): %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, user, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/entries", base, lid), map[string]any{
		"tx_date": today, "ux_action": "spend", "amount_minor": 500000,
		"from_account_id": checkingID, "to_account_id": foodID,
		"merchant": "Ayam Penyet", "description": "Lunch",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("food spend failed (%d): %s", resp.StatusCode, raw)
	}

	getSummary := func() ledger.Summary {
		r, b := doJSON(t, user, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/summary?month=%s", base, lid, month), nil, nil)
		if r.StatusCode != 200 {
			t.Fatalf("summary failed (%d): %s", r.StatusCode, b)
		}
		var s ledger.Summary
		_ = json.Unmarshal(b, &s)
		return s
	}

	sum := getSummary()
	if sum.WeeklySpentMinor != 500000 || sum.WeeklyExcludedSpentMinor != 100000000 || sum.WeeklyRemainingMinor != 99500000 {
		t.Fatalf("unexpected weekly split: spent=%d excluded=%d remaining=%d", sum.WeeklySpentMinor, sum.WeeklyExcludedSpentMinor, sum.WeeklyRemainingMinor)
	}
	if sum.MonthlyExpenseMinor != 100500000 {
		t.Fatalf("expected monthly expense to include both (100500000), got %d", sum.MonthlyExpenseMinor)
	}

	// 3. Affordability Check on excluded category (Rp 500k) should NOT touch WeeklyRemainingAfter or trigger weekly caution
	resp, raw = doJSON(t, user, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/advisor/check?month=%s", base, lid, month), map[string]any{
		"amount_minor":        50000000,
		"category_account_id": familySupportID,
		"item_name":           "Family Allowance",
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("affordability check failed (%d): %s", resp.StatusCode, raw)
	}
	var chk advisor.CheckResult
	_ = json.Unmarshal(raw, &chk)
	if chk.CountsTowardWeekly {
		t.Fatalf("expected counts_toward_weekly=false for excluded category, got %+v", chk)
	}
	if chk.WeeklyRemainingAfter != 99500000 {
		t.Fatalf("expected weekly_remaining_after_minor unchanged (99500000), got %d", chk.WeeklyRemainingAfter)
	}
	if chk.Verdict != "approve" {
		t.Fatalf("expected approve for Rp 500k within category & monthly cap, got %+v", chk)
	}

	// 4. Toggle Family Support ON via PATCH /accounts/{id} -> weekly spend immediately jumps to Rp 1,005,000
	resp, raw = doJSON(t, user, "PATCH", fmt.Sprintf("%s/api/v1/ledgers/%s/accounts/%s", base, lid, familySupportID), map[string]any{
		"include_in_weekly_allowance": true,
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch account failed (%d): %s", resp.StatusCode, raw)
	}
	sum = getSummary()
	if sum.WeeklySpentMinor != 100500000 || sum.WeeklyExcludedSpentMinor != 0 || sum.WeeklyRemainingMinor != -500000 {
		t.Fatalf("expected weekly spend 100500000 after toggling on, got spent=%d excluded=%d rem=%d", sum.WeeklySpentMinor, sum.WeeklyExcludedSpentMinor, sum.WeeklyRemainingMinor)
	}

	// 5. Bulk customize via PATCH /ledgers/{id} (only Food & Dining selected)
	resp, raw = doJSON(t, user, "PATCH", fmt.Sprintf("%s/api/v1/ledgers/%s", base, lid), map[string]any{
		"weekly_category_ids": []uuid.UUID{foodID},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch ledger weekly_category_ids failed (%d): %s", resp.StatusCode, raw)
	}
	sum = getSummary()
	if sum.WeeklySpentMinor != 500000 || sum.WeeklyExcludedSpentMinor != 100000000 {
		t.Fatalf("expected weekly spent=500000 excluded=100000000 after bulk update, got spent=%d excluded=%d", sum.WeeklySpentMinor, sum.WeeklyExcludedSpentMinor)
	}
	for _, cs := range sum.CategorySpends {
		if cs.AccountID == foodID && !cs.IncludeInWeeklyAllowance {
			t.Fatalf("expected Food & Dining included after bulk update")
		}
		if cs.AccountID == transportID && cs.IncludeInWeeklyAllowance {
			t.Fatalf("expected Transport & Fuel excluded after bulk update")
		}
	}

	// Empty slice excludes all categories dynamically
	resp, raw = doJSON(t, user, "PATCH", fmt.Sprintf("%s/api/v1/ledgers/%s", base, lid), map[string]any{
		"weekly_category_ids": []uuid.UUID{},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch ledger empty weekly_category_ids failed (%d): %s", resp.StatusCode, raw)
	}
	sum = getSummary()
	if sum.WeeklySpentMinor != 0 || sum.WeeklyExcludedSpentMinor != 100500000 {
		t.Fatalf("expected weekly spent=0 excluded=100500000 for empty selection, got spent=%d excluded=%d", sum.WeeklySpentMinor, sum.WeeklyExcludedSpentMinor)
	}

	// 6. Creating a new custom expense category with include_in_weekly_allowance=false persists false
	resp, raw = doJSON(t, user, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/accounts", base, lid), map[string]any{
		"name":                        "Rent & Mortgage",
		"account_type":                "expense",
		"subtype":                     "category",
		"currency":                    "IDR",
		"monthly_budget_minor":        300000000,
		"include_in_weekly_allowance": false,
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create custom expense category failed (%d): %s", resp.StatusCode, raw)
	}
	var created ledger.Account
	_ = json.Unmarshal(raw, &created)
	if created.IncludeInWeeklyAllowance {
		t.Fatalf("expected custom expense category to persist include_in_weekly_allowance=false, got %+v", created)
	}
}

