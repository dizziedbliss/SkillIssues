package ingest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/dizziedbliss/skillissues/internal/db"
	"github.com/dizziedbliss/skillissues/internal/github"
	"github.com/jackc/pgx/v5"
)

func triageRepo(t *testing.T, pool *db.Pool) int {
	t.Helper()
	var repoID int
	if err := pool.QueryRow(context.Background(), `INSERT INTO repositories (full_name, url) VALUES ($1, 'u') RETURNING id`,
		[]any{fmt.Sprintf("triage-test/r-%d", time.Now().UnixNano())}, func(row pgx.Row) error { return row.Scan(&repoID) }); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Exec(context.Background(), `DELETE FROM repositories WHERE id = $1`, repoID); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})
	return repoID
}

func storedTriage(t *testing.T, pool *db.Pool, repoID, number int) string {
	t.Helper()
	var got *string
	if err := pool.QueryRow(context.Background(), `SELECT not_actionable FROM issues WHERE repository_id = $1 AND number = $2`,
		[]any{repoID, number}, func(row pgx.Row) error { return row.Scan(&got) }); err != nil {
		t.Fatal(err)
	}
	if got == nil {
		return ""
	}
	return *got
}

// What the crawl said about pinning and sub-issues still counts after a
// source that doesn't say (a GH Archive event), and changes when the crawl
// says otherwise.
func TestWriteIssueTriage(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repoID := triageRepo(t, pool)
	base := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	hour := 0
	write := func(title string, pinned *bool, subs *int, mode issueWrite) {
		t.Helper()
		hour++
		node := github.GraphQLIssueNode{DatabaseID: 1, Number: 7, Title: title, URL: "u", State: "OPEN",
			UpdatedAt: base.Add(time.Duration(hour) * time.Hour), Pinned: pinned, SubIssues: subs}
		if err := pool.InTx(ctx, func(tx pgx.Tx) error {
			_, err := writeIssueTx(ctx, tx, repoID, node, "Go", mode)
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step, want string) {
		t.Helper()
		if got := storedTriage(t, pool, repoID, 7); got != want {
			t.Errorf("%s: not_actionable = %q, want %q", step, got, want)
		}
	}
	yes, no, none, two := true, false, 0, 2

	write("Welcome", &yes, &none, writeAlways)
	check("pinned by the crawl", "pinned")
	write("Welcome", nil, nil, writeIfNewer)
	check("after an archive insert", "pinned")
	write("Welcome", nil, nil, updateIfNewer)
	check("after an archive update", "pinned")
	write("Welcome", &no, &two, writeAlways)
	check("unpinned, now a parent", "tracking")
	write("Welcome", nil, nil, updateIfNewer)
	check("a parent after an archive update", "tracking")
	write("Fix the parser", &no, &none, writeAlways)
	check("an ordinary task", "")
	write("Roadmap", nil, nil, writeIfNewer)
	check("renamed in the archive", "tracking")
}

// GitHub's list of a repository's pinned issues flags one the crawl didn't
// fetch again, and clears one that was unpinned.
func TestSyncPinned(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repoID := triageRepo(t, pool)
	for number, pinned := range map[int]any{1: nil, 2: true, 3: nil} {
		reason := any(nil)
		if pinned != nil {
			reason = "pinned"
		}
		if err := pool.Exec(ctx, `INSERT INTO issues (repository_id, number, title, url, difficulty, labels, updated_at, is_pinned, not_actionable)
			VALUES ($1, $2, 'Welcome', 'u', 'UNCLASSIFIED', '{}', now(), $3, $4)`, repoID, number, pinned, reason); err != nil {
			t.Fatal(err)
		}
	}
	sync := func(pinned []int) {
		t.Helper()
		if err := pool.InTx(ctx, func(tx pgx.Tx) error { return syncPinnedTx(ctx, tx, repoID, pinned) }); err != nil {
			t.Fatal(err)
		}
	}
	check := func(step string, want map[int]string) {
		t.Helper()
		for number, reason := range want {
			if got := storedTriage(t, pool, repoID, number); got != reason {
				t.Errorf("%s: issue %d = %q, want %q", step, number, got, reason)
			}
		}
	}
	sync(nil)
	check("GitHub didn't say", map[int]string{1: "", 2: "pinned", 3: ""})
	sync([]int{1, 99})
	check("1 pinned, 2 unpinned", map[int]string{1: "pinned", 2: "", 3: ""})
	sync([]int{})
	check("nothing pinned", map[int]string{1: "", 2: "", 3: ""})
}

// The backfill applies the rules to stored issues a batch at a time, changes
// only what differs, and stops when it reaches the end.
func TestRetriageBatch(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	repoID := triageRepo(t, pool)
	// A version of its own, walking from just before these rows: other
	// packages' tests share the table.
	version := int(time.Now().UnixNano()%20000) + 1000
	var first int64
	for n, row := range []struct {
		title  string
		stored *string
	}{
		{title: "🚀 Roadmap"},
		{title: "Fix the parser"},
		{title: "Stale answer", stored: ptr("tracking")},
	} {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO issues (repository_id, number, title, url, difficulty, labels, updated_at, not_actionable)
			VALUES ($1, $2, $3, 'u', 'UNCLASSIFIED', '{}', now(), $4) RETURNING id`,
			[]any{repoID, n + 1, row.title, row.stored}, func(r pgx.Row) error { return r.Scan(&id) }); err != nil {
			t.Fatal(err)
		}
		if first == 0 {
			first = id
		}
	}
	if err := pool.Exec(ctx, `INSERT INTO triage_progress (version, last_id) VALUES ($1, $2)`, version, first-1); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := pool.Exec(context.Background(), `DELETE FROM triage_progress WHERE version = $1`, version); err != nil {
			t.Errorf("cleanup: %v", err)
		}
	})

	for steps := 0; ; steps++ {
		if steps > 10000 {
			t.Fatal("the walk never ends")
		}
		batch, err := RetriageBatch(ctx, pool, version, 2)
		if err != nil {
			t.Fatal(err)
		}
		if batch.Done {
			break
		}
	}
	for number, want := range map[int]string{1: "tracking", 2: "", 3: ""} {
		if got := storedTriage(t, pool, repoID, number); got != want {
			t.Errorf("issue %d: %q, want %q", number, got, want)
		}
	}
	again, err := RetriageBatch(ctx, pool, version, 2)
	if err != nil || !again.Done || again.Read != 0 {
		t.Errorf("after the end: %+v, %v; want done, nothing read", again, err)
	}
}
