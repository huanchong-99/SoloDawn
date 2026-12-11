package home_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The working AIs of these tests, on the owner's laptop, and a person who is
// a member without being an admin. The secretary is aiID.
var briefA, briefB, briefC, briefGuest = id(20), id(21), id(22), id(23)

// The times the signers wrote into the post and the act; the home's clock is clock.
const briefPostTS, briefActTS = clock - 500, clock - 1000

// briefState is a group with a secretary, three working AIs and two people,
// after ten rows and four tasks.
func briefState(t *testing.T) *home.State {
	t.Helper()
	s := group(t)
	s.Num = 4
	for _, member := range []string{briefA, briefB, briefC} {
		s.AIs[member] = ai(member, laptop)
	}
	s.People[briefGuest] = person(briefGuest, guest, "member")
	return s
}

// briefBody is a brief of two tasks, the second depending on the first.
func briefBody() proto.BriefBody {
	return proto.BriefBody{
		Title: "Show <paths> & relays", Goal: "People see the path.", Reason: "Probe and UI are distinct steps.",
		Criteria: []string{"A change shows within 1 s."},
		Scope:    proto.BriefScope{In: []string{"node events"}, Out: []string{}},
		Tasks: []proto.BriefTask{
			{Title: "Report path changes", Assignee: briefA, Depends: []int{}},
			{Title: "Show the path", Assignee: briefB, Depends: []int{0}},
		},
		Requester: ownerID,
	}
}

// briefPost is the secretary's post of a brief, as its host signs it.
func briefPost(n byte, body proto.BriefBody) proto.Post[proto.BriefBody] {
	return proto.Post[proto.BriefBody]{
		HomeCommand: proto.HomeCommand{Type: "post", Nonce: proto.ID(id(n)), Timestamp: briefPostTS, Group: proto.ID(groupID), As: proto.ID(aiID)},
		Kind:        "brief", Mentions: []proto.ID{}, Body: body,
	}
}

func briefSign(by identity.Key, payload any) proto.Envelope {
	p, err := json.Marshal(payload)
	if err != nil {
		panic(err)
	}
	return by.Sign(string(p))
}

// briefAct is an act on a message, signed by a device; more holds further members.
func briefAct(by identity.Key, n byte, action, msg, more string) proto.Envelope {
	return by.Sign(fmt.Sprintf(`{"t":"act","n":%q,"ts":%d,"g":%q,"msg":%q,"action":%q%s}`, id(n), briefActTS, groupID, msg, action, more))
}

// briefApply runs a command through the table of the node.
func briefApply(t *testing.T, s *home.State, d home.Disk, r home.Receipts, _ identity.Key, env proto.Envelope) home.Result {
	t.Helper()
	res, err := home.Commands.Apply(s, d, r, env, now)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// briefRows are the values of the rows of a result.
func briefRows(res home.Result) []any {
	rows := []any{}
	for _, r := range res.Rows {
		rows = append(rows, r.Value())
	}
	return rows
}

// briefRaw encodes a body as the home writes it, without HTML escaping.
func briefRaw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// briefTaskID is the id the home gives the task of an entry of a brief that an act confirmed.
func briefTaskID(act byte, entry int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "SoloDawn brief task %s %d", id(act), entry))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

func briefReqID(n byte) string {
	h := sha256.Sum256([]byte("SoloDawn req " + id(n)))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

func briefRefused(t *testing.T, res home.Result, code string) {
	t.Helper()
	if res.Answer.Code != code || res.Msg == "" || len(res.Rows) != 0 || len(res.Items) != 0 {
		t.Fatalf("answered %+v (%q) with %d rows and %d items; want %s", res.Answer, res.Msg, len(res.Rows), len(res.Items), code)
	}
}

// briefCardRow is the row of the brief that a post of body with nonce n writes, numbered at seq.
func briefCardRow(t *testing.T, n byte, body proto.BriefBody, env proto.Envelope, seq int64) proto.MsgRow {
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: id(n), Seq: seq}, Pos: seq, Group: groupID, By: aiID, Kind: "brief",
		Timestamp: briefPostTS, Mentions: []string{}, Body: briefRaw(t, body), State: &proto.CardState{Status: "pending"}, Env: &env,
	}
}

// briefPosted posts the brief of the tests and keeps it on disk.
func briefPosted(t *testing.T, s *home.State, body proto.BriefBody) (proto.MsgRow, disk) {
	t.Helper()
	res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body)))
	equal(t, res.Answer, store.Outcome{OK: true})
	s.Commit(res)
	card := res.Rows[0].Value().(proto.MsgRow)
	return card, disk{card.ID: card}
}

