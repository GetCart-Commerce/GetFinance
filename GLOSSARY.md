# GetFinance

Personal and family finance domain covering double-entry accounting, multi-currency balances, shared household wallets, bank statement reconciliation, goal funding, and pre-spend decision checks.

## Core Accounting Language

**User**:
A registered person who owns one **Personal Ledger** and may belong to one or more **Family Wallets**.
_Avoid_: Customer, client, profile, member (unless referring to a role inside a **Ledger**)

**Ledger**:
An isolated accounting workspace containing its own **Accounts**, **Journal Entries**, **Goals**, and spending caps. Every **Ledger** has one **Base Currency**.
_Avoid_: Workspace, book, organization, tenant

**Personal Ledger**:
A private **Ledger** owned exclusively by one **User** whose balances and **Journal Entries** are never visible to other **Users**.
_Avoid_: Private account, solo wallet

**Family Wallet**:
A shared **Ledger** that multiple **Users** access with assigned roles (`owner`, `editor`, `viewer`), tracking both pooled balances and which **User** paid or contributed to each **Journal Entry**.
_Avoid_: Joint account, group, household book

**Account**:
A named bucket inside a **Ledger** classified as `asset`, `liability`, `receivable`, `equity`, `income`, or `expense`, denominated in a single currency.
_Avoid_: Category (when referring to a bank or card), wallet (when referring to an asset bucket inside a **Ledger**)

**Journal Entry**:
An immutable financial event in a **Ledger** composed of two or more **Journal Lines** whose **Base Currency** amounts sum to zero, mapped to one natural **Action** (`spend`, `income`, `move`, `split`, `sync`, `pass_through`).
_Avoid_: Transaction (ambiguous between raw bank line and balanced accounting record), record

**Journal Line**:
A single signed leg of a **Journal Entry** targeting one **Account**, storing the native **Minor Unit** amount, currency, FX rate, and **Base Currency** equivalent.
_Avoid_: Leg, split, item

**Minor Unit**:
The smallest indivisible integer unit of a currency (e.g., 1/100th of IDR or USD cent) used for all monetary math to prevent rounding drift.
_Avoid_: Float, decimal amount

**Base Currency**:
The primary reporting currency of a **Ledger** (default IDR) in which Net Worth, spending caps, and **Goal Buckets** are aggregated.
_Avoid_: Home currency, display currency

**Action**:
The plain-language intent a **User** picks when recording a **Journal Entry** (`spend`, `income`, `move`, `split`, `sync`, `pass_through`) so accounting debits and credits stay hidden from everyday UX.
_Avoid_: Transaction type, entry kind

**Receivable**:
An **Account** tracking money a **User** fronted for a partner, friend, or employer that will be reimbursed later, keeping personal expense totals accurate.
_Avoid_: Loan, IOU, debt (ambiguous with **Liability**)

**Pass-Through**:
A third-party purchase and matching reimbursement routed through a clearing **Account** so neither side inflates personal income or expense while any leftover margin stays visible for reconciliation.
_Avoid_: Refund, offset

## Budgeting, Goals & Reconciliation Language

**Weekly Allowance**:
The fixed discretionary spending limit for a **Ledger** per week, summing only expense **Accounts** opted into the weekly cap (excluding fixed or recurring categories such as bills, subscriptions, and family support, which still count toward the monthly cap), used as the primary daily guardrail before a **User** spends.
_Avoid_: Pocket money, spending budget

**Affordability Check**:
A deterministic pre-spend evaluation of a proposed purchase against a **Ledger**'s remaining **Weekly Allowance**, monthly cap, liquid runway, and **Goal Bucket** delay, producing a verdict (`approve`, `caution`, `block`).
_Avoid_: AI chat, budget check

**Goal Bucket**:
A ring-fenced financial target inside a **Ledger** (such as Emergency Fund, Wedding Fund, House DP + Closing, or **Parallel Portfolio**) linked to specific **Accounts** and risk rules.
_Avoid_: Savings jar, pocket (ambiguous with BCA Poket)

**Parallel Portfolio**:
A dedicated low-to-moderate risk **Goal Bucket** funded simultaneously alongside near-term cash goals so long-term compounding runs without exposing near-term cash targets to market drawdown.
_Avoid_: Investment account, brokerage

**Statement Import**:
A verified batch ingestion of a bank PDF or CSV statement into a **Ledger**, gated by an arithmetic balance check and deterministic deduplication.
_Avoid_: Upload, bank sync

**Reconciliation Residual**:
The arithmetic difference between actual account balance change and recorded cash flow plus **Pass-Through** margins and statement cut-off timing; must equal zero.
_Avoid_: Discrepancy, drift, error

**Offline Outbox**:
A client-side queue on a **User**'s device storing **Journal Entries** created without connectivity until they sync idempotently to the server.
_Avoid_: Local cache, draft queue
