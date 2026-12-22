package host

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const liveRefusal = `{"re":1,"err":{"code":"forbidden","msg":"no"}}`

var (
	liveTask  = SessionKey{Group: runGroup1, Member: runAI1, Task: runTask1}
	liveGroup = SessionKey{Group: runGroup1, Member: runAI1}
)

// A liveRig is a host in a synctest bubble with a task session and the group
// session of one AI, whose events it reports itself.
type liveRig struct {
	t      *testing.T
	h      *Host
	home   *runHome
	drv    *fakeDriver
	folder string
	seen   int // the requests that sent has returned
}

func liveBubble(t *testing.T, test func(r *liveRig)) {
	t.Helper()
	saveRuntimeGlobals(t)
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		h, home, drv, shutdown := setupBubbleEnv(t, dir)
		defer shutdown()
		defer settleLive(h)
		Listeners["live"] = listenLive
		r := &liveRig{t: t, h: h, home: home, drv: drv, folder: folder}
		r.session(makeRunSession(liveTask, TaskSession, folder))
		r.session(makeRunSession(liveGroup, GroupSession, folder))
		test(r)
	})
}

func (r *liveRig) session(s Session) {
	r.t.Helper()
	if err := r.h.Sessions.Create(s); err != nil {
		r.t.Fatal(err)
	}
}

func (r *liveRig) report(events ...Event) {
	for _, e := range events {
		r.h.Report(liveTask, e)
	}
}

// began reports the start of a turn of the task with those items.
func (r *liveRig) began(turn Turn, items ...proto.Item) { r.beganIn(liveTask, turn, items...) }

func (r *liveRig) beganIn(key SessionKey, turn Turn, items ...proto.Item) {
	batch := make([]verifiedItem, len(items))
	for i, item := range items {
		batch[i].item = item
	}
	if turn.Kind == ItemsTurn {
		liveOf(r.h).give(key, batch)
	}
	r.h.Sessions.SetTurn(key, turn)
	r.h.Report(key, Event{Kind: TurnBegan})
}

// startTask has the AI call start_task in its group session, whose home does
// that before it answers, and makes the session of the task.
func (r *liveRig) startTask(answer string, before func()) SessionKey {
	r.t.Helper()
	key := liveGroup
	r.home.cmdFn = func(cmd map[string]any) (json.RawMessage, error) {
		if cmd["t"] == "task" {
			key.Task = cmd["id"].(string)
			before()
		}
		return json.RawMessage(answer), nil
	}
	s, _ := r.h.Sessions.Get(liveGroup)
	Tools["start_task"].Call(r.t.Context(), r.h, Caller{Session: s}, json.RawMessage(`{"title":"T","plan":"P"}`))
	r.session(makeRunSession(key, TaskSession, r.folder))
	return key
}

// task puts the row of the task as the home would.
func (r *liveRig) task(state, assignee string) {
	row := proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: runTask1}, Group: runGroup1, State: state, Assignee: assignee, Depends: []string{}}
	r.h.Rows.Put(runGroup1, "task", runTask1, json.RawMessage(marshalWire(row)))
}

func ended(status string) Event { return Event{Kind: TurnEnded, Status: status} }

func did(a Action) Event { return Event{Kind: Did, Action: &a} }

func mention(id proto.ID) proto.Item { return proto.Item{Why: "mention", Msg: id} }

func (r *liveRig) write(name, text string) string {
	r.t.Helper()
	file := filepath.Join(r.folder, name)
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
	return file
}

// puts waits until every step of now is due, and returns the new requests.
func (r *liveRig) puts() []proto.LivePut {
	time.Sleep(liveDelay)
	synctest.Wait()
	puts := r.home.snapshotPuts()[r.seen:]
	r.seen += len(puts)
	return puts
}

func (r *liveRig) sent() []proto.LiveStep {
	var steps []proto.LiveStep
	for _, put := range r.puts() {
		steps = append(steps, put.Steps...)
	}
	return steps
}

