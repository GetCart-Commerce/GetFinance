# 03: Shared Family Wallets & Member Roles

**What to build:** Allow any **User** to create one or more **Family Wallets** (separate shared **Ledgers**), generate shareable invite links with assigned roles (`owner`, `editor`, `viewer`), join via invite, switch between **Personal Ledger** and **Family Wallets** from a top switcher pill, track per-member contributions (`paid_by_user_id`), and transfer funds cleanly from a **Personal Ledger** into a **Family Wallet** without exposing private accounts.

**Blocked by:** 02: Natural Quick-Add & Multi-Currency Double-Entry Ledger

**Status:** ready-for-agent

- [x] A **User** can create a **Family Wallet**, invite another **User** via invite link/token, and manage member roles (`owner`, `editor`, `viewer`).
- [x] RBAC enforcement verified at the HTTP API seam: `viewer` can read but receives 403 on writes; `editor` can record **Journal Entries**; `owner` can invite/remove members and edit wallet settings; non-members receive 403/404.
- [x] Shared **Journal Entries** record `paid_by_user_id` and expose a per-member contribution summary alongside pooled family totals.
- [x] A personal-to-family contribution action records balanced legs in both the **Personal Ledger** and **Family Wallet** without exposing any private account details to family members.
- [x] Top **Ledger** switcher pill updates Home, Activity, Goals, and Wallets context seamlessly on mobile and desktop.
