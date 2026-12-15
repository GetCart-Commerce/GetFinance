# 07: External AI Suite (Inbound MCP/API Keys + Outbound BYOK Advisor & Quick Entry)

**What to build:** Build both sides of external AI connectivity: (1) encrypted per-user BYOK LLM provider configuration (OpenAI, Gemini, Anthropic, Ollama) powering natural-text Quick Entry (`"ramen 120k pakai bca cc"`), AI-enriched **Affordability Check** consultation, and optional AI fallback statement parsing; and (2) scoped personal API keys (`gf_live_...`, SHA-256 hashed) authenticating REST endpoints and a built-in **MCP server (`/mcp`)** for external AI assistants and bots.

**Blocked by:** 04: Deterministic Affordability Check & Weekly Allowance Guardrails, 05: 4-Bucket Goal Planner, Parallel Portfolio & KPR Stress Test, 06: Bank Statement PDF/CSV Importer & Zero-Residual Reconciliation

**Status:** ready-for-agent

- [ ] **Users** can save/test/delete BYOK LLM provider configs in Settings; API keys are encrypted at rest with AES-256-GCM and never returned in plaintext after creation.
- [ ] Natural-text quick entry returns a structured draft **Action** (amount, category, account, merchant) for user confirmation; **"Ask Advisor"** sends the deterministic **Affordability Check** payload to the configured provider for concise advice; AI fallback statement parser still enforces the arithmetic balance check before commit.
- [ ] **Users** can create, list, and revoke scoped API keys (`gf_live_...`) limited to `read`/`write` and specific **Ledgers**.
- [ ] Built-in `/mcp` JSON-RPC endpoint exposes `get_balance_sheet`, `get_spending_summary`, `check_affordability`, `log_expense`, and `list_goals`, respecting API key **Ledger** scopes and verified with HTTP API seam tests (using stub HTTP LLM transport, no live paid keys required in tests).