// want compares the steps the home got since the last call, as JSON without
// n, ai and task.
func (r *liveRig) want(want ...string) {
	r.t.Helper()
	got := liveJSON(r.sent())
	if !slices.Equal(got, want) {
		r.t.Fatalf("steps\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func liveJSON(steps []proto.LiveStep) []string {
	out := make([]string, len(steps))
	for i, step := range steps {
		step.N, step.AI, step.Task = 0, "", ""
		out[i] = strings.Replace(marshalWire(step), `"n":0,"ai":"",`, "", 1)
	}
	return out
}

func TestLiveStepsOfATurn(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		start := r.h.Now().UnixMilli()
		r.began(Turn{Kind: ItemsTurn}, mention("m1"), proto.Item{Why: "notice", Msg: "m2"})
		r.report(
			Event{Kind: Said, Words: "I look first."},
			Event{Kind: Said},
			Event{Kind: Ready, Session: "s"},
			did(Action{Act: "read", Path: filepath.Join(r.folder, "web", "bill.ts"), OK: true}),
			did(Action{Act: "search", Name: "split", OK: true}),
			did(Action{Act: "run", Name: "go test ./...", Out: "FAIL\n"}),
			did(Action{Act: "other", Name: "WebFetch", OK: true}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "web", "bill.ts"), OK: true, Diff: "@@ -1 +1,2 @@\n-a\n+b\n+c\n", Before: "a\n"}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "web", "bill.ts")}),
			ended("completed"),
		)
		puts := r.puts()
		if len(puts) != 1 || puts[0].Type != "live.put" || puts[0].Group != runGroup1 || puts[0].ID != 1 {
			t.Fatalf("requests = %+v", puts)
		}
		for i, step := range puts[0].Steps {
			if step.N != start+int64(i) || step.AI != runAI1 || step.Task != runTask1 {
				t.Fatalf("step %d = %+v, the turn began at %d", i, step, start)
			}
		}
		assertEqual(t, liveJSON(puts[0].Steps), []string{
			`{"k":"msg","msg":"m1"}`,
			`{"k":"say","text":"I look first."}`,
			`{"k":"act","text":"web/bill.ts","act":"read","ok":true}`,
			`{"k":"act","text":"split","act":"search","ok":true}`,
			`{"k":"act","text":"go test ./...","act":"run","ok":false,"more":"FAIL\n"}`,
			`{"k":"act","text":"WebFetch","act":"other","ok":true}`,
			`{"k":"act","text":"web/bill.ts","act":"edit","ok":true,"add":2,"del":1,"more":"@@ -1 +1,2 @@\n-a\n+b\n+c\n"}`,
			`{"k":"act","text":"web/bill.ts","act":"edit","ok":false}`,
			`{"k":"end","text":"completed","msgs":["m1"],"edits":1}`,
		})

		// The clock is ahead of the last step again, and the next turn counts
		// from 0. A session that is not there, and an end without a turn, give
		// nothing.
		now := r.h.Now().UnixMilli()
		r.h.Report(liveGroup, Event{Kind: TurnBegan})
		r.h.Report(liveGroup, ended("completed"))
		r.h.Report(liveGroup, ended("completed"))
		r.h.Report(SessionKey{Group: runGroup1, Member: runAI2}, Event{Kind: Said, Words: "?"})
		edits := 0
		assertEqual(t, r.sent(), []proto.LiveStep{{N: now, AI: runAI1, Kind: "end", Text: "completed", Edits: &edits}})
	})
}

// The turn that goes on after one that did not complete ends with its
// messages too; a jump in between leaves them, and a turn about something
// else drops them.
func TestLiveMessagesOfATurnThatGoesOn(t *testing.T) {
	resume := proto.Item{Why: "resume"}
	for name, c := range map[string]struct {
		next  Turn
		items []proto.Item
		want  []string
	}{
		"continued":    {next: Turn{Kind: ContinueTurn}, want: []string{`{"k":"end","text":"completed","msgs":["m1","m2"],"edits":0}`}},
		"resumed":      {next: Turn{Kind: ResumedTurn}, want: []string{`{"k":"end","text":"completed","msgs":["m1","m2"],"edits":0}`}},
		"online again": {next: Turn{Kind: OnlineTurn}, want: []string{`{"k":"end","text":"completed","msgs":["m1","m2"],"edits":0}`}},
		"replaced":     {next: Turn{Kind: ReplacedTurn}, want: []string{`{"k":"end","text":"completed","msgs":["m1","m2"],"edits":0}`}},
		"task resumed": {next: Turn{Kind: ItemsTurn}, items: []proto.Item{resume, mention("m3")}, want: []string{`{"k":"msg","msg":"m3"}`, `{"k":"end","text":"completed","msgs":["m1","m2","m3"],"edits":0}`}},
		"told again":   {next: Turn{Kind: ItemsTurn, Again: true}, items: []proto.Item{mention("m3")}, want: []string{`{"k":"msg","msg":"m3"}`, `{"k":"end","text":"completed","msgs":["m1","m2","m3"],"edits":0}`}},
		"in a jump":    {next: Turn{Kind: ItemsTurn, Again: true, Jump: true}, items: []proto.Item{mention("m3")}, want: []string{`{"k":"msg","msg":"m3"}`, `{"k":"end","text":"completed","msgs":["m1","m2","m3"],"edits":0}`}},
		"other work":   {next: Turn{Kind: ItemsTurn}, items: []proto.Item{mention("m3")}, want: []string{`{"k":"msg","msg":"m3"}`, `{"k":"end","text":"completed","msgs":["m3"],"edits":0}`}},
	} {
		t.Run(name, func(t *testing.T) {
			liveBubble(t, func(r *liveRig) {
				r.began(Turn{Kind: ItemsTurn}, mention("m1"))
				r.report(ended("interrupted"))
				r.began(Turn{Kind: ItemsTurn, Jump: true}, mention("m2"))
				r.report(ended("failed"))
				r.want(
					`{"k":"msg","msg":"m1"}`, `{"k":"end","text":"interrupted","msgs":["m1"],"edits":0}`,
					`{"k":"msg","msg":"m2"}`, `{"k":"end","text":"failed","msgs":["m2"],"edits":0}`,
				)
				r.began(c.next, c.items...)
				r.report(ended("completed"))
				r.want(c.want...)
				r.began(Turn{Kind: ContinueTurn})
				r.report(ended("completed"))
				r.want(`{"k":"end","text":"completed","edits":0}`)
			})
		})
	}
}

// A turn that cannot start has no steps. Its messages come with the turn that
// tells them again, each once.
func TestLiveMessagesOfATurnThatCouldNotStart(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		liveOf(r.h).give(liveTask, []verifiedItem{{item: mention("m1")}})
		r.began(Turn{Kind: ItemsTurn, Again: true}, mention("m2"))
		r.report(ended("completed"))
		r.want(`{"k":"msg","msg":"m1"}`, `{"k":"msg","msg":"m2"}`, `{"k":"end","text":"completed","msgs":["m1","m2"],"edits":0}`)
		liveOf(r.h).give(liveTask, []verifiedItem{{item: mention("m3")}})
		r.began(Turn{Kind: HandbackTurn, Again: true})
		r.report(ended("completed"))
		r.want(`{"k":"msg","msg":"m3"}`, `{"k":"end","text":"completed","msgs":["m3"],"edits":0}`)
	})
}

