package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/advisor"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/auth"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/importer"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
)

type ProviderConfig struct {
	Provider  string `json:"provider"` // openai | gemini | anthropic | ollama
	BaseURL   string `json:"base_url"`
	Model     string `json:"model"`
	HasAPIKey bool   `json:"has_api_key"`
}

type SaveConfigInput struct {
	Provider string `json:"provider"`
	BaseURL  string `json:"base_url"`
	Model    string `json:"model"`
	APIKey   string `json:"api_key"`
}

type NaturalEntryDraft struct {
	UXAction      string `json:"ux_action"`
	AmountMinor   int64  `json:"amount_minor"`
	Currency      string `json:"currency"`
	Merchant      string `json:"merchant"`
	Description   string `json:"description"`
	CategoryHint  string `json:"category_hint"`
	AccountHint   string `json:"account_hint"`
	TxDate        string `json:"tx_date"`
	UsedAI        bool   `json:"used_ai"`
}

type Service struct {
	pool       *pgxpool.Pool
	authSvc    *auth.Service
	ledgerSvc  *ledger.Service
	advisorSvc *advisor.Service
	httpClient *http.Client
}

func NewService(pool *pgxpool.Pool, authSvc *auth.Service, ledgerSvc *ledger.Service, advisorSvc *advisor.Service) *Service {
	return &Service{
		pool:       pool,
		authSvc:    authSvc,
		ledgerSvc:  ledgerSvc,
		advisorSvc: advisorSvc,
		httpClient: &http.Client{Timeout: 25 * time.Second},
	}
}

func (s *Service) SetHTTPClient(c *http.Client) {
	if c != nil {
		s.httpClient = c
	}
}

func (s *Service) GetConfig(ctx context.Context, userID uuid.UUID) (*ProviderConfig, error) {
	var cfg ProviderConfig
	var enc []byte
	err := s.pool.QueryRow(ctx, `
		SELECT provider, base_url, model, encrypted_api_key
		FROM ai_provider_configs WHERE user_id = $1
	`, userID).Scan(&cfg.Provider, &cfg.BaseURL, &cfg.Model, &enc)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cfg.HasAPIKey = len(enc) > 0
	return &cfg, nil
}

func (s *Service) SaveConfig(ctx context.Context, userID uuid.UUID, in SaveConfigInput) (ProviderConfig, error) {
	p := strings.ToLower(strings.TrimSpace(in.Provider))
	if p != "openai" && p != "gemini" && p != "anthropic" && p != "ollama" {
		return ProviderConfig{}, errors.New("provider must be openai, gemini, anthropic, or ollama")
	}
	model := strings.TrimSpace(in.Model)
	if model == "" {
		switch p {
		case "openai":
			model = "gpt-4o-mini"
		case "gemini":
			model = "gemini-2.5-flash"
		case "anthropic":
			model = "claude-3-5-haiku-latest"
		case "ollama":
			model = "llama3.2"
		}
	}

	var enc []byte
	var err error
	if strings.TrimSpace(in.APIKey) != "" {
		enc, err = s.authSvc.EncryptSecret(strings.TrimSpace(in.APIKey))
		if err != nil {
			return ProviderConfig{}, err
		}
	} else {
		// Keep existing encrypted key if user is only updating model/base_url
		_ = s.pool.QueryRow(ctx, `SELECT encrypted_api_key FROM ai_provider_configs WHERE user_id = $1`, userID).Scan(&enc)
	}

	_, err = s.pool.Exec(ctx, `
		INSERT INTO ai_provider_configs (user_id, provider, base_url, model, encrypted_api_key, updated_at)
		VALUES ($1, $2, $3, $4, $5, NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			provider = EXCLUDED.provider,
			base_url = EXCLUDED.base_url,
			model = EXCLUDED.model,
			encrypted_api_key = EXCLUDED.encrypted_api_key,
			updated_at = NOW()
	`, userID, p, strings.TrimSpace(in.BaseURL), model, enc)
	if err != nil {
		return ProviderConfig{}, err
	}
	return ProviderConfig{Provider: p, BaseURL: strings.TrimSpace(in.BaseURL), Model: model, HasAPIKey: len(enc) > 0}, nil
}

