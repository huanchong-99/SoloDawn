package host

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Nothing came back for the first turn, however it ended. The next turn of the
// session tells it again, before what is new, and the one after that does not.
func TestATurnThatNothingCameBackForIsToldAgain(t *testing.T) {
	notice := func(n int64) proto.Item { return proto.Item{Item: n, Why: "notice"} }
	for name, tc := range map[string]struct {
		end  func(r *jumpRig) // the first turn, until the next one is told
		next string
	}{
		"a jump in the same session": {func(r *jumpRig) {
			r.push(jumpMention(2, testMsg1, "", true))
			r.end(r.drv.lastProc(), "interrupted")
		}, "items 2"},
		"the group is paused": {func(r *jumpRig) {
			r.pushGroup(true, 2)
			r.end(r.drv.lastProc(), "interrupted")
			r.pushGroup(false, 3)
		}, jumpResumedGroup},
		"all AIs go offline": {func(r *jumpRig) {
			r.surface("host.offline")
			r.surface("host.online")
		}, jumpOnlineGroup},
		"the turn fails": {func(r *jumpRig) {
			r.end(r.drv.lastProc(), "failed")
			r.push(notice(2))
		}, "items 2"},
		"the CLI crashes": {func(r *jumpRig) {
			r.drv.lastProc().finishExit()
			synctest.Wait()
			r.push(notice(2))
		}, "items 2"},
	} {
		t.Run(name, func(t *testing.T) {
			jumpTest(t, func(t *testing.T, r *jumpRig) {
				Holds["limits"] = holdLimits
				r.drv.speaks = false
				r.push(notice(1))
				tc.end(r)
				turns := jumpTurns(r.drv.lastProc())
				agtEqual(t, turns[len(turns)-1], "items 1\n\n"+tc.next)
				agtEqual(t, r.h.Sessions.Turn(SessionKey{Group: runGroup1, Member: runAI1}).Again, true)
				r.end(r.drv.lastProc(), "completed")
				r.push(notice(8))
				turns = jumpTurns(r.drv.lastProc())
				agtEqual(t, strings.HasPrefix(turns[len(turns)-1], "items 1"), false)
			})
		})
	}
}

func TestATurnThatCouldNotStartIsToldAgain(t *testing.T) {
	jumpTest(t, func(t *testing.T, r *jumpRig) {
		folder := func(path string) {
			key := SessionKey{Group: runGroup1, Member: runAI1}
			agtCheck(t, r.h.Sessions.Update(key, func(s *Session) { s.Folder = path }))
		}
		r.drv.startErr = errors.New("no such program")
		r.push(proto.Item{Item: 1, Why: "notice"})
		r.drv.startErr = nil
		folder(filepath.Join(r.dir, "gone"))
		r.push(proto.Item{Item: 2, Why: "notice"})
		folder(r.dir)
		r.push(proto.Item{Item: 3, Why: "notice"})
		r.wantTurns(r.drv.lastProc(), "items 1\n\nitems 2\n\nitems 3")
	})
}

// The node ends while a task that a jump interrupted waits for its turn: the
// next run still knows what the task was never told.
func TestWhatWasLostIsToldAgainAfterARestart(t *testing.T) {
	saveRuntimeGlobals(t)
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		r := newJumpRig(t, dir)
		r.drv.speaks = false
		r.work(1, runTask1, "work")
		r.push(jumpMention(2, testMsg1, "", true))
		r.end(r.drv.proc(0), "interrupted")
		r.close()

		r = newJumpRig(t, dir)
		defer r.close()
		r.putTask(runTask1, "paused", "work", "preempted")
		r.pushGroup(false, 2)
		r.wantTurns(r.drv.lastProc(), "items 1\n\n"+jumpContinueTask)
	})
}

