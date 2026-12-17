ALTER TABLE journal_entries ADD COLUMN IF NOT EXISTS goal_id UUID REFERENCES goals(id) ON DELETE SET NULL;
CREATE INDEX IF NOT EXISTS idx_journal_entries_goal_id ON journal_entries (ledger_id, goal_id) WHERE goal_id IS NOT NULL;
