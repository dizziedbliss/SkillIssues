package ingest

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/dizziedbliss/skillissues/internal/db"
	"github.com/dizziedbliss/skillissues/internal/metrics"
	"github.com/dizziedbliss/skillissues/internal/sync"
	"github.com/jackc/pgx/v5"
)

// triageOf is what issues.not_actionable should hold for one write: NULL for
// a task, or sync.Triage's reason. A source that didn't say whether the issue
// is pinned or has sub-issues (a GH Archive event) is judged on what is stored,
// so it can't turn a pinned post back into a task.
func triageOf(ctx context.Context, tx pgx.Tx, repoID, number int, title string, labels []string, pinned *bool, subIssues *int) (*string, error) {
	if pinned == nil || subIssues == nil {
		var storedPinned *bool
		var storedSubs *int
		err := tx.QueryRow(ctx, `SELECT is_pinned, sub_issues FROM issues WHERE repository_id = $1 AND number = $2`,
			repoID, number).Scan(&storedPinned, &storedSubs)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("ingest: read pinned state of issue #%d: %w", number, err)
		}
		if pinned == nil {
			pinned = storedPinned
		}
		if subIssues == nil {
			subIssues = storedSubs
		}
	}
	return triageReason(title, labels, pinned, subIssues), nil
}

// triageReason is sync.Triage in the column's terms: nil for a task.
func triageReason(title string, labels []string, pinned *bool, subIssues *int) *string {
	subs := 0
	if subIssues != nil {
		subs = *subIssues
	}
	if reason := sync.Triage(title, labels, pinned != nil && *pinned, subs); reason != "" {
		return &reason
	}
	return nil
}

// syncPinnedTx sets which of a repository's stored issues are pinned from
// GitHub's list of them, and triages again the ones that changed. Pinning an
// issue doesn't make a freshness pass fetch it, so without this a pinned post
// that nobody touches would never be flagged, nor an unpinned one cleared.
// A nil list means GitHub didn't say, and changes nothing.
func syncPinnedTx(ctx context.Context, tx pgx.Tx, repoID int, pinned []int) error {
	if pinned == nil {
		return nil
	}
	type change struct {
		id     int64
		pinned bool
		reason *string
	}
	rows, err := tx.Query(ctx, `SELECT id, number, title, COALESCE(labels, '{}'), is_pinned, sub_issues
		FROM issues
		WHERE repository_id = $1 AND (number = ANY($2) OR is_pinned)
		  AND COALESCE(is_pinned, false) <> (number = ANY($2))`, repoID, pinned)
	if err != nil {
		return fmt.Errorf("ingest: read pinned issues: %w", err)
	}
	defer rows.Close()
	var changes []change
	for rows.Next() {
		var id int64
		var number int
		var title string
		var labels []string
		var was *bool
		var subs *int
		if err := rows.Scan(&id, &number, &title, &labels, &was, &subs); err != nil {
			return fmt.Errorf("ingest: read pinned issue: %w", err)
		}
		now := slices.Contains(pinned, number)
		changes = append(changes, change{id, now, triageReason(title, labels, &now, subs)})
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("ingest: read pinned issues: %w", err)
	}
	rows.Close()
	for _, c := range changes {
		if _, err := tx.Exec(ctx, `UPDATE issues SET is_pinned = $2, not_actionable = $3 WHERE id = $1`,
			c.id, c.pinned, c.reason); err != nil {
			return fmt.Errorf("ingest: write pinned issue %d: %w", c.id, err)
		}
	}
	return nil
}

// TriageBatch is what one step of the backfill did.
type TriageBatch struct {
	Read    int
	Changed map[string]int // new value ("task" for NULL) to rows
	Done    bool           // every stored issue has been read by these rules
	LastID  int64          // how far the walk has got
}

// RetriageBatch applies version's rules to the next size stored issues, in id
// order from where triage_progress left off, writing only the rows whose
// answer changes: stamping every row would rewrite the whole table. Issues
// written after the walk passed them were triaged as they were written.
func RetriageBatch(ctx context.Context, pool *db.Pool, version, size int) (TriageBatch, error) {
	out := TriageBatch{Changed: map[string]int{}}
	err := pool.InTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO triage_progress (version) VALUES ($1) ON CONFLICT (version) DO NOTHING`, version); err != nil {
			return err
		}
		// Locked, so a second ingestd waits instead of walking the same rows.
		var lastID int64
		if err := tx.QueryRow(ctx, `SELECT last_id, done_at IS NOT NULL FROM triage_progress WHERE version = $1 FOR UPDATE`,
			version).Scan(&lastID, &out.Done); err != nil {
			return err
		}
		if out.Done {
			return nil
		}

		var ids []int64
		var reasons []*string
		var versions []string
		rows, err := tx.Query(ctx, `SELECT id, title, COALESCE(labels, '{}'), is_pinned, sub_issues, not_actionable, xmin::text
			FROM issues WHERE id > $1 ORDER BY id LIMIT $2`, lastID, size)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id int64
			var title, rowVersion string
			var labels []string
			var pinned *bool
			var subs *int
			var stored *string
			if err := rows.Scan(&id, &title, &labels, &pinned, &subs, &stored, &rowVersion); err != nil {
				return err
			}
			out.Read++
			lastID = id
			reason := triageReason(title, labels, pinned, subs)
			if (reason == nil) != (stored == nil) || (reason != nil && *reason != *stored) {
				ids, reasons, versions = append(ids, id), append(reasons, reason), append(versions, rowVersion)
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		rows.Close()

		if len(ids) > 0 {
			// One statement for the batch: the catalog's stats triggers fire
			// per statement. Only rows as they were read: a crawl that wrote
			// one since has already triaged it from newer data, and any other
			// writer's row is triaged when the crawl next writes it.
			written, err := tx.Query(ctx, `UPDATE issues i SET not_actionable = c.reason
				FROM unnest($1::bigint[], $2::text[], $3::text[]) AS c(id, reason, row_version)
				WHERE i.id = c.id AND i.xmin::text = c.row_version
				RETURNING COALESCE(i.not_actionable, 'task')`, ids, reasons, versions)
			if err != nil {
				return fmt.Errorf("write triage: %w", err)
			}
			defer written.Close()
			for written.Next() {
				var result string
				if err := written.Scan(&result); err != nil {
					return err
				}
				out.Changed[result]++
			}
			if err := written.Err(); err != nil {
				return fmt.Errorf("write triage: %w", err)
			}
			written.Close()
		}

		out.Done = out.Read < size
		out.LastID = lastID
		_, err = tx.Exec(ctx, `UPDATE triage_progress SET last_id = $2, done_at = CASE WHEN $3 THEN now() END WHERE version = $1`,
			version, lastID, out.Done)
		return err
	})
	if err != nil {
		return TriageBatch{}, fmt.Errorf("ingest: retriage: %w", err)
	}
	for result, n := range out.Changed {
		metrics.IngestTriageRows.WithLabelValues(result).Add(float64(n))
	}
	if out.LastID > 0 {
		metrics.IngestTriageLastID.Set(float64(out.LastID))
	}
	return out, nil
}
