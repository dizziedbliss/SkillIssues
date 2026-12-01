-- +goose Up
-- Adding columns needs the table to itself for a moment. Give up rather than
-- queue every other query on issues behind a long one; the deploy then fails
-- and can be run again.
SET LOCAL lock_timeout = '10s';

-- Open issues nobody can pick up: pinned posts, announcements, roadmap and
-- tracking issues, and ones labelled won't fix or duplicate. The rules live in
-- one place, sync.Triage; this stores its answer. NULL = a task, or not yet
-- read by these rules (see triage_progress).
ALTER TABLE issues ADD COLUMN IF NOT EXISTS not_actionable TEXT;
-- GitHub's own answers, read by the crawl. NULL = not said (GH Archive events
-- carry neither, and rows older than this migration have not been re-crawled).
ALTER TABLE issues ADD COLUMN IF NOT EXISTS is_pinned BOOLEAN;
ALTER TABLE issues ADD COLUMN IF NOT EXISTS sub_issues INTEGER;

ALTER TABLE issues DROP CONSTRAINT IF EXISTS issues_not_actionable_check;
-- NOT VALID: every existing row is NULL, and validating would scan the whole
-- table under a lock. New and updated rows are still checked.
ALTER TABLE issues ADD CONSTRAINT issues_not_actionable_check
  CHECK (not_actionable IN ('pinned', 'announcement', 'tracking', 'closed_out')) NOT VALID;

-- Without statistics the planner assumes "not_actionable IS NULL" keeps 0.5% of
-- issues rather than nearly all of them, and picks catalog plans to match.
ANALYZE issues (not_actionable);

-- How far ingestd's walk that applies a version of the rules to stored issues
-- has got (ingest.RetriageBatch).
CREATE TABLE IF NOT EXISTS triage_progress (
  version SMALLINT PRIMARY KEY,
  last_id BIGINT NOT NULL DEFAULT 0,
  done_at TIMESTAMPTZ
);
GRANT SELECT, INSERT, UPDATE ON triage_progress TO skillissues_ingest;

INSERT INTO settings (key, value, value_type, min_value, max_value, description) VALUES
  ('api.issues.hide_not_actionable', 'false', 'bool', NULL, NULL,
   'Leave pinned posts, announcements, roadmap and tracking issues and closed-out ones out of every issue list. Their own pages still open.'),
  ('ingest.triage.batch_size', '5000', 'int', 100, 50000,
   'Stored issues ingestd re-reads per cycle after the triage rules change.'),
  ('api.foryou.quiet_days', '180', 'int', 30, 1095,
   'An issue not updated for this many days goes below the fresher ones of its For you chunk. Keep equal to the issue page''s checklist (180).')
ON CONFLICT (key) DO NOTHING;

-- +goose Down
DELETE FROM settings WHERE key IN ('api.issues.hide_not_actionable', 'ingest.triage.batch_size', 'api.foryou.quiet_days');
DROP TABLE IF EXISTS triage_progress;
ALTER TABLE issues DROP CONSTRAINT IF EXISTS issues_not_actionable_check;
ALTER TABLE issues DROP COLUMN IF EXISTS sub_issues;
ALTER TABLE issues DROP COLUMN IF EXISTS is_pinned;
ALTER TABLE issues DROP COLUMN IF EXISTS not_actionable;