func (s *Service) DeleteConfig(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM ai_provider_configs WHERE user_id = $1`, userID)
	return err
}

func (s *Service) loadDecryptedConfig(ctx context.Context, userID uuid.UUID) (provider, baseURL, model, apiKey string, ok bool, err error) {
	var enc []byte
	err = s.pool.QueryRow(ctx, `
		SELECT provider, base_url, model, encrypted_api_key
		FROM ai_provider_configs WHERE user_id = $1
	`, userID).Scan(&provider, &baseURL, &model, &enc)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", "", "", false, nil
	}
	if err != nil {
		return "", "", "", "", false, err
	}
	if len(enc) > 0 {
		apiKey, err = s.authSvc.DecryptSecret(enc)
		if err != nil {
			return "", "", "", "", false, err
		}
	}
	return provider, baseURL, model, apiKey, true, nil
}

// CompleteText dispatches a prompt to the user's configured BYOK provider (OpenAI, Gemini, Anthropic, Ollama).
func (s *Service) CompleteText(ctx context.Context, userID uuid.UUID, systemPrompt, userPrompt string) (string, error) {
	provider, baseURL, model, apiKey, ok, err := s.loadDecryptedConfig(ctx, userID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("no BYOK AI provider configured")
	}

	switch provider {
	case "openai", "ollama":
		endpoint := strings.TrimRight(baseURL, "/")
		if endpoint == "" {
			if provider == "ollama" {
				endpoint = "http://localhost:11434/v1"
			} else {
				endpoint = "https://api.openai.com/v1"
			}
		}
		body, _ := json.Marshal(map[string]any{
			"model": model,
			"messages": []map[string]string{
				{"role": "system", "content": systemPrompt},
				{"role": "user", "content": userPrompt},
			},
			"temperature": 0.2,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+apiKey)
		}
		resp, err := s.httpClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			return "", fmt.Errorf("provider %s HTTP %d: %s", provider, resp.StatusCode, string(raw))
		}
		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
			return "", fmt.Errorf("unexpected %s response", provider)
		}
		return strings.TrimSpace(parsed.Choices[0].Message.Content), nil

	case "gemini":
		endpoint := strings.TrimRight(baseURL, "/")
		if endpoint == "" {
			endpoint = "https://generativelanguage.googleapis.com/v1beta"
		}
		url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", endpoint, model, apiKey)
		body, _ := json.Marshal(map[string]any{
			"systemInstruction": map[string]any{"parts": []map[string]string{{"text": systemPrompt}}},
			"contents":          []map[string]any{{"parts": []map[string]string{{"text": userPrompt}}}},
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.httpClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			return "", fmt.Errorf("gemini HTTP %d: %s", resp.StatusCode, string(raw))
		}
		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
			return "", errors.New("unexpected gemini response")
		}
		return strings.TrimSpace(parsed.Candidates[0].Content.Parts[0].Text), nil

	case "anthropic":
		endpoint := strings.TrimRight(baseURL, "/")
		if endpoint == "" {
			endpoint = "https://api.anthropic.com/v1"
		}
		body, _ := json.Marshal(map[string]any{
			"model":      model,
			"max_tokens": 600,
			"system":     systemPrompt,
			"messages":   []map[string]string{{"role": "user", "content": userPrompt}},
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/messages", bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("x-api-key", apiKey)
		req.Header.Set("anthropic-version", "2023-06-01")
		resp, err := s.httpClient.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			return "", fmt.Errorf("anthropic HTTP %d: %s", resp.StatusCode, string(raw))
		}
		var parsed struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Content) == 0 {
			return "", errors.New("unexpected anthropic response")
		}
		return strings.TrimSpace(parsed.Content[0].Text), nil
	default:
		return "", fmt.Errorf("unsupported provider %s", provider)
	}
}

var reNaturalAmt = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(jt|juta|m|rb|ribu|k)?\b`)

