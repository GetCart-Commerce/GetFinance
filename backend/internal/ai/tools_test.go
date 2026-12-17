package ai_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/leroymichael/get-finance/backend/internal/advisor"
	"github.com/leroymichael/get-finance/backend/internal/ai"
	"github.com/leroymichael/get-finance/backend/internal/auth"
	"github.com/leroymichael/get-finance/backend/internal/db"
	"github.com/leroymichael/get-finance/backend/internal/ledger"
)

func TestCompleteWithToolsOpenAIGeminiAnthropic(t *testing.T) {
	ctx := context.Background()
	adminDSN := os.Getenv("TEST_DATABASE_URL")
	if adminDSN == "" {
		adminDSN = "postgres://getfinance:getfinance@localhost:5439/getfinance_test?sslmode=disable"
	}
	adminPool, err := db.Open(ctx, adminDSN)
	if err != nil {
		t.Fatalf("connect admin postgres: %v", err)
	}
	_, _ = adminPool.Exec(ctx, `CREATE DATABASE getfinance_test_ai`)
	adminPool.Close()

	pkgDSN := strings.Replace(adminDSN, "/getfinance_test", "/getfinance_test_ai", 1)
	pool, err := db.Open(ctx, pkgDSN)
	if err != nil {
		t.Fatalf("connect ai test postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `TRUNCATE users CASCADE`); err != nil {
		t.Fatal(err)
	}

	authSvc, err := auth.NewService(pool, "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	ledgerSvc := ledger.NewService(pool)
	advisorSvc := advisor.NewService(pool, ledgerSvc)
	aiSvc := ai.NewService(pool, authSvc, ledgerSvc, advisorSvc)

	user, _, err := authSvc.RegisterUser(ctx, "ai-tools@example.com", "AI User", "strongpass123", ledgerSvc.ProvisionPersonalLedger)
	if err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/chat/completions"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{
					"finish_reason": "tool_calls",
					"message": map[string]any{
						"tool_calls": []map[string]any{{
							"id":   "oa_1",
							"type": "function",
							"function": map[string]any{
								"name":      "list_accounts",
								"arguments": `{}`,
							},
						}},
					},
				}},
			})
		case strings.Contains(r.URL.Path, ":generateContent"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"candidates": []map[string]any{{
					"finishReason": "STOP",
					"content": map[string]any{
						"parts": []map[string]any{{
							"functionCall": map[string]any{
								"name": "list_accounts",
								"args": map[string]any{},
							},
						}},
					},
				}},
			})
		case strings.HasSuffix(r.URL.Path, "/messages"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"stop_reason": "tool_use",
				"content": []map[string]any{{
					"type":  "tool_use",
					"id":    "anth_1",
					"name":  "list_accounts",
					"input": map[string]any{},
				}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	tools := []ai.ToolSpec{{
		Name:        "list_accounts",
		Description: "List accounts",
		Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
	}}
	msgs := []ai.ChatMessage{{Role: "user", Content: "List my accounts"}}

	for _, prov := range []string{"openai", "gemini", "anthropic"} {
		if _, err := aiSvc.SaveConfig(ctx, user.ID, ai.SaveConfigInput{
			Provider: prov,
			Model:    "test-model",
			BaseURL:  srv.URL,
			APIKey:   "test-key",
		}); err != nil {
			t.Fatal(err)
		}
		comp, err := aiSvc.CompleteWithTools(ctx, user.ID, "system", msgs, tools)
		if err != nil {
			t.Fatalf("%s CompleteWithTools failed: %v", prov, err)
		}
		if len(comp.ToolCalls) != 1 || comp.ToolCalls[0].Name != "list_accounts" {
			t.Fatalf("%s unexpected tool calls: %+v", prov, comp.ToolCalls)
		}
	}
}
