//go:build acceptance

package features

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The steps of features/home_board.feature (A12.4 to A12.15): the commands
// board put, ok and veto, and what the home makes of them, on the world of
// the board fixture (home_board_steps_test.go). A member writes through the
// real commands; what a scenario needs before that is seeded.

func init() {
	stepSets["home_board"] = func(sc *godog.ScenarioContext, _ fixtures) {
		homeBputSteps(sc, &homeBputWorld{homeBoardWorld: homeBoard(sc)})
	}
}

// homeBputWorld is the world of the board fixture with the commands of the
// written entries.
type homeBputWorld struct {
	*homeBoardWorld
	asked []proto.Item // what the questions of the last "asks" step have queued
}

func homeBputSteps(sc *godog.ScenarioContext, w *homeBputWorld) {
	sc.Step(`^"([^"]*)" writes the (claim|agreement|blocked entry|question|decision) (E\d+)(?: in (REQ-\d+))?(?: on "([^"]*)")?(?: for task (\d+))?(?: about "([^"]*)")?(?: to "([^"]*)")?(?: with the text "([^"]*)")?$`,
		func(who, kind, label, req, what, task, refs, to, text string) error {
			return w.write(who, label, func(p *proto.BoardPut) {
				p.Kind, p.What, p.Task = strings.TrimSuffix(kind, " entry"), what, proto.ID(w.ids["task "+task])
				p.Refs, p.To = w.list(refs), w.list(to)
				if req != "" {
					p.Req = proto.ID(w.id(req))
				}
				if text != "" {
					p.Text = text
				}
			})
		})
	sc.Step(`^"([^"]*)" puts (an? [a-z0-9 ]+) on the board$`, w.writeForm)
	sc.Step(`^"([^"]*)" changes the text of (E\d+) to "([^"]*)"(?: with the card (D\d+))?$`, func(who, label, text, card string) error {
		return w.change(who, label, func(p *proto.BoardPut) { p.Text, p.Card = text, proto.ID(w.ids[card]) })
	})
	sc.Step(`^"([^"]*)" closes (E\d+)$`, func(who, label string) error {
		return w.change(who, label, func(p *proto.BoardPut) { p.Status = "closed" })
	})
	sc.Step(`^"([^"]*)" approves (E\d+)$`, func(who, label string) error {
		return w.send(who, proto.BoardCommand{HomeCommand: w.header("board", who), Op: "ok", ID: proto.ID(w.id(label))})
	})
	sc.Step(`^"([^"]*)" vetoes (E\d+)(?: with the reason "([^"]*)")?$`, func(who, label, reason string) error {
		return w.send(who, proto.BoardVeto{
			BoardCommand: proto.BoardCommand{HomeCommand: w.header("board", who), Op: "veto", ID: proto.ID(w.id(label))}, Text: reason,
		})
	})
	sc.Step(`^"([^"]*)" asks "([^"]*)" (\d+) questions? on the board$`, w.ask)

	sc.Step(`^the requirement (REQ-\d+) in work with task (\d+) of "([^"]*)"$`, func(label string, task int, ai string) error {
		num, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-")) // the pattern gives digits
		return errors.Join(w.putReq(num, "Another request", "working", nil), w.putTask(task, label, ai, "", "active", nil))
	})
	sc.Step(`^"([^"]*)" has the working AI "([^"]*)"$`, w.putAI)
	sc.Step(`^the decision card (D\d+) is (pending|decided by "[^"]*"|settled by "[^"]*")$`, w.putCard)
	sc.Step(`^(REQ-\d+) has a running meeting that "([^"]*)" attends$`, func(label, ai string) error {
		req, err := w.req(label)
		if err != nil {
			return err
		}
		req.Meeting = &proto.ReqMeeting{Card: w.id("meeting card"), Attendees: []string{w.id(ai)}, Round: 1, At: w.id(ai), Ready: []string{}, Since: w.clock.Load()}
		return w.seed(home.RowOf(req))
	})
	sc.Step(`^(REQ-\d+) holds (\d+) open entries$`, func(label string, n int) error {
		var rows []home.Row
		for i := range n {
			rows = append(rows, home.RowOf(proto.BoardRow{
				RowHeader: proto.RowHeader{Type: "board", ID: w.id(fmt.Sprint("filler ", i))}, Group: w.group, Req: w.id(label), Kind: "question",
				Status: "open", Rev: 1, Text: "filler", By: w.id("Alex"), Timestamp: w.clock.Load(), Ed: w.id("Alex"), At: w.clock.Load(),
				Refs: []string{}, To: []string{},
			}))
		}
		return w.seed(rows...)
	})
	sc.Step(`^the board home closes (E\d+) as released$`, func(label string) error {
		e, err := w.entry(label)
		if err != nil {
			return err
		}
		e.Status, e.Wait, e.Why, e.Rev, e.Ed, e.At = "closed", "", "released", e.Rev+1, "system", w.clock.Load()
		return w.result(home.Result{Rows: []home.Row{home.RowOf(e), home.RowOf(homeBoardRev(e))}})
	})
	sc.Step(`^a result of the board home ends task (\d+) as (done|cancelled)$`, func(num int, state string) error {
		task, err := w.task(num)
		if err != nil {
			return err
		}
		homeBoardTaskState(&task, state, w.clock.Load(), "")
		return w.result(home.Result{Rows: []home.Row{home.RowOf(task)}})
	})

	sc.Step(`^the refusal of the board home says "([^"]*)"$`, func(sentence string) error {
		if w.said != sentence {
			return fmt.Errorf("the home said %q (%s)", w.said, w.code)
		}
		return nil
	})
	sc.Step(`^(E\d+) stands at version (\d+), written by "([^"]*)"(?: with why "([^"]*)")?$`, func(label string, rev int, by, why string) error {
		e, err := w.entry(label)
		if err == nil && (e.Rev != rev || w.name(e.Ed) != by || e.Why != why) {
			err = fmt.Errorf("%s stands at version %d, written by %s with why %q", label, e.Rev, w.name(e.Ed), e.Why)
		}
		return err
	})
	sc.Step(`^the versions of (E\d+) are:$`, w.versions)
	sc.Step(`^(E\d+) waits behind (E\d+)$`, func(label, holder string) error {
		e, err := w.entry(label)
		if err == nil && e.Wait != w.id(holder) {
			err = fmt.Errorf("%s waits behind %q", label, w.name(e.Wait))
		}
		return err
	})
	sc.Step(`^(E\d+) is approved by "([^"]*)"(?: with the card (D\d+))?$`, func(label, by, card string) error {
		e, err := w.entry(label)
		if err == nil && (e.OK == nil || w.name(e.OK.By) != by || e.OK.Card != w.ids[card]) {
			err = fmt.Errorf("the ok of %s is %+v", label, e.OK)
		}
		return err
	})
	sc.Step(`^(E\d+) was vetoed by "([^"]*)" with the reason "([^"]*)"$`, func(label, by, reason string) error {
		e, err := w.entry(label)
		if err == nil && (e.Veto == nil || w.name(e.Veto.By) != by || e.Veto.Text != reason) {
			err = fmt.Errorf("the veto of %s is %+v", label, e.Veto)
		}
		return err
	})
	sc.Step(`^the board item of "([^"]*)" is "([^"]*)" for (E\d+) of (REQ-\d+), in (?:the session of task (\d+)|no session of a task)$`, w.oneItem)
	sc.Step(`^the board home has told "([^"]*)" for (E\d+) to "([^"]*)" and to nobody else$`, func(code, label, names string) error {
		items, err := w.items()
		var told []string
		for _, it := range items {
			if it.Why != "board" || it.Code != code || string(it.Entry) != w.id(label) {
				return fmt.Errorf("the home has queued %+v", it)
			}
			told = append(told, w.name(string(it.AI)))
		}
		slices.Sort(told)
		if err == nil && strings.Join(told, ", ") != names {
			err = fmt.Errorf("the home has told %q", strings.Join(told, ", "))
		}
		return err
	})
	sc.Step(`^task (\d+) has counted (\d+) rounds? and task (\d+) has counted (\d+)$`, func(first, firstRounds, second, secondRounds int) error {
		a, errA := w.task(first)
		b, errB := w.task(second)
		if a.Thread.Rounds != firstRounds || b.Thread.Rounds != secondRounds {
			return fmt.Errorf("task %d has counted %d rounds and task %d has counted %d", first, a.Thread.Rounds, second, b.Thread.Rounds)
		}
		return errors.Join(errA, errB)
	})
	sc.Step(`^task (\d+) of the board home is "([^"]*)"(?: with the wait "([^"]*)")?$`, func(num int, state, wait string) error {
		task, err := w.task(num)
		held := ""
		if task.Wait != nil {
			held = task.Wait.Kind
		}
		if err == nil && (task.State != state || held != wait) {
			err = fmt.Errorf("task %d is %q with the wait %q", num, task.State, held)
		}
		return err
	})
	sc.Step(`^the secretary is told of the rounds limit of task (\d+) with its system message$`, w.roundsLimit)
	sc.Step(`^the board home holds back (\d+) of the (\d+) items of "([^"]*)"$`, w.heldBack)
}