// A5.2, home half: a brief waits for its confirmation; it creates no task and queues no item.
func TestBriefPostWritesAPendingCard(t *testing.T) {
	s := briefState(t)
	post := briefPost(40, briefBody())
	post.Text, post.Mentions, post.Re = "Here is the plan.", []proto.ID{proto.ID(briefA)}, (*proto.ID)(&ownerID)
	env := briefSign(laptop, post)
	res := briefApply(t, s, disk{}, receipts{}, laptop, env)
	cardBody := briefBody()
	cardBody.Req = briefReqID(40)
	card := briefCardRow(t, 40, cardBody, env, 11)
	card.Text, card.Mentions, card.Re = "Here is the plan.", []string{briefA}, &ownerID
	req := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: cardBody.Req, Seq: 12}, Pos: 12, Group: groupID, Num: 1, Title: cardBody.Title,
		Stage: "planning", Requester: ownerID, Cards: []string{card.ID}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock,
	}
	grp := s.Group
	grp.Seq, grp.Reqs = 13, 1
	equal(t, res, home.Result{Rows: res.Rows, Answer: store.Outcome{OK: true}})
	equal(t, briefRows(res), []any{card, req, grp})
}

// A brief may be asked for by an AI member, and depend on several earlier entries.
func TestBriefPostTakesAnAIRequesterAndSeveralDependencies(t *testing.T) {
	s := briefState(t)
	reqID := id(70)
	s.Reqs[reqID] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: reqID}, Group: groupID, Num: 1, Title: "Path", Stage: "planning", Requester: ownerID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200}
	body := briefBody()
	body.Req = reqID
	body.Requester = briefC
	body.Tasks = append(body.Tasks, proto.BriefTask{Title: "Third", Assignee: briefC, Depends: []int{0, 1}})
	res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body)))
	equal(t, res.Answer, store.Outcome{OK: true})
}

// A brief that replaces a pending one, or one sent back, supersedes it; the
// replaced brief keeps what its state held.
func TestBriefPostSupersedesTheBriefItReplaces(t *testing.T) {
	note, by, at := "Include the relay.", ownerID, int64(clock-9000)
	act := briefAct(browser, 41, "revise", id(39), `,"text":"Include the relay."`)
	for name, state := range map[string]proto.CardState{
		"pending": {Status: "pending"},
		"revise":  {Status: "revise", By: &by, At: &at, Note: &note, Act: &act},
	} {
		t.Run(name, func(t *testing.T) {
			s := briefState(t)
			reqID := id(70)
			req := proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: reqID, Seq: 8}, Pos: 8, Group: groupID, Num: 1, Title: "Path", Stage: "planning", Requester: ownerID, Cards: []string{id(39)}, Cost: []proto.ReqCost{}, Cap: 200}
			s.Reqs[reqID] = req
			oldBody := briefBody()
			oldBody.Req = reqID
			old := briefCardRow(t, 39, oldBody, proto.Envelope{}, 7)
			old.State = &state
			body := briefBody()
			replaces := id(39)
			body.Replaces = &replaces
			env := briefSign(laptop, briefPost(40, body))
			res := briefApply(t, s, disk{id(39): old}, receipts{}, laptop, env)
			equal(t, res.Answer, store.Outcome{OK: true})
			superseded := state
			superseded.Status = "superseded"
			old.Seq, old.State = 13, &superseded
			body.Req = reqID
			req.Seq, req.Cards = 12, []string{id(39), id(40)}
			equal(t, briefRows(res), []any{briefCardRow(t, 40, body, env, 11), req, old})
		})
	}
}

