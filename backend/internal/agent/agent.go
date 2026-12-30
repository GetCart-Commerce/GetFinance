package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ai"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/connectors"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/ledger"
	"github.com/GetCart-Commerce/GetFinance/backend/internal/scheduler"
)

const (
	MaxSteps   = 12
	RunTimeout = 90 * time.Second
)

var ErrConversationNotFound = errors.New("conversation not found")

type Conversation struct {
	ID        uuid.UUID `json:"id"`
	LedgerID  uuid.UUID `json:"ledger_id"`
	UserID    uuid.UUID `json:"user_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type ToolStep struct {
	Step       int    `json:"step"`
	Name       string `json:"name"`
	Arguments  string `json:"arguments"`
	Result     string `json:"result,omitempty"`
	Error      string `json:"error,omitempty"`
	DurationMs int64  `json:"duration_ms"`
}

type MessageRecord struct {
	ID             uuid.UUID    `json:"id"`
	ConversationID uuid.UUID    `json:"conversation_id"`
	Role           string       `json:"role"` // user | assistant | tool
	Content        string       `json:"content"`
	ToolCalls      []ai.ToolCall `json:"tool_calls,omitempty"`
	ToolSteps      []ToolStep   `json:"tool_steps,omitempty"`
	CreatedAt      time.Time    `json:"created_at"`
}

type ChatInput struct {
	LedgerID       uuid.UUID  `json:"ledger_id"`
	UserID         uuid.UUID  `json:"user_id"`
	ConversationID *uuid.UUID `json:"conversation_id,omitempty"`
	Message        string     `json:"message"`
	Mode           string     `json:"mode"` // review_queue (default) | auto_post
}

type ChatResponse struct {
	ConversationID uuid.UUID  `json:"conversation_id"`
	Reply          string     `json:"reply"`
	ToolSteps      []ToolStep `json:"tool_steps"`
	EntriesCreated int        `json:"entries_created"`
	EntriesStaged  int        `json:"entries_staged"`
}

type Service struct {
	pool      *pgxpool.Pool
	ledgerSvc *ledger.Service
	llm       ai.ToolCaller
	connSvc   *connectors.Service
	schedSvc  *scheduler.Service
}

func NewService(
	pool *pgxpool.Pool,
	ledgerSvc *ledger.Service,
	llm ai.ToolCaller,
	connSvc *connectors.Service,
	schedSvc *scheduler.Service,
) *Service {
	return &Service{
		pool:      pool,
		ledgerSvc: ledgerSvc,
		llm:       llm,
		connSvc:   connSvc,
		schedSvc:  schedSvc,
	}
}

func (s *Service) ListConversations(ctx context.Context, userID, ledgerID uuid.UUID) ([]Conversation, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, ledger_id, user_id, title, created_at, updated_at
		FROM agent_conversations
		WHERE user_id = $1 AND ledger_id = $2
		ORDER BY updated_at DESC
		LIMIT 30
	`, userID, ledgerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Conversation, 0)
	for rows.Next() {
		var c Conversation
		if err := rows.Scan(&c.ID, &c.LedgerID, &c.UserID, &c.Title, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Service) GetConversation(ctx context.Context, userID, ledgerID, convID uuid.UUID) (Conversation, []MessageRecord, error) {
	var c Conversation
	err := s.pool.QueryRow(ctx, `
		SELECT id, ledger_id, user_id, title, created_at, updated_at
		FROM agent_conversations
		WHERE id = $1 AND user_id = $2 AND ledger_id = $3
	`, convID, userID, ledgerID).Scan(&c.ID, &c.LedgerID, &c.UserID, &c.Title, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Conversation{}, nil, ErrConversationNotFound
	}
	if err != nil {
		return Conversation{}, nil, err
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, conversation_id, role, content, tool_calls_json, tool_results_json, created_at
		FROM agent_messages
		WHERE conversation_id = $1
		ORDER BY created_at ASC
	`, convID)
	if err != nil {
		return Conversation{}, nil, err
	}
	defer rows.Close()

	msgs := make([]MessageRecord, 0)
	for rows.Next() {
		var m MessageRecord
		var tcBytes, trBytes []byte
		if err := rows.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &tcBytes, &trBytes, &m.CreatedAt); err != nil {
			return Conversation{}, nil, err
		}
		if len(tcBytes) > 0 {
			_ = json.Unmarshal(tcBytes, &m.ToolCalls)
		}
		if len(trBytes) > 0 {
			_ = json.Unmarshal(trBytes, &m.ToolSteps)
		}
		msgs = append(msgs, m)
	}
	return c, msgs, rows.Err()
}

func (s *Service) DeleteConversation(ctx context.Context, userID, ledgerID, convID uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `
		DELETE FROM agent_conversations WHERE id = $1 AND user_id = $2 AND ledger_id = $3
	`, convID, userID, ledgerID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConversationNotFound
	}
	return nil
}

// Chat executes a user message through the multi-step tool-calling loop (max 12 steps, 90s timeout).
func (s *Service) Chat(ctx context.Context, in ChatInput) (ChatResponse, error) {
	msgText := strings.TrimSpace(in.Message)
	if msgText == "" {
		return ChatResponse{}, errors.New("message is required")
	}
	mode := strings.ToLower(strings.TrimSpace(in.Mode))
	if mode == "" {
		mode = "review_queue"
	}
	if mode != "review_queue" && mode != "auto_post" {
		return ChatResponse{}, errors.New("mode must be review_queue or auto_post")
	}

	var convID uuid.UUID
	var history []ai.ChatMessage
	if in.ConversationID != nil && *in.ConversationID != uuid.Nil {
		_, prev, err := s.GetConversation(ctx, in.UserID, in.LedgerID, *in.ConversationID)
		if err != nil {
			return ChatResponse{}, err
		}
		convID = *in.ConversationID
		// Include recent turns for context (limit to last 20 messages to control tokens).
		start := 0
		if len(prev) > 20 {
			start = len(prev) - 20
		}
		for _, m := range prev[start:] {
			if m.Role == "user" || (m.Role == "assistant" && len(m.ToolCalls) == 0 && strings.TrimSpace(m.Content) != "") {
				history = append(history, ai.ChatMessage{Role: m.Role, Content: m.Content})
			}
		}
	} else {
		title := msgText
		if len(title) > 64 {
			title = title[:61] + "..."
		}
		err := s.pool.QueryRow(ctx, `
			INSERT INTO agent_conversations (ledger_id, user_id, title)
			VALUES ($1, $2, $3)
			RETURNING id
		`, in.LedgerID, in.UserID, title).Scan(&convID)
		if err != nil {
			return ChatResponse{}, err
		}
	}

	if err := s.appendDBMessage(ctx, convID, "user", msgText, nil, nil); err != nil {
		return ChatResponse{}, err
	}
	history = append(history, ai.ChatMessage{Role: "user", Content: msgText})

	runCtx, cancel := context.WithTimeout(ctx, RunTimeout)
	defer cancel()

	rc := &runContext{
		userID:         in.UserID,
		ledgerID:       in.LedgerID,
		conversationID: &convID,
		mode:           mode,
	}
	reply, steps, err := s.executeLoop(runCtx, rc, history)
	if err != nil {
		errMsg := fmt.Sprintf("Agent error: %s", err.Error())
		_ = s.appendDBMessage(ctx, convID, "assistant", errMsg, nil, steps)
		_, _ = s.pool.Exec(ctx, `UPDATE agent_conversations SET updated_at = NOW() WHERE id = $1`, convID)
		return ChatResponse{
			ConversationID: convID,
			Reply:          errMsg,
			ToolSteps:      steps,
			EntriesCreated: rc.entriesCreated,
			EntriesStaged:  rc.entriesStaged,
		}, err
	}

	_ = s.appendDBMessage(ctx, convID, "assistant", reply, nil, steps)
	_, _ = s.pool.Exec(ctx, `UPDATE agent_conversations SET updated_at = NOW() WHERE id = $1`, convID)
	return ChatResponse{
		ConversationID: convID,
		Reply:          reply,
		ToolSteps:      steps,
		EntriesCreated: rc.entriesCreated,
		EntriesStaged:  rc.entriesStaged,
	}, nil
}

// RunScheduledTask implements scheduler.AgentRunner for automated cron executions.
func (s *Service) RunScheduledTask(ctx context.Context, req scheduler.RunRequest) (scheduler.RunResult, error) {
	mode := "review_queue"
	if m, ok := req.Schedule.Config["mode"].(string); ok && (m == "review_queue" || m == "auto_post") {
		mode = m
	}

	runCtx, cancel := context.WithTimeout(ctx, RunTimeout)
	defer cancel()

	rc := &runContext{
		userID:         req.Schedule.CreatedByUserID,
		ledgerID:       req.Schedule.LedgerID,
		scheduleRunID:  &req.RunID,
		schedule:       &req.Schedule,
		allowedConnIDs: req.Schedule.AllowedConnectionIDs,
		mode:           mode,
		cursorFrom:     &req.CursorFrom,
		cursorTo:       &req.CursorTo,
	}
	msgs := []ai.ChatMessage{{Role: "user", Content: req.Prompt}}
	reply, steps, err := s.executeLoop(runCtx, rc, msgs)
	return scheduler.RunResult{
		Summary:        reply,
		ToolCallsCount: len(steps),
		EntriesCreated: rc.entriesCreated,
		EntriesStaged:  rc.entriesStaged,
		UpdatedState:   rc.updatedState,
	}, err
}

type runContext struct {
	userID         uuid.UUID
	ledgerID       uuid.UUID
	conversationID *uuid.UUID
	scheduleRunID  *uuid.UUID
	schedule       *scheduler.Schedule
	allowedConnIDs []uuid.UUID
	mode           string
	cursorFrom     *time.Time
	cursorTo       *time.Time

	entriesCreated int
	entriesStaged  int
	updatedState   map[string]any
}

func (s *Service) executeLoop(ctx context.Context, rc *runContext, msgs []ai.ChatMessage) (string, []ToolStep, error) {
	if s.llm == nil {
		return "", nil, errors.New("LLM service not initialized")
	}

	var connTools []connectors.ToolDef
	var activeConns []connectors.Connection
	if s.connSvc != nil {
		var err error
		connTools, activeConns, err = s.connSvc.ListActiveTools(ctx, rc.userID, rc.ledgerID, rc.allowedConnIDs)
		if err != nil {
			return "", nil, err
		}
	}

	sysPrompt, err := s.buildSystemPrompt(ctx, rc, activeConns)
	if err != nil {
		return "", nil, err
	}
	toolSpecs := s.buildToolSpecs(rc, connTools)

	var steps []ToolStep
	for step := 1; step <= MaxSteps; step++ {
		if err := ctx.Err(); err != nil {
			return "", steps, err
		}
		comp, err := s.llm.CompleteWithTools(ctx, rc.userID, sysPrompt, msgs, toolSpecs)
		if err != nil {
			return "", steps, err
		}
		if len(comp.ToolCalls) == 0 {
			reply := strings.TrimSpace(comp.Content)
			if reply == "" {
				reply = fmt.Sprintf("Completed in %d steps (created: %d, staged: %d).", len(steps), rc.entriesCreated, rc.entriesStaged)
			}
			return reply, steps, nil
		}

		msgs = append(msgs, ai.ChatMessage{
			Role:      "assistant",
			Content:   comp.Content,
			ToolCalls: comp.ToolCalls,
		})

		for _, tc := range comp.ToolCalls {
			started := time.Now()
			out, execErr := s.dispatchTool(ctx, rc, tc.Name, tc.Arguments)
			dur := time.Since(started).Milliseconds()

			var resultStr string
			var errStr string
			if execErr != nil {
				errStr = execErr.Error()
				b, _ := json.Marshal(map[string]string{"error": errStr})
				resultStr = string(b)
			} else {
				b, _ := json.Marshal(out)
				resultStr = string(b)
				if len(resultStr) > 48000 {
					resultStr = resultStr[:48000]
				}
			}

			steps = append(steps, ToolStep{
				Step:       step,
				Name:       tc.Name,
				Arguments:  compactJSON(tc.Arguments),
				Result:     resultStr,
				Error:      errStr,
				DurationMs: dur,
			})

			msgs = append(msgs, ai.ChatMessage{
				Role:       "tool",
				ToolCallID: tc.ID,
				ToolName:   tc.Name,
				Content:    resultStr,
			})
		}

		if step == MaxSteps-2 || step == MaxSteps-1 {
			msgs = append(msgs, ai.ChatMessage{
				Role:    "user",
				Content: fmt.Sprintf("[Step budget notice: step %d/%d completed. Stop searching or reading additional emails. Immediately call stage_transactions (or record_transaction in auto_post mode) for any transactions already extracted, then reply with a concise summary.]", step, MaxSteps),
			})
		}
	}

	if ctx.Err() == nil {
		wrapMsgs := append(msgs, ai.ChatMessage{
			Role:    "user",
			Content: fmt.Sprintf("Step limit (%d/%d) reached. Summarize cleanly what tools ran, what emails or records were found, how many transactions were staged (%d) or created (%d), and whether any remaining items need a follow-up.", MaxSteps, MaxSteps, rc.entriesStaged, rc.entriesCreated),
		})
		if comp, err := s.llm.CompleteWithTools(ctx, rc.userID, sysPrompt, wrapMsgs, nil); err == nil {
			if reply := strings.TrimSpace(comp.Content); reply != "" {
				return reply, steps, nil
			}
		}
	}

	return fmt.Sprintf("Reached maximum %d reasoning steps (created: %d, staged: %d). Ask me to continue if more items remain.", MaxSteps, rc.entriesCreated, rc.entriesStaged), steps, nil
}

func (s *Service) buildSystemPrompt(ctx context.Context, rc *runContext, activeConns []connectors.Connection) (string, error) {
	sum, err := s.ledgerSvc.GetSummary(ctx, rc.ledgerID, rc.userID, "")
	if err != nil {
		return "", err
	}
	var acctLines []string
	for _, a := range sum.Accounts {
		acctLines = append(acctLines, fmt.Sprintf("- %s (type=%s, subtype=%s, currency=%s, balance_minor=%d)", a.Name, a.AccountType, a.Subtype, a.Currency, a.BalanceMinor))
	}

	var connLines []string
	for _, c := range activeConns {
		connLines = append(connLines, fmt.Sprintf("- id=%s provider=%s auth=%s account=%s", c.ID, c.Provider, c.AuthType, c.AccountLabel))
	}
	if len(connLines) == 0 {
		connLines = append(connLines, "- (none connected yet)")
	}

	jkt, err := time.LoadLocation(scheduler.DefaultTimezone)
	if err != nil {
		jkt = time.UTC
	}
	now := time.Now().UTC()

	modeInstruction := "DEFAULT MODE is review_queue: when extracting transactions from emails or external sources, call stage_transactions so the user can review and approve them with 1 tap. Only call record_transaction directly if the user explicitly asks to auto-post immediately."
	if rc.mode == "auto_post" {
		modeInstruction = "MODE is auto_post: post extracted economic transactions directly to the ledger using record_transaction."
	}

	var schedSection string
	if rc.schedule != nil {
		stateBytes, _ := json.Marshal(rc.schedule.State)
		schedSection = fmt.Sprintf(`
SCHEDULED EXECUTION CONTEXT:
- Schedule ID: %s (%s)
- Incremental Window: %s to %s
- Persistent state_json: %s
- Use set_schedule_state if you want to save cursor metadata or counters across runs.
`, rc.schedule.ID, rc.schedule.Name, rc.cursorFrom.Format(time.RFC3339), rc.cursorTo.Format(time.RFC3339), string(stateBytes))
	}

	return fmt.Sprintf(`You are the GetFinance In-App AI Agent operating on double-entry accounting data.
Current time: %s (WIB: %s).
Active Ledger: %s (base_currency=%s, kind=%s).

ACCOUNTS IN ACTIVE LEDGER (already loaded, do not waste a step calling list_accounts unless needed):
%s

CONNECTED INTEGRATIONS SCOPED TO THIS RUN:
%s
%s
STEP-EFFICIENT GMAIL WORKFLOW (you have a max of %d tool steps):
- Step 1: Call gmail_search_emails ONCE. For windows <= 14 days, pass query="" with after_iso/before_iso and max_results=50 so no bank or e-wallet sender is missed.
- Step 2: Inspect the returned subjects/senders, pick ONLY genuine bank/e-wallet/receipt emails (skip promos, OTPs, newsletters), and call gmail_read_emails ONCE with up to 15 message_ids in a single batch (never call gmail_read_email in a loop one by one).
- Step 3: Call stage_transactions ONCE with all extracted transactions (or record_transaction in auto_post mode), then reply concisely.

CORE RULES:
1. %s
2. Every transaction recorded or staged from Gmail MUST include idempotency_key = "gmail:<message_id>" (for example, "gmail:uid-123" or "gmail:193a8b").
3. Double-entry mapping:
   - spend: from_account = asset or credit card liability, to_account = expense category.
   - income: from_account = income category, to_account = asset account.
   - move: from_account = source asset, to_account = destination asset or credit card liability (for paying CC bill).
   - split: from_account = asset or credit card, to_account = Partner / Friend Splits receivable.
4. Skip self-transfers between the user's own accounts unless explicitly modeling a move, and skip paired credit card reversals/refunds when they net to zero.
5. Never invent transaction data. Read emails first with gmail_search_emails and gmail_read_emails before staging or posting.
6. Only you (the AI Agent) can create, update, pause, resume, or delete schedules via the scheduler tools. When creating a schedule, default timezone to "Asia/Jakarta" and include {{prev_run_at}} and {{current_time}} in prompt_template for incremental scraping.
7. Be concise, factual, and never use em-dashes in responses.`,
		now.Format(time.RFC3339),
		now.In(jkt).Format(time.RFC3339),
		sum.Ledger.Name, sum.Ledger.BaseCurrency, sum.Ledger.Kind,
		strings.Join(acctLines, "\n"),
		strings.Join(connLines, "\n"),
		schedSection,
		MaxSteps,
		modeInstruction,
	), nil
}

func (s *Service) buildToolSpecs(rc *runContext, connTools []connectors.ToolDef) []ai.ToolSpec {
	specs := []ai.ToolSpec{
		{
			Name:        "get_balance_sheet",
			Description: "Get live net worth, cash, investments, receivables, liabilities, monthly income/expense, and category spend.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"month": map[string]any{"type": "string", "description": "Optional YYYY-MM month."},
				},
			},
		},
		{
			Name:        "list_accounts",
			Description: "List all active asset, liability, receivable, income, and expense accounts with balances.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "list_entries",
			Description: "List recent journal entries in the ledger.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"month":  map[string]any{"type": "string", "description": "Optional YYYY-MM filter."},
					"action": map[string]any{"type": "string", "description": "Optional ux_action filter (spend, income, move, split, sync)."},
					"query":  map[string]any{"type": "string", "description": "Optional merchant/description search."},
					"limit":  map[string]any{"type": "integer", "description": "Max rows (default 30, max 100)."},
				},
			},
		},
		{
			Name:        "get_holdings",
			Description: "List multi-asset holdings (stocks in lots, gold in grams, crypto, FX) with current Rp valuation.",
			Parameters: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "stage_transactions",
			Description: "Stage extracted transactions into the Pending Review queue (default safe mode). Enforces idempotency_key deduplication.",
			Parameters: map[string]any{
				"type":     "object",
				"required": []string{"transactions"},
				"properties": map[string]any{
					"transactions": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type":     "object",
							"required": []string{"tx_date", "ux_action", "amount_idr", "from_account", "to_account", "merchant", "idempotency_key"},
							"properties": map[string]any{
								"tx_date":           map[string]any{"type": "string", "description": "YYYY-MM-DD"},
								"ux_action":         map[string]any{"type": "string", "enum": []string{"spend", "income", "move", "split", "sync"}},
								"amount_idr":        map[string]any{"type": "number", "description": "Positive display amount in ledger/account currency (e.g. 125000 for Rp 125,000)."},
								"currency":          map[string]any{"type": "string", "description": "Currency code (default IDR)."},
								"from_account":      map[string]any{"type": "string", "description": "Exact source account name or UUID."},
								"to_account":        map[string]any{"type": "string", "description": "Exact destination account/category name or UUID."},
								"merchant":          map[string]any{"type": "string"},
								"description":       map[string]any{"type": "string"},
								"notes":             map[string]any{"type": "string"},
								"idempotency_key":   map[string]any{"type": "string", "description": "MUST be gmail:<message_id> for email transactions."},
								"source_message_id": map[string]any{"type": "string"},
							},
						},
					},
				},
			},
		},
		{
			Name:        "record_transaction",
			Description: "Post a balanced double-entry transaction directly to the ledger (auto_post mode). Enforces idempotency_key deduplication.",
			Parameters: map[string]any{
				"type":     "object",
				"required": []string{"ux_action", "amount_idr", "from_account", "to_account", "merchant", "idempotency_key"},
				"properties": map[string]any{
					"tx_date":         map[string]any{"type": "string", "description": "YYYY-MM-DD"},
					"ux_action":       map[string]any{"type": "string", "enum": []string{"spend", "income", "move", "split", "sync"}},
					"amount_idr":      map[string]any{"type": "number", "description": "Positive display amount (e.g. 85000 for Rp 85,000)."},
					"currency":        map[string]any{"type": "string", "description": "Default IDR."},
					"from_account":    map[string]any{"type": "string", "description": "Exact source account name or UUID."},
					"to_account":      map[string]any{"type": "string", "description": "Exact destination account/category name or UUID."},
					"merchant":        map[string]any{"type": "string"},
					"description":     map[string]any{"type": "string"},
					"notes":           map[string]any{"type": "string"},
					"idempotency_key": map[string]any{"type": "string", "description": "Unique key, e.g. gmail:<message_id>."},
				},
			},
		},
	}

	for _, ct := range connTools {
		specs = append(specs, ai.ToolSpec{
			Name:        ct.Name,
			Description: ct.Description,
			Parameters:  ct.Parameters,
		})
	}

	if s.schedSvc != nil {
		specs = append(specs,
			ai.ToolSpec{
				Name:        "list_schedules",
				Description: "List all AI-managed automated schedules for the active ledger.",
				Parameters:  map[string]any{"type": "object", "properties": map[string]any{}},
			},
			ai.ToolSpec{
				Name:        "create_schedule",
				Description: "Create a recurring AI-only cron schedule (5-field cron, default Asia/Jakarta, default mode review_queue).",
				Parameters: map[string]any{
					"type":     "object",
					"required": []string{"name", "cron_expr", "prompt_template"},
					"properties": map[string]any{
						"name":                   map[string]any{"type": "string"},
						"description":            map[string]any{"type": "string"},
						"cron_expr":              map[string]any{"type": "string", "description": "5-field cron expression, e.g. '0 */6 * * *'."},
						"timezone":               map[string]any{"type": "string", "description": "IANA timezone, default Asia/Jakarta."},
						"prompt_template":        map[string]any{"type": "string", "description": "Supports {{prev_run_at}}, {{current_time}}, and {{ledger_name}}."},
						"mode":                   map[string]any{"type": "string", "enum": []string{"review_queue", "auto_post"}},
						"allowed_connection_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
				},
			},
			ai.ToolSpec{
				Name:        "update_schedule",
				Description: "Update an existing AI-managed schedule's cron, prompt, mode, or connection scope.",
				Parameters: map[string]any{
					"type":     "object",
					"required": []string{"schedule_id"},
					"properties": map[string]any{
						"schedule_id":            map[string]any{"type": "string"},
						"name":                   map[string]any{"type": "string"},
						"description":            map[string]any{"type": "string"},
						"cron_expr":              map[string]any{"type": "string"},
						"timezone":               map[string]any{"type": "string"},
						"prompt_template":        map[string]any{"type": "string"},
						"mode":                   map[string]any{"type": "string", "enum": []string{"review_queue", "auto_post"}},
						"allowed_connection_ids": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
				},
			},
			ai.ToolSpec{
				Name:        "pause_schedule",
				Description: "Pause an active AI-managed schedule.",
				Parameters: map[string]any{
					"type":       "object",
					"required":   []string{"schedule_id"},
					"properties": map[string]any{"schedule_id": map[string]any{"type": "string"}},
				},
			},
			ai.ToolSpec{
				Name:        "resume_schedule",
				Description: "Resume a paused AI-managed schedule and recompute its next_run_at.",
				Parameters: map[string]any{
					"type":       "object",
					"required":   []string{"schedule_id"},
					"properties": map[string]any{"schedule_id": map[string]any{"type": "string"}},
				},
			},
			ai.ToolSpec{
				Name:        "delete_schedule",
				Description: "Permanently delete an AI-managed schedule.",
				Parameters: map[string]any{
					"type":       "object",
					"required":   []string{"schedule_id"},
					"properties": map[string]any{"schedule_id": map[string]any{"type": "string"}},
				},
			},
		)
		if rc.schedule != nil {
			specs = append(specs, ai.ToolSpec{
				Name:        "set_schedule_state",
				Description: "Persist key-value state_json across runs of this schedule.",
				Parameters: map[string]any{
					"type":     "object",
					"required": []string{"state"},
					"properties": map[string]any{
						"state": map[string]any{"type": "object"},
					},
				},
			})
		}
	}
	return specs
}

func (s *Service) dispatchTool(ctx context.Context, rc *runContext, name string, rawArgs json.RawMessage) (any, error) {
	switch name {
	case "get_balance_sheet":
		var a struct {
			Month string `json:"month"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		return s.ledgerSvc.GetSummary(ctx, rc.ledgerID, rc.userID, a.Month)

	case "list_accounts":
		accts, err := s.ledgerSvc.ListAccounts(ctx, rc.ledgerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accounts": accts}, nil

	case "list_entries":
		var a struct {
			Month  string `json:"month"`
			Action string `json:"action"`
			Query  string `json:"query"`
			Limit  int    `json:"limit"`
		}
		_ = json.Unmarshal(rawArgs, &a)
		if a.Limit <= 0 || a.Limit > 100 {
			a.Limit = 30
		}
		entries, err := s.ledgerSvc.ListJournalEntries(ctx, rc.ledgerID, a.Month, a.Action, a.Query, nil, nil, a.Limit)
		if err != nil {
			return nil, err
		}
		return map[string]any{"entries": entries, "count": len(entries)}, nil

	case "get_holdings":
		holdings, err := s.ledgerSvc.ListHoldings(ctx, rc.ledgerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"holdings": holdings}, nil

	case "stage_transactions":
		var a struct {
			Transactions []StageTransactionInput `json:"transactions"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, fmt.Errorf("invalid stage_transactions arguments: %w", err)
		}
		res, err := s.StageTransactions(ctx, rc.ledgerID, rc.userID, rc.conversationID, rc.scheduleRunID, a.Transactions)
		if err != nil {
			return nil, err
		}
		rc.entriesStaged += res.StagedCount
		return res, nil

	case "record_transaction":
		var a struct {
			TxDate          string  `json:"tx_date"`
			UXAction        string  `json:"ux_action"`
			AmountIDR       float64 `json:"amount_idr"`
			AmountMinor     int64   `json:"amount_minor"`
			Currency        string  `json:"currency"`
			FXRateMicros    int64   `json:"fx_rate_micros"`
			FromAccount     string  `json:"from_account"`
			ToAccount       string  `json:"to_account"`
			Merchant        string  `json:"merchant"`
			Description     string  `json:"description"`
			Notes           string  `json:"notes"`
			IdempotencyKey  string  `json:"idempotency_key"`
			SourceMessageID string  `json:"source_message_id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, fmt.Errorf("invalid record_transaction arguments: %w", err)
		}
		idem := normalizeIdempotencyKey(a.IdempotencyKey, a.SourceMessageID)
		if idem == "" {
			return nil, errors.New("idempotency_key is required (e.g. gmail:<message_id>)")
		}
		var existingID uuid.UUID
		if err := s.pool.QueryRow(ctx, `
			SELECT id FROM journal_entries WHERE ledger_id = $1 AND idempotency_key = $2
		`, rc.ledgerID, idem).Scan(&existingID); err == nil {
			return map[string]any{"created": false, "duplicate": true, "entry_id": existingID, "idempotency_key": idem}, nil
		}

		accts, err := s.ledgerSvc.ListAccounts(ctx, rc.ledgerID)
		if err != nil {
			return nil, err
		}
		fromAcct, ok := resolveAccount(accts, a.FromAccount)
		if !ok {
			return nil, fmt.Errorf("unknown from_account %q; call list_accounts first", a.FromAccount)
		}
		toAcct, ok := resolveAccount(accts, a.ToAccount)
		if !ok {
			return nil, fmt.Errorf("unknown to_account %q; call list_accounts first", a.ToAccount)
		}
		amtMinor, cur, fxMicros := normalizeAmountAndCurrency(a.AmountMinor, a.AmountIDR, a.Currency, a.FXRateMicros)
		if amtMinor <= 0 {
			return nil, errors.New("positive amount_idr or amount_minor is required")
		}
		desc := strings.TrimSpace(a.Description)
		if desc == "" {
			desc = strings.TrimSpace(a.Merchant)
		}
		entry, err := s.ledgerSvc.RecordAction(ctx, rc.ledgerID, rc.userID, ledger.RecordActionInput{
			TxDate:         a.TxDate,
			UXAction:       strings.ToLower(strings.TrimSpace(a.UXAction)),
			AmountMinor:    amtMinor,
			Currency:       cur,
			FXRateMicros:   fxMicros,
			FromAccountID:  fromAcct.ID,
			ToAccountID:    toAcct.ID,
			Merchant:       strings.TrimSpace(a.Merchant),
			Description:    desc,
			Notes:          strings.TrimSpace(a.Notes),
			IdempotencyKey: idem,
			Source:         "ai_agent",
		})
		if err != nil {
			return nil, err
		}
		rc.entriesCreated++
		return map[string]any{"created": true, "duplicate": false, "entry": entry}, nil

	case "list_schedules":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		items, err := s.schedSvc.ListSchedules(ctx, rc.ledgerID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"schedules": items, "count": len(items)}, nil

	case "create_schedule":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		var a struct {
			Name                 string   `json:"name"`
			Description          string   `json:"description"`
			CronExpr             string   `json:"cron_expr"`
			Timezone             string   `json:"timezone"`
			PromptTemplate       string   `json:"prompt_template"`
			Mode                 string   `json:"mode"`
			AllowedConnectionIDs []string `json:"allowed_connection_ids"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		connIDs, err := parseUUIDSlice(a.AllowedConnectionIDs)
		if err != nil {
			return nil, err
		}
		cfg := map[string]any{}
		if strings.TrimSpace(a.Mode) != "" {
			cfg["mode"] = strings.TrimSpace(a.Mode)
		}
		return s.schedSvc.CreateSchedule(ctx, rc.ledgerID, rc.userID, scheduler.CreateScheduleInput{
			Name:                 a.Name,
			Description:          a.Description,
			CronExpr:             a.CronExpr,
			Timezone:             a.Timezone,
			PromptTemplate:       a.PromptTemplate,
			AllowedConnectionIDs: connIDs,
			Config:               cfg,
		})

	case "update_schedule":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		var a struct {
			ScheduleID           string    `json:"schedule_id"`
			Name                 *string   `json:"name"`
			Description          *string   `json:"description"`
			CronExpr             *string   `json:"cron_expr"`
			Timezone             *string   `json:"timezone"`
			PromptTemplate       *string   `json:"prompt_template"`
			Mode                 *string   `json:"mode"`
			AllowedConnectionIDs *[]string `json:"allowed_connection_ids"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		sid, err := uuid.Parse(strings.TrimSpace(a.ScheduleID))
		if err != nil {
			return nil, errors.New("invalid schedule_id")
		}
		in := scheduler.UpdateScheduleInput{
			Name:           a.Name,
			Description:    a.Description,
			CronExpr:       a.CronExpr,
			Timezone:       a.Timezone,
			PromptTemplate: a.PromptTemplate,
		}
		if a.Mode != nil {
			in.Config = map[string]any{"mode": strings.TrimSpace(*a.Mode)}
		}
		if a.AllowedConnectionIDs != nil {
			ids, err := parseUUIDSlice(*a.AllowedConnectionIDs)
			if err != nil {
				return nil, err
			}
			in.AllowedConnectionIDs = &ids
		}
		return s.schedSvc.UpdateSchedule(ctx, rc.ledgerID, rc.userID, sid, in)

	case "pause_schedule":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		var a struct {
			ScheduleID string `json:"schedule_id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		sid, err := uuid.Parse(strings.TrimSpace(a.ScheduleID))
		if err != nil {
			return nil, errors.New("invalid schedule_id")
		}
		return s.schedSvc.PauseSchedule(ctx, rc.ledgerID, sid)

	case "resume_schedule":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		var a struct {
			ScheduleID string `json:"schedule_id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		sid, err := uuid.Parse(strings.TrimSpace(a.ScheduleID))
		if err != nil {
			return nil, errors.New("invalid schedule_id")
		}
		return s.schedSvc.ResumeSchedule(ctx, rc.ledgerID, sid)

	case "delete_schedule":
		if s.schedSvc == nil {
			return nil, errors.New("scheduler not configured")
		}
		var a struct {
			ScheduleID string `json:"schedule_id"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		sid, err := uuid.Parse(strings.TrimSpace(a.ScheduleID))
		if err != nil {
			return nil, errors.New("invalid schedule_id")
		}
		if err := s.schedSvc.DeleteSchedule(ctx, rc.ledgerID, sid); err != nil {
			return nil, err
		}
		return map[string]any{"deleted": true, "schedule_id": sid}, nil

	case "set_schedule_state":
		var a struct {
			State map[string]any `json:"state"`
		}
		if err := json.Unmarshal(rawArgs, &a); err != nil {
			return nil, err
		}
		if a.State == nil {
			a.State = map[string]any{}
		}
		rc.updatedState = a.State
		return map[string]any{"saved": true, "state": a.State}, nil

	default:
		if s.connSvc == nil {
			return nil, fmt.Errorf("unknown tool %q", name)
		}
		res, _, err := s.connSvc.ExecuteTool(ctx, rc.userID, rc.ledgerID, rc.allowedConnIDs, name, rawArgs)
		return res, err
	}
}

func (s *Service) appendDBMessage(ctx context.Context, convID uuid.UUID, role, content string, toolCalls []ai.ToolCall, steps []ToolStep) error {
	tcBytes := []byte("[]")
	if len(toolCalls) > 0 {
		tcBytes, _ = json.Marshal(toolCalls)
	}
	trBytes := []byte("[]")
	if len(steps) > 0 {
		trBytes, _ = json.Marshal(steps)
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO agent_messages (conversation_id, role, content, tool_calls_json, tool_results_json)
		VALUES ($1, $2, $3, $4, $5)
	`, convID, role, content, tcBytes, trBytes)
	return err
}

func parseUUIDSlice(raw []string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		id, err := uuid.Parse(strings.TrimSpace(s))
		if err != nil {
			return nil, fmt.Errorf("invalid uuid %q", s)
		}
		out = append(out, id)
	}
	return out, nil
}

func compactJSON(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "{}"
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return string(raw)
	}
	return string(b)
}