// section is the section a scenario writes into unless it names one: REQ-1
// when it has one, else General.
func (w *homeBputWorld) section() string {
	if req := w.ids["REQ-1"]; req != "" {
		return req
	}
	return w.group
}

// list is the ids of the names of a list like "E1, task 1".
func (w *homeBputWorld) list(names string) []proto.ID {
	ids := []proto.ID{}
	for _, name := range strings.Split(names, ", ") {
		if name != "" {
			ids = append(ids, proto.ID(w.id(name)))
		}
	}
	return ids
}

// write sends the put of a new entry of who: a question with its label as
// its text, in the scenario's section, as fill changes it.
func (w *homeBputWorld) write(who, label string, fill func(*proto.BoardPut)) error {
	p := proto.BoardPut{
		BoardCommand: proto.BoardCommand{HomeCommand: w.header("board", who), Op: "put", ID: proto.ID(w.id(label))},
		Req:          proto.ID(w.section()), Kind: "question", Text: label, Status: "open", Refs: []proto.ID{}, To: []proto.ID{},
	}
	fill(&p)
	return w.send(who, p)
}

// change sends the put of who that changes an entry: the entry as it
// stands, as fill changes it.
func (w *homeBputWorld) change(who, label string, fill func(*proto.BoardPut)) error {
	e, err := w.entry(label)
	if err != nil {
		return err
	}
	p := proto.BoardPut{
		BoardCommand: proto.BoardCommand{HomeCommand: w.header("board", who), Op: "put", ID: proto.ID(e.ID)},
		Req:          proto.ID(e.Req), Kind: e.Kind, Text: e.Text, Status: "open", Refs: []proto.ID{}, To: []proto.ID{},
		Task: proto.ID(e.Task), What: e.What,
	}
	for _, ref := range e.Refs {
		p.Refs = append(p.Refs, proto.ID(ref))
	}
	for _, ai := range e.To {
		p.To = append(p.To, proto.ID(ai))
	}
	fill(&p)
	return w.send(who, p)
}