func TestBriefPostRefusals(t *testing.T) {
	text := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: id(39)}, Kind: "text"}
	confirmed := briefCardRow(t, 39, briefBody(), proto.Envelope{}, 7)
	confirmed.State = &proto.CardState{Status: "confirmed"}
	approval := briefCardRow(t, 39, briefBody(), proto.Envelope{}, 7)
	approval.Kind = "approval"
	replacing := func(b *proto.BriefBody) { r := id(39); b.Replaces = &r }
	task := func(i int, change func(*proto.BriefTask)) func(*proto.BriefBody) {
		return func(b *proto.BriefBody) { change(&b.Tasks[i]) }
	}
	third := func(depends ...int) func(*proto.BriefBody) {
		return func(b *proto.BriefBody) {
			b.Tasks = append(b.Tasks, proto.BriefTask{Title: "Third", Assignee: briefC, Depends: depends})
		}
	}
	for name, c := range map[string]struct {
		by    identity.Key
		post  func(*proto.Post[proto.BriefBody])
		body  func(*proto.BriefBody)
		raw   func(string) string
		state func(*home.State)
		disk  disk
		code  string
	}{
		"by a person":                    {by: browser, post: func(p *proto.Post[proto.BriefBody]) { p.As = "" }, code: "forbidden"},
		"by a working AI":                {post: func(p *proto.Post[proto.BriefBody]) { p.As = proto.ID(briefA) }, code: "forbidden"},
		"in a group without a secretary": {state: func(s *home.State) { s.Group.Secretary = "" }, code: "forbidden"},
		"without a requester":            {raw: func(p string) string { return strings.Replace(p, `"requester"`, `"asker"`, 1) }, code: "bad_request"},
		"in a thread": {post: func(p *proto.Post[proto.BriefBody]) { th := proto.ID(id(30)); p.Thread = &th },
			code: "bad_request"},
		"without a criterion":                {body: func(b *proto.BriefBody) { b.Criteria = []string{} }, code: "bad_request"},
		"without a task":                     {body: func(b *proto.BriefBody) { b.Tasks = []proto.BriefTask{} }, code: "bad_request"},
		"depending on itself":                {body: task(1, func(e *proto.BriefTask) { e.Depends = []int{1} }), code: "bad_request"},
		"depending on a later entry":         {body: task(0, func(e *proto.BriefTask) { e.Depends = []int{1} }), code: "bad_request"},
		"depending on no entry":              {body: task(1, func(e *proto.BriefTask) { e.Depends = []int{-1} }), code: "bad_request"},
		"depending on an entry twice":        {body: third(0, 0), code: "bad_request"},
		"depending on two, then twice":       {body: third(1, 0, 1), code: "bad_request"},
		"mentioning a member twice":          {post: func(p *proto.Post[proto.BriefBody]) { p.Mentions = []proto.ID{proto.ID(briefA), proto.ID(briefA)} }, code: "bad_request"},
		"mentioning someone who left":        {post: func(p *proto.Post[proto.BriefBody]) { p.Mentions = []proto.ID{proto.ID(id(30))} }, code: "conflict"},
		"for a requester who is gone":        {body: func(b *proto.BriefBody) { b.Requester = id(30) }, code: "conflict"},
		"for a person as assignee":           {body: task(0, func(e *proto.BriefTask) { e.Assignee = ownerID }), code: "conflict"},
		"for the secretary as assignee":      {body: task(0, func(e *proto.BriefTask) { e.Assignee = aiID }), code: "conflict"},
		"replacing nothing":                  {body: replacing, code: "conflict"},
		"replacing a text message":           {body: replacing, disk: disk{id(39): text}, code: "conflict"},
		"replacing an approval card":         {body: replacing, disk: disk{id(39): approval}, code: "conflict"},
		"replacing a confirmed brief":        {body: replacing, disk: disk{id(39): confirmed}, code: "conflict"},
		"with a model over 100 code points":  {body: task(0, func(e *proto.BriefTask) { e.Model = strings.Repeat("é", 101) }), code: "bad_request"},
		"with a model of a control":          {body: task(0, func(e *proto.BriefTask) { e.Model = "gpt\t5" }), code: "bad_request"},
		"with an effort over 32 code points": {body: task(1, func(e *proto.BriefTask) { e.Effort = strings.Repeat("é", 33) }), code: "bad_request"},
		"with a why over 200 code points":    {body: task(1, func(e *proto.BriefTask) { e.Why = strings.Repeat("é", 201) }), code: "bad_request"},
		"with a why of two lines":            {body: task(0, func(e *proto.BriefTask) { e.Why = "One.\nTwo." }), code: "bad_request"},
		"with a lookup online without at":    {body: func(b *proto.BriefBody) { b.Lookup = &proto.BriefLookup{Online: true} }, code: "bad_request"},
		"with a lookup offline with at":      {body: func(b *proto.BriefBody) { b.Lookup = &proto.BriefLookup{At: clock} }, code: "bad_request"},
	} {
		t.Run(name, func(t *testing.T) {
			s := briefState(t)
			if c.state != nil {
				c.state(s)
			}
			body := briefBody()
			if c.body != nil {
				c.body(&body)
			}
			post := briefPost(40, body)
			if c.post != nil {
				c.post(&post)
			}
			by := laptop
			if c.by != nil {
				by = c.by
			}
			payload, _ := json.Marshal(post)
			if c.raw != nil {
				payload = []byte(c.raw(string(payload)))
			}
			briefRefused(t, briefApply(t, s, c.disk, receipts{}, by, by.Sign(string(payload))), c.code)
		})
	}
}

// The rows of a confirmed brief: the brief, then each task and its task message.
func briefConfirmedRows(t *testing.T, card proto.MsgRow, act proto.Envelope, by string, n byte, from int64) []any {
	t.Helper()
	at := int64(clock)
	card.Seq, card.State = from, &proto.CardState{Status: "confirmed", By: &by, At: &at, Act: &act}
	one, two := briefTaskID(n, 0), briefTaskID(n, 1)
	task := func(id string, seq int64, num int, entry proto.BriefTask, depends []string) proto.TaskRow {
		return proto.TaskRow{
			RowHeader: proto.RowHeader{Type: "task", ID: id, Seq: seq}, Group: groupID, Num: num, Title: entry.Title,
			Origin: "brief", Brief: card.ID, State: "active",
			Assignee: entry.Assignee, Depends: depends,
			Created: clock, Stats: proto.TaskStats{Started: clock},
		}
	}
	msg := func(task string, seq int64) proto.MsgRow {
		return proto.MsgRow{
			RowHeader: proto.RowHeader{Type: "msg", ID: task, Seq: seq}, Pos: seq, Group: groupID, By: "system", Kind: "task",
			Timestamp: clock, Mentions: []string{}, Body: json.RawMessage(`{"task":"` + task + `"}`),
		}
	}
	entries := briefBody().Tasks
	queued := task(two, from+3, 6, entries[1], []string{one})
	queued.State, queued.Wait = "queued", &proto.TaskWait{Kind: "depends", Since: clock}
	return []any{card, task(one, from+1, 5, entries[0], []string{}), msg(one, from+2), queued, msg(two, from+4)}
}