// A correction of finished work reaches the group session, which changes no
// file: its AI starts a task for it. The turns of that task name the message,
// and those of the group session do not, however they end.
func TestLiveMessagesGoOverToTheTaskThatATurnStarts(t *testing.T) {
	const started, refused = `{"re":1,"ok":true,"num":4}`, `{"re":1,"err":{"code":"conflict","msg":"no"}}`
	jump, assign := Turn{Kind: ItemsTurn, Jump: true}, proto.Item{Why: "assign"}
	end := func(status, names string) string {
		return `{"k":"end","text":"` + status + `",` + names + `"edits":0}`
	}
	liveBubble(t, func(r *liveRig) {
		group := func(events ...Event) {
			for _, e := range events {
				r.h.Report(liveGroup, e)
			}
		}
		works := func(task SessionKey, names string) {
			t.Helper()
			r.beganIn(task, Turn{Kind: ItemsTurn}, assign)
			r.h.Report(task, ended("completed"))
			r.want(end("completed", names))
		}
		none := func() {}

		// The next correction interrupts the turn after it has started its task.
		r.beganIn(liveGroup, jump, mention("c1"))
		first := r.startTask(started, none)
		group(ended("interrupted"))
		r.beganIn(liveGroup, jump, mention("c2"))
		second := r.startTask(started, none)
		group(ended("completed"))
		r.beganIn(liveGroup, Turn{Kind: ContinueTurn})
		group(ended("completed"))
		r.want(
			`{"k":"msg","msg":"c1"}`, end("interrupted", ""),
			`{"k":"msg","msg":"c2"}`, end("completed", ""),
			end("completed", ""),
		)
		works(first, `"msgs":["c1"],`)
		works(second, `"msgs":["c2"],`)
		works(first, "")

		// It interrupts the turn before that has started one: what the turn
		// that goes on has to do is not the task of the other correction.
		r.beganIn(liveGroup, jump, mention("c3"))
		group(ended("interrupted"))
		r.beganIn(liveGroup, jump, mention("c4"))
		task := r.startTask(started, none)
		group(ended("completed"))
		r.beganIn(liveGroup, Turn{Kind: ContinueTurn})
		group(ended("completed"))
		r.want(
			`{"k":"msg","msg":"c3"}`, end("interrupted", `"msgs":["c3"],`),
			`{"k":"msg","msg":"c4"}`, end("completed", ""),
			end("completed", `"msgs":["c3"],`),
		)
		works(task, `"msgs":["c4"],`)

		// It interrupts the turn while the home answers. That turn stays over.
		r.beganIn(liveGroup, jump, mention("c5"))
		task = r.startTask(started, func() { group(ended("interrupted")) })
		group(ended("completed"))
		r.beganIn(liveGroup, Turn{Kind: ContinueTurn})
		group(ended("completed"))
		r.want(`{"k":"msg","msg":"c5"}`, end("interrupted", `"msgs":["c5"],`), end("completed", ""))
		works(task, `"msgs":["c5"],`)

		// The home refuses the task: the group session answers for the message.
		r.beganIn(liveGroup, jump, mention("c6"))
		task = r.startTask(refused, none)
		group(ended("completed"))
		r.want(`{"k":"msg","msg":"c6"}`, end("completed", `"msgs":["c6"],`))
		works(task, "")
	})
}

// No turn comes after the one that submits the task, so it names what is owed
// too, also when it is a jump turn; nothing is owed after it. A jump turn that
// leaves the task open still leaves what is owed to the turn that goes on.
func TestLiveLastTurnOfATaskNamesWhatIsOwed(t *testing.T) {
	ends := func(r *liveRig) { r.drv.lastProc().emit(ended("completed")) }
	closed := func(r *liveRig) { Runner.Close(r.h, liveTask) }
	for name, c := range map[string]struct {
		state       string
		end         func(r *liveRig)
		names, next string
	}{
		"ends by itself": {"done", ends, `"msgs":["m1","m2"],`, ""},
		"is closed":      {"done", closed, `"msgs":["m1","m2"],`, ""},
		"is not over":    {"active", ends, `"msgs":["m2"],`, `"msgs":["m1"],`},
	} {
		t.Run(name, func(t *testing.T) {
			liveBubble(t, func(r *liveRig) {
				r.began(Turn{Kind: ItemsTurn}, mention("m1"))
				r.report(ended("interrupted"))
				liveOf(r.h).give(liveTask, []verifiedItem{{item: mention("m2")}})
				if err := Runner.Turn(t.Context(), r.h, liveTask, "go", Turn{Kind: ItemsTurn, Jump: true}); err != nil {
					t.Fatal(err)
				}
				r.task(c.state, runAI1)
				c.end(r)
				r.want(
					`{"k":"msg","msg":"m1"}`, `{"k":"end","text":"interrupted","msgs":["m1"],"edits":0}`,
					`{"k":"msg","msg":"m2"}`, `{"k":"end","text":"completed",`+c.names+`"edits":0}`,
				)
				r.began(Turn{Kind: ContinueTurn})
				r.report(ended("completed"))
				r.want(`{"k":"end","text":"completed",` + c.next + `"edits":0}`)
			})
		})
	}
}