// ParseNaturalEntry parses natural text like "ramen 120k bca cc" using BYOK LLM if configured, with a fast deterministic local fallback.
func (s *Service) ParseNaturalEntry(ctx context.Context, userID uuid.UUID, text string) NaturalEntryDraft {
	draft := deterministicParseNatural(text)

	sys := `Extract a JSON object with keys: ux_action (spend|income|move|split), amount_idr (number), merchant (string), category_hint (Food & Dining|Transport & Fuel|Shopping & Retail|Bills & Utilities|Family Support & Insurance|Subscriptions & Tech|Health & Grooming|Entertainment & Misc|Salary|Side / Freelance Income), account_hint (Bank Checking|Payroll Account|Credit Card|E-Wallet|Cash). Output raw JSON only.`
	if reply, err := s.CompleteText(ctx, userID, sys, text); err == nil {
		cleaned := strings.TrimSpace(reply)
		cleaned = strings.TrimPrefix(cleaned, "```json")
		cleaned = strings.TrimPrefix(cleaned, "```")
		cleaned = strings.TrimSuffix(cleaned, "```")
		var llmOut struct {
			UXAction     string  `json:"ux_action"`
			AmountIDR    float64 `json:"amount_idr"`
			Merchant     string  `json:"merchant"`
			CategoryHint string  `json:"category_hint"`
			AccountHint  string  `json:"account_hint"`
		}
		if json.Unmarshal([]byte(strings.TrimSpace(cleaned)), &llmOut) == nil && llmOut.AmountIDR > 0 {
			draft.UXAction = llmOut.UXAction
			draft.AmountMinor = int64(math.Round(llmOut.AmountIDR * 100))
			if llmOut.Merchant != "" {
				draft.Merchant = llmOut.Merchant
			}
			if llmOut.CategoryHint != "" {
				draft.CategoryHint = llmOut.CategoryHint
			}
			if llmOut.AccountHint != "" {
				draft.AccountHint = llmOut.AccountHint
			}
			draft.UsedAI = true
		}
	}
	return draft
}

