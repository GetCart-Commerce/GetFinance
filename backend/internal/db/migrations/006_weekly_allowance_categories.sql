ALTER TABLE accounts
    ADD COLUMN IF NOT EXISTS include_in_weekly_allowance BOOLEAN NOT NULL DEFAULT TRUE;

-- Backfill existing ledgers: exclude fixed/recurring expense categories and family transfers from Weekly Allowance
UPDATE accounts
SET include_in_weekly_allowance = FALSE
WHERE account_type = 'expense'
  AND (
    subtype = 'family_transfer'
    OR LOWER(name) IN (
      'bills & utilities',
      'family support & insurance',
      'subscriptions & tech'
    )
  );
