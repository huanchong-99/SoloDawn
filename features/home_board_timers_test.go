//go:build acceptance

package features

import (
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["home_board_timers"] = func(sc *godog.ScenarioContext, _ fixtures) { homeBtimerSteps(sc, homeBoard(sc)) }
}

func homeBtimerSteps(sc *godog.ScenarioContext, w *homeBoardWorld) {
	sc.Step(`^a board home with requirement (REQ-\d+) in work and the group paused$`, func(label string) error {
		return homeBtimerOpenPaused(w, label)
	})
	sc.Step(`^(E\d+) is "([^"]*)" and the board home has queued no item$`, func(label, status string) error {
		return homeBtimerStatusAndEmpty(w, label, status)
	})
	sc.Step(`^(E\d+) is "([^"]*)" with why "([^"]*)", version (\d+), written by "([^"]*)"$`, func(label, status, why string, rev int, by string) error {
		return homeBtimerEntryMeta(w, label, status, why, rev, by)
	})
	sc.Step(`^the board home holds version (\d+) of (E\d+) as a rev row$`, func(rev int, label string) error {
		return homeBtimerHoldsRev(w, label, rev)
	})
	sc.Step(`^the board home has queued "(\S+) (\S+) (\S+)" naming (E\d+) and (REQ-\d+)$`, func(why, name, code, entry, req string) error {
		return homeBtimerQueuedNamingReq(w, why, name, code, entry, req)
	})
	sc.Step(`^the board home's task (\d+) is done and the timers run$`, func(n int) error {
		return homeBtimerFinishTaskAndTick(w, n)
	})
	sc.Step(`^(E\d+) is "([^"]*)" with why "([^"]*)" and the board home has queued no notice$`, func(label, status, why string) error {
		return homeBtimerClosedNoNotice(w, label, status, why)
	})
	sc.Step(`^task (\d+) gets the assignee "([^"]*)" and the reviewer "([^"]*)" and the timers run$`, func(n int, assignee, reviewer string) error {
		return homeBtimerReassignAndTick(w, n, assignee, reviewer)
	})
	sc.Step(`^a claim of ([A-Za-z0-9_-]+) without a task is "([^"]*)" after (\d+) (minutes?|hours?)$`, func(who, status string, n int, unit string) error {
		return homeBtimerTasklessClaim(w, who, status, n, unit)
	})
	sc.Step(`^the board home has queued "(\S+) (\S+) (\S+)" naming (E\d+), and nothing for (E\d+) or (E\d+)$`, func(why, name, code, entry, _, _ string) error {
		return homeBtimerQueuedNamingEntry(w, why, name, code, entry)
	})
	sc.Step(`^"([^"]*)" changes the text of (E\d+), (\d+) (minutes?|hours?) pass(?:es)? and the timers run$`, func(who, label string, n int, unit string) error {
		return homeBtimerEditAndTick(w, who, label, n, unit)
	})
	sc.Step(`^the board home has queued "(\S+) (\S+) (\S+)" naming (E\d+)$`, func(why, name, code, entry string) error {
		return homeBtimerQueuedNamingEntry(w, why, name, code, entry)
	})
	sc.Step(`^an open blocked entry of the same age is told the same way$`, func() error {
		return homeBtimerBlockedParity(w)
	})
}

func homeBtimerOpenPaused(w *homeBoardWorld, label string) error {
	if label != "REQ-1" {
		return fmt.Errorf("unexpected requirement %q", label)
	}
	if err := w.openInWork(); err != nil {
		return err
	}
	var grp proto.GroupRow
	if err := w.row("group", w.group, &grp); err != nil {
		return err
	}
	grp.Paused = &proto.GroupPause{By: w.id("Alex"), At: w.clock.Load()}
	return w.seed(home.RowOf(grp))
}

func homeBtimerStatusAndEmpty(w *homeBoardWorld, label, status string) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	if e.Status != status {
		return fmt.Errorf("%s is %q; want %q", label, e.Status, status)
	}
	return w.queued("")
}

type btimerMeta struct {
	status, why string
	rev         int
	ed          string
}

type btimerRev struct {
	entry       string
	n           int
	status, why string
}

func homeBtimerEntryMeta(w *homeBoardWorld, label, status, why string, rev int, by string) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	wantBy := by
	if by != "system" {
		wantBy = w.id(by)
	}
	if (btimerMeta{e.Status, e.Why, e.Rev, e.Ed}) != (btimerMeta{status, why, rev, wantBy}) {
		return fmt.Errorf("%s is %q why %q rev %d ed %q; want %q why %q rev %d ed %q",
			label, e.Status, e.Why, e.Rev, w.name(e.Ed), status, why, rev, by)
	}
	return nil
}

func homeBtimerHoldsRev(w *homeBoardWorld, label string, rev int) error {
	v, err := w.rev(label, rev)
	if err != nil {
		return err
	}
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	if (btimerRev{v.Entry, v.N, v.Status, v.Why}) != (btimerRev{e.ID, rev, e.Status, e.Why}) {
		return fmt.Errorf("rev %s:%d = %+v; entry = %+v", label, rev, v, e)
	}
	return nil
}

