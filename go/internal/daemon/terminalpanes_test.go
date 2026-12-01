package daemon

import (
	"errors"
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
	// (Looked up straight away: it is new.)
	again := agent
	again.Started = started.Add(time.Hour)
	m.terminalPanes([]attach.Process{again})
	if lookups != 2 {
		t.Errorf("a new process on a reused pid was not looked up: %d lookups", lookups)
	}
}

// Regression: iTerm2 answered with a session list that did not pair up, the
// lookup failed, nothing was adopted, and the next scan three seconds later
// asked again -- for as long as the agent ran.
func TestAFruitlessLookupWaitsBeforeTheNext(t *testing.T) {
	m, _ := reconcileFixture(t)
	lookups := 0
	was := adoptablePanes
	adoptablePanes = func() (map[string]attach.TermTarget, error) {
		lookups++
		return nil, errors.New("iTerm2 reported 10 session ids and 11 ttys")
	}
	t.Cleanup(func() { adoptablePanes = was })

	started := time.Unix(1_700_000_000, 0)
	agent := attach.Process{Pid: 4242, TTY: "ttys003", Ancestor: "iterm2", Started: started}
	for range 10 {
		m.terminalPanes([]attach.Process{agent})
	}
	if lookups != 1 {
		t.Fatalf("a failed lookup was repeated on the next scans: %d lookups", lookups)
	}

	// A new agent is looked for at once, not made to wait.
	other := attach.Process{Pid: 4343, TTY: "ttys004", Ancestor: "iterm2", Started: started}
	m.terminalPanes([]attach.Process{agent, other})
	if lookups != 2 {
		t.Errorf("a new agent was not looked up: %d lookups", lookups)
	}

	// After paneRetry, the first is tried again.
	m.mu.Lock()
	for k := range m.paneLookups {
		m.paneLookups[k] = time.Now().Add(-paneRetry)
	}
	m.mu.Unlock()
	m.terminalPanes([]attach.Process{agent, other})
	if lookups != 3 {
		t.Errorf("a waiting agent was not looked up again after %v: %d lookups", paneRetry, lookups)
	}
}