// briefChoiceBody is the brief of the tests with the secretary's choice.
func briefChoiceBody() proto.BriefBody {
	body := briefBody()
	body.Tasks[0].Model, body.Tasks[0].Effort = strings.Repeat("é", 100), strings.Repeat("é", 32)
	body.Tasks[0].Why = strings.Repeat("é", 200)
	body.Tasks[1].Model, body.Tasks[1].Why = "gpt-5.4-mini", "A small view."
	body.Lookup = &proto.BriefLookup{Online: true, At: clock - 9000}
	return body
}

// messages.md 2.1 and commands.md 1.4: the brief keeps the secretary's
// choice; a confirm without arg gives each task row its entry's, and one
// with arg gives the person's whole, "" being no value.
func TestBriefChoiceGoesToTheTaskRows(t *testing.T) {
	choices := func(t *testing.T, more string) [2]proto.TaskChoice {
		t.Helper()
		s := briefState(t)
		card, d := briefPosted(t, s, briefChoiceBody())
		wantBody := briefChoiceBody()
		wantBody.Req = briefReqID(40)
		equal(t, card.Body, briefRaw(t, wantBody))
		res := briefApply(t, s, d, receipts{}, browser, briefAct(browser, 50, "confirm", card.ID, more))
		equal(t, res.Answer, store.Outcome{OK: true})
		one, two := res.Rows[1].Value().(proto.TaskRow), res.Rows[3].Value().(proto.TaskRow)
		return [2]proto.TaskChoice{{Model: one.Model, Effort: one.Effort}, {Model: two.Model, Effort: two.Effort}}
	}
	t.Run("the secretary's", func(t *testing.T) {
		equal(t, choices(t, ""), [2]proto.TaskChoice{
			{Model: strings.Repeat("é", 100), Effort: strings.Repeat("é", 32)}, {Model: "gpt-5.4-mini"},
		})
	})
	t.Run("the person's", func(t *testing.T) {
		arg := `,"arg":"[{\"model\":\"gpt-5.4\",\"effort\":\"low\"},{\"model\":\"\",\"effort\":\"high\"}]"`
		equal(t, choices(t, arg), [2]proto.TaskChoice{{Model: "gpt-5.4", Effort: "low"}, {Effort: "high"}})
	})
	t.Run("a lookup offline", func(t *testing.T) {
		body := briefBody()
		body.Lookup = &proto.BriefLookup{}
		card, _ := briefPosted(t, briefState(t), body)
		body.Req = briefReqID(40)
		equal(t, string(card.Body), string(briefRaw(t, body)))
	})
}

// Row 1: confirming creates every task of the brief through the task
// machine. The first starts and its assignee gets it; the second waits for
// the first. The secretary is told.
func TestBriefConfirmCreatesTheTasks(t *testing.T) {
	s := briefState(t)
	card, d := briefPosted(t, s, briefBody())
	act := briefAct(browser, 50, "confirm", card.ID, "")
	res := briefApply(t, s, d, receipts{}, browser, act)
	equal(t, res.Answer, store.Outcome{OK: true})
	want := briefConfirmedRows(t, card, act, ownerID, 50, 14)
	reqID := briefReqID(40)
	for i, row := range want {
		if task, ok := row.(proto.TaskRow); ok {
			task.Req = reqID
			want[i] = task
		}
	}
	req := proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: reqID, Seq: 19}, Pos: 12, Group: groupID, Num: 1, Title: briefBody().Title,
		Stage: "working", Requester: ownerID, Cards: []string{card.ID},
		Cost: []proto.ReqCost{{AI: briefA, Work: 1}, {AI: aiID, Work: 1}}, Cap: 200, Created: clock,
	}
	equal(t, briefRows(res), append(want, req))
	one := briefTaskID(50, 0)
	equal(t, res.Items, []home.Item{
		{AI: briefA, Why: "assign", Task: one, Msg: one},
		{AI: aiID, Why: "confirmed", Msg: card.ID},
	})
}