// homeBputForms are the entries of A12.5, each as it differs from a
// question with a short text.
var homeBputForms = map[string]func(w *homeBputWorld, p *proto.BoardPut){
	"a claim without what":         func(_ *homeBputWorld, p *proto.BoardPut) { p.Kind = "claim" },
	"a question of 600 bytes":      func(_ *homeBputWorld, p *proto.BoardPut) { p.Text = strings.Repeat("x", 600) },
	"a question of 601 bytes":      func(_ *homeBputWorld, p *proto.BoardPut) { p.Text = strings.Repeat("x", 601) },
	"an agreement of 1200 bytes":   func(_ *homeBputWorld, p *proto.BoardPut) { p.Kind, p.Text = "agreement", strings.Repeat("x", 1200) },
	"an agreement of 1201 bytes":   func(_ *homeBputWorld, p *proto.BoardPut) { p.Kind, p.Text = "agreement", strings.Repeat("x", 1201) },
	"a question of 6 lines":        func(_ *homeBputWorld, p *proto.BoardPut) { p.Text = "1\n2\n3\n4\n5\n6" },
	"a question of 7 lines":        func(_ *homeBputWorld, p *proto.BoardPut) { p.Text = "1\n2\n3\n4\n5\n6\n7" },
	"a blocked entry without refs": func(_ *homeBputWorld, p *proto.BoardPut) { p.Kind = "blocked" },
	"a claim with to": func(w *homeBputWorld, p *proto.BoardPut) {
		p.Kind, p.What, p.To = "claim", "internal/conn/switch.go", w.list("secretary")
	},
	"a question with 9 refs": func(w *homeBputWorld, p *proto.BoardPut) {
		p.Refs = w.list("E11, E12, E13, E14, E15, E16, E17, E18, E19")
	},
}