// homeBtimerOneItem checks that the home has queued one item since the last
// check, with that why, recipient and code, and returns it.
func homeBtimerOneItem(w *homeBoardWorld, why, name, code string) (proto.Item, error) {
	items, err := w.items()
	if err != nil {
		return proto.Item{}, err
	}
	if len(items) != 1 || items[0].Why != why || string(items[0].AI) != w.id(name) || items[0].Code != code {
		return proto.Item{}, fmt.Errorf("the board home has queued %+v; want %s %s %s", items, why, name, code)
	}
	return items[0], nil
}

func homeBtimerQueuedNamingReq(w *homeBoardWorld, why, name, code, entry, req string) error {
	it, err := homeBtimerOneItem(w, why, name, code)
	if err != nil {
		return err
	}
	if it.Entry != proto.ID(w.id(entry)) || it.Req != proto.ID(w.id(req)) {
		return fmt.Errorf("item = %+v; want entry %s and req %s", it, entry, req)
	}
	return nil
}

func homeBtimerQueuedNamingEntry(w *homeBoardWorld, why, name, code, entry string) error {
	it, err := homeBtimerOneItem(w, why, name, code)
	if err != nil {
		return err
	}
	if it.Entry != proto.ID(w.id(entry)) {
		return fmt.Errorf("item entry = %q; want %s (%q)", it.Entry, entry, w.id(entry))
	}
	return nil
}

func homeBtimerFinishTaskAndTick(w *homeBoardWorld, n int) error {
	task, err := w.task(n)
	if err != nil {
		return err
	}
	homeBoardTaskState(&task, "done", w.clock.Load(), w.id("Alex"))
	if err := w.result(home.Result{Rows: []home.Row{home.RowOf(task)}}); err != nil {
		return err
	}
	return w.tick()
}

func homeBtimerClosedNoNotice(w *homeBoardWorld, label, status, why string) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	if e.Status != status || e.Why != why {
		return fmt.Errorf("%s is %q with why %q; want %q with why %q", label, e.Status, e.Why, status, why)
	}
	items, err := w.items()
	if err != nil {
		return err
	}
	if slices.ContainsFunc(items, func(it proto.Item) bool { return it.Why == "notice" }) {
		return fmt.Errorf("unexpected notice queued: %+v", items)
	}
	return nil
}

func homeBtimerReassignAndTick(w *homeBoardWorld, n int, assignee, reviewer string) error {
	task, err := w.task(n)
	if err != nil {
		return err
	}
	task.Assignee, task.Reviewer = w.id(assignee), w.id(reviewer)
	if err := w.result(home.Result{Rows: []home.Row{home.RowOf(task)}}); err != nil {
		return err
	}
	return w.tick()
}

func homeBtimerTasklessClaim(w *homeBoardWorld, who, status string, n int, unit string) error {
	if err := w.putEntry("Alex's claim", who, "claim", "open", func(e *proto.BoardRow) { e.What = "c.go" }); err != nil {
		return err
	}
	w.pass(homeBoardSpan(n, unit))
	if err := w.tick(); err != nil {
		return err
	}
	got, err := w.entry("Alex's claim")
	if err != nil {
		return err
	}
	if got.Status != status {
		return fmt.Errorf("taskless claim is %q; want %q", got.Status, status)
	}
	return w.queued("")
}

// The next two steps write versions by hand: a fixture seed restarts the home
// and clears State.stale, which would hide a broken once-per-version check.
func homeBtimerEditAndTick(w *homeBoardWorld, who, label string, n int, unit string) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	e.Rev++
	e.Text = e.Text + " v" + strconv.Itoa(e.Rev)
	e.Ed, e.At = w.id(who), w.clock.Load()
	if err := w.result(home.Result{Rows: []home.Row{home.RowOf(e), home.RowOf(homeBoardRev(e))}}); err != nil {
		return err
	}
	w.pass(homeBoardSpan(n, unit))
	return w.tick()
}

func homeBtimerBlockedParity(w *homeBoardWorld) error {
	at := w.now().Add(-29 * time.Minute).UnixMilli()
	e := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: w.id("E7")}, Group: w.group, Req: w.id("REQ-1"),
		Kind: "blocked", Status: "open", Rev: 1, Text: "waiting on E5",
		By: w.id("ai-two"), Timestamp: at, Ed: w.id("ai-two"), At: at,
		Refs: []string{w.id("E5")}, To: []string{}, Task: w.id("task 2"),
	}
	steps := []func() error{
		func() error {
			return w.result(home.Result{Rows: []home.Row{home.RowOf(e), home.RowOf(homeBoardRev(e))}})
		},
		w.tick,
		func() error { return w.queued("") },
		func() error { w.pass(time.Minute); return w.tick() },
		func() error { return homeBtimerQueuedNamingEntry(w, "notice", "secretary", "board_stale", "E7") },
		func() error { w.pass(2 * time.Hour); return w.tick() },
		func() error { return w.queued("") },
		func() error { return homeBtimerEditAndTick(w, "ai-two", "E7", 30, "minutes") },
		func() error { return homeBtimerQueuedNamingEntry(w, "notice", "secretary", "board_stale", "E7") },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}
	return nil
}