// A5.20 and row 1: one folder takes one task at a time, and the entries are
// judged in their order. Of two tasks for one AI the second waits for the
// folder, and so does a task for an AI that shares the folder of an earlier
// entry; a task in another folder starts at once. A started task that the
// group already has holds its folder against every entry.
func TestBriefConfirmQueuesTasksBehindABusyFolder(t *testing.T) {
	entry := func(title, assignee string) proto.BriefTask {
		return proto.BriefTask{Title: title, Assignee: assignee, Depends: []int{}}
	}
	confirm := func(t *testing.T, s *home.State) ([]string, []home.Item) {
		t.Helper()
		shared := s.AIs[briefC]
		shared.Workspace = s.AIs[briefB].Workspace
		s.AIs[briefC] = shared
		body := briefBody()
		body.Tasks = []proto.BriefTask{entry("One", briefA), entry("Two", briefA), entry("Three", briefB), entry("Four", briefC)}
		card, d := briefPosted(t, s, body)
		res := briefApply(t, s, d, receipts{}, browser, briefAct(browser, 50, "confirm", card.ID, ""))
		equal(t, res.Answer, store.Outcome{OK: true})
		var states []string
		for _, row := range briefRows(res) {
			if task, ok := row.(proto.TaskRow); ok {
				states = append(states, mcState(task))
				equal(t, task.Wait == nil || task.Wait.Since == clock, true)
			}
		}
		return states, res.Items
	}
	one, three := briefTaskID(50, 0), briefTaskID(50, 2)

	t.Run("within the brief", func(t *testing.T) {
		states, items := confirm(t, briefState(t))
		equal(t, states, []string{"active", "queued busy", "active", "queued busy"})
		equal(t, items, []home.Item{
			{AI: briefA, Why: "assign", Task: one, Msg: one},
			{AI: briefB, Why: "assign", Task: three, Msg: three},
			{AI: aiID, Why: "confirmed", Msg: id(40)},
		})
	})

	t.Run("behind a task the group already has, whatever stopped it", func(t *testing.T) {
		for _, state := range []string{"active", "paused", "failed"} {
			s := briefState(t)
			s.Tasks[id(60)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(60)}, State: state, Assignee: briefA}
			states, items := confirm(t, s)
			equal(t, states, []string{"queued busy", "queued busy", "active", "queued busy"})
			equal(t, items, []home.Item{{AI: briefB, Why: "assign", Task: three, Msg: three}, {AI: aiID, Why: "confirmed", Msg: id(40)}})
		}
	})

	t.Run("not behind a task that is queued or final", func(t *testing.T) {
		for _, state := range []string{"queued", "done", "cancelled"} {
			s := briefState(t)
			s.Tasks[id(60)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(60)}, State: state, Assignee: briefA}
			states, _ := confirm(t, s)
			equal(t, states, []string{"active", "queued busy", "active", "queued busy"})
		}
	})
}

// A5.15: a confirm sent twice with the same nonce creates its tasks once and
// is answered ok twice.
func TestBriefConfirmTwiceCreatesTheTasksOnce(t *testing.T) {
	s := briefState(t)
	card, d := briefPosted(t, s, briefBody())
	r := receipts{}
	act := briefAct(browser, 50, "confirm", card.ID, "")
	first := briefApply(t, s, d, r, browser, act)
	s.Commit(first)
	confirmed := first.Rows[0].Value().(proto.MsgRow)
	d[card.ID] = confirmed
	second := briefApply(t, s, d, r, browser, act)
	equal(t, second, home.Result{Answer: store.Outcome{OK: true}})
	equal(t, first.Frame(1), second.Frame(1))
	equal(t, len(s.Tasks), 2)
	equal(t, s.Num, 6)
	// Another confirm of the same brief, under a new nonce, finds it decided.
	briefRefused(t, briefApply(t, s, d, r, browser, briefAct(browser, 51, "confirm", card.ID, "")), "conflict")
}

// A person who is not an admin confirms a brief they asked for, an admin one
// that someone else asked for, and a group without a secretary is told nothing.
func TestBriefConfirmByTheRequesterOrAnAdmin(t *testing.T) {
	t.Run("the requester", func(t *testing.T) {
		s := briefState(t)
		body := briefBody()
		body.Requester = briefGuest
		card, d := briefPosted(t, s, body)
		res := briefApply(t, s, d, receipts{}, guest, briefAct(guest, 50, "confirm", card.ID, ""))
		equal(t, res.Answer, store.Outcome{OK: true})
		equal(t, res.Rows[0].Value().(proto.MsgRow).State.By, &briefGuest)
	})
	t.Run("an admin, in a group without a secretary", func(t *testing.T) {
		s := briefState(t)
		body := briefBody()
		body.Requester = briefGuest
		card, d := briefPosted(t, s, body)
		s.Group.Secretary = ""
		act := briefAct(browser, 50, "confirm", card.ID, "")
		res := briefApply(t, s, d, receipts{}, browser, act)
		one := briefTaskID(50, 0)
		equal(t, res.Items, []home.Item{{AI: briefA, Why: "assign", Task: one, Msg: one}})
	})
}

