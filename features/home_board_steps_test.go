//go:build acceptance

package features

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The shared fixture of the group board (planning/steps/board-acceptance.md):
// one home with the tables of a node over a store in memory, which every home
// feature of the board uses. A step file gets the world of its scenario with
// homeBoard(sc) and adds its own steps on it; the steps below are the common
// ones, each registered once, here.
//
// A Given writes its rows straight into the store (seed), so no feature
// needs the commands of another unit to set its scene. The home starts with
// the first step that needs it. A seed after that stops the home and the next
// step starts it again from the store: what a home keeps in memory only (the
// wake-up counts, the quiet periods it has told) begins anew, as after a
// restart of the node. A step that needs the rules of the home on rows it
// makes up gives them to result instead, which runs them through the running
// home as the result of an event.
//
// The common steps say "the board home answers ..." and "the board home has
// queued ...": "the home answers ..." and "the home has queued ..." are steps
// of home_brief_test.go, and the suite refuses a step that two files define.
//
// The names of this file start with homeBoard, and no other step file adds
// one: each has a prefix of its own (internal/home/README.md, "The files of
// the units").
//
// Names. People are Alex (owner) and Bob (member). The AIs are "secretary",
// "ai-one", "ai-two" and "ai-three", all Alex's, on the computer "laptop".
// A requirement is "REQ-<num>", a task "task <num>", an entry "E<n>", the
// brief of a requirement "brief REQ-<num>": id gives the id of each.

func init() {
	stepSets["home_board_fixture"] = func(sc *godog.ScenarioContext, _ fixtures) { homeBoardSteps(sc, homeBoard(sc)) }
}

const (
	homeBoardClock = 1763600000000 // the home's clock when a scenario begins, in Unix milliseconds
	// homeBoardResult is the event whose result is the home.Result it is given.
	homeBoardResult = "board fixture result"
)

var (
	homeBoardMu     sync.Mutex
	homeBoardWorlds = map[*godog.ScenarioContext]*homeBoardWorld{}
)

// homeBoard returns the world of the board fixture for the scenario of sc:
// the same value for every step set of one scenario.
func homeBoard(sc *godog.ScenarioContext) *homeBoardWorld {
	homeBoardMu.Lock()
	defer homeBoardMu.Unlock()
	if w := homeBoardWorlds[sc]; w != nil {
		return w
	}
	clear(homeBoardWorlds)
	w := &homeBoardWorld{ids: map[string]string{}, keys: map[string]identity.Key{}}
	w.clock.Store(homeBoardClock)
	homeBoardWorlds[sc] = w
	afterScenario(sc)(func() {
		w.stop()
		if w.db != nil {
			w.db.Close()
		}
		homeBoardMu.Lock()
		delete(homeBoardWorlds, sc)
		homeBoardMu.Unlock()
	})
	return w
}

// dropHomeBoard forgets sc once its step sets have registered: when -run skips
// a scenario subtest, godog never runs After hooks and retaining sc keeps every
// compiled step regexp of the skipped scenario live.
func dropHomeBoard(sc *godog.ScenarioContext) {
	homeBoardMu.Lock()
	delete(homeBoardWorlds, sc)
	homeBoardMu.Unlock()
}

// homeBoardWorld is the home of a board scenario.
type homeBoardWorld struct {
	clock atomic.Int64 // the home's clock, in Unix milliseconds
	db    *store.Store
	loop  *home.Loop // nil while the home is stopped
	ghost *home.Conn // a connection that is gone: a Sync on it waits for the group and sends nothing
	group string
	keys  map[string]identity.Key // the devices: "Alex" and "Bob" (their browsers), "laptop", "node"
	ids   map[string]string       // the id of every member, requirement, task, entry and brief, by its name
	peers map[string]*homeBoardPeer
	nonce int
	seen  int64 // the number of the last inbox item a step looked at

	// code and said are the answer of the last command: "" for ok, else the
	// error code and its sentence. num is its result field num.
	code, said string
	num        int

	mu       sync.Mutex
	reported []error // what the loop reported and no step has returned yet
}

