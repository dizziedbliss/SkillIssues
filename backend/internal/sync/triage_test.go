package sync

import "testing"

func TestTriage(t *testing.T) {
	cases := []struct {
		name      string
		title     string
		labels    []string
		pinned    bool
		subIssues int
		want      string
	}{
		// The two reported cases.
		{name: "bernstein #6346", title: "Contributor recognition: how the LinkedIn posts, opt-in and the soft gate work", labels: []string{"size/s", "docs", "pinned"}, want: NotActionablePinned},
		{name: "fastapi #10370", title: "🚀 Roadmap", want: NotActionableTracking},

		{name: "pinned on GitHub", title: "Welcome", pinned: true, want: NotActionablePinned},
		{name: "parent of sub-issues", title: "Rework the parser", subIssues: 3, want: NotActionableTracking},
		{name: "epic label", title: "Rework the parser", labels: []string{" Epic "}, want: NotActionableTracking},
		{name: "meta prefix", title: "[Meta] Python 3.14 support", want: NotActionableTracking},
		{name: "tracking issue inside", title: "Python 3.14 tracking issue", want: NotActionableTracking},
		{name: "roadmap with year", title: "Roadmap 2027", want: NotActionableTracking},
		{name: "tracking issue for", title: "Tracking issue for async closures", want: NotActionableTracking},
		{name: "tracking issue colon", title: "Tracking Issue: stabilise the parser", want: NotActionableTracking},
		{name: "tracking issue in brackets", title: "Free-threading support (tracking issue)", want: NotActionableTracking},
		{name: "bracketed tracking", title: "[Tracking] Windows port", want: NotActionableTracking},
		{name: "epic prefix", title: "Epic: new settings screen", want: NotActionableTracking},
		{name: "renovate", title: "Dependency Dashboard", want: NotActionableTracking},
		{name: "release checklist", title: "Release v2.1 checklist", want: NotActionableTracking},
		{name: "tip", title: "TIP: how to run the tests", want: NotActionableAnnouncement},
		{name: "bracketed announcement", title: "[Announcement] we moved", want: NotActionableAnnouncement},
		{name: "announcement label", title: "We moved", labels: []string{"Announcement"}, want: NotActionableAnnouncement},
		{name: "wontfix", title: "Support Python 2", labels: []string{"wontfix"}, want: NotActionableClosedOut},
		{name: "duplicate", title: "Crash on start", labels: []string{"bug", "duplicate"}, want: NotActionableClosedOut},

		// Near misses that are real tasks.
		{name: "roadmap page", title: "Add a roadmap page to the docs"},
		{name: "tracking pixel", title: "Fix tracking pixel bug"},
		{name: "meta tags", title: "Meta tags missing on the landing page"},
		{name: "tracking as a verb", title: "Tracking of downloads is off by one"},
		{name: "epic as a word", title: "Epic Games launcher is not detected"},
		{name: "tipping", title: "Tipping calculator rounds wrong"},
		{name: "tip without colon", title: "Tip percentage ignores tax"},
		{name: "news feature", title: "News feed shows duplicates"},
		{name: "ordinary labels", title: "Add DOCX parser", labels: []string{"good first issue", "question", "news-feed"}},
		// "tracking issue" in the middle or at the end of a bug report, and
		// words that double as component names in "scope: subject" titles.
		{name: "mouse tracking", title: "Mouse tracking issue on Wayland"},
		{name: "eye tracking", title: "Fix eye tracking issue when head moves"},
		{name: "time tracking", title: "Time tracking issue: totals wrong"},
		{name: "ends with tracking issue", title: "Fix object tracking issue"},
		{name: "meta scope", title: "meta: update CI to Node 22"},
		{name: "Meta the company", title: "Meta: Llama 3 support"},
		{name: "meta description", title: "Meta description is missing"},
		{name: "tracking scope", title: "tracking: pixel not firing"},
		{name: "tracking issue words", title: "Tracking issue numbers is broken"},
		{name: "news scope", title: "News: article page crashes"},
		{name: "news bracket", title: "[news] Feed doesn't load"},
		{name: "epic scope word", title: "Epic launcher: login fails"},
		{name: "empty"},
	}
	for _, c := range cases {
		if got := Triage(c.title, c.labels, c.pinned, c.subIssues); got != c.want {
			t.Errorf("%s: Triage(%q, %v) = %q, want %q", c.name, c.title, c.labels, got, c.want)
		}
	}
}