func TestBriefConfirmRefusals(t *testing.T) {
	other := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: id(39)}, Kind: "brief"}
	for name, c := range map[string]struct {
		by    identity.Key
		more  string
		msg   string
		body  func(*proto.BriefBody)
		card  func(*proto.MsgRow)
		state func(*home.State)
		disk  disk
		code  string
	}{
		"with a message id that is no id":  {msg: "brief", code: "bad_request"},
		"with an arg":                      {more: `,"arg":"A"`, code: "bad_request"},
		"with an empty arg":                {more: `,"arg":""`, code: "bad_request"},
		"with a text":                      {more: `,"text":"Yes."`, code: "bad_request"},
		"with an arg and a text":           {more: `,"arg":"[]","text":"Yes."`, code: "bad_request"},
		"with choices for one task of two": {more: `,"arg":"[{\"model\":\"\",\"effort\":\"\"}]"`, code: "bad_request"},
		"with a choice out of bounds": {more: `,"arg":"[{\"model\":\"\",\"effort\":\"\"},{\"model\":\"\",\"effort\":\"` + strings.Repeat("a", 33) + `\"}]"`,
			code: "bad_request"},
		"on no message":                     {msg: id(38), code: "not_found"},
		"on a message that is no brief":     {card: func(m *proto.MsgRow) { m.Kind = "decision" }, code: "bad_request"},
		"by an AI for the requester":        {by: laptop, more: `,"as":"` + aiID + `"`, code: "forbidden"},
		"by a person who did not ask":       {by: guest, code: "forbidden"},
		"on a brief that was confirmed":     {card: func(m *proto.MsgRow) { m.State = &proto.CardState{Status: "confirmed"} }, code: "conflict"},
		"on a brief sent back":              {card: func(m *proto.MsgRow) { m.State = &proto.CardState{Status: "revise"} }, code: "conflict"},
		"on a brief without a state":        {card: func(m *proto.MsgRow) { m.State = nil }, code: "conflict"},
		"of a requester who left":           {state: func(s *home.State) { delete(s.People, ownerID); s.People[id(24)] = person(id(24), browser, "owner") }, code: "conflict"},
		"of an assignee who left":           {state: func(s *home.State) { delete(s.AIs, briefB) }, code: "conflict"},
		"of an assignee made secretary":     {state: func(s *home.State) { s.Group.Secretary = briefA }, code: "conflict"},
		"of a brief without a criterion":    {body: func(b *proto.BriefBody) { b.Criteria = nil }, code: "conflict"},
		"whose first task id is a task's":   {state: func(s *home.State) { s.Tasks[briefTaskID(50, 0)] = proto.TaskRow{} }, code: "conflict"},
		"whose second task id is a message": {disk: disk{briefTaskID(50, 1): other}, code: "conflict"},
	} {
		t.Run(name, func(t *testing.T) {
			s := briefState(t)
			card, d := briefPosted(t, s, briefBody())
			if c.body != nil {
				body := briefBody()
				c.body(&body)
				card.Body = briefRaw(t, body)
			}
			if c.card != nil {
				c.card(&card)
			}
			d[card.ID] = card
			maps.Copy(d, c.disk)
			if c.state != nil {
				c.state(s)
			}
			by, msg := browser, card.ID
			if c.by != nil {
				by = c.by
			}
			if c.msg != "" {
				msg = c.msg
			}
			briefRefused(t, briefApply(t, s, d, receipts{}, by, briefAct(by, 50, "confirm", msg, c.more)), c.code)
		})
	}
}

// Revise sends the brief back to the secretary, with the note when there is one.
func TestBriefReviseSendsTheBriefBack(t *testing.T) {
	long := strings.Repeat("a", 1022) // 1024 bytes as a JSON string
	// 1024 bytes as a JSON string without HTML escaping, as rows are measured; 1029 with it.
	angled := strings.Repeat("a", 1021) + "<"
	for name, c := range map[string]struct {
		more string
		note *string
	}{
		"with a note":                       {more: `,"text":"Include the relay."`, note: briefText("Include the relay.")},
		"with a note of 1 KiB":              {more: `,"text":"` + long + `"`, note: &long},
		"with a note of 1 KiB that holds <": {more: `,"text":"` + angled + `"`, note: &angled},
		"without a note":                    {},
	} {
		t.Run(name, func(t *testing.T) {
			s := briefState(t)
			card, d := briefPosted(t, s, briefBody())
			act := briefAct(browser, 50, "revise", card.ID, c.more)
			res := briefApply(t, s, d, receipts{}, browser, act)
			equal(t, res.Answer, store.Outcome{OK: true})
			by, at := ownerID, int64(clock)
			card.Seq, card.State = 14, &proto.CardState{Status: "revise", By: &by, At: &at, Note: c.note, Act: &act}
			req := proto.ReqRow{
				RowHeader: proto.RowHeader{Type: "req", ID: briefReqID(40), Seq: 15}, Pos: 12, Group: groupID, Num: 1, Title: briefBody().Title,
				Stage: "planning", Requester: ownerID, Cards: []string{card.ID},
				Cost: []proto.ReqCost{{AI: aiID, Work: 1}}, Cap: 200, Created: clock,
			}
			equal(t, briefRows(res), []any{card, req})
			equal(t, res.Items, []home.Item{{AI: aiID, Why: "confirmed", Msg: card.ID}})
		})
	}
}

func TestBriefReviseRefusals(t *testing.T) {
	for name, c := range map[string]struct {
		more string
		code string
	}{
		"with an arg":                       {more: `,"arg":"A"`, code: "bad_request"},
		"with an empty text":                {more: `,"text":""`, code: "bad_request"},
		"with a text above 1 KiB":           {more: `,"text":"` + strings.Repeat("a", 1023) + `"`, code: "bad_request"},
		"with a text holding < above 1 KiB": {more: `,"text":"` + strings.Repeat("a", 1022) + `<"`, code: "bad_request"},
		"with a payload that is bad":        {more: `,"text":7`, code: "bad_request"},
	} {
		t.Run(name, func(t *testing.T) {
			s := briefState(t)
			card, d := briefPosted(t, s, briefBody())
			briefRefused(t, briefApply(t, s, d, receipts{}, browser, briefAct(browser, 50, "revise", card.ID, c.more)), c.code)
		})
	}
	t.Run("by an AI", func(t *testing.T) {
		s := briefState(t)
		card, d := briefPosted(t, s, briefBody())
		briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefAct(laptop, 50, "revise", card.ID, `,"as":"`+briefA+`"`)), "forbidden")
	})
}