// homeBoardPeer is one connection of a device to the home.
type homeBoardPeer struct {
	conn   *home.Conn
	client homeFrameClient
	re     int64
}

func (p *homeBoardPeer) next() ([]byte, error) {
	return recvFrame(p.client.ch, 10*time.Second, p.client.saw, frameBrief)
}

// rows reads the next frame, which is a push of rows.
func (p *homeBoardPeer) rows() ([]json.RawMessage, error) {
	raw, err := p.next()
	if err != nil {
		return nil, err
	}
	var push proto.Rows
	if err := json.Unmarshal(raw, &push); err != nil || push.Type != "rows" {
		return nil, fmt.Errorf("got %s (%v); want a rows frame", raw, err)
	}
	return push.Rows, nil
}

func homeBoardSteps(sc *godog.ScenarioContext, w *homeBoardWorld) {
	sc.Step(`^a board home$`, w.open)
	sc.Step(`^a board home with requirement REQ-1 in work$`, w.openInWork)
	sc.Step(`^"([^"]*)" has an? (open|waiting|closed|vetoed) (claim|agreement|blocked entry|question|decision) (E\d+)(?: on "([^"]*)")?(?: for task (\d+))?(?: behind (E\d+))?$`,
		func(by, status, kind, label, what, task, behind string) error {
			return w.putEntry(label, by, kind, status, func(e *proto.BoardRow) {
				e.What, e.Task, e.Wait = what, w.ids["task "+task], w.ids[behind]
			})
		})
	sc.Step(`^"([^"]*)" wrote an? (open|waiting|closed|vetoed) (claim|agreement|blocked entry|question|decision) (E\d+)(?: on "([^"]*)")?(?: for task (\d+))? (\d+) (minutes?|hours?) ago$`,
		func(by, status, kind, label, what, task string, n int, unit string) error {
			at := w.now().Add(-homeBoardSpan(n, unit)).UnixMilli()
			return w.putEntry(label, by, kind, status, func(e *proto.BoardRow) {
				e.What, e.Task, e.Timestamp, e.At = what, w.ids["task "+task], at, at
			})
		})
	sc.Step(`^(E\d+) has (\d+) versions$`, func(label string, n int) error {
		for v := 2; v <= n; v++ {
			text := label + ", version " + strconv.Itoa(v)
			if err := w.nextEntry(label, "", func(e *proto.BoardRow) { e.Text = text }); err != nil {
				return err
			}
		}
		return nil
	})
	sc.Step(`^the archived requirement (REQ-\d+) with the entry (E\d+)$`, func(req, entry string) error {
		num, _ := strconv.Atoi(strings.TrimPrefix(req, "REQ-")) // the pattern gives digits
		if err := w.putReq(num, "An earlier request", "archived", nil); err != nil {
			return err
		}
		return w.putEntry(entry, "ai-one", "claim", "open", func(e *proto.BoardRow) { e.Req, e.What = w.id(req), "old.go" })
	})
	sc.Step(`^the requirement (REQ-\d+) is archived$`, func(label string) error {
		req, err := w.req(label)
		if err != nil {
			return err
		}
		at := w.clock.Load()
		req.Stage, req.Archived = "archived", &at
		return w.seed(home.RowOf(req))
	})
	sc.Step(`^"([^"]*)" has been (working|waiting|dormant|takeover|paused|limited|offline) for (\d+) (minutes?|hours?)$`,
		func(name, state string, n int, unit string) error {
			return w.setMember(name, state, homeBoardSpan(n, unit))
		})
	sc.Step(`^"([^"]*)" went (offline|limited) (\d+) (minutes?|hours?) ago$`,
		func(name, state string, n int, unit string) error {
			return w.setMember(name, state, homeBoardSpan(n, unit))
		})
	sc.Step(`^task (\d+) is (queued|active|paused|failed|cancelled)$`,
		func(n int, state string) error { return w.setTask(n, state, 0, nil) })
	sc.Step(`^task (\d+) and task (\d+) are done$`, func(first, second int) error {
		return errors.Join(w.setTask(first, "done", 0, nil), w.setTask(second, "done", 0, nil))
	})
	sc.Step(`^task (\d+) has been paused for (\d+) (minutes?|hours?)$`,
		func(n, span int, unit string) error { return w.setTask(n, "paused", homeBoardSpan(span, unit), nil) })
	sc.Step(`^task (\d+) is active with (no wait|wait approval|wait decision|wait confirm|wait reviewer) and was last active (\d+) (minutes?|hours?) ago$`,
		func(n int, wait string, span int, unit string) error {
			at := w.now().Add(-homeBoardSpan(span, unit)).UnixMilli()
			return w.setTask(n, "active", 0, func(t *proto.TaskRow) {
				t.Thread.Count, t.Thread.Last = 1, &proto.ThreadMessage{By: t.Assignee, Kind: "progress", Timestamp: at}
				if kind, waits := strings.CutPrefix(wait, "wait "); waits {
					t.Wait = &proto.TaskWait{Kind: kind, Since: at}
				}
			})
		})
	sc.Step(`^the timers run$`, w.tick)
	sc.Step(`^(\d+) (?:more )?(minutes?|hours?|days?) pass(?:es)? and the timers run$`, func(n int, unit string) error {
		w.pass(homeBoardSpan(n, unit))
		return w.tick()
	})
	sc.Step(`^the board home answers ok$`, func() error { return w.answered("") })
	sc.Step(`^the board home answers "([^"]*)"$`, w.answered)
	sc.Step(`^the board home has queued "([^"]*)"$`, w.queued)
	sc.Step(`^the board home has queued no item$`, func() error { return w.queued("") })
	sc.Step(`^(E\d+) is "([^"]*)"$`, func(label, status string) error {
		e, err := w.entry(label)
		if err == nil && e.Status != status {
			err = fmt.Errorf("%s is %q, version %d by %s", label, e.Status, e.Rev, w.name(e.Ed))
		}
		return err
	})
	sc.Step(`^(REQ-\d+) is at stage "([^"]*)"$`, func(label, stage string) error {
		r, err := w.req(label)
		if err == nil && r.Stage != stage {
			err = fmt.Errorf("%s is at stage %q", label, r.Stage)
		}
		return err
	})
}