// A CLI that exits in its turn reports no end; the host gives it one.
func TestLiveEndOfATurnWhoseCLIExits(t *testing.T) {
	leave := func(r *liveRig) { r.drv.lastProc().finishExit() }
	closed := func(r *liveRig) { Runner.Close(r.h, liveTask) }
	task := func(state, assignee string) func(r *liveRig) {
		return func(r *liveRig) { r.task(state, assignee) }
	}
	for name, c := range map[string]struct {
		before, end func(r *liveRig)
		want        string
	}{
		"crash":           {task("active", runAI1), leave, "failed"},
		"closed":          {task("active", runAI1), closed, "interrupted"},
		"submitted":       {task("done", runAI1), closed, "completed"},
		"done by another": {task("done", runAI2), closed, "interrupted"},
		"deaf to the stop": {task("active", runAI1), func(r *liveRig) {
			interruptSessionTurn(r.h, liveTask, "stop", "")
			time.Sleep(stopSeconds * time.Second)
		}, "interrupted"},
	} {
		t.Run(name, func(t *testing.T) {
			liveBubble(t, func(r *liveRig) {
				c.before(r)
				if err := Runner.Turn(t.Context(), r.h, liveTask, "go", Turn{Kind: ItemsTurn}); err != nil {
					t.Fatal(err)
				}
				c.end(r)
				r.want(`{"k":"end","text":"` + c.want + `","edits":0}`)
			})
		})
	}
}

// What delivery hands a session is known before its turn begins.
func TestDeliveryNotesWhatATurnGives(t *testing.T) {
	r := newDeliverRig(t, false)
	r.seedGroupAndMembers()
	r.pushItem(r.homeKey, r.homeKey.ID(), testGroup1, proto.Item{Item: 1, AI: testAI1, Why: "mention", Msg: testMsg1}, r.makeTextMsg(testMsg1, nil, "hi"))
	r.waitUntil("turn", func() bool { return len(r.runtime.recorded()) == 1 })
	lp := liveOf(r.h)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	assertEqual(t, lp.given, map[SessionKey]liveGiven{{Group: testGroup1, Member: testAI1}: {msgs: []proto.ID{testMsg1}}})
}

func TestLiveDocuments(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		edit := func(name, before, diff string) Event {
			return did(Action{Act: "edit", Path: filepath.Join(r.folder, name), OK: true, Before: before, Diff: diff})
		}
		run := did(Action{Act: "run", Name: "make", OK: true})
		const ran = `{"k":"act","text":"make","act":"run","ok":true}`

		// A new document has no earlier text, and one that was there has.
		r.write("a.md", "old\n")
		r.began(Turn{Kind: ItemsTurn})
		r.write("notes.md", "one\n")
		r.write("a.md", "new\n")
		r.report(edit("notes.md", "", "+one\n"), edit("a.md", "old\n", "@@ -1 +1 @@\n-old\n+new\n"))
		r.want(
			`{"k":"act","text":"notes.md","act":"edit","ok":true,"add":1,"del":0,"more":"@@ -0,0 +1,1 @@\n+one\n"}`,
			`{"k":"doc","text":"notes.md","more":"one\n"}`,
			`{"k":"doc","text":"a.md","more":"old\n"}`,
			`{"k":"act","text":"a.md","act":"edit","ok":true,"add":1,"del":1,"more":"@@ -1 +1 @@\n-old\n+new\n"}`,
			`{"k":"doc","text":"a.md","more":"new\n"}`,
		)

		// Two edits in a row give one version, the later; the text before is
		// known by now.
		r.report(edit("notes.md", "one\n", ""))
		r.write("notes.md", "three\n")
		r.report(edit("notes.md", "two\n", ""))
		const edited = `{"k":"act","text":"notes.md","act":"edit","ok":true}`
		r.want(edited, edited, `{"k":"doc","text":"notes.md","more":"three\n"}`)

		// A command: what it changed is sent, in the order of the names.
		r.report(run)
		r.want(ran)
		r.write("notes.md", "four\n")
		r.write("a.md", "")
		r.report(run)
		r.want(ran, `{"k":"doc","text":"a.md","more":"\n"}`, `{"k":"doc","text":"notes.md","more":"four\n"}`)

		// Too long to show, and gone.
		r.write("notes.md", strings.Repeat("x", liveDocLimit-1))
		if err := os.Remove(filepath.Join(r.folder, "a.md")); err != nil {
			t.Fatal(err)
		}
		r.report(run)
		r.want(ran, `{"k":"doc","text":"notes.md"}`)
		text := strings.Repeat("x", liveDocLimit-2)
		r.write("notes.md", text)
		r.report(run)
		r.want(ran, `{"k":"doc","text":"notes.md","more":"`+text+`"}`)

		// A group session changes no file, so its commands say nothing of what
		// the task beside it writes.
		r.h.Report(liveGroup, Event{Kind: TurnBegan})
		r.write("notes.md", "five\n")
		r.h.Report(liveGroup, run)
		r.h.Report(liveGroup, ended("completed"))
		r.want(ran, `{"k":"end","text":"completed","edits":0}`)

		// No documents: a file of another kind, one outside the folder, one an
		// edit left as it was, and one with a secret's name.
		outside := filepath.Join(filepath.Dir(r.folder), "out.md")
		r.report(
			did(Action{Act: "edit", Path: outside, OK: true, Before: "x"}),
			edit("main.go", "x", ""),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "b.md"), Before: "x"}),
			did(Action{Act: "read", Path: filepath.Join(r.folder, "b.md"), OK: true}),
			edit(".env.md", "x", "@@ -1 +1 @@\n-x\n+y\n"),
		)
		r.want(
			`{"k":"act","text":`+marshalWire(filepath.ToSlash(outside))+`,"act":"edit","ok":true}`,
			`{"k":"act","text":"main.go","act":"edit","ok":true}`,
			`{"k":"act","text":"b.md","act":"edit","ok":false}`,
			`{"k":"act","text":"b.md","act":"read","ok":true}`,
			`{"k":"act","text":".env.md","act":"edit","ok":true}`,
		)
	})
}