func (w *homeBputWorld) writeForm(who, form string) error {
	fill, known := homeBputForms[form]
	if !known {
		return fmt.Errorf("the steps know no entry that is %q", form)
	}
	return w.write(who, "the entry of this form", func(p *proto.BoardPut) { fill(w, p) })
}

// ask has an AI write n questions to another, each a new entry without a
// task, and checks that each has queued its item.
func (w *homeBputWorld) ask(who, to string, n int) error {
	for i := range n {
		label := fmt.Sprintf("question %d of %s at %d", i, who, w.nonce)
		if err := w.write(who, label, func(p *proto.BoardPut) { p.To = w.list(to) }); err != nil {
			return err
		}
		if w.code != "" {
			return fmt.Errorf("question %d was refused: %s (%s)", i+1, w.code, w.said)
		}
	}
	items, err := w.items()
	asked := 0
	for _, it := range items {
		if it.Why == "board" && it.Code == "asked" && string(it.AI) == w.id(to) {
			asked++
		}
	}
	w.asked = items
	if err == nil && asked != n {
		err = fmt.Errorf("%d questions have queued %d items for %s", n, asked, to)
	}
	return err
}

// putAI seeds a working AI of a person, on the laptop.
func (w *homeBputWorld) putAI(owner, name string) error {
	ms := w.clock.Load()
	return w.seed(home.RowOf(proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.id(name)}, Group: w.group, Kind: "ai",
			User: w.keys[owner].ID(), Name: name, LastSeen: ms},
		CLI: "claude", Host: w.keys["laptop"].ID(), HostName: "laptop", Workspace: "/work/" + name, Account: "personal", Allow: []string{},
		Approvers: []string{w.keys[owner].ID()}, State: "waiting", Since: ms, Path: "direct", Profile: proto.Profile{Tier: "standard"},
	}))
}

// putCard seeds a decision card of "ai-one" for Alex and Bob: pending,
// decided by the person that state names, or settled by the secretary.
func (w *homeBputWorld) putCard(label, state string) error {
	ms := w.clock.Load()
	by, settled := strings.CutPrefix(state, "settled by ")
	body, err := marshalNoEscape(proto.DecisionBody{Question: "Which way?", Options: []proto.DecisionOption{},
		To: []string{w.keys["Alex"].ID(), w.keys["Bob"].ID()}, Settled: proto.True(settled)})
	if err != nil {
		return err
	}
	card := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: w.id(label)}, Group: w.group, Main: true, By: w.id("ai-one"),
		Kind: "decision", Timestamp: ms, Mentions: []string{}, Body: body, State: &proto.CardState{Status: "pending"}}
	if settled {
		who, choice := w.id(strings.Trim(by, `"`)), "A"
		card.State = &proto.CardState{Status: "decided", By: &who, At: &ms, Choice: &choice}
	} else if by, decided := strings.CutPrefix(state, "decided by "); decided {
		who, text := w.id(strings.Trim(by, `"`)), "This way."
		card.State = &proto.CardState{Status: "decided", By: &who, At: &ms, Text: &text}
	}
	return w.seed(home.RowOf(card))
}

