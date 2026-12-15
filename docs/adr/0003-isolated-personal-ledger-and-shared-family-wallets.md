# Isolated Personal Ledger and Separate Shared Family Wallets

Every **User** receives one private **Personal Ledger** on signup and may create or join separate **Family Wallets** with explicit role-based membership (`owner`, `editor`, `viewer`). Every query and mutation is scoped by `ledger_id` after verifying membership, keeping private transactions strictly isolated while allowing family members to track pooled household cash flow and per-member contributions (`paid_by_user_id`).

## Considered Options

- **Account-level sharing inside one flat user scope**: Rejected because mixing personal and shared **Accounts** inside one workspace breaks personal vs household P&L separation and risks exposing private transfer legs.
- **Single merged household workspace**: Rejected because users require strictly isolated personal transactions alongside shared family budgets.