func liveRan(name string) (event Event, step string) {
	return did(Action{Act: "run", Name: name, OK: true}), `{"k":"act","text":"` + name + `","act":"run","ok":true}`
}

func liveEnd(edits int) string {
	return fmt.Sprintf(`{"k":"end","text":"completed","edits":%d}`, edits)
}

// A document that a command wrote follows its step. One that was there before
// is not taken for a new one: a step without a text goes ahead.
func TestLiveDocumentsOfCommands(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		run, ran := liveRan("make")
		if err := os.MkdirAll(filepath.Join(r.folder, "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		r.write("docs/old.md", "Old.\n")
		r.write("same.md", "Same.\n")
		r.began(Turn{Kind: ItemsTurn})
		r.write("docs/new.md", "New.\n")
		r.write("docs/old.md", "Changed.\n")
		r.write("bill.py", "print()\n")
		r.report(run)
		r.want(
			`{"k":"doc","text":"docs/old.md"}`, ran,
			`{"k":"doc","text":"docs/new.md","more":"New.\n"}`,
			`{"k":"doc","text":"docs/old.md","more":"Changed.\n"}`,
		)

		// The home knows both by now. A command that failed can have written
		// too, and one that wrote nothing gives nothing.
		r.write("docs/old.md", "Changed again.\n")
		r.report(did(Action{Act: "run", Name: "make"}), run, ended("completed"))
		r.want(`{"k":"act","text":"make","act":"run","ok":false}`, `{"k":"doc","text":"docs/old.md","more":"Changed again.\n"}`, ran, liveEnd(3))

		// What somebody changes between two turns is not the AI's.
		r.write("docs/new.md", "Not by the AI.\n")
		r.began(Turn{Kind: ItemsTurn})
		r.report(run, ended("completed"))
		r.want(ran, liveEnd(0))
	})
}

// A file that is moved or copied keeps its time, which may be long ago.
func TestLiveDocumentsThatKeepTheirTime(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		run, ran := liveRan("mv")
		past := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
		aged := func(name, text string) string {
			file := r.write(name, text)
			if err := os.Chtimes(file, past, past); err != nil {
				t.Fatal(err)
			}
			return file
		}
		draft, sameTime := aged("draft.md", "Draft.\n"), aged("notes.txt", "Longer notes.\n")
		aged("notes.md", "Notes.\n")
		r.began(Turn{Kind: ItemsTurn})
		for from, to := range map[string]string{draft: "rules.md", sameTime: "notes.md"} {
			if err := os.Rename(from, filepath.Join(r.folder, to)); err != nil {
				t.Fatal(err)
			}
		}
		r.report(run)
		r.want(
			`{"k":"doc","text":"notes.md"}`, ran,
			`{"k":"doc","text":"notes.md","more":"Longer notes.\n"}`, `{"k":"doc","text":"rules.md","more":"Draft.\n"}`,
		)
	})
}

// The file tool and the search know of each other's documents.
func TestLiveDocumentsOfBothWays(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		run, ran := liveRan("sed")
		edit := func(name, before string) Event {
			return did(Action{Act: "edit", Path: filepath.Join(r.folder, name), OK: true, Before: before})
		}
		if err := os.Mkdir(filepath.Join(r.folder, ".github"), 0o700); err != nil {
			t.Fatal(err)
		}
		r.write("there.md", "There.\n")
		r.write(".github/help.md", "Help.\n")
		r.began(Turn{Kind: ItemsTurn})

		// The command after an edit finds nothing. The CLI did not tell the
		// text before; that there was one is known all the same.
		r.write("there.md", "Edited.\n")
		r.write(".github/help.md", "More help.\n")
		r.report(edit("there.md", ""), edit(".github/help.md", "Help.\n"), run, ended("completed"))
		r.want(
			`{"k":"doc","text":"there.md"}`, `{"k":"act","text":"there.md","act":"edit","ok":true}`, `{"k":"doc","text":"there.md","more":"Edited.\n"}`,
			`{"k":"doc","text":".github/help.md","more":"Help.\n"}`, `{"k":"act","text":".github/help.md","act":"edit","ok":true}`, `{"k":"doc","text":".github/help.md","more":"More help.\n"}`,
			ran, liveEnd(2),
		)

		// A document the home was told of is looked at also where the search
		// does not go.
		r.began(Turn{Kind: ItemsTurn})
		r.write(".github/help.md", "Even more help.\n")
		r.report(run, ended("completed"))
		r.want(ran, `{"k":"doc","text":".github/help.md","more":"Even more help.\n"}`, liveEnd(1))

		// The look after a command finds what an edit beside it wrote. That is
		// one change.
		r.began(Turn{Kind: ItemsTurn})
		r.write("beside.md", "Beside.\n")
		r.report(run, edit("beside.md", ""), ended("completed"))
		r.want(ran, `{"k":"act","text":"beside.md","act":"edit","ok":true}`, `{"k":"doc","text":"beside.md","more":"Beside.\n"}`, liveEnd(1))
	})
}