// versions checks the stored versions of an entry against a table of their
// number, text, writer and whole minutes after the first.
func (w *homeBputWorld) versions(label string, table *godog.Table) error {
	first, err := w.rev(label, 1)
	if err != nil {
		return err
	}
	for _, row := range table.Rows[1:] {
		n, _ := strconv.Atoi(row.Cells[0].Value) // a number of the feature file
		v, err := w.rev(label, n)
		if err != nil {
			return err
		}
		got := []string{strconv.Itoa(v.N), v.Text, w.name(v.By), strconv.FormatInt((v.Timestamp-first.Timestamp)/60_000, 10)}
		for i, cell := range row.Cells {
			if cell.Value != got[i] {
				return fmt.Errorf("version %d of %s is %q", n, label, got)
			}
		}
	}
	if found, err := w.holds(label + ":" + strconv.Itoa(len(table.Rows))); err != nil || found {
		return fmt.Errorf("%s has more than %d versions (%v)", label, len(table.Rows)-1, err)
	}
	return nil
}

// oneItem checks that the home has queued one item since the last check: an
// item of the board for that AI, with what it names.
func (w *homeBputWorld) oneItem(ai, code, entry, req, task string) error {
	items, err := w.items()
	if err != nil {
		return err
	}
	want := proto.Item{AI: proto.ID(w.id(ai)), Why: "board", Task: proto.ID(w.ids["task "+task]), Code: code,
		Req: proto.ID(w.id(req)), Entry: proto.ID(w.id(entry))}
	if len(items) == 1 {
		want.Item = items[0].Item
	}
	if len(items) != 1 || items[0] != want {
		return fmt.Errorf("the home has queued %+v; want %+v", items, want)
	}
	return nil
}

// roundsLimit checks what the last question has queued: its item, and the
// secretary's notice with the system message of the task's pause.
func (w *homeBputWorld) roundsLimit(num int) error {
	items, task := w.asked, w.id("task "+strconv.Itoa(num))
	if len(items) != 2 || items[0].Why != "board" || items[1].Why != "notice" || items[1].Code != "rounds_limit" ||
		string(items[1].AI) != w.id("secretary") || string(items[1].Task) != task {
		return fmt.Errorf("the home has queued %+v", items)
	}
	msg, err := w.msg(string(items[1].Msg))
	if err != nil {
		return err
	}
	var body proto.RoundsLimitBody
	if err := json.Unmarshal(msg.Body, &body); err != nil {
		return err
	}
	if msg.Kind != "system" || msg.Thread != nil || body.Code != "rounds_limit" || body.Task != task || body.N != 10 {
		return fmt.Errorf("the system message is %+v with the body %s", msg, msg.Body)
	}
	return nil
}

// heldBack checks how many of the queued items of an AI the wake-up cap
// holds back: those that are not sent before a later time.
func (w *homeBputWorld) heldBack(held, all int, ai string) error {
	if err := w.settle(); err != nil {
		return err
	}
	var queued []store.Item
	if err := w.db.Write(func(tx *store.Tx) (err error) {
		queued, err = tx.Queued(w.group)
		return err
	}); err != nil {
		return err
	}
	gotAll, gotHeld := 0, 0
	for _, q := range queued {
		if q.AI != w.id(ai) {
			continue
		}
		gotAll++
		if q.NotBefore > w.clock.Load() {
			gotHeld++
		}
	}
	if gotAll != all || gotHeld != held {
		return fmt.Errorf("the home holds back %d of the %d items of %s", gotHeld, gotAll, ai)
	}
	return nil
}
