package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
)

// ToolSpec defines a JSON-schema tool exposed to the user's BYOK LLM.
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

// ToolCall represents a single tool invocation requested by the LLM.
type ToolCall struct {
	ID               string          `json:"id"`
	Name             string          `json:"name"`
	Arguments        json.RawMessage `json:"arguments"`
	ThoughtSignature string          `json:"thought_signature,omitempty"`
}

// ChatMessage represents a message in a multi-step tool-calling conversation.
type ChatMessage struct {
	Role       string     `json:"role"` // user | assistant | tool
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolName   string     `json:"tool_name,omitempty"`
}

// ToolCompletion is the single-step response from the LLM.
type ToolCompletion struct {
	Content      string     `json:"content"`
	ToolCalls    []ToolCall `json:"tool_calls,omitempty"`
	FinishReason string     `json:"finish_reason,omitempty"`
}

// ToolCaller abstracts BYOK LLM tool-calling so internal/agent can be unit-tested cleanly.
type ToolCaller interface {
	CompleteWithTools(ctx context.Context, userID uuid.UUID, systemPrompt string, messages []ChatMessage, tools []ToolSpec) (ToolCompletion, error)
}

func (s *Service) toolHTTPClient() *http.Client {
	if s.httpClient != nil && s.httpClient.Timeout != 25*time.Second {
		return s.httpClient
	}
	return &http.Client{Timeout: 60 * time.Second}
}

// CompleteWithTools executes one structured tool-calling completion step across OpenAI/OpenRouter/Ollama, Gemini, or Anthropic.
func (s *Service) CompleteWithTools(ctx context.Context, userID uuid.UUID, systemPrompt string, messages []ChatMessage, tools []ToolSpec) (ToolCompletion, error) {
	provider, baseURL, model, apiKey, ok, err := s.loadDecryptedConfig(ctx, userID)
	if err != nil {
		return ToolCompletion{}, err
	}
	if !ok {
		return ToolCompletion{}, errors.New("no BYOK AI provider configured; configure your AI model in Settings first")
	}

	switch provider {
	case "openai", "ollama":
		return s.completeOpenAITools(ctx, provider, baseURL, model, apiKey, systemPrompt, messages, tools)
	case "gemini":
		return s.completeGeminiTools(ctx, baseURL, model, apiKey, systemPrompt, messages, tools)
	case "anthropic":
		return s.completeAnthropicTools(ctx, baseURL, model, apiKey, systemPrompt, messages, tools)
	default:
		return ToolCompletion{}, fmt.Errorf("unsupported provider %s", provider)
	}
}