// homeBoardSpan is n minutes, hours or days.
func homeBoardSpan(n int, unit string) time.Duration {
	switch unit[0] {
	case 'h':
		return time.Duration(n) * time.Hour
	case 'd':
		return time.Duration(n) * 24 * time.Hour
	}
	return time.Duration(n) * time.Minute
}

func (w *homeBoardWorld) now() time.Time { return time.UnixMilli(w.clock.Load()) }

// pass moves the home's clock on.
func (w *homeBoardWorld) pass(d time.Duration) { w.clock.Add(d.Milliseconds()) }

// id is the id that the fixture gives a name, the same in every scenario.
func (w *homeBoardWorld) id(name string) string {
	if w.ids[name] == "" {
		w.ids[name] = string(exampleID("board " + name))
	}
	return w.ids[name]
}

// name is the name of an id of the fixture, or the id itself.
func (w *homeBoardWorld) name(id string) string {
	for name, held := range w.ids {
		if held == id {
			return name
		}
	}
	return id
}

// open is "a board home": the group with Alex, Bob, the secretary and the
// three working AIs, in the store of a home that has not started yet.
func (w *homeBoardWorld) open() error {
	db, err := store.Open(":memory:")
	if err != nil {
		return err
	}
	w.db, w.group = db, w.id("group")
	for _, name := range []string{"Alex", "Bob", "node", "laptop"} {
		w.keys[name] = exampleKey("board " + name)
	}
	bob, err := logEntry(w.keys["Bob"], w.keys["Bob"], 1, "add", w.keys["Bob"])
	if err != nil {
		return err
	}
	var entry proto.DeviceEntry
	if err := proto.Decode([]byte(bob.Payload), &entry); err != nil {
		return err
	}
	ms := w.clock.Load()
	rows := []home.Row{
		home.RowOf(proto.GroupRow{
			RowHeader: proto.RowHeader{Type: "group", ID: w.group}, Name: "Website", Home: w.keys["node"].ID(),
			Secretary: w.id("secretary"), Pass: 90, PassFoundation: 70,
			Limits: proto.Limits{Rounds: 10, WakesPerHour: 20, TurnMinutes: 60, Failures: 3, ReviewRounds: 5,
				AskDepth: 4, AskWaitS: 45, ApprovalWaitS: 600, IdleNoticeMinutes: 30},
			Created: ms,
		}),
		w.personRow("Alex", "owner"), w.personRow("Bob", "member"),
		home.RowOf(proto.DeviceRow{RowHeader: proto.RowHeader{Type: "device", ID: w.keys["Bob"].ID() + ":1"}, DeviceChange: entry.DeviceChange, Env: bob}),
	}
	for _, name := range []string{"secretary", "ai-one", "ai-two", "ai-three"} {
		rows = append(rows, home.RowOf(proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.id(name)}, Group: w.group, Kind: "ai",
				User: w.keys["Alex"].ID(), Name: name, LastSeen: ms},
			CLI: "claude", Host: w.keys["laptop"].ID(), HostName: "laptop", Workspace: "/work/" + name, Secretary: name == "secretary",
			Account: "personal", Allow: []string{}, Approvers: []string{w.keys["Alex"].ID()}, State: "waiting", Since: ms, Path: "direct",
			Profile: proto.Profile{Tier: "standard"},
		}))
	}
	return w.seed(rows...)
}

