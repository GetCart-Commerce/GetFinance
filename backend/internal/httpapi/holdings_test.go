package httpapi_test

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
)

func TestHoldingsInstrumentsAndRevalue(t *testing.T) {
	env := setupTestServer(t)
	base := env.ts.URL
	c := newClient(t)
	resp, raw := doJSON(t, c, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "holder@example.com", "name": "Holder", "password": "strongpassword123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("register failed (%d): %s", resp.StatusCode, raw)
	}
	var reg struct {
		Ledgers []ledger.Ledger `json:"ledgers"`
	}
	_ = json.Unmarshal(raw, &reg)
	lid := reg.Ledgers[0].ID
	api := fmt.Sprintf("%s/api/v1/ledgers/%s", base, lid)
	today := time.Now().Format("2006-01-02")

	listAccts := func() []ledger.Account {
		_, raw := doJSON(t, c, "GET", api+"/accounts", nil, nil)
		var r struct {
			Accounts []ledger.Account `json:"accounts"`
		}
		_ = json.Unmarshal(raw, &r)
		return r.Accounts
	}
	holdings := func() []ledger.Holding {
		_, raw := doJSON(t, c, "GET", api+"/holdings", nil, nil)
		var r struct {
			Holdings []ledger.Holding `json:"holdings"`
		}
		_ = json.Unmarshal(raw, &r)
		return r.Holdings
	}
	netWorth := func() int64 {
		_, raw := doJSON(t, c, "GET", api+"/summary", nil, nil)
		var s struct {
			NetWorth int64 `json:"net_worth_minor"`
			Expense  int64 `json:"monthly_expense_minor"`
			Income   int64 `json:"monthly_income_minor"`
		}
		_ = json.Unmarshal(raw, &s)
		return s.NetWorth
	}

	// Catalog contains lots, gr and BTC with 8 decimals
	_, raw = doJSON(t, c, "GET", api+"/instruments", nil, nil)
	var cat struct {
		Instruments []ledger.Instrument `json:"instruments"`
	}
	_ = json.Unmarshal(raw, &cat)
	find := func(code string) *ledger.Instrument {
		for i := range cat.Instruments {
			if cat.Instruments[i].Code == code {
				return &cat.Instruments[i]
			}
		}
		return nil
	}
	if i := find("BBCA"); i == nil || i.UnitLabel != "lot" || i.Decimals != 0 {
		t.Fatalf("BBCA should be lot with 0 decimals: %+v", i)
	}
	if i := find("BTC"); i == nil || i.Decimals != 8 {
		t.Fatalf("BTC should have 8 decimals: %+v", i)
	}
	if i := find("GOLD"); i == nil || i.UnitLabel != "gr" {
		t.Fatalf("GOLD should be gr: %+v", i)
	}

	// Custom instrument validation
	resp, _ = doJSON(t, c, "POST", api+"/instruments", map[string]any{"code": "bad code", "kind": "crypto", "decimals": 8}, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("invalid instrument code must be rejected, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, c, "POST", api+"/instruments", map[string]any{"code": "ORI024", "name": "ORI024 bond", "kind": "bond", "unit_label": "Rp", "decimals": 2}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("custom instrument should save, got %d", resp.StatusCode)
	}

	// Create holding accounts
	mk := func(name, sub, cur string) {
		resp, raw := doJSON(t, c, "POST", api+"/accounts", map[string]any{"name": name, "account_type": "asset", "subtype": sub, "currency": cur}, nil)
		if resp.StatusCode != 201 {
			t.Fatalf("create %s failed (%d): %s", name, resp.StatusCode, raw)
		}
	}
	mk("BBCA", "stocks", "BBCA")
	mk("Bitcoin", "crypto", "BTC")
	accts := listAccts()
	bbca, btc := findAcctID(accts, "BBCA"), findAcctID(accts, "Bitcoin")
	checking := findAcctID(accts, "Bank Checking")
	opening := findAcctID(accts, "Opening Balance / Valuation")
	if opening.String() == "00000000-0000-0000-0000-000000000000" {
		t.Skip("no opening balance account in starter set")
	}
	// Fund checking with Rp 10,000,000 then buy 11 lot BBCA for Rp 6,270,000 and 0.0020538 BTC for Rp 1,624,497.93
	resp, raw = doJSON(t, c, "POST", api+"/entries", map[string]any{"tx_date": today, "ux_action": "sync", "amount_minor": 1000000000, "currency": "IDR", "from_account_id": opening, "to_account_id": checking, "merchant": "Opening"}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("opening failed: %s", raw)
	}
	before := netWorth()
	buy := func(key string, to any, cur string, qty int64, rpMinor int64, label string) {
		resp, raw := doJSON(t, c, "POST", api+"/entries", map[string]any{
			"tx_date": today, "ux_action": "move", "merchant": label, "idempotency_key": key,
			"lines": []map[string]any{
				{"account_id": to, "amount_minor": qty, "currency": cur, "fx_rate_micros": 1000000, "base_amount_minor": rpMinor},
				{"account_id": checking, "amount_minor": -rpMinor, "currency": "IDR", "fx_rate_micros": 1000000, "base_amount_minor": -rpMinor},
			},
		}, nil)
		if resp.StatusCode != 201 {
			t.Fatalf("buy %s failed (%d): %s", label, resp.StatusCode, raw)
		}
	}
	buy("h-bbca", bbca, "BBCA", 11, 627000000, "Buy BBCA")
	buy("h-btc", btc, "BTC", 205380, 162449793, "Buy BTC")
	buy("h-btc", btc, "BTC", 205380, 162449793, "Buy BTC") // idempotent retry
	if nw := netWorth(); nw != before {
		t.Fatalf("buying assets at cost must not change net worth: before %d after %d", before, nw)
	}
	hs := holdings()
	seen := map[string]bool{}
	for _, h := range hs {
		seen[h.Code] = true
	}
	if !seen["BBCA"] || !seen["BTC"] {
		t.Fatalf("expected BBCA and BTC holdings, got %+v", hs)
	}
	for _, h := range hs {
		switch h.Code {
		case "BBCA":
			if h.Quantity != "11" || h.UnitLabel != "lot" || h.BookValueMinor != 627000000 {
				t.Fatalf("bad BBCA holding: %+v", h)
			}
		case "BTC":
			if h.Quantity != "0.00205380" || h.BookValueMinor != 162449793 {
				t.Fatalf("bad BTC holding (idempotency or decimals): %+v", h)
			}
		}
	}

	// Price up: BBCA Rp 600,000 per lot => 11 lot = Rp 6,600,000 (+330,000 unrealized)
	resp, raw = doJSON(t, c, "POST", api+"/prices", map[string]any{"code": "BBCA", "price_micros": 600000000000, "date": today}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("set price failed (%d): %s", resp.StatusCode, raw)
	}
	if nw := netWorth(); nw != before+33000000 {
		t.Fatalf("net worth should rise by 33,000,000 minor, got delta %d", nw-before)
	}
	// Price down: Rp 500,000 => 5,500,000 (-1,100,000 from cost)
	doJSON(t, c, "POST", api+"/prices", map[string]any{"code": "BBCA", "price_micros": 500000000000, "date": today}, nil)
	if nw := netWorth(); nw != before+(550000000-627000000) {
		t.Fatalf("net worth should reflect the lower price, delta %d", nw-before)
	}
	// Re-posting the same price is a no-op
	nw1 := netWorth()
	doJSON(t, c, "POST", api+"/prices", map[string]any{"code": "BBCA", "price_micros": 500000000000, "date": today}, nil)
	if nw2 := netWorth(); nw2 != nw1 {
		t.Fatalf("same price must not change net worth again")
	}

	// Revaluation must never appear in income or expense
	_, raw = doJSON(t, c, "GET", api+"/summary", nil, nil)
	var s struct {
		Expense int64 `json:"monthly_expense_minor"`
		Income  int64 `json:"monthly_income_minor"`
	}
	_ = json.Unmarshal(raw, &s)
	if s.Expense != 0 || s.Income != 0 {
		t.Fatalf("unrealized gain/loss leaked into P&L: income %d expense %d", s.Income, s.Expense)
	}

	// Archive refuses non-zero balance
	resp, _ = doJSON(t, c, "POST", fmt.Sprintf("%s/accounts/%s/archive", api, bbca), nil, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("archiving a funded account must fail, got %d", resp.StatusCode)
	}

	// Update account metadata (rename)
	resp, raw = doJSON(t, c, "PATCH", fmt.Sprintf("%s/accounts/%s", api, bbca), map[string]any{"name": "BBCA IDX"}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("update account failed (%d): %s", resp.StatusCode, raw)
	}

	// Reconcile holding directly from 11 lots to 15 lots (at Rp 500,000/lot => Rp 7,500,000)
	resp, raw = doJSON(t, c, "POST", fmt.Sprintf("%s/accounts/%s/reconcile", api, bbca), map[string]any{"target_minor": 15, "date": today, "note": "Counted 15 lots"}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("reconcile holding failed (%d): %s", resp.StatusCode, raw)
	}
	for _, h := range holdings() {
		if h.Code == "BBCA" {
			if h.Quantity != "15" || h.BookValueMinor != 750000000 || h.Name != "BBCA IDX" {
				t.Fatalf("unexpected BBCA after reconcile: %+v", h)
			}
		}
	}

	// Reconcile to 0 and archive succeeds
	resp, raw = doJSON(t, c, "POST", fmt.Sprintf("%s/accounts/%s/reconcile", api, bbca), map[string]any{"target_minor": 0, "date": today}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("reconcile to 0 failed (%d): %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, c, "POST", fmt.Sprintf("%s/accounts/%s/archive", api, bbca), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("archive after zeroing failed (%d): %s", resp.StatusCode, raw)
	}

	// Entry edit and delete
	nwBeforeEntry := netWorth()
	var expID string
	_, raw = doJSON(t, c, "GET", api+"/accounts", nil, nil)
	var acctsResp struct {
		Accounts []struct {
			ID          string `json:"id"`
			AccountType string `json:"account_type"`
		} `json:"accounts"`
	}
	_ = json.Unmarshal(raw, &acctsResp)
	for _, a := range acctsResp.Accounts {
		if a.AccountType == "expense" {
			expID = a.ID
			break
		}
	}
	resp, raw = doJSON(t, c, "POST", api+"/entries", map[string]any{
		"tx_date":         today,
		"ux_action":       "spend",
		"amount_minor":    5000000,
		"from_account_id": checking,
		"to_account_id":   expID,
		"merchant":        "Coffee",
		"description":     "Latte",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create spend failed (%d): %s", resp.StatusCode, raw)
	}
	var createdEntry struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &createdEntry)
	if nw := netWorth(); nw != nwBeforeEntry-5000000 {
		t.Fatalf("net worth after spend: got %d want %d", nw, nwBeforeEntry-5000000)
	}
	resp, raw = doJSON(t, c, "PATCH", fmt.Sprintf("%s/entries/%s", api, createdEntry.ID), map[string]any{
		"merchant":     "Coffee Shop",
		"amount_minor": 7500000,
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("patch entry failed (%d): %s", resp.StatusCode, raw)
	}
	if nw := netWorth(); nw != nwBeforeEntry-7500000 {
		t.Fatalf("net worth after patch: got %d want %d", nw, nwBeforeEntry-7500000)
	}
	resp, raw = doJSON(t, c, "DELETE", fmt.Sprintf("%s/entries/%s", api, createdEntry.ID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("delete entry failed (%d): %s", resp.StatusCode, raw)
	}
	if nw := netWorth(); nw != nwBeforeEntry {
		t.Fatalf("net worth after delete: got %d want %d", nw, nwBeforeEntry)
	}

	// Account drill-down filter on GET /entries?account_id=...
	resp, raw = doJSON(t, c, "GET", fmt.Sprintf("%s/entries?account_id=%s", api, btc), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("list entries by account_id failed (%d): %s", resp.StatusCode, raw)
	}
	var filteredEntries struct {
		Entries []ledger.JournalEntry `json:"entries"`
	}
	_ = json.Unmarshal(raw, &filteredEntries)
	if len(filteredEntries.Entries) == 0 {
		t.Fatalf("expected at least 1 entry for BTC account")
	}
	for _, e := range filteredEntries.Entries {
		foundBTC := false
		for _, l := range e.Lines {
			if l.AccountID == btc {
				foundBTC = true
				break
			}
		}
		if !foundBTC {
			t.Fatalf("entry %s does not include BTC account %s", e.ID, btc)
		}
	}
	resp, _ = doJSON(t, c, "GET", fmt.Sprintf("%s/entries?account_id=not-a-uuid", api), nil, nil)
	if resp.StatusCode != 400 {
		t.Fatalf("expected 400 for invalid account_id, got %d", resp.StatusCode)
	}

	// Goal Create / Edit / Delete
	resp, raw = doJSON(t, c, "POST", api+"/goals", map[string]any{
		"name":               "Japan Trip",
		"bucket_kind":        "custom",
		"target_minor":       3000000000,
		"target_date":        "2027-06-01",
		"expected_yield_bps": 450,
		"risk_tier":          "low",
		"vehicle_note":       "RDPU / High-yield savings",
		"linked_account_ids": []string{checking.String()},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("create goal failed (%d): %s", resp.StatusCode, raw)
	}
	var createdGoal struct {
		ID         string  `json:"id"`
		Name       string  `json:"name"`
		TargetDate *string `json:"target_date"`
	}
	_ = json.Unmarshal(raw, &createdGoal)
	if createdGoal.ID == "" || createdGoal.Name != "Japan Trip" || createdGoal.TargetDate == nil || *createdGoal.TargetDate != "2027-06-01" {
		t.Fatalf("unexpected created goal: %s", raw)
	}

	// Update goal
	resp, raw = doJSON(t, c, "POST", api+"/goals", map[string]any{
		"id":                 createdGoal.ID,
		"name":               "Japan Autumn Trip",
		"bucket_kind":        "custom",
		"target_minor":       3500000000,
		"target_date":        "2027-11-01",
		"expected_yield_bps": 500,
		"risk_tier":          "low",
		"vehicle_note":       "RDPU",
		"linked_account_ids": []string{checking.String()},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("update goal failed (%d): %s", resp.StatusCode, raw)
	}

	// Delete goal
	resp, raw = doJSON(t, c, "DELETE", fmt.Sprintf("%s/goals/%s", api, createdGoal.ID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("delete goal failed (%d): %s", resp.StatusCode, raw)
	}
	// Second delete should return 404
	resp, _ = doJSON(t, c, "DELETE", fmt.Sprintf("%s/goals/%s", api, createdGoal.ID), nil, nil)
	if resp.StatusCode != 404 {
		t.Fatalf("expected 404 on deleting already-deleted goal, got %d", resp.StatusCode)
	}

	// Reorder accounts: put BTC holding first, then checking
	resp, raw = doJSON(t, c, "PUT", api+"/accounts/order", map[string]any{
		"account_ids": []string{btc.String(), checking.String()},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("reorder accounts failed (%d): %s", resp.StatusCode, raw)
	}
	_, raw = doJSON(t, c, "GET", api+"/accounts", nil, nil)
	var orderedAccts struct {
		Accounts []struct {
			ID        string `json:"id"`
			SortOrder int    `json:"sort_order"`
		} `json:"accounts"`
	}
	_ = json.Unmarshal(raw, &orderedAccts)
	if len(orderedAccts.Accounts) < 2 || orderedAccts.Accounts[0].ID != btc.String() || orderedAccts.Accounts[1].ID != checking.String() {
		t.Fatalf("expected custom order [btc, checking], got %+v", orderedAccts.Accounts[:min(3, len(orderedAccts.Accounts))])
	}

	// Goal-tagged transaction flow: create goal -> record move with goal_id -> verify funded_minor -> filter by goal_id -> clear goal_id via PATCH
	resp, raw = doJSON(t, c, "POST", api+"/goals", map[string]any{
		"name":               "Laptop Fund",
		"bucket_kind":        "custom",
		"target_minor":       2000000000,
		"expected_yield_bps": 0,
		"risk_tier":          "low",
		"vehicle_note":       "Savings",
		"linked_account_ids": []string{},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("create laptop goal failed (%d): %s", resp.StatusCode, raw)
	}
	var laptopGoal struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(raw, &laptopGoal)

	var dstAsset string
	for _, a := range acctsResp.Accounts {
		if a.AccountType == "asset" && a.ID != checking.String() {
			dstAsset = a.ID
			break
		}
	}
	resp, raw = doJSON(t, c, "POST", api+"/entries", map[string]any{
		"tx_date":         today,
		"ux_action":       "move",
		"amount_minor":    250000000,
		"from_account_id": checking,
		"to_account_id":   dstAsset,
		"merchant":        "Laptop Allocation",
		"description":     "Set aside Rp 2.5M",
		"goal_id":         laptopGoal.ID,
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("create goal-tagged entry failed (%d): %s", resp.StatusCode, raw)
	}
	var taggedEntry struct {
		ID       string `json:"id"`
		GoalID   string `json:"goal_id"`
		GoalName string `json:"goal_name"`
	}
	_ = json.Unmarshal(raw, &taggedEntry)
	if taggedEntry.GoalID != laptopGoal.ID || taggedEntry.GoalName != "Laptop Fund" {
		t.Fatalf("unexpected goal fields on created entry: %s", raw)
	}

	// Verify goal funded_minor reflects Rp 2.5M and tagged_entries_count == 1
	_, raw = doJSON(t, c, "GET", api+"/goals", nil, nil)
	var goalsOv struct {
		Goals []struct {
			ID                 string `json:"id"`
			FundedMinor        int64  `json:"funded_minor"`
			TaggedEntriesCount int    `json:"tagged_entries_count"`
		} `json:"goals"`
	}
	_ = json.Unmarshal(raw, &goalsOv)
	foundGoal := false
	for _, g := range goalsOv.Goals {
		if g.ID == laptopGoal.ID {
			foundGoal = true
			if g.FundedMinor != 250000000 || g.TaggedEntriesCount != 1 {
				t.Fatalf("expected funded=250000000 count=1, got %+v", g)
			}
		}
	}
	if !foundGoal {
		t.Fatalf("laptop goal not found in overview")
	}

	// Verify GET /entries?goal_id=... returns the tagged entry
	_, raw = doJSON(t, c, "GET", fmt.Sprintf("%s/entries?goal_id=%s", api, laptopGoal.ID), nil, nil)
	var goalEntries struct {
		Entries []struct {
			ID string `json:"id"`
		} `json:"entries"`
	}
	_ = json.Unmarshal(raw, &goalEntries)
	if len(goalEntries.Entries) != 1 || goalEntries.Entries[0].ID != taggedEntry.ID {
		t.Fatalf("expected 1 entry for goal_id, got %s", raw)
	}

	// Clear goal_id via PATCH and confirm funded_minor returns to 0
	resp, raw = doJSON(t, c, "PATCH", fmt.Sprintf("%s/entries/%s", api, taggedEntry.ID), map[string]any{
		"goal_id": "",
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("clear goal_id via patch failed (%d): %s", resp.StatusCode, raw)
	}
	_, raw = doJSON(t, c, "GET", api+"/goals", nil, nil)
	_ = json.Unmarshal(raw, &goalsOv)
	for _, g := range goalsOv.Goals {
		if g.ID == laptopGoal.ID && (g.FundedMinor != 0 || g.TaggedEntriesCount != 0) {
			t.Fatalf("expected funded=0 count=0 after clearing goal_id, got %+v", g)
		}
	}

	// Link dstAsset to laptopGoal and confirm GET /entries?goal_id=... now includes dstAsset's untagged transaction
	resp, raw = doJSON(t, c, "POST", api+"/goals", map[string]any{
		"id":                 laptopGoal.ID,
		"name":               "Laptop Fund",
		"bucket_kind":        "custom",
		"target_minor":       2000000000,
		"expected_yield_bps": 0,
		"risk_tier":          "low",
		"vehicle_note":       "Savings",
		"linked_account_ids": []string{dstAsset},
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("link dstAsset to goal failed (%d): %s", resp.StatusCode, raw)
	}
	_, raw = doJSON(t, c, "GET", fmt.Sprintf("%s/entries?goal_id=%s", api, laptopGoal.ID), nil, nil)
	_ = json.Unmarshal(raw, &goalEntries)
	foundLinkedEntry := false
	for _, e := range goalEntries.Entries {
		if e.ID == taggedEntry.ID {
			foundLinkedEntry = true
		}
	}
	if !foundLinkedEntry {
		t.Fatalf("expected linked account entry %s in GET /entries?goal_id=..., got %s", taggedEntry.ID, raw)
	}
}