// A command that changed many documents checked them out. Only those the home
// was told of are sent and counted.
func TestLiveDocumentsOfACheckout(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		run, ran := liveRan("git pull")
		checkout := func(from, to int, text string) (steps []string) {
			for i := from; i <= to; i++ {
				r.write(fmt.Sprintf("%d.md", i), text+"\n")
				steps = append(steps, fmt.Sprintf(`{"k":"doc","text":"%d.md","more":"%s\n"}`, i, text))
			}
			return steps
		}
		r.began(Turn{Kind: ItemsTurn})
		few := checkout(1, liveDocsAtOnce, "One.")
		r.report(run)
		r.want(append([]string{ran}, few...)...)
		known := len(few) - 1
		many := checkout(2, liveDocsAtOnce+2, "Two of them.")
		r.report(run, ended("completed"))
		r.want(slices.Concat([]string{ran}, many[:known], []string{liveEnd(len(few) + known)})...)
	})
}

// A command that was stopped with its turn may not be reported. What it wrote
// is sent with the end of the turn, before the next one takes it for old.
func TestLiveDocumentsOfAStoppedCommand(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		r.began(Turn{Kind: ItemsTurn})
		r.write("plan.md", "Plan.\n")
		r.report(ended("interrupted"), ended("interrupted"))
		r.want(`{"k":"doc","text":"plan.md","more":"Plan.\n"}`, `{"k":"end","text":"interrupted","edits":1}`)
	})
}

// The home folder of the user, and a folder that holds it, are not searched:
// what the file tool did not name stays unseen there.
func TestLiveDocumentsInTheHomeFolder(t *testing.T) {
	for _, home := range []string{".", "people/kim"} {
		t.Run(home, func(t *testing.T) {
			liveBubble(t, func(r *liveRig) {
				dir := filepath.Join(r.folder, home)
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"HOME", "USERPROFILE"} {
					r.t.Setenv(name, dir)
				}
				run, ran := liveRan("make")
				r.began(Turn{Kind: ItemsTurn})
				r.write("letter.md", "Not the AI's.\n")
				edit := did(Action{Act: "edit", Path: r.write("plan.md", "One.\n"), OK: true})
				r.report(edit, run)
				r.want(`{"k":"act","text":"plan.md","act":"edit","ok":true}`, `{"k":"doc","text":"plan.md","more":"One.\n"}`, ran)
				r.write("plan.md", "Two of them.\n")
				r.report(run, ended("completed"))
				r.want(ran, `{"k":"doc","text":"plan.md","more":"Two of them.\n"}`, liveEnd(2))
			})
		})
	}
}

func TestListDocs(t *testing.T) {
	folder := filepath.Join(t.TempDir(), ".project")
	for _, name := range []string{
		"a.md", "docs/b.md", "docs/deep/c.md", "a.txt", ".env.md", ".hidden.md", "folder.md/d.md",
		".git/e.md", "docs/.cache/f.md", "web/node_modules/g/h.md", ".github/told.md", ".github/untold.md",
	} {
		file := filepath.Join(folder, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), os.WriteFile(file, []byte(name), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	docs := listDocs(folder, []string{"a.md", ".github/told.md", "gone.md"})
	assertEqual(t, slices.Sorted(maps.Keys(docs)), []string{".github/told.md", ".hidden.md", "a.md", "docs/b.md", "docs/deep/c.md", "folder.md/d.md"})
	if size := docs["docs/b.md"].size; size != int64(len("docs/b.md")) {
		t.Errorf("docs/b.md has %d bytes in the list", size)
	}
	assertEqual(t, listDocs(filepath.Join(folder, "gone"), nil), docList{})
}

func TestLiveMasksSecrets(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		r.write("keys.md", "key "+runSecret+"\n")
		r.report(
			Event{Kind: Said, Words: "I use " + runSecret + " now."},
			did(Action{Act: "run", Name: "login " + runSecret, OK: true, Out: "with " + runSecret}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "keys.md"), OK: true, Before: "old " + runSecret, Diff: "@@ -1 +1 @@\n-old " + runSecret + "\n+key " + runSecret + "\n"}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "prod.txt"), OK: true, Diff: "@@ -1 +1,4 @@\n # local\n A=1\n+API_KEY=2\n+B=3\n+end\n"}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "plain.txt"), OK: true, Diff: "+A=1\n+B=2\n+C=3\n"}),
		)
		r.want(
			`{"k":"say","text":"I use [redacted] now."}`,
			`{"k":"act","text":"login [redacted]","act":"run","ok":true,"more":"with [redacted]"}`,
			`{"k":"doc","text":"keys.md","more":"old [redacted]"}`,
			`{"k":"act","text":"keys.md","act":"edit","ok":true,"add":1,"del":1,"more":"@@ -1 +1 @@\n-old [redacted]\n+key [redacted]\n"}`,
			`{"k":"doc","text":"keys.md","more":"key [redacted]\n"}`,
			`{"k":"act","text":"prod.txt","act":"edit","ok":true,"add":3,"del":0,"more":"@@ -1 +1,4 @@\n # local\n [redacted]\n+end\n"}`,
			`{"k":"act","text":"plain.txt","act":"edit","ok":true,"add":3,"del":0,"more":"@@ -0,0 +1,3 @@\n+A=1\n+B=2\n+C=3\n"}`,
		)
	})
}

func TestSecretFile(t *testing.T) {
	for name, want := range map[string]bool{
		".env": true, "web/.env.local": true, "cert.pem": true, "a/id.key": true, "/etc/ssl/a.key": true,
		"my.env": false, "env": false, "pem": false, "a.key/notes.md": false, "": false,
	} {
		if got := secretFile(name); got != want {
			t.Errorf("secretFile(%q) = %v", name, got)
		}
	}
}