func (w *homeBoardWorld) personRow(name, role string) home.Row {
	return home.RowOf(proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.id(name)}, Group: w.group, Kind: "human",
			User: w.keys[name].ID(), Name: name, LastSeen: w.clock.Load()},
		Role: role,
	})
}

// openInWork is "a board home with requirement REQ-1 in work": REQ-1 "Show
// the connection path" of Alex at stage working, its confirmed brief, task 1
// of "ai-one" (reviewer "ai-two", active at work) and task 2 of "ai-two"
// (reviewer "ai-one", queued behind task 1).
func (w *homeBoardWorld) openInWork() error {
	if err := w.open(); err != nil {
		return err
	}
	if err := w.putReq(1, "Show the connection path", "working", nil); err != nil {
		return err
	}
	if err := w.putTask(1, "REQ-1", "ai-one", "ai-two", "active", nil); err != nil {
		return err
	}
	return w.putTask(2, "REQ-1", "ai-two", "ai-one", "queued", func(t *proto.TaskRow) { t.Depends = []string{w.id("task 1")} })
}

// putReq seeds the requirement REQ-<num> of Alex at a stage, with a
// confirmed brief of the secretary as its one card, and raises the group's
// counter to num. change, when not nil, has the last word on the row.
func (w *homeBoardWorld) putReq(num int, title, stage string, change func(*proto.ReqRow)) error {
	label, ms := "REQ-"+strconv.Itoa(num), w.clock.Load()
	alex := w.id("Alex")
	body, err := marshalNoEscape(proto.BriefBody{
		Title: title, Goal: title, Criteria: []string{"It works"}, Scope: proto.BriefScope{In: []string{}, Out: []string{}},
		Tasks: []proto.BriefTask{}, Pass: 90, Requester: alex, Req: w.id(label),
	})
	if err != nil {
		return err
	}
	brief := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: w.id("brief " + label)}, Group: w.group, By: w.id("secretary"), Kind: "brief",
		Timestamp: ms, Mentions: []string{alex}, Body: body, State: &proto.CardState{Status: "confirmed", By: &alex, At: &ms},
	}
	req := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: w.id(label)}, Group: w.group, Num: num, Title: title, Stage: stage,
		Requester: alex, Cards: []string{brief.ID}, Cost: []proto.ReqCost{}, Cap: 200, Created: ms,
	}
	if stage == "archived" {
		req.Archived = &ms
	}
	if change != nil {
		change(&req)
	}
	var group proto.GroupRow
	if err := w.row("group", w.group, &group); err != nil {
		return err
	}
	group.Reqs = max(group.Reqs, num)
	return w.seed(home.RowOf(group), home.RowOf(brief), home.RowOf(req))
}

