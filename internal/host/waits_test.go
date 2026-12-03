package host

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// timedOut is the failure of a wait that ran out: its time, what it was for,
// and the last 20 of what it saw.
func timedOut(d time.Duration, what string, saw []string) string {
	return fmt.Sprintf("timed out after %s waiting for %s; saw %d: %s", d, what, len(saw), strings.Join(saw[max(0, len(saw)-20):], ", "))
}

// sessionStates lists the sessions of h and their states.
func sessionStates(h *Host) string {
	var out []string
	for _, s := range h.Sessions.All() {
		out = append(out, fmt.Sprintf("%s/%s:%s", s.Member, s.Task, s.State))
	}
	return strings.Join(out, " ")
}

// poll calls check every millisecond until it returns "". What it returns
// instead is what it saw; each reading that differs from the one before is
// listed when the wait runs out.
func poll(t testing.TB, d time.Duration, what string, check func() string) {
	t.Helper()
	var saw []string
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	timeout := time.After(d)
	for {
		got := check()
		if got == "" {
			return
		}
		if len(saw) == 0 || saw[len(saw)-1] != got {
			saw = append(saw, got)
		}
		select {
		case <-tick.C:
		case <-timeout:
			t.Fatal(pollTimedOut(d, what, saw))
		}
	}
}

// pollTimedOut is the failure of poll. A d of 0 or less comes from a deadline
// that had passed before the wait began, and the failure says so rather than
// "after -1s" (issues.md 2026-12-03, A8.1).
func pollTimedOut(d time.Duration, what string, saw []string) string {
	if d <= 0 {
		return timedOut(0, fmt.Sprintf("%s: no time was left, its deadline had passed %s before the wait began", what, (-d).Round(time.Millisecond)), saw)
	}
	return timedOut(d, what, saw)
}

func TestPollTimedOutSaysWhenNoTimeWasLeft(t *testing.T) {
	if got, want := pollTimedOut(-1200*time.Millisecond, "x", []string{"n"}), "timed out after 0s waiting for x: no time was left, its deadline had passed 1.2s before the wait began; saw 1: n"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got, want := pollTimedOut(time.Second, "x", nil), "timed out after 1s waiting for x; saw 0: "; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