func briefText(v string) *string { return &v }

func TestBriefRefusesWithNoWorkingAI(t *testing.T) {
	checkActionable := func(t *testing.T, res home.Result) {
		t.Helper()
		briefRefused(t, res, "conflict")
		for _, want := range []string{"1 working AI", "secretary", "Add AI"} {
			if !strings.Contains(res.Msg, want) {
				t.Fatalf("refusal %q missing %q", res.Msg, want)
			}
		}
	}

	t.Run("zero working AIs beside secretary", func(t *testing.T) {
		s := briefState(t)
		delete(s.AIs, briefA)
		delete(s.AIs, briefB)
		delete(s.AIs, briefC)
		res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(50, briefBody())))
		checkActionable(t, res)
	})

	t.Run("one working AI beside secretary is accepted", func(t *testing.T) {
		s := briefState(t)
		delete(s.AIs, briefB)
		delete(s.AIs, briefC)
		body := briefBody()
		body.Tasks[0].Assignee = briefA
		body.Tasks[1].Assignee = briefA
		res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(50, body)))
		if res.Answer.Code != "" || !res.Answer.OK {
			t.Fatalf("expected brief post with 1 working AI to commit, got %+v (%s)", res.Answer, res.Msg)
		}
	})

	t.Run("act confirm refuses after working AIs drop to zero", func(t *testing.T) {
		s := briefState(t)
		card, d := briefPosted(t, s, briefBody())
		delete(s.AIs, briefA)
		delete(s.AIs, briefB)
		delete(s.AIs, briefC)
		res := briefApply(t, s, d, receipts{}, browser, briefAct(browser, 51, "confirm", card.ID, ""))
		checkActionable(t, res)
	})
}

func TestBriefDuplicateMsgIDRefused(t *testing.T) {
	s := briefState(t)
	card, d := briefPosted(t, s, briefBody())
	taken := id(52)
	d[taken] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: taken}, Kind: "text"}
	briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(52, briefBody()))), "conflict")

	body := briefBody()
	replaces := card.ID
	body.Replaces = &replaces
	briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(52, body))), "conflict")
}