// putTask seeds task <num> (T-<num>) of a requirement, "" for a task of
// General, with its task message: active at work, or in another state as
// setTask writes it.
func (w *homeBoardWorld) putTask(num int, req, assignee, reviewer, state string, change func(*proto.TaskRow)) error {
	id, ms := w.id("task "+strconv.Itoa(num)), w.clock.Load()
	task := proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: w.group, Num: num, Title: "Part " + strconv.Itoa(num), Origin: "brief",
		Req: w.ids[req], Brief: w.ids["brief "+req], State: "active", Step: "work", Assignee: w.id(assignee), Reviewer: w.ids[reviewer],
		Pass: 90, Depends: []string{}, Stats: proto.TaskStats{Started: ms}, Created: ms,
	}
	body, err := marshalNoEscape(proto.TaskBody{Task: id})
	if err != nil {
		return err
	}
	msg := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: id}, Group: w.group, By: "system", Kind: "task",
		Timestamp: ms, Mentions: []string{}, Body: body}
	homeBoardTaskState(&task, state, ms, w.id("Alex"))
	if change != nil {
		change(&task)
	}
	return w.seed(home.RowOf(task), home.RowOf(msg))
}

// homeBoardTaskState gives a task row a state as the task machine leaves
// it, since that time.
func homeBoardTaskState(t *proto.TaskRow, state string, since int64, by string) {
	t.State, t.Wait = state, nil
	switch state {
	case "queued":
		t.Wait = &proto.TaskWait{Kind: "depends", Since: since}
	case "paused":
		t.Wait = &proto.TaskWait{Kind: "manual", Since: since, By: by}
	case "done", "cancelled":
		t.Stats.Ended = &since
	}
}

// setTask seeds a task in another state, which it has been in for that
// long. change, when not nil, has the last word on the row.
func (w *homeBoardWorld) setTask(num int, state string, age time.Duration, change func(*proto.TaskRow)) error {
	task, err := w.task(num)
	if err != nil {
		return err
	}
	homeBoardTaskState(&task, state, w.now().Add(-age).UnixMilli(), w.id("Alex"))
	if change != nil {
		change(&task)
	}
	return w.seed(home.RowOf(task))
}

// setMember seeds an AI in a state that began that long ago.
func (w *homeBoardWorld) setMember(name, state string, age time.Duration) error {
	var ai proto.AIMemberRow
	if err := w.row("member", w.id(name), &ai); err != nil {
		return err
	}
	ai.State, ai.Since = state, w.now().Add(-age).UnixMilli()
	return w.seed(home.RowOf(ai))
}

// putEntry seeds the entry <label> as its first version, which the member
// by wrote now, with that version's rev row. It belongs to REQ-1 when the
// scenario has one, else to General, whose row comes with it. change, when
// not nil, has the last word on the entry.
func (w *homeBoardWorld) putEntry(label, by, kind, status string, change func(*proto.BoardRow)) error {
	ms, req := w.clock.Load(), w.group
	if w.ids["REQ-1"] != "" {
		req = w.ids["REQ-1"]
	}
	e := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: w.id(label)}, Group: w.group, Req: req, Kind: strings.TrimSuffix(kind, " entry"),
		Status: status, Rev: 1, Text: label, By: w.id(by), Timestamp: ms, Ed: w.id(by), At: ms, Refs: []string{}, To: []string{},
	}
	if change != nil {
		change(&e)
	}
	rows := []home.Row{home.RowOf(e), home.RowOf(homeBoardRev(e))}
	_, general, err := w.find("req", w.group)
	if err != nil {
		return err
	}
	if e.Req == w.group && !general {
		rows = append(rows, home.RowOf(proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: w.group}, Group: w.group, Title: "General",
			Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}, Created: ms}))
	}
	return w.seed(rows...)
}

// nextEntry seeds the next version of an entry: change makes it from the
// entry as it stands, and the member by wrote it now: "system" for the
// home, "" for the entry's author.
func (w *homeBoardWorld) nextEntry(label, by string, change func(*proto.BoardRow)) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	change(&e)
	e.Rev, e.At = e.Rev+1, w.clock.Load()
	switch by {
	case "":
		e.Ed = e.By
	case "system":
		e.Ed = by
	default:
		e.Ed = w.id(by)
	}
	return w.seed(home.RowOf(e), home.RowOf(homeBoardRev(e)))
}

