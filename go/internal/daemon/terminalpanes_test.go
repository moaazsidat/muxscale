package daemon

import (
	"testing"
	"time"

	"github.com/muxscale/muxscale/go/internal/attach"
)

// Regression: an agent in iTerm2, adopted through its pane, was still counted
// as wanting one, so every discovery scan -- every three seconds -- listed
// iTerm2's panes over osascript, until macOS ran out of LaunchServices
// check-ins.
func TestAnAdoptedPaneIsNotLookedUpAgain(t *testing.T) {
	m, _ := reconcileFixture(t)
	lookups := 0
	was := adoptablePanes
	adoptablePanes = func() (map[string]attach.TermTarget, error) {
		lookups++
		return map[string]attach.TermTarget{}, nil
	}
	t.Cleanup(func() { adoptablePanes = was })

	started := time.Unix(1_700_000_000, 0)
	agent := attach.Process{Pid: 4242, TTY: "ttys003", Ancestor: "iterm2", Started: started}

	m.terminalPanes([]attach.Process{agent})
	if lookups != 1 {
		t.Fatalf("an agent with no pane yet was not looked up: %d lookups", lookups)
	}

	m.mu.Lock()
	m.termctlTargets["s1"] = attach.TermTarget{Kind: attach.TermITerm2, ID: "w0t0p0", TTY: "/dev/ttys003", Pid: 4242, Started: started}
	m.mu.Unlock()
	for range 5 {
		m.terminalPanes([]attach.Process{agent})
	}
	if lookups != 1 {
		t.Errorf("an adopted pane was looked up again: %d lookups", lookups)
	}

	// A process with no terminal of its own -- one an agent started in the
	// background -- has no pane to find.
	m.terminalPanes([]attach.Process{{Pid: 5151, TTY: "??", Ancestor: "iterm2", Started: started}})
	if lookups != 1 {
		t.Errorf("a process with no terminal was looked up: %d lookups", lookups)
	}

	// The pid reused by a later process is a different agent.
	again := agent
	again.Started = started.Add(time.Hour)
	m.terminalPanes([]attach.Process{again})
	if lookups != 2 {
		t.Errorf("a new process on a reused pid was not looked up: %d lookups", lookups)
	}
}