func (s *Service) completeOpenAITools(ctx context.Context, provider, baseURL, model, apiKey, systemPrompt string, messages []ChatMessage, tools []ToolSpec) (ToolCompletion, error) {
	endpoint := strings.TrimRight(baseURL, "/")
	if endpoint == "" {
		if provider == "ollama" {
			endpoint = "http://localhost:11434/v1"
		} else {
			endpoint = "https://api.openai.com/v1"
		}
	}

	type oaFuncCall struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	type oaToolCall struct {
		ID       string     `json:"id"`
		Type     string     `json:"type"`
		Function oaFuncCall `json:"function"`
	}
	type oaMessage struct {
		Role       string       `json:"role"`
		Content    *string      `json:"content,omitempty"`
		ToolCalls  []oaToolCall `json:"tool_calls,omitempty"`
		ToolCallID string       `json:"tool_call_id,omitempty"`
	}

	oaMsgs := make([]oaMessage, 0, len(messages)+1)
	if strings.TrimSpace(systemPrompt) != "" {
		sys := systemPrompt
		oaMsgs = append(oaMsgs, oaMessage{Role: "system", Content: &sys})
	}
	for _, m := range messages {
		switch m.Role {
		case "user":
			c := m.Content
			oaMsgs = append(oaMsgs, oaMessage{Role: "user", Content: &c})
		case "assistant":
			msg := oaMessage{Role: "assistant"}
			if m.Content != "" || len(m.ToolCalls) == 0 {
				c := m.Content
				msg.Content = &c
			}
			for _, tc := range m.ToolCalls {
				argsStr := strings.TrimSpace(string(tc.Arguments))
				if argsStr == "" {
					argsStr = "{}"
				}
				msg.ToolCalls = append(msg.ToolCalls, oaToolCall{
					ID:   tc.ID,
					Type: "function",
					Function: oaFuncCall{
						Name:      tc.Name,
						Arguments: argsStr,
					},
				})
			}
			oaMsgs = append(oaMsgs, msg)
		case "tool":
			c := m.Content
			oaMsgs = append(oaMsgs, oaMessage{
				Role:       "tool",
				ToolCallID: m.ToolCallID,
				Content:    &c,
			})
		}
	}

	payload := map[string]any{
		"model":       model,
		"messages":    oaMsgs,
		"temperature": 0.1,
	}
	if len(tools) > 0 {
		oaTools := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			params := t.Parameters
			if params == nil {
				params = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			oaTools = append(oaTools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name":        t.Name,
					"description": t.Description,
					"parameters":  params,
				},
			})
		}
		payload["tools"] = oaTools
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return ToolCompletion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}
	resp, err := s.toolHTTPClient().Do(req)
	if err != nil {
		return ToolCompletion{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return ToolCompletion{}, fmt.Errorf("provider %s HTTP %d: %s", provider, resp.StatusCode, string(raw))
	}

	var parsed struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content   string       `json:"content"`
				ToolCalls []oaToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return ToolCompletion{}, fmt.Errorf("unexpected %s response: %s", provider, string(raw))
	}
	ch := parsed.Choices[0]
	out := ToolCompletion{
		Content:      strings.TrimSpace(ch.Message.Content),
		FinishReason: ch.FinishReason,
	}
	for i, tc := range ch.Message.ToolCalls {
		id := tc.ID
		if id == "" {
			id = fmt.Sprintf("call_%d_%s", i, tc.Function.Name)
		}
		args := normalizeJSONArgs(tc.Function.Arguments)
		out.ToolCalls = append(out.ToolCalls, ToolCall{
			ID:        id,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}
	return out, nil
}

func (s *Service) completeGeminiTools(ctx context.Context, baseURL, model, apiKey, systemPrompt string, messages []ChatMessage, tools []ToolSpec) (ToolCompletion, error) {
	endpoint := strings.TrimRight(baseURL, "/")
	if endpoint == "" {
		endpoint = "https://generativelanguage.googleapis.com/v1beta"
	}
	url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", endpoint, model, apiKey)

	contents := make([]map[string]any, 0, len(messages))
	var pendingToolParts []map[string]any
	flushToolParts := func() {
		if len(pendingToolParts) > 0 {
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": pendingToolParts,
			})
			pendingToolParts = nil
		}
	}

	for _, m := range messages {
		if m.Role == "tool" {
			var respObj map[string]any
			if err := json.Unmarshal([]byte(m.Content), &respObj); err != nil {
				respObj = map[string]any{"output": m.Content}
			}
			pendingToolParts = append(pendingToolParts, map[string]any{
				"functionResponse": map[string]any{
					"name":     m.ToolName,
					"response": respObj,
				},
			})
			continue
		}
		flushToolParts()

		switch m.Role {
		case "user":
			contents = append(contents, map[string]any{
				"role":  "user",
				"parts": []map[string]any{{"text": m.Content}},
			})
		case "assistant":
			parts := make([]map[string]any, 0, 1+len(m.ToolCalls))
			if strings.TrimSpace(m.Content) != "" {
				parts = append(parts, map[string]any{"text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				var argsMap map[string]any
				if len(tc.Arguments) > 0 {
					_ = json.Unmarshal(tc.Arguments, &argsMap)
				}
				if argsMap == nil {
					argsMap = map[string]any{}
				}
				partMap := map[string]any{
					"functionCall": map[string]any{
						"name": tc.Name,
						"args": argsMap,
					},
				}
				if tc.ThoughtSignature != "" {
					partMap["thoughtSignature"] = tc.ThoughtSignature
				}
				parts = append(parts, partMap)
			}
			if len(parts) == 0 {
				parts = append(parts, map[string]any{"text": ""})
			}
			contents = append(contents, map[string]any{
				"role":  "model",
				"parts": parts,
			})
		}
	}
	flushToolParts()

	payload := map[string]any{
		"contents": contents,
		"generationConfig": map[string]any{
			"temperature": 0.1,
		},
	}
	if strings.TrimSpace(systemPrompt) != "" {
		payload["systemInstruction"] = map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		}
	}
	if len(tools) > 0 {
		decls := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			params := sanitizeGeminiSchema(t.Parameters)
			decls = append(decls, map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  params,
			})
		}
		payload["tools"] = []map[string]any{{"functionDeclarations": decls}}
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return ToolCompletion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.toolHTTPClient().Do(req)
	if err != nil {
		return ToolCompletion{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return ToolCompletion{}, fmt.Errorf("gemini HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Candidates []struct {
			FinishReason string `json:"finishReason"`
			Content      struct {
				Parts []struct {
					Text             string `json:"text"`
					ThoughtSignature string `json:"thoughtSignature"`
					FunctionCall     *struct {
						Name string          `json:"name"`
						Args json.RawMessage `json:"args"`
					} `json:"functionCall"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Candidates) == 0 {
		return ToolCompletion{}, fmt.Errorf("unexpected gemini response: %s", string(raw))
	}

	var texts []string
	var calls []ToolCall
	cand := parsed.Candidates[0]
	for i, part := range cand.Content.Parts {
		if strings.TrimSpace(part.Text) != "" {
			texts = append(texts, strings.TrimSpace(part.Text))
		}
		if part.FunctionCall != nil {
			args := part.FunctionCall.Args
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			calls = append(calls, ToolCall{
				ID:               fmt.Sprintf("gem_%d_%s", i, uuid.NewString()[:8]),
				Name:             part.FunctionCall.Name,
				Arguments:        args,
				ThoughtSignature: part.ThoughtSignature,
			})
		}
	}
	return ToolCompletion{
		Content:      strings.Join(texts, "\n"),
		ToolCalls:    calls,
		FinishReason: cand.FinishReason,
	}, nil
}

func sanitizeGeminiSchema(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{"type": "object"}
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		if k == "properties" {
			if m, ok := v.(map[string]any); ok && len(m) == 0 {
				continue
			}
		}
		out[k] = v
	}
	if _, ok := out["type"]; !ok {
		out["type"] = "object"
	}
	return out
}

func (s *Service) completeAnthropicTools(ctx context.Context, baseURL, model, apiKey, systemPrompt string, messages []ChatMessage, tools []ToolSpec) (ToolCompletion, error) {
	endpoint := strings.TrimRight(baseURL, "/")
	if endpoint == "" {
		endpoint = "https://api.anthropic.com/v1"
	}

	anthMsgs := make([]map[string]any, 0, len(messages))
	var pendingResults []map[string]any
	flushResults := func() {
		if len(pendingResults) > 0 {
			anthMsgs = append(anthMsgs, map[string]any{
				"role":    "user",
				"content": pendingResults,
			})
			pendingResults = nil
		}
	}

	for _, m := range messages {
		if m.Role == "tool" {
			pendingResults = append(pendingResults, map[string]any{
				"type":        "tool_result",
				"tool_use_id": m.ToolCallID,
				"content":     m.Content,
			})
			continue
		}
		flushResults()

		switch m.Role {
		case "user":
			anthMsgs = append(anthMsgs, map[string]any{
				"role":    "user",
				"content": m.Content,
			})
		case "assistant":
			if len(m.ToolCalls) == 0 {
				anthMsgs = append(anthMsgs, map[string]any{
					"role":    "assistant",
					"content": m.Content,
				})
				continue
			}
			blocks := make([]map[string]any, 0, 1+len(m.ToolCalls))
			if strings.TrimSpace(m.Content) != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				var inp map[string]any
				if len(tc.Arguments) > 0 {
					_ = json.Unmarshal(tc.Arguments, &inp)
				}
				if inp == nil {
					inp = map[string]any{}
				}
				blocks = append(blocks, map[string]any{
					"type":  "tool_use",
					"id":    tc.ID,
					"name":  tc.Name,
					"input": inp,
				})
			}
			anthMsgs = append(anthMsgs, map[string]any{
				"role":    "assistant",
				"content": blocks,
			})
		}
	}
	flushResults()

	payload := map[string]any{
		"model":      model,
		"max_tokens": 2048,
		"system":     systemPrompt,
		"messages":   anthMsgs,
	}
	if len(tools) > 0 {
		anthTools := make([]map[string]any, 0, len(tools))
		for _, t := range tools {
			schema := t.Parameters
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			anthTools = append(anthTools, map[string]any{
				"name":         t.Name,
				"description":  t.Description,
				"input_schema": schema,
			})
		}
		payload["tools"] = anthTools
	}

	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint+"/messages", bytes.NewReader(body))
	if err != nil {
		return ToolCompletion{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	resp, err := s.toolHTTPClient().Do(req)
	if err != nil {
		return ToolCompletion{}, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return ToolCompletion{}, fmt.Errorf("anthropic HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		StopReason string `json:"stop_reason"`
		Content    []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ToolCompletion{}, fmt.Errorf("unexpected anthropic response: %s", string(raw))
	}

	var texts []string
	var calls []ToolCall
	for i, blk := range parsed.Content {
		switch blk.Type {
		case "text":
			if strings.TrimSpace(blk.Text) != "" {
				texts = append(texts, strings.TrimSpace(blk.Text))
			}
		case "tool_use":
			id := blk.ID
			if id == "" {
				id = fmt.Sprintf("anth_%d_%s", i, blk.Name)
			}
			args := blk.Input
			if len(args) == 0 {
				args = json.RawMessage(`{}`)
			}
			calls = append(calls, ToolCall{
				ID:        id,
				Name:      blk.Name,
				Arguments: args,
			})
		}
	}
	return ToolCompletion{
		Content:      strings.Join(texts, "\n"),
		ToolCalls:    calls,
		FinishReason: parsed.StopReason,
	}, nil
}

func normalizeJSONArgs(raw string) json.RawMessage {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return json.RawMessage(`{}`)
	}
	if json.Valid([]byte(trimmed)) {
		return json.RawMessage(trimmed)
	}
	b, _ := json.Marshal(map[string]string{"raw": trimmed})
	return json.RawMessage(b)
}