func deterministicParseNatural(text string) NaturalEntryDraft {
	low := strings.ToLower(strings.TrimSpace(text))
	draft := NaturalEntryDraft{
		UXAction:     "spend",
		Currency:     "IDR",
		Merchant:     strings.TrimSpace(text),
		Description:  strings.TrimSpace(text),
		CategoryHint: "Food & Dining",
		AccountHint:  "Bank Checking",
		TxDate:       time.Now().Format("2006-01-02"),
	}

	if strings.Contains(low, "gaji") || strings.Contains(low, "salary") || strings.Contains(low, "income") || strings.Contains(low, "terima") {
		draft.UXAction = "income"
		draft.CategoryHint = "Salary"
		draft.AccountHint = "Payroll Account"
	} else if strings.Contains(low, "transfer") || strings.Contains(low, "bayar cc") || strings.Contains(low, "invest") {
		draft.UXAction = "move"
	} else if strings.Contains(low, "split") || strings.Contains(low, "talangin") || strings.Contains(low, "pinjam") {
		draft.UXAction = "split"
		draft.CategoryHint = "Partner / Friend Splits"
	}

	if strings.Contains(low, "cc") || strings.Contains(low, "kartu kredit") {
		draft.AccountHint = "Credit Card"
	} else if strings.Contains(low, "ovo") || strings.Contains(low, "gopay") || strings.Contains(low, "octo pay") {
		draft.AccountHint = "E-Wallet"
	} else if strings.Contains(low, "cimb") || strings.Contains(low, "payroll") {
		draft.AccountHint = "Payroll Account"
	}

	if strings.Contains(low, "bensin") || strings.Contains(low, "spbu") || strings.Contains(low, "grab") || strings.Contains(low, "flazz") || strings.Contains(low, "parkir") {
		draft.CategoryHint = "Transport & Fuel"
	} else if strings.Contains(low, "shopee") || strings.Contains(low, "tokped") || strings.Contains(low, "sepatu") || strings.Contains(low, "baju") {
		draft.CategoryHint = "Shopping & Retail"
	} else if strings.Contains(low, "listrik") || strings.Contains(low, "pln") || strings.Contains(low, "pulsa") {
		draft.CategoryHint = "Bills & Utilities"
	} else if strings.Contains(low, "claude") || strings.Contains(low, "chatgpt") || strings.Contains(low, "server") || strings.Contains(low, "yt") {
		draft.CategoryHint = "Subscriptions & Tech"
	}

	if m := reNaturalAmt.FindStringSubmatch(low); len(m) >= 2 {
		numStr := strings.ReplaceAll(m[1], ",", ".")
		if val, err := strconv.ParseFloat(numStr, 64); err == nil {
			mult := 1.0
			switch strings.ToLower(m[2]) {
			case "k", "rb", "ribu":
				mult = 1_000
			case "jt", "juta", "m":
				mult = 1_000_000
			}
			draft.AmountMinor = int64(math.Round(val * mult * 100))
			merchant := strings.TrimSpace(reNaturalAmt.ReplaceAllString(text, ""))
			if merchant != "" {
				draft.Merchant = merchant
			}
		}
	}
	return draft
}

func (s *Service) AdviseOnCheck(ctx context.Context, userID uuid.UUID, check advisor.CheckResult, itemName string) (string, bool) {
	payload, _ := json.Marshal(check)
	sys := "You are a brutally honest, concise personal finance advisor. Never use flattery or em-dashes. Give a 2-sentence verdict based strictly on the provided JSON accounting metrics."
	userPrompt := fmt.Sprintf("Item: %s\nDeterministic Check JSON: %s", itemName, string(payload))
	reply, err := s.CompleteText(ctx, userID, sys, userPrompt)
	if err == nil && reply != "" {
		return reply, true
	}
	return fmt.Sprintf("%s %s", check.Headline, strings.Join(check.Reasons, " ")), false
}

