# Deterministic Affordability Guardrail Before External LLM Advice

Pre-spend **Affordability Checks** always execute pure deterministic Go accounting math first (remaining **Weekly Allowance**, monthly category cap, liquid runway months, goal delay days, and KPR DSR check) and return a verdict (`approve`, `caution`, `block`) without requiring any LLM call. External AI connects in two cleanly separated directions: outbound encrypted BYOK LLM adapters (OpenAI, Gemini, Anthropic, Ollama) enrich the deterministic payload or draft quick-entry fields, while inbound scoped API keys (`gf_live_...`) expose an MCP server (`/mcp`) and REST endpoints so external AI assistants and bots can query balances and log spend securely.

## Consequences

- Core pre-spend guardrails remain fast (<10ms), auditable, and functional at Rp 0 LLM cost even if no BYOK key is configured.
- All BYOK provider keys are encrypted at rest with AES-256-GCM; all inbound API keys are stored as SHA-256 hashes scoped to specific **Ledgers** and permissions.
