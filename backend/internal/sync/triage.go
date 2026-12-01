package sync

import (
	"regexp"
	"strings"
)

// Why an open issue is not a task anyone can pick up. Stored in
// issues.not_actionable (00067, whose CHECK lists the same values).
const (
	NotActionablePinned       = "pinned"
	NotActionableAnnouncement = "announcement"
	NotActionableTracking     = "tracking"
	NotActionableClosedOut    = "closed_out"
)

// TriageVersion names these rules. Bump it with any change to them: ingestd
// then re-reads every stored issue (ingest.RetriageBatch).
const TriageVersion = 1

// The label net is deliberately narrow: "question" or "discussion" alone would
// hide on the order of 100,000 open issues, many of them real tasks. Widen it
// only after counting what each label would hide.
var notActionableLabels = map[string]string{
	"pinned":       NotActionablePinned,
	"announcement": NotActionableAnnouncement, "announcements": NotActionableAnnouncement,
	"news": NotActionableAnnouncement, "psa": NotActionableAnnouncement,
	"meta": NotActionableTracking, "epic": NotActionableTracking, "tracking": NotActionableTracking,
	"tracking issue": NotActionableTracking, "roadmap": NotActionableTracking, "umbrella": NotActionableTracking,
	"wontfix": NotActionableClosedOut, "won't fix": NotActionableClosedOut,
	"duplicate": NotActionableClosedOut, "invalid": NotActionableClosedOut,
}

// A title only counts when it can hardly mean anything else: these flags show
// on the issue's page as soon as they're stored. "tracking issue" is a common
// way to report a bug in tracking ("Mouse tracking issue on Wayland"), and
// "meta:", "tracking:" and "news:" name parts of a codebase.
var (
	// "TIP: …", "[Announcement] …": the word has to be marked off as a prefix,
	// so "Tip percentage is wrong" stays a task.
	announcementTitle = regexp.MustCompile(titleStart + `(?:(?:tip|psa|announcement)\s*(?::|\]|\s-\s)|\[psa\])`)

	trackingTitle = regexp.MustCompile(strings.Join([]string{
		// The whole title: "🚀 Roadmap".
		titleStart + `(?:roadmap|tracking|tracking issue|meta|epic|umbrella)[^\p{L}\p{N}]*$`,
		// A tag: "[Meta] …".
		`^[^\p{L}\p{N}\[]*\[(?:roadmap|tracking|tracking issue|meta|epic|umbrella)\]`,
		// Prefixes that name a kind of issue, not a part of a codebase.
		titleStart + `(?:roadmap|epic|umbrella|tracking issue)(?:\s*:|\s+-\s)`,
		titleStart + `(?:tracking issue\s+for\b|roadmap\s+(?:for\b|to\b|(?:q[1-4]\s+)?20\d\d\b))`,
		// "… (tracking issue)", "Python 3.14 tracking issue".
		`\(tracking issue\)`,
		`\b\d+\.\d+(?:\s+support)?\s+tracking issue$`,
		// Renovate's.
		`\bdependency dashboard\b`,
		titleStart + `release\s+v?\d+\.\d+.*\b(?:checklist|tracking|plan)\b`,
	}, "|"))
)

// titleStart is the start of a title, past any emoji or punctuation.
const titleStart = `^[^\p{L}\p{N}]*`

// Triage says why an issue is not actionable, or "" when it is. pinned and
// subIssues are GitHub's own answers; false and 0 also stand for "not said".
// The first reason that applies wins, most certain first.
func Triage(title string, labels []string, pinned bool, subIssues int) string {
	found := map[string]bool{}
	for _, l := range labels {
		if reason, ok := notActionableLabels[strings.ToLower(strings.TrimSpace(l))]; ok {
			found[reason] = true
		}
	}
	t := strings.ToLower(strings.TrimSpace(title))
	switch {
	case pinned || found[NotActionablePinned]:
		return NotActionablePinned
	case found[NotActionableAnnouncement] || announcementTitle.MatchString(t):
		return NotActionableAnnouncement
	case found[NotActionableTracking] || subIssues > 0 || trackingTitle.MatchString(t):
		return NotActionableTracking
	case found[NotActionableClosedOut]:
		return NotActionableClosedOut
	}
	return ""
}