// FallbackParseStatement uses the user's BYOK LLM to extract structured entries for unsupported banks, still gated by Opening + In - Out == Closing.
func (s *Service) FallbackParseStatement(ctx context.Context, userID uuid.UUID, fileName, rawText string) (importer.ParsedStatement, error) {
	sys := `Extract a bank statement into JSON: {"account":"Bank Checking","period":"YYYY-MM","currency":"IDR","opening_idr":0,"closing_idr":0,"transactions":[{"date":"YYYY-MM-DD","description":"...","credit_idr":0,"debit_idr":0}]}. Output JSON only.`
	if len(rawText) > 12000 {
		rawText = rawText[:12000]
	}
	reply, err := s.CompleteText(ctx, userID, sys, rawText)
	if err != nil {
		return importer.ParsedStatement{}, err
	}
	cleaned := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(reply), "```json"), "```"), "```"))
	var out struct {
		Account      string  `json:"account"`
		Period       string  `json:"period"`
		Currency     string  `json:"currency"`
		OpeningIDR   float64 `json:"opening_idr"`
		ClosingIDR   float64 `json:"closing_idr"`
		Transactions []struct {
			Date        string  `json:"date"`
			Description string  `json:"description"`
			CreditIDR   float64 `json:"credit_idr"`
			DebitIDR    float64 `json:"debit_idr"`
		} `json:"transactions"`
	}
	if err := json.Unmarshal([]byte(cleaned), &out); err != nil {
		return importer.ParsedStatement{}, fmt.Errorf("AI fallback returned invalid JSON: %w", err)
	}
	if out.Currency == "" {
		out.Currency = "IDR"
	}
	if out.Account == "" {
		out.Account = "Bank Checking"
	}
	openM := int64(math.Round(out.OpeningIDR * 100))
	closeM := int64(math.Round(out.ClosingIDR * 100))
	var totCR, totDB int64
	txs := make([]importer.ParsedTx, 0, len(out.Transactions))
	for i, t := range out.Transactions {
		crM := int64(math.Round(t.CreditIDR * 100))
		dbM := int64(math.Round(t.DebitIDR * 100))
		totCR += crM
		totDB += dbM
		mon := t.Date
		if len(mon) >= 7 {
			mon = mon[:7]
		}
		txs = append(txs, importer.ParsedTx{
			Date:           t.Date,
			Month:          mon,
			Account:        out.Account,
			SubAccount:     "AI Fallback",
			RawDescription: t.Description,
			Merchant:       t.Description,
			CreditMinor:    crM,
			DebitMinor:     dbM,
			Currency:       out.Currency,
			SourceFile:     fileName,
			DedupHash:      importer.ComputeDedupHash(out.Account, "AI Fallback", t.Date, crM, dbM, t.Description, i),
			UXAction:       "spend",
			CategoryHint:   "Entertainment & Misc",
		})
	}
	residual := (openM + totCR - totDB) - closeM
	if residual < 0 {
		residual = -residual
	}
	return importer.ParsedStatement{
		FileName:         fileName,
		BankFormat:       "ai_fallback",
		Account:          out.Account,
		SubAccount:       "AI Fallback",
		Period:           out.Period,
		Currency:         out.Currency,
		OpeningMinor:     openM,
		TotalCreditMinor: totCR,
		TotalDebitMinor:  totDB,
		ClosingMinor:     closeM,
		ResidualMinor:    residual,
		Transactions:     txs,
	}, nil
}

// Inbound MCP JSON-RPC 2.0 Server
type MCPRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type MCPResponse struct {
	JSONRPC string `json:"jsonrpc"`
	ID      any    `json:"id"`
	Result  any    `json:"result,omitempty"`
	Error   any    `json:"error,omitempty"`
}

