package httpapi_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/GetCart-Commerce/GetFinance/backend/internal/agent"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

func TestConnectionsAgentAndStrictSchedulerAccessBoundary(t *testing.T) {
	env := setupTestServer(t)
	base := env.ts.URL

	alice := newClient(t)
	bob := newClient(t)

	// Register Alice and Bob
	resp, raw := doJSON(t, alice, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "alice-agent@example.com", "name": "Alice", "password": "strongpassword123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("alice register failed (%d): %s", resp.StatusCode, raw)
	}
	var aliceReg struct {
		Ledgers []ledger.Ledger `json:"ledgers"`
	}
	_ = json.Unmarshal(raw, &aliceReg)
	aliceLID := aliceReg.Ledgers[0].ID

	resp, _ = doJSON(t, bob, "POST", base+"/api/v1/auth/register", map[string]string{
		"email": "bob-agent@example.com", "name": "Bob", "password": "strongpassword123",
	}, nil)
	if resp.StatusCode != 201 {
		t.Fatalf("bob register failed")
	}

	// 1. Same-host Origin header is permitted by csrfCheck even when different port than AppURL, cross-origin is rejected
	hostHeader := strings.TrimPrefix(base, "http://")
	resp, raw = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/connectors/catalog", base, aliceLID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("catalog failed (%d): %s", resp.StatusCode, raw)
	}
	var catResp struct {
		Providers []connectors.ProviderMeta `json:"providers"`
	}
	_ = json.Unmarshal(raw, &catResp)
	if len(catResp.Providers) < 3 || catResp.Providers[0].ID != "gmail" || catResp.Providers[0].Status != "active" {
		t.Fatalf("unexpected catalog: %+v", catResp.Providers)
	}

	// Cross-site Origin must be rejected
	resp, _ = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/connections", base, aliceLID), map[string]any{
		"provider": "gmail", "auth_type": "app_password",
		"credentials": map[string]string{"email": "a@gmail.com", "app_password": "1234 5678 1234 5678"},
	}, map[string]string{"Origin": "https://evil.example.com"})
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d", resp.StatusCode)
	}

	// Same-host Origin succeeds
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/connections", base, aliceLID), map[string]any{
		"provider": "gmail", "auth_type": "app_password",
		"credentials": map[string]string{"email": "alice@gmail.com", "app_password": "1234 5678 1234 5678"},
	}, map[string]string{"Origin": "http://" + hostHeader})
	if resp.StatusCode != 201 {
		t.Fatalf("expected 201 creating connection (%d): %s", resp.StatusCode, raw)
	}
	var createdConn struct {
		Connection connectors.Connection `json:"connection"`
	}
	_ = json.Unmarshal(raw, &createdConn)
	if strings.Contains(string(raw), "1234 5678") {
		t.Fatalf("API response must never contain plaintext credentials")
	}

	// Bob cannot read Alice's connections
	resp, _ = doJSON(t, bob, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/connections", base, aliceLID), nil, nil)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for Bob reading Alice connections, got %d", resp.StatusCode)
	}

	// 2. Configure stub OpenAI server for Alice and run Agent Chat (stages entry + creates AI schedule)
	var llmStep atomic.Int32
	stubLLM := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := llmStep.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if n == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"finish_reason": "tool_calls",
					"message": map[string]any{
						"role": "assistant",
						"tool_calls": []map[string]any{
							{
								"id":   "tc1",
								"type": "function",
								"function": map[string]any{
									"name":      "stage_transactions",
									"arguments": `{"transactions":[{"tx_date":"2026-12-16","ux_action":"spend","amount_idr":75000,"from_account":"Bank Checking","to_account":"Food & Dining","merchant":"Ramen Ya","idempotency_key":"gmail:uid-777"}]}`,
								},
							},
							{
								"id":   "tc2",
								"type": "function",
								"function": map[string]any{
									"name":      "create_schedule",
									"arguments": `{"name":"Daily Gmail Sync","cron_expr":"0 8 * * *","timezone":"Asia/Jakarta","prompt_template":"Scrape {{prev_run_at}} to {{current_time}}","mode":"review_queue"}`,
								},
							},
						},
					},
				}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{
				"finish_reason": "stop",
				"message": map[string]any{
					"role":    "assistant",
					"content": "Staged Ramen Ya (Rp 75,000) and created the Daily Gmail Sync schedule.",
				},
			}},
		})
	}))
	defer stubLLM.Close()

	resp, raw = doJSON(t, alice, "PUT", base+"/api/v1/ai/config", map[string]string{
		"provider": "openai",
		"model":    "gpt-4o-mini",
		"base_url": stubLLM.URL + "/v1",
		"api_key":  "sk-test",
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("save AI config failed (%d): %s", resp.StatusCode, raw)
	}

	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/agent/chat", base, aliceLID), map[string]any{
		"message": "Stage Ramen Ya and create a daily schedule",
		"mode":    "review_queue",
	}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("agent chat failed (%d): %s", resp.StatusCode, raw)
	}
	var chatOut agent.ChatResponse
	_ = json.Unmarshal(raw, &chatOut)
	if chatOut.EntriesStaged != 1 || len(chatOut.ToolSteps) != 2 {
		t.Fatalf("unexpected chat output: %+v", chatOut)
	}

	// Approve staged transaction via HTTP endpoint
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/agent/staged/approve-all", base, aliceLID), map[string]any{}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("approve-all failed (%d): %s", resp.StatusCode, raw)
	}
	var appRes struct {
		ApprovedCount int `json:"approved_count"`
	}
	_ = json.Unmarshal(raw, &appRes)
	if appRes.ApprovedCount != 1 {
		t.Fatalf("expected 1 approved entry, got %d", appRes.ApprovedCount)
	}

	// 3. STRICT Scheduler Access Boundary tests
	// Human POST /schedules and PATCH /schedules/{id} MUST return 404 or 405
	resp, _ = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules", base, aliceLID), map[string]any{
		"name": "Bypass", "cron_expr": "0 * * * *", "prompt_template": "hi",
	}, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404/405 for human POST /schedules, got %d", resp.StatusCode)
	}

	// Human GET /schedules works
	resp, raw = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules", base, aliceLID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("GET /schedules failed (%d): %s", resp.StatusCode, raw)
	}
	var schedList struct {
		Schedules []scheduler.Schedule `json:"schedules"`
	}
	_ = json.Unmarshal(raw, &schedList)
	if len(schedList.Schedules) != 1 {
		t.Fatalf("expected 1 AI-created schedule, got %d", len(schedList.Schedules))
	}
	schedID := schedList.Schedules[0].ID

	// Human PATCH /schedules/{id} and POST /schedules/{id}/resume MUST return 404 or 405
	resp, _ = doJSON(t, alice, "PATCH", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules/%s", base, aliceLID, schedID), map[string]any{"name": "Hack"}, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404/405 for human PATCH /schedules/{id}, got %d", resp.StatusCode)
	}
	resp, _ = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules/%s/resume", base, aliceLID, schedID), map[string]any{}, nil)
	if resp.StatusCode != http.StatusMethodNotAllowed && resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404/405 for human POST /schedules/{id}/resume, got %d", resp.StatusCode)
	}

	// Human GET /schedules/{id}/runs, POST /schedules/{id}/stop, and DELETE /schedules/{id} MUST work
	resp, _ = doJSON(t, alice, "GET", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules/%s/runs", base, aliceLID, schedID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 GET /runs, got %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, alice, "POST", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules/%s/stop", base, aliceLID, schedID), map[string]any{}, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 POST /stop, got %d: %s", resp.StatusCode, raw)
	}
	var stopped struct {
		Schedule scheduler.Schedule `json:"schedule"`
	}
	_ = json.Unmarshal(raw, &stopped)
	if stopped.Schedule.Status != "paused" {
		t.Fatalf("expected paused status after stop, got %s", stopped.Schedule.Status)
	}

	resp, _ = doJSON(t, alice, "DELETE", fmt.Sprintf("%s/api/v1/ledgers/%s/schedules/%s", base, aliceLID, schedID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 DELETE /schedules/{id}, got %d", resp.StatusCode)
	}

	// Clean up connection
	resp, _ = doJSON(t, alice, "DELETE", fmt.Sprintf("%s/api/v1/ledgers/%s/connections/%s", base, aliceLID, createdConn.Connection.ID), nil, nil)
	if resp.StatusCode != 200 {
		t.Fatalf("expected 200 DELETE /connections/{id}, got %d", resp.StatusCode)
	}
}
