# 06: Bank Statement PDF/CSV Importer & Zero-Residual Reconciliation

**What to build:** Port the verified Indonesian bank statement parsers (BCA Credit Card, BCA Tahapan + Pokets + Poket Valas USD, CIMB OCTO Sav Payroll Pro, CIMB OCTO Pay) plus a generic CSV mapper into Go, enforce `Opening + In - Out == Closing` zero-residual verification and SHA-256 `dedup_hash` deduplication, log excluded internal transfers and **Pass-Throughs** cleanly, and expose a preview-then-commit upload flow in **Wallets**.

**Blocked by:** 02: Natural Quick-Add & Multi-Currency Double-Entry Ledger

**Status:** ready-for-agent

- [x] All 4 deterministic Go PDF parsers parse all 13 real bank statement PDFs (22 account/Poket sections) with `Reconciliation Residual == 0` (`Opening + In - Out == Closing` exact to Rp 0.00) verified at the Statement Parser seam.
- [x] Generic CSV importer supports configurable column mapping (date, description, credit/debit or signed amount) with the same `dedup_hash` idempotency.
- [x] Re-importing the same PDF or CSV commits `0` duplicate **Journal Entries**; internal transfers, CC payments, reversals, and **Pass-Throughs** are cleanly separated and recorded in the statement import audit log.
- [x] **Wallets** UI supports drag-and-drop PDF/CSV upload, displays parsed preview + balance verification badge + excluded transfer summary, and commits atomically on user confirmation.