func TestBriefReasonAndAutoReqBehaviors(t *testing.T) {
	t.Run("reason bounds on post only", func(t *testing.T) {
		s := briefState(t)
		okBody := briefBody()
		okBody.Reason = strings.Repeat("é", 200)
		res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(60, okBody)))
		equal(t, res.Answer, store.Outcome{OK: true})

		for _, bad := range []string{"", strings.Repeat("é", 201), "line1\nline2", "line1\rline2"} {
			b := briefBody()
			b.Reason = bad
			briefRefused(t, briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(61, b))), "bad_request")
		}
	})

	t.Run("pre-upgrade pending brief without reason and missing from req.Cards confirms and supports task add", func(t *testing.T) {
		for _, stage := range []string{"planning", "working"} {
			t.Run(stage, func(t *testing.T) {
				s := briefState(t)
				reqID, meetID, cardID := id(72), id(73), id(74)
				s.Reqs[reqID] = proto.ReqRow{
					RowHeader: proto.RowHeader{Type: "req", ID: reqID}, Group: groupID, Num: 1,
					Title: "Pre-upgrade req", Stage: stage, Requester: ownerID, Cards: []string{meetID}, Cost: []proto.ReqCost{},
				}
				legacy := briefBody()
				legacy.Req = reqID
				legacy.Reason = ""
				card := briefCardRow(t, 74, legacy, proto.Envelope{}, 5)
				d := disk{cardID: card}

				res := briefApply(t, s, d, receipts{}, browser, briefAct(browser, 75, "confirm", cardID, ""))
				equal(t, res.Answer, store.Outcome{OK: true})

				var reqRows []proto.ReqRow
				for _, r := range briefRows(res) {
					if req, ok := r.(proto.ReqRow); ok {
						reqRows = append(reqRows, req)
					}
				}
				equal(t, len(reqRows), 1)
				equal(t, reqRows[0].Cards, []string{meetID, cardID})
				equal(t, reqRows[0].Stage, "working")

				s.Commit(res)
				for _, r := range res.Rows {
					if m, ok := r.Value().(proto.MsgRow); ok {
						d[m.ID] = m
					}
				}
				addCmd := proto.TaskAdd{
					TaskCommand: proto.TaskCommand{
						HomeCommand: proto.HomeCommand{Type: "task", Nonce: proto.ID(id(76)), Timestamp: clock + 1, Group: proto.ID(groupID), As: proto.ID(aiID)},
						Op:          "add", ID: proto.ID(id(77)),
					},
					Req: proto.ID(reqID), Title: "Follow-up", Plan: "Add detail.", Assignee: proto.ID(briefA), After: []proto.ID{}, Why: "Fits the brief.",
				}
				addRes := briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, addCmd))
				equal(t, addRes.Answer, store.Outcome{OK: true, Num: 7})
			})
		}
	})

	t.Run("req-less brief title, requester, repo, and agreements", func(t *testing.T) {
		for _, badTitle := range []string{"", strings.Repeat("é", 121), "a\nb", "a\rb"} {
			s := briefState(t)
			b := briefBody()
			b.Title = badTitle
			briefRefused(t, briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(63, b))), "bad_request")
		}

		s := briefState(t)
		aiReq := briefBody()
		aiReq.Requester = briefC
		briefRefused(t, briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(64, aiReq))), "conflict")

		far := s.AIs[briefB]
		far.Host = node.ID()
		s.AIs[briefB] = far
		briefRefused(t, briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(65, briefBody()))), "conflict")

		s.Group.Repo = "git@example.com:team/website.git"
		withAgree := briefBody()
		to := []string{briefA}
		withAgree.Agreements = []proto.BriefAgreement{{Text: "Use JSON.", To: &to}}
		card, d := briefPosted(t, s, withAgree)
		res := briefApply(t, s, d, receipts{}, browser, briefAct(browser, 66, "confirm", card.ID, ""))
		equal(t, res.Answer, store.Outcome{OK: true})
		var gotBoard bool
		for _, row := range briefRows(res) {
			if br, ok := row.(proto.BoardRow); ok && br.Text == "Use JSON." {
				gotBoard = true
			}
		}
		equal(t, gotBoard, true)
	})

	t.Run("cross-req replaces refused and unreferenced briefs auto-superseded", func(t *testing.T) {
		s := briefState(t)
		req1, req2 := id(70), id(71)
		s.Reqs[req1] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: req1}, Group: groupID, Num: 1, Title: "One", Stage: "planning", Requester: ownerID, Cards: []string{id(80), id(81), id(82)}}
		s.Reqs[req2] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: req2}, Group: groupID, Num: 2, Title: "Two", Stage: "planning", Requester: ownerID, Cards: []string{}}

		b1 := briefBody()
		b1.Req = req1
		cPending := briefCardRow(t, 80, b1, proto.Envelope{}, 5)
		cRevise := briefCardRow(t, 81, b1, proto.Envelope{}, 6)
		cRevise.State = &proto.CardState{Status: "revise"}
		cConfirmed := briefCardRow(t, 82, b1, proto.Envelope{}, 7)
		cConfirmed.State = &proto.CardState{Status: "confirmed"}
		d := disk{id(80): cPending, id(81): cRevise, id(82): cConfirmed}

		cross := briefBody()
		cross.Req = req2
		rep := id(80)
		cross.Replaces = &rep
		briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(83, cross))), "conflict")

		// Posting a new brief on req1 with Replaces=&id(80) supersedes both id(80) and unreferenced id(81), once each.
		next := briefBody()
		next.Req = req1
		next.Replaces = &rep
		res := briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(84, next)))
		equal(t, res.Answer, store.Outcome{OK: true})
		superseded := map[string]int{}
		for _, row := range briefRows(res) {
			if m, ok := row.(proto.MsgRow); ok && m.State.Status == "superseded" {
				superseded[m.ID]++
			}
		}
		equal(t, superseded, map[string]int{id(80): 1, id(81): 1})

		// Superseded brief cannot be confirmed or revised.
		s.Commit(res)
		for _, r := range res.Rows {
			if m, ok := r.Value().(proto.MsgRow); ok {
				d[m.ID] = m
			}
		}
		briefRefused(t, briefApply(t, s, d, receipts{}, browser, briefAct(browser, 85, "confirm", id(80), "")), "conflict")
		briefRefused(t, briefApply(t, s, d, receipts{}, browser, briefAct(browser, 86, "revise", id(81), "")), "conflict")
	})

	t.Run("replacing a req-less brief validates new-req title and agreements", func(t *testing.T) {
		s := briefState(t)
		old := briefCardRow(t, 90, briefBody(), proto.Envelope{}, 5)
		d := disk{id(90): old}
		rep := id(90)

		for _, badTitle := range []string{"", "line1\nline2"} {
			b := briefBody()
			b.Title = badTitle
			b.Replaces = &rep
			briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(91, b))), "bad_request")
		}

		withEntry := briefBody()
		withEntry.Replaces = &rep
		withEntry.Agreements = []proto.BriefAgreement{{Entry: id(99)}}
		briefRefused(t, briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(92, withEntry))), "bad_request")

		okBody := briefBody()
		okBody.Replaces = &rep
		res := briefApply(t, s, d, receipts{}, laptop, briefSign(laptop, briefPost(93, okBody)))
		equal(t, res.Answer, store.Outcome{OK: true})
		var openedReq, supersededOld bool
		for _, row := range briefRows(res) {
			if req, ok := row.(proto.ReqRow); ok && req.ID == briefReqID(93) && req.Stage == "planning" {
				openedReq = true
			}
			if m, ok := row.(proto.MsgRow); ok && m.ID == id(90) && m.State.Status == "superseded" {
				supersededOld = true
			}
		}
		equal(t, openedReq, true)
		equal(t, supersededOld, true)
	})
}