func TestLiveHunks(t *testing.T) {
	for diff, want := range map[string]struct {
		hunks          string
		added, deleted int
	}{
		"+a\n+b":   {"@@ -0,0 +1,2 @@\n+a\n+b", 2, 0},
		"-a\n-b\n": {"@@ -1,2 +0,0 @@\n-a\n-b\n", 0, 2},
		"@@ -1 +1 @@\n-a\n\\ No newline at end of file\n+b\n\\ No newline at end of file\n": {"@@ -1 +1 @@\n-a\n+b\n", 1, 1},
		"@@ -1,2 +1,1 @@\n a\n-b\n@@ -9 +8,2 @@\n c\n+@d\n":                                 {"@@ -1,2 +1,1 @@\n a\n-b\n@@ -9 +8,2 @@\n c\n+@d\n", 1, 1},
	} {
		if hunks, added, deleted := liveHunks(diff); hunks != want.hunks || added != want.added || deleted != want.deleted {
			t.Errorf("liveHunks(%q) = %q %d %d", diff, hunks, added, deleted)
		}
	}
}

// Every limit counts the bytes of the JSON text, quotes and escapes included.
func TestLiveLimits(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		long := strings.Repeat("é", liveSayLimit)
		r.report(
			Event{Kind: Said, Words: long + "end"},
			did(Action{Act: "run", Name: "go " + long, Out: "start" + long}),
			did(Action{Act: "run", Name: "go", OK: true, Out: "start" + long}),
			did(Action{Act: "edit", Path: filepath.Join(r.folder, "a.txt"), OK: true, Diff: "@@ -0,0 +1 @@\n+" + long + "\n+last\n"}),
		)
		steps := r.sent()
		words := ""
		for _, step := range steps[:len(steps)-3] {
			words += step.Text
		}
		run, worked, edit := steps[len(steps)-3], steps[len(steps)-2], steps[len(steps)-1]
		if words != long+"end" || len(steps) != 6 || len(marshalWire(steps[0].Text)) != liveSayLimit {
			t.Fatalf("%d steps, %d bytes of words, the first %d", len(steps), len(words), len(steps[0].Text))
		}
		if len(marshalWire(run.Text)) != liveTextLimit-1 || !strings.HasPrefix(run.Text, "go é") {
			t.Fatalf("command of %d bytes: %.10q", len(run.Text), run.Text)
		}
		for more, limit := range map[string]int{run.More: 4096, worked.More: 1024} {
			if len(marshalWire(more)) != limit || !strings.HasSuffix(more, "é") {
				t.Fatalf("output of %d bytes, want %d", len(marshalWire(more)), limit)
			}
		}
		if len(marshalWire(edit.More)) != liveDiffLimit || !strings.HasPrefix(edit.More, "@@ -0,0 +1 @@\n+é") || *edit.Add != 2 {
			t.Fatalf("diff of %d bytes, %d lines added", len(marshalWire(edit.More)), *edit.Add)
		}
	})
}

func TestShortenJSONText(t *testing.T) {
	for _, c := range []struct {
		text, begin, end string
	}{
		{"", "", ""},
		{"abcdef", "abcdef", "abcdef"},
		{"abcdefg", "abcdef", "bcdefg"},
		{"a\nb\nc", "a\nb\n", "\nb\nc"},
		{"\n\n\n\n", "\n\n\n", "\n\n\n"},
		{"éééé", "ééé", "ééé"},
		{"a世界世b", "a世", "世b"},
		{"\x01ab", "\x01", "ab"},
	} {
		if got, cut := shortenJSONText(c.text, 8); got != c.begin || cut != (c.begin != c.text) {
			t.Errorf("the beginning of %q is %q, %v", c.text, got, cut)
		}
		if got := endOfJSONText(c.text, 8); got != c.end {
			t.Errorf("the end of %q is %q", c.text, got)
		}
	}
}

func TestLiveFileNames(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(root, "project")
	if name, inside := liveFile(folder, filepath.Join(folder, "docs", "a.md")); name != "docs/a.md" || !inside {
		t.Errorf("a file in the folder is %q, %v", name, inside)
	}
	for _, file := range []string{filepath.Join(root, "a.md"), filepath.Join(root, "gone", "a.md"), folder + "2", ""} {
		if name, inside := liveFile(folder, file); name != filepath.ToSlash(file) || inside {
			t.Errorf("liveFile(%q) = %q, %v", file, name, inside)
		}
	}
}

func said(words string) Event { return Event{Kind: Said, Words: words} }

func liveSay(words string) string { return `{"k":"say","text":"` + words + `"}` }

// Steps wait half a second at most, and a home has one request at a time.
func TestLivePutsOneAtATime(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		release := make(chan struct{})
		r.home.putFn = func(proto.LivePut) (json.RawMessage, error) {
			<-release
			return json.RawMessage(`{"re":1,"ok":true}`), nil
		}
		r.report(said("a"))
		time.Sleep(499 * time.Millisecond)
		synctest.Wait()
		r.report(said("b"))
		assertEqual(t, len(r.home.snapshotPuts()), 0)
		r.want(liveSay("a"), liveSay("b"))
		r.report(said("c"))
		r.want()
		close(release)
		r.want(liveSay("c"))
		assertEqual(t, liveOf(r.h).sending, map[string]bool{}) // it waits for nothing
	})
}