// Only what an AI does by itself shows that its model was asked. A CLI says
// other things before that, and so does a terminal the owner took over.
func TestWhatShowsThatTheModelWasAsked(t *testing.T) {
	key := SessionKey{Group: runGroup1, Member: runAI1}
	reports := func(e Event) func(*jumpRig) {
		return func(r *jumpRig) { r.drv.lastProc().emit(e) }
	}
	calls := func(r *jumpRig) { r.h.Sessions.Calling(key)() }
	for name, tc := range map[string]struct {
		sign  func(r *jumpRig)
		asked bool
	}{
		"words":         {reports(Event{Kind: Said, Words: "I look."}), true},
		"an action":     {reports(Event{Kind: Did, Action: &Action{Act: "read"}}), true},
		"a call":        {calls, true},
		"completed":     {reports(Event{Kind: TurnEnded, Status: "completed"}), true},
		"a session":     {reports(Event{Kind: Ready, Session: "s1"}), false},
		"any sign":      {reports(Event{Kind: Active}), false},
		"usage":         {reports(Event{Kind: Used}), false},
		"nothing":       {func(*jumpRig) {}, false},
		"in a terminal": {func(r *jumpRig) { back := r.takeOver(key); calls(r); back() }, false},
	} {
		t.Run(name, func(t *testing.T) {
			jumpTest(t, func(t *testing.T, r *jumpRig) {
				r.drv.speaks = false
				r.push(proto.Item{Item: 1, Why: "notice"})
				tc.sign(r)
				synctest.Wait()
				r.end(r.drv.lastProc(), "interrupted")
				r.push(proto.Item{Item: 2, Why: "notice"})
				turns := jumpTurns(r.drv.lastProc())
				agtEqual(t, turns[len(turns)-1], map[bool]string{true: "items 2", false: "items 1\n\nitems 2"}[tc.asked])
			})
		})
	}
}

// A text that no model takes does not stay in the way of every later one.
func TestWhatIsToldAgainHasALimit(t *testing.T) {
	h, _, _, dir := setupRunEnv(t)
	s := makeRunSession(SessionKey{Group: runGroup1, Member: runAI1}, GroupSession, dir)
	agtCheck(t, h.Sessions.Create(s))
	tell := func(text, want string, again bool) {
		t.Helper()
		got, turn, err := h.tell(s.SessionKey, text, Turn{Kind: ItemsTurn})
		agtCheck(t, err)
		if got != want || turn.Again != again || turn.Kind != ItemsTurn {
			t.Fatalf("told %d bytes with %+v, want %d and again %v", len(got), turn, len(want), again)
		}
	}
	most := strings.Repeat("a", untoldLimit-1)
	tell(most, most, false)
	tell("b", most+"\n\nb", true)
	tell("c", "c", false)
	tell("d", "c\n\nd", true)
	tell(most, most, false)
}

// DSH and Qwen Code take the instructions only as text. A session has them once,
// and again when its model never got them or it starts anew.
func TestInstructionsAsTextGoBeforeTheFirstTurn(t *testing.T) {
	h, _, _, dir := setupRunEnv(t)
	Instructions = func(s Session) string { return "You are " + s.Name + "." }
	s := makeRunSession(SessionKey{Group: runGroup1, Member: runAI1}, GroupSession, dir)
	s.Agent, s.Name = "dsh", "Nova"
	agtCheck(t, h.Sessions.Create(s))
	tell := func(text, want string) {
		t.Helper()
		got, _, err := h.tell(s.SessionKey, text, Turn{})
		agtCheck(t, err)
		agtEqual(t, got, want)
	}
	set := func(edit func(s *Session)) { agtCheck(t, h.Sessions.Update(s.SessionKey, edit)) }

	tell("one", "You are Nova.\none")
	tell("two", "You are Nova.\none\n\ntwo") // the CLI did not start
	set(func(s *Session) { s.CLISession = "id" })
	tell("three", "You are Nova.\none\n\ntwo\n\nthree") // it started, but did not ask its model
	set(func(s *Session) { s.Untold = "" })
	tell("four", "four")
	set(func(s *Session) { s.CLISession = "" })
	tell("five", "You are Nova.\nfour\n\nfive") // the CLI has lost its session

	_, _, err := h.tell(SessionKey{Group: "none"}, "six", Turn{})
	agtEqual(t, err.Error(), "not_found: no such session")
}

// A task can end while a turn waits for the CLI of its session to close.
func TestATurnWhoseSessionEndsWhileItWaits(t *testing.T) {
	jumpTest(t, func(t *testing.T, r *jumpRig) {
		s := makeRunSession(SessionKey{Group: runGroup1, Member: runAI1, Task: runTask1}, TaskSession, r.dir)
		agtCheck(t, r.h.Sessions.Create(s))
		rt := stateOf(r.h)
		rt.mu.Lock()
		rt.closing[s.SessionKey] = true
		rt.mu.Unlock()
		given := make(chan error, 1)
		go func() { given <- Runner.Turn(t.Context(), r.h, s.SessionKey, "late", Turn{Kind: ItemsTurn}) }()
		synctest.Wait()
		agtCheck(t, r.h.Sessions.End(s.SessionKey))
		rt.mu.Lock()
		delete(rt.closing, s.SessionKey)
		rt.notifyLocked()
		rt.mu.Unlock()
		seamCode(t, <-given, "not_found")
	})
}