// homeBoardRev is the version row of an entry as it stands.
func homeBoardRev(e proto.BoardRow) proto.RevRow {
	return proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: e.ID + ":" + strconv.Itoa(e.Rev)}, Group: e.Group, Entry: e.ID, Req: e.Req, N: e.Rev,
		Kind: e.Kind, Status: e.Status, Text: e.Text, By: e.Ed, Timestamp: e.At, Refs: e.Refs, To: e.To, OK: e.OK,
		What: e.What, Wait: e.Wait, Veto: e.Veto, Why: e.Why,
	}
}

// seed writes rows straight into the store, under the next sequence numbers
// and without a rule of the home. It stops a home that runs.
func (w *homeBoardWorld) seed(rows ...home.Row) error {
	w.stop()
	ms := w.clock.Load()
	return w.db.Write(func(tx *store.Tx) error {
		seq, _, err := tx.Counters(w.group)
		if err != nil {
			return err
		}
		sealed := (&home.State{Seq: seq}).Seal(home.Result{Rows: rows})
		if sealed.Answer.Code != "" {
			return errors.New("a seeded row was refused: " + sealed.Msg)
		}
		for _, r := range sealed.Rows {
			if _, err := tx.NextSeq(w.group); err != nil {
				return err
			}
			if err := r.Put(tx, w.group, ms); err != nil {
				return err
			}
			if task, ok := r.Value().(proto.TaskRow); ok {
				err = tx.RaiseNum(w.group, task.Num)
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// start starts the home on the store, with the tables of a node, unless it
// runs.
func (w *homeBoardWorld) start() error {
	if w.loop != nil {
		return nil
	}
	keys := []identity.Key{w.keys["Alex"], w.keys["node"], w.keys["laptop"]}
	if _, err := homeLog(keys); err != nil {
		return err
	}
	tables := home.NodeTables()
	tables.Events = maps.Clone(tables.Events)
	tables.Events[homeBoardResult] = func(_ *home.State, _ home.Disk, _ int64, event any) home.Result { return event.(home.Result) }
	loop, err := home.StartLoop(home.LoopConfig{
		Store: w.db, Home: w.keys["node"].ID(), Owner: w.keys["Alex"].ID(), Tables: tables,
		Logs: func(user string) *identity.Log {
			log, _ := homeLog(keys) // it was made once above
			if log.User != user {
				return nil
			}
			return log
		},
		Now: w.now,
		Report: func(err error) {
			w.mu.Lock()
			defer w.mu.Unlock()
			w.reported = append(w.reported, err)
		},
	})
	if err != nil {
		return err
	}
	w.loop, w.peers = loop, map[string]*homeBoardPeer{}
	w.ghost = loop.Attach("a ghost", newHomeFrameClient(1))
	loop.Detach(w.ghost)
	return nil
}

// stop closes a home that runs.
func (w *homeBoardWorld) stop() {
	if w.loop != nil {
		w.loop.Close()
		w.loop, w.peers = nil, nil
	}
}

// settle waits until the home has done everything it was given, and returns
// what its loop reported since the last time.
func (w *homeBoardWorld) settle() error {
	if w.loop != nil {
		w.loop.Sync(w.ghost, proto.Sync{Group: w.group})
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	err := errors.Join(w.reported...)
	w.reported = nil
	return err
}

// attach gives a device a new connection to the home.
func (w *homeBoardWorld) attach(device string) (*homeBoardPeer, error) {
	if err := w.start(); err != nil {
		return nil, err
	}
	client := newHomeFrameClient(256)
	return &homeBoardPeer{conn: w.loop.Attach(w.keys[device].ID(), client), client: client}, nil
}

// signer is the device that speaks for a person or an AI, by its name in
// keys: a person's own browser, and the laptop for an AI.
func (w *homeBoardWorld) signer(who string) string {
	if _, person := w.keys[who]; person {
		return who
	}
	return "laptop"
}

// header is the head of a home command that who sends now: a person, or an
// AI, which its payload then names in as.
func (w *homeBoardWorld) header(t, who string) proto.HomeCommand {
	w.nonce++
	h := proto.HomeCommand{Type: t, Nonce: exampleID("board nonce " + strconv.Itoa(w.nonce)), Timestamp: w.clock.Load(), Group: proto.ID(w.group)}
	if w.signer(who) != who {
		h.As = proto.ID(w.id(who))
	}
	return h
}

// send signs a command for who, hands it to the home and waits for the
// answer, which it leaves in code, said and num.
func (w *homeBoardWorld) send(who string, payload any) error {
	raw, err := marshalNoEscape(payload)
	if err != nil {
		return err
	}
	return w.sendSigned(who, w.keys[w.signer(who)].Sign(string(raw)))
}

// sendSigned is send for a command that is signed already: to send one again.
func (w *homeBoardWorld) sendSigned(who string, env proto.Envelope) error {
	device := w.signer(who)
	if err := w.start(); err != nil {
		return err
	}
	if w.peers[device] == nil {
		p, err := w.attach(device)
		if err != nil {
			return err
		}
		w.peers[device] = p
	}
	p := w.peers[device]
	p.re++
	w.loop.Cmd(p.conn, p.re, env)
	raw, err := p.next()
	if err != nil {
		return err
	}
	var answer struct {
		Re  int64            `json:"re"`
		Err *proto.WireError `json:"err"`
		Num int              `json:"num"`
	}
	if err := json.Unmarshal(raw, &answer); err != nil || answer.Re != p.re {
		return fmt.Errorf("got %s (%v); want the answer to request %d", raw, err, p.re)
	}
	w.code, w.said, w.num = "", "", answer.Num
	if answer.Err != nil {
		w.code, w.said = answer.Err.Code, answer.Err.Message
	}
	return w.settle()
}

// answered checks the answer of the last command: "" for ok, else its code.
func (w *homeBoardWorld) answered(code string) error {
	if w.code != code {
		return fmt.Errorf("the board home answered %q (%s); want %q", w.code, w.said, code)
	}
	return nil
}

// result runs a result through the running home as the result of an event:
// the finishers run on it, and it is sealed, written and pushed.
func (w *homeBoardWorld) result(res home.Result) error {
	if err := w.start(); err != nil {
		return err
	}
	w.loop.Event(homeBoardResult, res)
	return w.settle()
}

// tick runs the timers of the home at its clock.
func (w *homeBoardWorld) tick() error {
	if err := w.start(); err != nil {
		return err
	}
	w.loop.Tick(w.now())
	return w.settle()
}

// homeBoardRead is what a read of the group gave before synced.
type homeBoardRead struct {
	reset bool
	rows  []json.RawMessage
	seq   int64
}

// read gives a device a new connection that reads the group from since and
// watches it from then on, only the state rows with stateOnly.
func (w *homeBoardWorld) read(device string, since int64, stateOnly bool) (*homeBoardPeer, homeBoardRead, error) {
	var got homeBoardRead
	p, err := w.attach(device)
	if err != nil {
		return nil, got, err
	}
	w.loop.Sync(p.conn, proto.Sync{Request: proto.Request{Type: "sync", ID: 1}, Group: w.group, Since: since, StateOnly: stateOnly})
	for {
		raw, err := p.next()
		if err != nil {
			return nil, got, err
		}
		var frame struct {
			Type string            `json:"t"`
			Rows []json.RawMessage `json:"rows"`
			Seq  int64             `json:"seq"`
		}
		if err := json.Unmarshal(raw, &frame); err != nil {
			return nil, got, err
		}
		switch frame.Type {
		case "reset":
			got.reset = true
		case "rows":
			got.rows = append(got.rows, frame.Rows...)
		case "synced":
			got.seq = frame.Seq
			return p, got, nil
		default:
			return nil, got, fmt.Errorf("the read was answered %s", raw)
		}
	}
}

// names lists the rows of one type among rows by their names in the
// fixture, in their order: "REQ-1, REQ-2". A version is "E1:2".
func (w *homeBoardWorld) names(rows []json.RawMessage, r string) string {
	var names []string
	for _, raw := range rows {
		var h proto.RowHeader
		json.Unmarshal(raw, &h) // a row the home sent
		if h.Type == r {
			entry, n, _ := strings.Cut(h.ID, ":")
			names = append(names, strings.TrimSuffix(w.name(entry)+":"+n, ":"))
		}
	}
	return strings.Join(names, ", ")
}

// find reads one row of the store and reports whether the store holds it.
func (w *homeBoardWorld) find(r, id string) (raw json.RawMessage, found bool, err error) {
	err = w.db.Write(func(tx *store.Tx) (err error) {
		raw, err = tx.Row(w.group, r, id)
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	return raw, err == nil, err
}

// row reads one row of the store into v, once the home has done what it
// was given. It is an error when the home has reported one, or when the
// store does not hold the row.
func (w *homeBoardWorld) row(r, id string, v any) error {
	if err := w.settle(); err != nil {
		return err
	}
	raw, found, err := w.find(r, id)
	if err != nil {
		return err
	}
	if !found {
		return fmt.Errorf("the store holds no %s %s", r, w.name(id))
	}
	return json.Unmarshal(raw, v)
}

func (w *homeBoardWorld) task(num int) (t proto.TaskRow, err error) {
	return t, w.row("task", w.id("task "+strconv.Itoa(num)), &t)
}

func (w *homeBoardWorld) req(label string) (r proto.ReqRow, err error) {
	return r, w.row("req", w.id(label), &r)
}

func (w *homeBoardWorld) entry(label string) (e proto.BoardRow, err error) {
	return e, w.row("board", w.id(label), &e)
}

// rev reads version n of an entry.
func (w *homeBoardWorld) rev(label string, n int) (v proto.RevRow, err error) {
	return v, w.row("rev", w.id(label)+":"+strconv.Itoa(n), &v)
}

func (w *homeBoardWorld) msg(id string) (m proto.MsgRow, err error) {
	return m, w.row("msg", id, &m)
}

// holds reports whether the store holds the row with that name: a
// requirement ("REQ-1"), a task ("task 1"), a brief ("brief REQ-1"), an
// entry ("E1") or a version of one ("E1:2").
func (w *homeBoardWorld) holds(name string) (bool, error) {
	entry, version, isVersion := strings.Cut(name, ":")
	r, id := "board", w.id(entry)
	switch {
	case isVersion:
		r, id = "rev", id+":"+version
	case strings.HasPrefix(name, "REQ-"):
		r = "req"
	case strings.HasPrefix(name, "task "):
		r = "task"
	case strings.HasPrefix(name, "brief "):
		r = "msg"
	}
	_, found, err := w.find(r, id)
	return found, err
}

// items returns the inbox items that the home has queued since the last
// call, oldest first, as they are stored.
func (w *homeBoardWorld) items() ([]proto.Item, error) {
	if err := w.settle(); err != nil {
		return nil, err
	}
	var queued []store.Item
	err := w.db.Write(func(tx *store.Tx) (err error) {
		queued, err = tx.Queued(w.group)
		return err
	})
	var items []proto.Item
	for _, q := range queued {
		if q.ID <= w.seen {
			continue
		}
		var it proto.Item
		err = errors.Join(err, json.Unmarshal(q.Env, &it))
		items, w.seen = append(items, it), q.ID
	}
	return items, err
}

// queued checks the items queued since the last check, written as "why
// member" and, for an item that has one, its code: "meet ai-two, notice
// secretary meeting_ended". "" is no item.
func (w *homeBoardWorld) queued(want string) error {
	items, err := w.items()
	if err != nil {
		return err
	}
	var got []string
	for _, it := range items {
		got = append(got, strings.TrimSpace(it.Why+" "+w.name(string(it.AI))+" "+it.Code))
	}
	if strings.Join(got, ", ") != want {
		return fmt.Errorf("the board home has queued %q; want %q", strings.Join(got, ", "), want)
	}
	return nil
}