// A step without an answer goes again, the same, when the home is connected
// again: a document with the text it had.
func TestLiveSendsAgainAfterABreak(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		file := r.write("a.md", "one\n")
		broken := r.home
		broken.putFn = func(proto.LivePut) (json.RawMessage, error) {
			close(broken.done)
			return nil, errors.New("the connection ended")
		}
		r.report(did(Action{Act: "edit", Path: file, OK: true}))
		first := r.sent()
		r.write("a.md", "two\n")
		r.report(said("still here"))
		assertEqual(t, len(r.sent()), 0)

		r.home, r.seen = newRunHome("local"), 0
		r.h.Attach("home-dev", r.home)
		again := r.sent()
		assertEqual(t, again[:2], first)
		assertEqual(t, liveJSON(again[1:]), []string{`{"k":"doc","text":"a.md","more":"one\n"}`, liveSay("still here")})
		r.want()
	})
}

// An error over a connection that stays open is tried again too.
func TestLiveSendsAgainOnTheSameConnection(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		r.home.putFn = func(proto.LivePut) (json.RawMessage, error) {
			r.home.putFn = nil
			return nil, errors.New("no answer")
		}
		r.report(said("a"))
		r.want(liveSay("a"))
		r.want(liveSay("a"))
		r.want()
	})
}

// A home that refuses gets nothing more of that group until it is connected
// again; other groups go on.
func TestLiveIsSilentForAGroupItsHomeRefuses(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		other := SessionKey{Group: runGroup2, Member: runAI2}
		r.session(makeRunSession(other, GroupSession, r.folder))
		away := makeRunSession(SessionKey{Group: runGroup1, Member: runAI2}, GroupSession, r.folder)
		away.Home = "other-dev"
		r.session(away)
		elsewhere := newRunHome("local")
		r.h.Attach("other-dev", elsewhere)
		refuse := func(put proto.LivePut) (json.RawMessage, error) {
			if put.Group == runGroup1 {
				return json.RawMessage(liveRefusal), nil
			}
			return json.RawMessage(`{"re":1,"ok":true}`), nil
		}
		r.home.putFn, elsewhere.putFn = refuse, refuse
		file := r.write("a.md", "one\n")
		edit := did(Action{Act: "edit", Path: file, OK: true, Before: "none\n"})
		steps := []string{`{"k":"doc","text":"a.md","more":"none\n"}`, `{"k":"act","text":"a.md","act":"edit","ok":true}`, `{"k":"doc","text":"a.md","more":"one\n"}`}
		r.h.Report(away.SessionKey, said("a"))
		r.report(edit)
		r.want(steps...)
		assertEqual(t, len(elsewhere.snapshotPuts()), 1)

		r.report(edit, said("b"))
		r.h.Report(other, said("c"))
		r.want(liveSay("c"))

		// The connection to this home says nothing of the other one. What the
		// home is told of a document starts from the beginning.
		r.home.putFn, elsewhere.putFn = nil, nil
		r.h.Attach("home-dev", r.home)
		r.h.Report(away.SessionKey, said("d"))
		r.report(edit)
		r.want(steps...)
		assertEqual(t, len(elsewhere.snapshotPuts()), 1)
	})
}

// Connecting again changes nothing for a group that was not refused.
func TestLiveKnowsItsDocumentsAfterABreak(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		edit := did(Action{Act: "edit", Path: r.write("a.md", "one\n"), OK: true})
		r.report(edit)
		r.sent()
		r.h.Attach("home-dev", r.home)
		r.report(edit)
		r.want(`{"k":"act","text":"a.md","act":"edit","ok":true}`)
	})
}

// More than a ctl message holds goes in several requests, each as full as it
// can be.
func TestLivePutsFitAMessage(t *testing.T) {
	step := func(size int) proto.LiveStep {
		return proto.LiveStep{Kind: "doc", More: strings.Repeat("x", size-len(marshalWire(proto.LiveStep{Kind: "doc", More: "x"}))+1)}
	}
	base := len(marshalWire(livePut(runGroup1, []proto.LiveStep{})))
	rest := ctlLimit - base - 1 - 40_000 - 1
	fits, over := []proto.LiveStep{step(40_000), step(rest)}, []proto.LiveStep{step(40_000), step(rest + 1)}
	if put := livePut(runGroup1, fits); len(put.Steps) != 2 || frameSize(put) != ctlLimit-1 {
		t.Errorf("%d steps in %d bytes", len(put.Steps), frameSize(put))
	}
	if put := livePut(runGroup1, over); len(put.Steps) != 1 {
		t.Errorf("%d steps in %d bytes", len(put.Steps), frameSize(put))
	}
	liveBubble(t, func(r *liveRig) {
		words := strings.Repeat("x", 9*(liveSayLimit-2))
		r.report(said(words))
		puts := r.puts()
		if len(puts) != 2 || len(puts[0].Steps) != 7 || len(puts[1].Steps) != 2 || puts[1].Steps[0].N != puts[0].Steps[6].N+1 {
			t.Fatalf("%d requests, the first of %d steps", len(puts), len(puts[0].Steps))
		}
	})
}

// A refusal in the middle of a long queue drops the rest of it.
func TestLiveRefusalDropsWhatWaits(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		r.home.putFn = func(proto.LivePut) (json.RawMessage, error) {
			r.report(said("later"))
			return json.RawMessage(liveRefusal), nil
		}
		r.report(said(strings.Repeat("x", 9*(liveSayLimit-2))))
		assertEqual(t, len(r.puts()), 1)
		assertEqual(t, len(r.puts()), 0)
	})
}

// After Settle nothing is sent, and no goroutine starts.
func TestLiveSettles(t *testing.T) {
	liveBubble(t, func(r *liveRig) {
		r.report(said("a"))
		settleLive(r.h)
		r.report(said("b"))
		r.h.Attach("home-dev", r.home)
		r.want()
	})
}