func (s *Service) HandleMCP(ctx context.Context, user auth.User, apiKey *auth.APIKeyContext, req MCPRequest) MCPResponse {
	resp := MCPResponse{JSONRPC: "2.0", ID: req.ID}

	switch req.Method {
	case "initialize":
		resp.Result = map[string]any{
			"protocolVersion": "2025-03-26",
			"serverInfo":      map[string]string{"name": "getfinance-mcp", "version": "1.1.0"},
			"capabilities":    map[string]any{"tools": map[string]any{}},
		}
		return resp

	case "ping":
		resp.Result = map[string]any{}
		return resp

	case "notifications/initialized", "notifications/cancelled":
		resp.Result = map[string]any{}
		return resp

	case "tools/list":
		resp.Result = map[string]any{
			"tools": []map[string]any{
				{"name": "list_ledgers", "description": "List accessible Personal and Family ledgers for the user.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{}}},
				{"name": "list_accounts", "description": "List accounts and categories inside a ledger.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}}}},
				{"name": "get_balance_sheet", "description": "Get real-time accounts, assets, liabilities, and net worth for a ledger.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "month": map[string]any{"type": "string"}}}},
				{"name": "get_spending_summary", "description": "Get monthly income, expenses by category, and weekly allowance remaining.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "month": map[string]any{"type": "string"}}}},
				{"name": "check_affordability", "description": "Run deterministic pre-spend affordability check before buying an item.", "inputSchema": map[string]any{"type": "object", "required": []string{"amount_idr"}, "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "amount_idr": map[string]any{"type": "number"}, "item_name": map[string]any{"type": "string"}, "category_name": map[string]any{"type": "string"}}}},
				{"name": "log_expense", "description": "Record a balanced double-entry spend journal entry.", "inputSchema": map[string]any{"type": "object", "required": []string{"amount_idr", "merchant"}, "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "amount_idr": map[string]any{"type": "number"}, "merchant": map[string]any{"type": "string"}, "category_name": map[string]any{"type": "string"}, "account_name": map[string]any{"type": "string"}, "tx_date": map[string]any{"type": "string"}}}},
				{"name": "record_entry", "description": "Record any balanced journal entry (spend, income, move, split, sync) using account names.", "inputSchema": map[string]any{"type": "object", "required": []string{"ux_action", "amount_idr", "from_account_name", "to_account_name", "merchant"}, "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "ux_action": map[string]any{"type": "string", "enum": []string{"spend", "income", "move", "split", "sync"}}, "amount_idr": map[string]any{"type": "number"}, "from_account_name": map[string]any{"type": "string"}, "to_account_name": map[string]any{"type": "string"}, "merchant": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"}, "tx_date": map[string]any{"type": "string"}}}},
				{"name": "list_instruments", "description": "List supported currencies and investment instruments (fiat, crypto, gold in gr, stocks in lots, funds) with unit label and decimals.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}}}},
				{"name": "get_holdings", "description": "List assets in their real units (e.g. 11 lot BBCA, 0.0020538 BTC, 13 gr gold, USD) with latest Rp price and market value.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}}}},
				{"name": "update_price", "description": "Set the current Rp price per 1 unit (1 BTC, 1 lot, 1 gr, 1 USD) of an instrument and revalue holdings. Gains and losses are unrealized and never counted as income or expense.", "inputSchema": map[string]any{"type": "object", "required": []string{"code", "price_idr"}, "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}, "code": map[string]any{"type": "string"}, "price_idr": map[string]any{"type": "number"}, "date": map[string]any{"type": "string"}}}},
				{"name": "list_goals", "description": "List 4-bucket goals, funding status, parallel investment scenarios, and KPR stress test.", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"ledger_id": map[string]any{"type": "string"}}}},
			},
		}
		return resp

	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			resp.Error = map[string]any{"code": -32602, "message": "invalid params"}
			return resp
		}
		out, err := s.callMCPTool(ctx, user, apiKey, p.Name, p.Arguments)
		if err != nil {
			resp.Error = map[string]any{"code": -32000, "message": err.Error()}
			return resp
		}
		encoded, _ := json.Marshal(out)
		resp.Result = map[string]any{
			"content": []map[string]any{{"type": "text", "text": string(encoded)}},
			"data":    out,
		}
		return resp

	default:
		resp.Error = map[string]any{"code": -32601, "message": "method not found"}
		return resp
	}
}

func (s *Service) resolveMCPLedger(ctx context.Context, userID uuid.UUID, apiKey *auth.APIKeyContext, rawLedgerID string, requiredScope, minRole string) (uuid.UUID, error) {
	if apiKey != nil && !apiKey.HasScope(requiredScope) {
		return uuid.Nil, fmt.Errorf("api key lacks required scope: %s", requiredScope)
	}
	var lid uuid.UUID
	if rawLedgerID != "" {
		parsed, err := uuid.Parse(rawLedgerID)
		if err != nil {
			return uuid.Nil, errors.New("invalid ledger_id")
		}
		lid = parsed
	} else {
		ledgers, err := s.ledgerSvc.ListUserLedgers(ctx, userID)
		if err != nil || len(ledgers) == 0 {
			return uuid.Nil, errors.New("no ledger found for user")
		}
		lid = ledgers[0].ID
	}
	if apiKey != nil && !apiKey.AllowsLedger(lid) {
		return uuid.Nil, errors.New("api key is not permitted for this ledger")
	}
	if _, err := s.ledgerSvc.RequireRole(ctx, lid, userID, minRole); err != nil {
		return uuid.Nil, errors.New("forbidden")
	}
	return lid, nil
}

func (s *Service) callMCPTool(ctx context.Context, user auth.User, apiKey *auth.APIKeyContext, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "list_ledgers":
		if apiKey != nil && !apiKey.HasScope("read") {
			return nil, errors.New("api key lacks required scope: read")
		}
		ledgers, err := s.ledgerSvc.ListUserLedgers(ctx, user.ID)
		if err != nil {
			return nil, err
		}
		if apiKey != nil {
			filtered := make([]ledger.Ledger, 0, len(ledgers))
			for _, l := range ledgers {
				if apiKey.AllowsLedger(l.ID) {
					filtered = append(filtered, l)
				}
			}
			ledgers = filtered
		}
		return map[string]any{"ledgers": ledgers}, nil

	case "list_accounts":
		var a struct {
			LedgerID string `json:"ledger_id"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		accts, err := s.ledgerSvc.ListAccounts(ctx, lid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accounts": accts}, nil

	case "get_balance_sheet", "get_spending_summary":
		var a struct {
			LedgerID string `json:"ledger_id"`
			Month    string `json:"month"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		return s.ledgerSvc.GetSummary(ctx, lid, user.ID, a.Month)

	case "check_affordability":
		var a struct {
			LedgerID     string  `json:"ledger_id"`
			AmountIDR    float64 `json:"amount_idr"`
			ItemName     string  `json:"item_name"`
			CategoryName string  `json:"category_name"`
			Month        string  `json:"month"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.AmountIDR <= 0 {
			return nil, errors.New("amount_idr must be positive")
		}
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		var catID *uuid.UUID
		if strings.TrimSpace(a.CategoryName) != "" {
			if accts, err := s.ledgerSvc.ListAccounts(ctx, lid); err == nil {
				for _, ac := range accts {
					if ac.AccountType == "expense" && strings.EqualFold(ac.Name, strings.TrimSpace(a.CategoryName)) {
						id := ac.ID
						catID = &id
						break
					}
				}
			}
		}
		return s.advisorSvc.CheckAffordability(ctx, lid, user.ID, a.Month, advisor.CheckRequest{
			AmountMinor:       int64(math.Round(a.AmountIDR * 100)),
			CategoryAccountID: catID,
			ItemName:          a.ItemName,
		})

	case "log_expense":
		var a struct {
			LedgerID     string  `json:"ledger_id"`
			AmountIDR    float64 `json:"amount_idr"`
			Merchant     string  `json:"merchant"`
			CategoryName string  `json:"category_name"`
			AccountName  string  `json:"account_name"`
			TxDate       string  `json:"tx_date"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.AmountIDR <= 0 || strings.TrimSpace(a.Merchant) == "" {
			return nil, errors.New("amount_idr and merchant are required")
		}
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "write", "editor")
		if err != nil {
			return nil, err
		}
		accts, err := s.ledgerSvc.ListAccounts(ctx, lid)
		if err != nil {
			return nil, err
		}
		var fromID, toID uuid.UUID
		for _, ac := range accts {
			if fromID == uuid.Nil && (ac.AccountType == "asset" || ac.AccountType == "liability") && (a.AccountName == "" && ac.Name == "Bank Checking" || strings.EqualFold(ac.Name, a.AccountName)) {
				fromID = ac.ID
			}
			if toID == uuid.Nil && ac.AccountType == "expense" && (a.CategoryName == "" && ac.Name == "Food & Dining" || strings.EqualFold(ac.Name, a.CategoryName)) {
				toID = ac.ID
			}
		}
		if fromID == uuid.Nil || toID == uuid.Nil {
			return nil, errors.New("could not resolve source account or expense category")
		}
		return s.ledgerSvc.RecordAction(ctx, lid, user.ID, ledger.RecordActionInput{
			TxDate:        a.TxDate,
			UXAction:      "spend",
			AmountMinor:   int64(math.Round(a.AmountIDR * 100)),
			Currency:      "IDR",
			FromAccountID: fromID,
			ToAccountID:   toID,
			Merchant:      a.Merchant,
			Description:   a.Merchant,
			Source:        "mcp",
		})

	case "record_entry":
		var a struct {
			LedgerID        string  `json:"ledger_id"`
			UXAction        string  `json:"ux_action"`
			AmountIDR       float64 `json:"amount_idr"`
			FromAccountName string  `json:"from_account_name"`
			ToAccountName   string  `json:"to_account_name"`
			Merchant        string  `json:"merchant"`
			Description     string  `json:"description"`
			TxDate          string  `json:"tx_date"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.AmountIDR <= 0 || strings.TrimSpace(a.Merchant) == "" {
			return nil, errors.New("ux_action, amount_idr, from_account_name, to_account_name, and merchant are required")
		}
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "write", "editor")
		if err != nil {
			return nil, err
		}
		accts, err := s.ledgerSvc.ListAccounts(ctx, lid)
		if err != nil {
			return nil, err
		}
		var fromID, toID uuid.UUID
		for _, ac := range accts {
			if fromID == uuid.Nil && strings.EqualFold(ac.Name, strings.TrimSpace(a.FromAccountName)) {
				fromID = ac.ID
			}
			if toID == uuid.Nil && strings.EqualFold(ac.Name, strings.TrimSpace(a.ToAccountName)) {
				toID = ac.ID
			}
		}
		if fromID == uuid.Nil || toID == uuid.Nil {
			return nil, errors.New("could not match from_account_name or to_account_name; call list_accounts first")
		}
		desc := strings.TrimSpace(a.Description)
		if desc == "" {
			desc = a.Merchant
		}
		return s.ledgerSvc.RecordAction(ctx, lid, user.ID, ledger.RecordActionInput{
			TxDate:        a.TxDate,
			UXAction:      strings.ToLower(strings.TrimSpace(a.UXAction)),
			AmountMinor:   int64(math.Round(a.AmountIDR * 100)),
			Currency:      "IDR",
			FromAccountID: fromID,
			ToAccountID:   toID,
			Merchant:      a.Merchant,
			Description:   desc,
			Source:        "mcp",
		})

	case "list_instruments":
		var a struct {
			LedgerID string `json:"ledger_id"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		items, err := s.ledgerSvc.ListInstruments(ctx, lid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"instruments": items}, nil

	case "get_holdings":
		var a struct {
			LedgerID string `json:"ledger_id"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		items, err := s.ledgerSvc.ListHoldings(ctx, lid)
		if err != nil {
			return nil, err
		}
		return map[string]any{"holdings": items}, nil

	case "update_price":
		var a struct {
			LedgerID string  `json:"ledger_id"`
			Code     string  `json:"code"`
			PriceIDR float64 `json:"price_idr"`
			Date     string  `json:"date"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil || a.Code == "" || a.PriceIDR < 0 {
			return nil, errors.New("code and a non-negative price_idr are required")
		}
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "write", "editor")
		if err != nil {
			return nil, err
		}
		if err := s.ledgerSvc.SetPrice(ctx, lid, a.Code, int64(math.Round(a.PriceIDR*1_000_000)), a.Date, "mcp"); err != nil {
			return nil, err
		}
		posted, err := s.ledgerSvc.Revalue(ctx, lid, user.ID, a.Date)
		if err != nil {
			return nil, err
		}
		return map[string]any{"price_set": true, "revaluation_entries": len(posted)}, nil

	case "list_goals":
		var a struct {
			LedgerID string `json:"ledger_id"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		lid, err := s.resolveMCPLedger(ctx, user.ID, apiKey, a.LedgerID, "read", "viewer")
		if err != nil {
			return nil, err
		}
		return s.advisorSvc.GetGoalsOverview(ctx, lid)

	default:
		return nil, fmt.Errorf("unknown tool: %s", name)
	}
}
