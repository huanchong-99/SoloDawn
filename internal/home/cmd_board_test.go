package home

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// bputID is a random id that follows from a number.
func bputID(n int) string {
	b := make([]byte, 16)
	binary.BigEndian.PutUint32(b[12:], uint32(n))
	return base64.RawURLEncoding.EncodeToString(b)
}

// The ids of the board tests: the group, three people, the secretary and
// four working AIs, three requirements and four tasks.
var (
	bputGroup = bputID(1)
	bputAlex  = bputID(2) // the owner, an admin
	bputBob   = bputID(3) // a member
	bputCarol = bputID(4) // a member
	bputSec   = bputID(5)
	bputA     = bputID(6) // Alex's, at work on task 1 of REQ-1
	bputB     = bputID(7) // Alex's, at work on task 2 of REQ-1
	bputC     = bputID(8) // Bob's, at work on task 3 of REQ-2
	bputD     = bputID(9) // Alex's, at work on task 4 of General
	bputReq1  = bputID(10)
	bputReq2  = bputID(11)
	bputFiled = bputID(12) // an archived requirement
	bputTask1 = bputID(21)
	bputTask2 = bputID(22)
	bputTask3 = bputID(23)
	bputTask4 = bputID(24)
)

const bputClock = 1763700000000

// bputWorld is a group with a board, a disk of messages, and the
// commands of a test, each a second after the one before.
type bputWorld struct {
	t    *testing.T
	s    *State
	d    cardTestDisk
	sent int
	now  int64
}

func bputTaskRow(id, req string, num int, assignee, reviewer string) proto.TaskRow {
	return proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id}, Group: bputGroup, Num: num, Req: req, State: taskActive,
		Step: stepWork, Assignee: assignee, Reviewer: reviewer, Depends: []string{}}
}

func bputNew(t *testing.T) *bputWorld {
	t.Helper()
	s := NewState(bputGroup, "home", "alex-user")
	s.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: bputGroup}, Secretary: bputSec, Limits: proto.Limits{Rounds: 3}}
	for id, p := range map[string][2]string{bputAlex: {"alex-user", "owner"}, bputBob: {"bob-user", "member"}, bputCarol: {"carol-user", "member"}} {
		s.People[id] = proto.HumanMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, User: p[0]}, Role: p[1]}
	}
	for id, user := range map[string]string{bputSec: "alex-user", bputA: "alex-user", bputB: "alex-user", bputC: "bob-user", bputD: "alex-user"} {
		s.AIs[id] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, User: user}, Host: "laptop"}
	}
	for num, id := range []string{bputReq1, bputReq2, bputFiled} {
		s.Reqs[id] = proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: id}, Group: bputGroup, Num: num + 1, Stage: reqWorking,
			Cards: []string{}, Cost: []proto.ReqCost{}}
	}
	filed := s.Reqs[bputFiled]
	filed.Stage = reqArchived
	s.Reqs[bputFiled] = filed
	for _, task := range []proto.TaskRow{
		bputTaskRow(bputTask1, bputReq1, 1, bputA, bputB), bputTaskRow(bputTask2, bputReq1, 2, bputB, bputA),
		bputTaskRow(bputTask3, bputReq2, 3, bputC, ""), bputTaskRow(bputTask4, "", 4, bputD, ""),
	} {
		s.Tasks[task.ID] = task
	}
	s.Seq = 100
	return &bputWorld{t: t, s: s, now: bputClock}
}

func bputPerson(id string) Who {
	users := map[string]string{bputAlex: "alex-user", bputBob: "bob-user", bputCarol: "carol-user"}
	return Who{Device: users[id] + "-browser", User: users[id], Human: id}
}

func bputAI(id string) Who {
	if id == bputC {
		return Who{Device: "laptop", User: "bob-user", Human: bputBob, AI: id}
	}
	return Who{Device: "laptop", User: "alex-user", Human: bputAlex, AI: id}
}

// bputF is the fields of a payload.
type bputF map[string]any

// command makes the board command of who with that op and those fields.
func (w *bputWorld) command(who Who, t, op string, fields bputF) Command {
	w.t.Helper()
	w.sent++
	w.now += 1000
	nonce := bputID(5000 + w.sent)
	payload := bputF{"t": t, "n": nonce, "ts": w.now, "g": bputGroup, "op": op}
	for name, value := range fields {
		payload[name] = value
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		w.t.Fatal(err)
	}
	return Command{
		PayloadHeader: proto.PayloadHeader{Type: t, Nonce: proto.ID(nonce), Timestamp: w.now, Group: proto.ID(bputGroup)},
		Env:           proto.Envelope{Payload: string(raw)}, Who: who, Now: w.now, Disk: w.d,
	}
}

// bputWire is the fields of a put as proto.BoardPut names them on the wire.
func bputWire(t *testing.T, fields bputF) bputF {
	t.Helper()
	text := func(name string) string {
		value, _ := fields[name].(string)
		return value
	}
	ids := func(name string) []proto.ID {
		list := []proto.ID{}
		for _, id := range fields[name].([]string) {
			list = append(list, proto.ID(id))
		}
		return list
	}
	raw, err := json.Marshal(proto.BoardPut{
		BoardCommand: proto.BoardCommand{ID: proto.ID(text("id"))}, Req: proto.ID(text("req")), Kind: text("kind"), Text: text("text"),
		Status: text("status"), Refs: ids("refs"), To: ids("to"), Task: proto.ID(text("task")), What: text("what"), Card: proto.ID(text("card")),
	})
	if err != nil {
		t.Fatal(err)
	}
	wire := bputF{}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	for _, header := range []string{"t", "n", "ts", "g", "op"} {
		delete(wire, header)
	}
	return wire
}

// send applies a board command as the home does: its function, the finisher
// board on what it returned, and the commit of the sealed result.
func (w *bputWorld) send(who Who, op string, fields bputF) (Result, *Refusal) {
	w.t.Helper()
	if op == "put" {
		fields = bputWire(w.t, fields)
	}
	return w.apply(w.command(who, "board", op, fields))
}

// apply is send for a command that is made already.
func (w *bputWorld) apply(c Command) (Result, *Refusal) {
	w.t.Helper()
	op, _ := c.field("op")
	res, refusal := Commands["board/"+op](w.s, c)
	if refusal != nil {
		return Result{}, refusal
	}
	return w.commit(bwakeFinish(w.s, &c, w.d, w.now, res)), nil
}

func (w *bputWorld) commit(res Result) Result {
	w.t.Helper()
	res = w.s.Seal(res)
	runSame(w.t, res.Answer.Code, "")
	w.s.Commit(res)
	return res
}

// ok sends a command that the home accepts.
func (w *bputWorld) ok(who Who, op string, fields bputF) Result {
	w.t.Helper()
	res, refusal := w.send(who, op, fields)
	if refusal != nil {
		w.t.Fatalf("%s was refused: %s (%s)", op, refusal.Code, refusal.Msg)
	}
	return res
}

// refused sends a command that the home refuses with that code, and returns
// the sentence. A refusal writes nothing.
func (w *bputWorld) refused(code string, who Who, op string, fields bputF) string {
	w.t.Helper()
	seq, entries := w.s.Seq, len(w.s.Board)
	res, refusal := w.send(who, op, fields)
	if refusal == nil {
		w.t.Fatalf("%s %v was accepted; want %s", op, fields, code)
	}
	if refusal.Code != code {
		w.t.Fatalf("%s %v was refused %s (%s); want %s", op, fields, refusal.Code, refusal.Msg, code)
	}
	runSame(w.t, []any{len(res.Rows), w.s.Seq, len(w.s.Board)}, []any{0, seq, entries})
	return refusal.Msg
}

// put is the fields of a put for a new entry of REQ-1, with those of more.
func (w *bputWorld) put(kind string, more bputF) bputF {
	w.sent++
	fields := bputF{"id": bputID(9000 + w.sent), "req": bputReq1, "kind": kind, "text": "words", "status": "open",
		"refs": []string{}, "to": []string{}}
	if kind == boardClaim {
		fields["what"] = "a.go"
	}
	for name, value := range more {
		fields[name] = value
	}
	return fields
}

// add writes a new entry and returns its id.
func (w *bputWorld) add(who Who, kind string, more bputF) string {
	w.t.Helper()
	fields := w.put(kind, more)
	w.ok(who, "put", fields)
	return fields["id"].(string)
}

// again is the fields of a put that changes an entry: the entry as it
// stands, with those of more.
func (w *bputWorld) again(id string, more bputF) bputF {
	e := w.s.Board[id]
	status := boardOpen
	if e.Status == boardClosed {
		status = boardClosed
	}
	fields := bputF{"id": id, "req": e.Req, "kind": e.Kind, "text": e.Text, "status": status, "refs": e.Refs, "to": e.To}
	if e.Task != "" {
		fields["task"] = e.Task
	}
	if e.What != "" {
		fields["what"] = e.What
	}
	for name, value := range more {
		fields[name] = value
	}
	return fields
}

// seed puts an entry straight into the state.
func (w *bputWorld) seed(req, kind, status, by string, change func(*proto.BoardRow)) string {
	w.sent++
	e := proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: bputID(9000 + w.sent), Seq: int64(w.sent)}, Pos: int64(w.sent),
		Group: bputGroup, Req: req, Kind: kind, Status: status, Rev: 1, Text: "seeded", By: by, Timestamp: bputClock, Ed: by, At: bputClock,
		Refs: []string{}, To: []string{}}
	if change != nil {
		change(&e)
	}
	w.s.Board[e.ID] = e
	return e.ID
}

// card puts a card on the disk and returns its id.
func (w *bputWorld) card(kind, status string) string {
	w.sent++
	by, at := bputBob, int64(bputClock-500)
	card := proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: bputID(7000 + w.sent)}, Kind: kind, Body: json.RawMessage(`{}`),
		State: &proto.CardState{Status: status}}
	if status != cardStatusPending {
		card.State.By, card.State.At = &by, &at
	}
	w.d = append(w.d, card)
	return card.ID
}

// bputRows names the rows of a result in their order: "board <status> v<rev>",
// "rev <n>", and the type of any other row.
func bputRows(res Result) []string {
	var names []string
	for _, row := range res.Rows {
		switch r := row.Value().(type) {
		case proto.BoardRow:
			names = append(names, fmt.Sprintf("board %s v%d", r.Status, r.Rev))
		case proto.RevRow:
			names = append(names, fmt.Sprintf("rev %d", r.N))
		case proto.ReqRow:
			names = append(names, "req")
		case proto.TaskRow:
			names = append(names, "task")
		case proto.MsgRow:
			names = append(names, "msg")
		}
	}
	return names
}

func bputNulls(t *testing.T, row any) {
	t.Helper()
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	runSame(t, proto.UnexpectedNulls(raw, "/ok", "/meeting", "/archived"), []string{})
}

// A12.4: an entry is written, changed twice and keeps its three versions.
func TestBputWritesAnEntryAndEachVersionOfIt(t *testing.T) {
	w := bputNew(t)
	fields := w.put(boardClaim, bputF{"task": bputTask1, "what": "internal/conn/switch.go", "text": "first"})
	id := fields["id"].(string)
	res := w.ok(bputAI(bputA), "put", fields)
	first := w.now
	entry := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: id, Seq: 101}, Pos: 101, Group: bputGroup, Req: bputReq1, Kind: "claim", Status: "open", Rev: 1,
		Text: "first", By: bputA, Timestamp: first, Ed: bputA, At: first, Refs: []string{}, To: []string{}, Task: bputTask1, What: "internal/conn/switch.go",
	}
	runSame(t, bputRows(res), []string{"board open v1", "rev 1"})
	runSame(t, res.Rows[0].Value(), any(entry))
	runSame(t, res.Rows[1].Value(), any(proto.RevRow{
		RowHeader: proto.RowHeader{Type: "rev", ID: id + ":1", Seq: 102}, Pos: 102, Group: bputGroup, Entry: id, Req: bputReq1, N: 1, Kind: "claim",
		Status: "open", Text: "first", By: bputA, Timestamp: first, Refs: []string{}, To: []string{}, What: "internal/conn/switch.go",
	}))
	bputNulls(t, res.Rows[0].Value())
	bputNulls(t, res.Rows[1].Value())
	runSame(t, []any{len(res.Items), res.Answer.OK, res.Answer.Num, res.Answer.ID}, []any{0, true, 0, ""})

	// The author changes it, then the owner of the AI that wrote it.
	w.ok(bputAI(bputA), "put", w.again(id, bputF{"text": "second"}))
	second := w.now
	res = w.ok(bputPerson(bputAlex), "put", w.again(id, bputF{"text": "third", "refs": []string{bputTask2}}))
	entry.Seq, entry.Rev, entry.Text, entry.Ed, entry.At, entry.Refs = 105, 3, "third", bputAlex, w.now, []string{bputTask2}
	runSame(t, bputRows(res), []string{"board open v3", "rev 3"})
	runSame(t, res.Rows[0].Value(), any(entry))
	runSame(t, w.s.Board[id], entry)
	version := res.Rows[1].Value().(proto.RevRow)
	runSame(t, []any{version.ID, version.N, version.Text, version.By, version.Timestamp, version.Refs, version.Pos},
		[]any{id + ":3", 3, "third", bputAlex, w.now, []string{bputTask2}, int64(106)})
	runSame(t, []bool{first < second, second < w.now}, []bool{true, true})
}

// Check 1 of a new entry and check 6 of a change: the form, at its bounds.
func TestBputChecksTheFormOfAnEntry(t *testing.T) {
	w := bputNew(t)
	text := func(n int) string { return strings.Repeat("x", n) }
	for _, c := range []struct {
		name string
		put  bputF
		said string
	}{
		{"no kind of the five", w.put("done", nil), "the kind of an entry is claim, agreement, blocked, question or decision"},
		{"a new entry that is closed", w.put(boardQuestion, bputF{"status": "closed"}), "the status of this put is open"},
		{"no text", w.put(boardQuestion, bputF{"text": ""}), "an entry has a text"},
		{"601 bytes", w.put(boardQuestion, bputF{"text": text(601)}), "the bytes of the text: 601, above the limit of 600"},
		{"601 bytes of a claim", w.put(boardClaim, bputF{"text": text(601)}), "the bytes of the text: 601, above the limit of 600"},
		{"601 bytes of a blocked entry", w.put(boardBlocked, bputF{"text": text(601), "refs": []string{bputTask1}}), "the bytes of the text: 601, above the limit of 600"},
		{"1,201 bytes of an agreement", w.put(boardAgreement, bputF{"text": text(1201)}), "the bytes of the text: 1201, above the limit of 1200"},
		{"1,201 bytes of a decision", w.put(boardDecision, bputF{"text": text(1201)}), "the bytes of the text: 1201, above the limit of 1200"},
		{"7 lines", w.put(boardQuestion, bputF{"text": "1\n2\n3\n4\n5\n6\n7"}), "the lines of the text: 7, above the limit of 6"},
		{"9 refs", w.put(boardQuestion, bputF{"refs": bputTestIDs(100, 9)}), "the members of refs: 9, above the limit of 8"},
		{"9 members of to", w.put(boardQuestion, bputF{"to": bputTestIDs(100, 9)}), "the members of to: 9, above the limit of 8"},
		{"a ref twice", w.put(boardQuestion, bputF{"refs": []string{bputTask1, bputTask2, bputTask1}}), "refs names a member twice"},
		{"a member of to twice", w.put(boardQuestion, bputF{"to": []string{bputA, bputA}}), "to names a member twice"},
	} {
		if said := w.refused("bad_request", bputPerson(bputAlex), "put", c.put); said != c.said {
			t.Errorf("%s: %q", c.name, said)
		}
	}

	// At the bounds an entry is accepted.
	for num := 30; num < 38; num++ {
		task := bputTaskRow(bputID(num), bputReq1, num, bputID(100+num), "")
		w.s.Tasks[task.ID] = task
		w.s.AIs[task.Assignee] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{ID: task.Assignee}}}
	}
	w.add(bputPerson(bputAlex), boardQuestion, bputF{"text": text(600)})
	w.add(bputPerson(bputAlex), boardAgreement, bputF{"text": text(1200)})
	w.add(bputPerson(bputAlex), boardDecision, bputF{"text": text(1200)})
	w.add(bputPerson(bputAlex), boardQuestion, bputF{"text": "1\n2\n3\n4\n5\n6"})
	id := w.add(bputPerson(bputAlex), boardQuestion, bputF{"refs": bputTestIDs(30, 8), "to": bputTestIDs(130, 8)})
	runSame(t, []int{len(w.s.Board[id].Refs), len(w.s.Board[id].To)}, []int{8, 8})

	// A change is held to the same form, and may close.
	for said, change := range map[string]bputF{
		"the bytes of the text: 601, above the limit of 600": {"text": text(601)},
		"the status of this put is open or closed":           {"text": "other", "status": "waiting"},
		"the members of refs: 9, above the limit of 8":       {"refs": bputTestIDs(30, 9)},
	} {
		runSame(t, w.refused("bad_request", bputPerson(bputAlex), "put", w.again(id, change)), said)
	}
	w.ok(bputPerson(bputAlex), "put", w.again(id, bputF{"text": text(600), "status": "closed"}))
	runSame(t, w.s.Board[id].Status, "closed")
}

// bputTestIDs lists n ids from bputID(from) on.
func bputTestIDs(from, n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = bputID(from + i)
	}
	return ids
}

// Check 2: the section. General gets its row with its first entry.
func TestBputChecksTheSectionAndWritesGeneral(t *testing.T) {
	w := bputNew(t)
	runSame(t, w.refused("not_found", bputPerson(bputAlex), "put", w.put(boardQuestion, bputF{"req": bputID(99)})), "the group has no such requirement")
	runSame(t, w.refused("conflict", bputPerson(bputAlex), "put", w.put(boardQuestion, bputF{"req": bputFiled})), "the requirement is archived")

	res := w.ok(bputPerson(bputBob), "put", w.put(boardQuestion, bputF{"req": bputGroup}))
	runSame(t, bputRows(res), []string{"req", "board open v1", "rev 1"})
	general := res.Rows[0].Value().(proto.ReqRow)
	runSame(t, general, proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: bputGroup, Seq: 101}, Pos: 101, Group: bputGroup, Title: "General",
		Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}, Created: w.now})
	bputNulls(t, general)
	runSame(t, res.Rows[1].Value().(proto.BoardRow).Req, bputGroup)

	res = w.ok(bputPerson(bputBob), "put", w.put(boardQuestion, bputF{"req": bputGroup}))
	runSame(t, bputRows(res), []string{"board open v1", "rev 1"})
}

// Check 3: what each kind needs.
func TestBputChecksAnEntryByItsKind(t *testing.T) {
	w := bputNew(t)
	noWhat := w.put(boardClaim, nil)
	delete(noWhat, "what")
	for _, c := range []struct {
		name string
		put  bputF
		said string
	}{
		{"a claim without what", noWhat, "a claim, and no other entry, says in what what it claims"},
		{"a question with what", w.put(boardQuestion, bputF{"what": "a.go"}), "a claim, and no other entry, says in what what it claims"},
		{"a blocked entry without refs", w.put(boardBlocked, nil), "a blocked entry names in refs what it waits for"},
		{"to on a claim", w.put(boardClaim, bputF{"to": []string{bputB}}), "only a question, an agreement or a decision has to"},
		{"to on a blocked entry", w.put(boardBlocked, bputF{"refs": []string{bputTask1}, "to": []string{bputB}}), "only a question, an agreement or a decision has to"},
		{"what on two lines", w.put(boardClaim, bputF{"what": "a.go\nb.go"}), "what a claim claims is one line"},
		{"what of 201 bytes", w.put(boardClaim, bputF{"what": strings.Repeat("w", 201)}), "the bytes of what: 201, above the limit of 200"},
	} {
		if said := w.refused("bad_request", bputPerson(bputAlex), "put", c.put); said != c.said {
			t.Errorf("%s: %q", c.name, said)
		}
	}
	w.add(bputPerson(bputAlex), boardClaim, bputF{"what": strings.Repeat("w", 200)})
	w.add(bputPerson(bputAlex), boardBlocked, bputF{"refs": []string{bputTask1}})
	for _, kind := range []string{boardQuestion, boardAgreement, boardDecision} {
		id := w.add(bputPerson(bputAlex), kind, bputF{"to": []string{bputB}})
		runSame(t, w.s.Board[id].To, []string{bputB})
	}

	// A change is held to the same: a blocked entry keeps a ref.
	blocked := w.add(bputPerson(bputAlex), boardBlocked, bputF{"refs": []string{bputTask1}})
	runSame(t, w.refused("bad_request", bputPerson(bputAlex), "put", w.again(blocked, bputF{"refs": []string{}})),
		"a blocked entry names in refs what it waits for")
}

// Checks 4, 5 and 6: who and what an entry names.
func TestBputChecksWhatAnEntryNames(t *testing.T) {
	w := bputNew(t)
	other := w.add(bputPerson(bputAlex), boardQuestion, bputF{"req": bputReq2})
	alex, a := bputPerson(bputAlex), bputAI(bputA)

	// 4: refs are entries the home holds and tasks of the group; to are AI members.
	const noRef, noAI = "refs names neither an entry of the board nor a task of the group", "to names no AI of the group"
	runSame(t, w.refused("not_found", alex, "put", w.put(boardQuestion, bputF{"refs": []string{bputTask1, bputID(99)}})), noRef)
	runSame(t, w.refused("not_found", alex, "put", w.put(boardQuestion, bputF{"to": []string{bputB, bputID(99)}})), noAI)
	runSame(t, w.refused("not_found", alex, "put", w.put(boardQuestion, bputF{"to": []string{bputBob}})), noAI)
	id := w.add(alex, boardQuestion, bputF{"refs": []string{other, bputTask3}})
	runSame(t, w.s.Board[id].Refs, []string{other, bputTask3})

	// 5: the task is one the writer is the assignee or the reviewer of.
	const noTask = "task names no task that the writer is the assignee or the reviewer of"
	runSame(t, w.refused("conflict", a, "put", w.put(boardQuestion, bputF{"task": bputTask3})), noTask)
	runSame(t, w.refused("conflict", a, "put", w.put(boardQuestion, bputF{"task": bputID(99)})), noTask)
	runSame(t, w.refused("conflict", alex, "put", w.put(boardQuestion, bputF{"task": bputTask1})), noTask)
	runSame(t, w.s.Board[w.add(a, boardQuestion, bputF{"task": bputTask1})].Task, bputTask1)
	runSame(t, w.s.Board[w.add(a, boardQuestion, bputF{"task": bputTask2})].Task, bputTask2)

	// 6: an AI in to takes part in the requirement.
	const noPart = "to names an AI that takes no part in the requirement: use ask to reach it"
	runSame(t, w.refused("conflict", a, "put", w.put(boardQuestion, bputF{"to": []string{bputB, bputC}})), noPart)
	runSame(t, w.refused("conflict", a, "put", w.put(boardAgreement, bputF{"to": []string{bputD}})), noPart)
	runSame(t, w.refused("conflict", a, "put", w.put(boardQuestion, bputF{"req": bputGroup, "to": []string{bputB}})), noPart)
	w.add(a, boardQuestion, bputF{"to": []string{bputB, bputSec}})
	w.add(a, boardQuestion, bputF{"req": bputGroup, "to": []string{bputD}})

	// A change is checked for what it adds: what the entry named before may be gone.
	asked := w.add(alex, boardQuestion, bputF{"refs": []string{other}, "to": []string{bputB}})
	delete(w.s.Board, other)
	done := w.s.Tasks[bputTask2]
	done.State = taskDone
	w.s.Tasks[bputTask2] = done
	w.ok(alex, "put", w.again(asked, bputF{"text": "asked again"}))
	runSame(t, w.refused("not_found", alex, "put", w.again(asked, bputF{"refs": []string{other, bputID(99)}})), noRef)
	runSame(t, w.refused("not_found", alex, "put", w.again(asked, bputF{"to": []string{bputB, bputID(99)}})), noAI)
	runSame(t, w.refused("conflict", alex, "put", w.again(asked, bputF{"to": []string{bputB, bputC}})), noPart)
	w.ok(alex, "put", w.again(asked, bputF{"refs": []string{other, bputTask1}, "to": []string{bputB, bputA}}))
}

// Check 7: a requirement holds fewer than 200 entries that are not closed
// and fewer than 1,000 in all.
func TestBputChecksTheRoomOfARequirement(t *testing.T) {
	w := bputNew(t)
	fill := func(req, status string, n int) {
		for range n {
			w.seed(req, boardQuestion, status, bputAlex, nil)
		}
	}
	fill(bputReq1, boardOpen, 100)
	fill(bputReq1, boardVetoed, 50)
	fill(bputReq1, boardWaiting, 49)
	fill(bputReq1, boardClosed, 300)
	fill(bputReq2, boardOpen, 150)
	w.add(bputPerson(bputAlex), boardQuestion, nil)
	runSame(t, w.refused("limit", bputPerson(bputAlex), "put", w.put(boardQuestion, nil)),
		"the requirement holds 500 entries, 200 of them not closed: at most 1000 and 200")
	w.add(bputPerson(bputAlex), boardQuestion, bputF{"req": bputReq2})

	w = bputNew(t)
	fill(bputReq1, boardClosed, 989)
	fill(bputReq1, boardOpen, 10)
	fill(bputReq2, boardClosed, 500)
	w.add(bputPerson(bputAlex), boardQuestion, nil)
	runSame(t, w.refused("limit", bputPerson(bputAlex), "put", w.put(boardQuestion, nil)),
		"the requirement holds 1000 entries, 11 of them not closed: at most 1000 and 200")
	w.add(bputPerson(bputAlex), boardQuestion, bputF{"req": bputReq2})

	// A change needs no room.
	id := w.seed(bputReq1, boardQuestion, boardOpen, bputAlex, nil)
	w.ok(bputPerson(bputAlex), "put", w.again(id, bputF{"text": "changed"}))
}

// Check 8 and 5.3: who approved an entry that a put writes.
func TestBputApprovesByItsWriterOrByADecidedCard(t *testing.T) {
	w := bputNew(t)
	alex, a := bputPerson(bputAlex), bputAI(bputA)
	decided, pending := w.card(cardKindDecision, cardStatusDecided), w.card(cardKindDecision, cardStatusPending)
	approval, expired := w.card(cardKindApproval, cardStatusDecided), w.card(cardKindDecision, "expired")
	settled := w.card(cardKindDecision, cardStatusDecided)
	w.d[len(w.d)-1].Body = briefJSON(proto.DecisionBody{Settled: true})

	// A person approves the agreement or the decision they write, and nothing else.
	for kind, approved := range map[string]bool{boardAgreement: true, boardDecision: true, boardQuestion: false, boardClaim: false} {
		e := w.s.Board[w.add(alex, kind, nil)]
		want := (*proto.BoardApproval)(nil)
		if approved {
			want = &proto.BoardApproval{By: bputAlex, At: e.Timestamp}
		}
		runSame(t, e.OK, want)
	}
	// An AI approves nothing by itself.
	runSame(t, w.s.Board[w.add(a, boardAgreement, nil)].OK, (*proto.BoardApproval)(nil))

	// With a decided decision card, the person who decided it approved the AI's entry.
	for _, kind := range []string{boardAgreement, boardDecision} {
		runSame(t, w.s.Board[w.add(a, kind, bputF{"card": decided})].OK, &proto.BoardApproval{By: bputBob, At: bputClock - 500, Card: decided})
	}
	const noCard = "card names no decision card that a person decided, for an agreement or a decision of an AI"
	for name, c := range map[string]struct {
		who Who
		put bputF
	}{
		"a pending card":                  {a, w.put(boardDecision, bputF{"card": pending})},
		"an expired card":                 {a, w.put(boardDecision, bputF{"card": expired})},
		"a decided approval card":         {a, w.put(boardDecision, bputF{"card": approval})},
		"a card settled by the secretary": {a, w.put(boardDecision, bputF{"card": settled})},
		"no message":                      {a, w.put(boardDecision, bputF{"card": bputID(99)})},
		"a card sent by a person":         {alex, w.put(boardDecision, bputF{"card": decided})},
		"a card on a question":            {a, w.put(boardQuestion, bputF{"card": decided})},
		"a card on a claim":               {a, w.put(boardClaim, bputF{"card": decided})},
		"a card on a blocked note":        {a, w.put(boardBlocked, bputF{"card": decided, "refs": []string{bputTask1}})},
	} {
		if said := w.refused("conflict", c.who, "put", c.put); said != noCard {
			t.Errorf("%s: %q", name, said)
		}
	}
}

// The checks of a new entry come in the order of the contract: of two that
// fail, the earlier answers.
func TestBputMakesTheChecksOfANewEntryInOrder(t *testing.T) {
	w := bputNew(t)
	a := bputAI(bputA)
	for range bputOpenLimit {
		w.seed(bputReq2, boardQuestion, boardOpen, bputAlex, nil)
	}
	for _, c := range []struct {
		checks, code string
		put          bputF
	}{
		{"1 before 2", "bad_request", w.put("done", bputF{"req": bputID(99)})},
		{"2 before 3", "not_found", w.put(boardBlocked, bputF{"req": bputID(99)})},
		{"2 before 3, archived", "conflict", w.put(boardBlocked, bputF{"req": bputFiled})},
		{"3 before 4", "bad_request", w.put(boardBlocked, bputF{"to": []string{bputID(99)}})},
		{"4 before 5", "not_found", w.put(boardQuestion, bputF{"refs": []string{bputID(99)}, "task": bputTask3})},
		{"5 before 6", "conflict", w.put(boardQuestion, bputF{"task": bputTask3, "to": []string{bputC}})},
		{"6 before 7", "conflict", w.put(boardQuestion, bputF{"req": bputReq2, "to": []string{bputB}})},
		{"7 before 8", "limit", w.put(boardDecision, bputF{"req": bputReq2, "card": bputID(99)})},
	} {
		said := w.refused(c.code, a, "put", c.put)
		if c.checks == "5 before 6" && !strings.HasPrefix(said, "task names no task") {
			t.Errorf("%s: %q", c.checks, said)
		}
		if c.checks == "6 before 7" && !strings.HasPrefix(said, "to names an AI that takes no part") {
			t.Errorf("%s: %q", c.checks, said)
		}
	}
}

// 5.5: a claim on a part that an open claim of another member holds waits.
func TestBputLetsAClaimWaitBehindTheHolderOfItsPart(t *testing.T) {
	w := bputNew(t)
	a, b := bputAI(bputA), bputAI(bputB)
	first := w.add(a, boardClaim, bputF{"what": "internal/conn/switch.go"})
	runSame(t, w.s.Board[first].Status, "open")

	// What is compared as written, after trimming, across the sections of the group.
	second := w.s.Board[w.add(b, boardClaim, bputF{"what": "  internal/conn/switch.go "})]
	runSame(t, []string{second.Status, second.Wait, second.What}, []string{"waiting", first, "  internal/conn/switch.go "})
	across := w.s.Board[w.add(bputPerson(bputBob), boardClaim, bputF{"req": bputGroup, "what": "internal/conn/switch.go"})]
	runSame(t, []string{across.Status, across.Wait}, []string{"waiting", first})
	for name, what := range map[string]string{"another part": "internal/conn/Switch.go", "a longer path": "internal/conn/switch.go.bak"} {
		if e := w.s.Board[w.add(b, boardClaim, bputF{"what": what})]; e.Status != "open" || e.Wait != "" {
			t.Errorf("%s: %s behind %q", name, e.Status, e.Wait)
		}
	}
	// A member's own claim does not hold a part against that member.
	own := w.s.Board[w.add(a, boardClaim, bputF{"what": "internal/conn/switch.go"})]
	runSame(t, []string{own.Status, own.Wait}, []string{"open", ""})

	// The oldest open claim of another member is the holder: no claim that waits, is vetoed or is closed.
	w = bputNew(t)
	w.seed(bputReq1, boardClaim, boardWaiting, bputA, func(e *proto.BoardRow) { e.What = "x" })
	w.seed(bputReq1, boardClaim, boardVetoed, bputA, func(e *proto.BoardRow) { e.What = "x" })
	w.seed(bputReq1, boardClaim, boardClosed, bputA, func(e *proto.BoardRow) { e.What = "x" })
	free := w.s.Board[w.add(b, boardClaim, bputF{"what": "x"})]
	runSame(t, []string{free.Status, free.Wait}, []string{"open", ""})
	younger := w.seed(bputReq2, boardClaim, boardOpen, bputC, func(e *proto.BoardRow) { e.What, e.Pos = "y", 60 })
	older := w.seed(bputReq1, boardClaim, boardOpen, bputD, func(e *proto.BoardRow) { e.What, e.Pos = "y", 50 })
	behind := w.s.Board[w.add(b, boardClaim, bputF{"what": "y"})]
	runSame(t, []any{behind.Status, behind.Wait, behind.Wait == younger}, []any{"waiting", older, false})

	// Only claims hold and wait: an entry without what is no part.
	w = bputNew(t)
	w.seed(bputReq1, boardQuestion, boardOpen, bputA, nil)
	blank := w.s.Board[w.add(b, boardClaim, bputF{"what": " "})]
	runSame(t, []string{blank.Status, blank.Wait}, []string{"open", ""})
	question := w.s.Board[w.add(bputAI(bputA), boardQuestion, nil)]
	runSame(t, []string{question.Status, question.Wait}, []string{"open", ""})
}

// The checks of a change, 1 to 5, each alone and in their order.
func TestBputChecksAChange(t *testing.T) {
	w := bputNew(t)
	a := bputAI(bputA)
	claim := w.add(a, boardClaim, bputF{"task": bputTask1})
	decided, pending := w.card(cardKindDecision, cardStatusDecided), w.card(cardKindDecision, cardStatusPending)

	// 3: kind, req, task and what are those of the entry.
	const same = "kind, req, task and what of an entry do not change"
	for name, change := range map[string]bputF{
		"kind": {"kind": boardQuestion, "text": "x"}, "req": {"req": bputReq2, "text": "x"}, "task": {"task": bputTask2, "text": "x"},
		"what": {"what": "b.go", "text": "x"},
	} {
		if said := w.refused("bad_request", a, "put", w.again(claim, change)); said != same {
			t.Errorf("%s: %q", name, said)
		}
	}
	noTask := w.again(claim, bputF{"text": "x"})
	delete(noTask, "task")
	runSame(t, w.refused("bad_request", a, "put", noTask), same)

	// 5: something changes; each of text, status, refs and to is a change.
	runSame(t, w.refused("conflict", a, "put", w.again(claim, nil)), "the put changes nothing")
	question := w.add(a, boardQuestion, nil)
	for _, change := range []bputF{{"text": "other"}, {"refs": []string{bputTask2}}, {"to": []string{bputB}}, {"status": "closed"}} {
		rev := w.s.Board[question].Rev
		w.ok(a, "put", w.again(question, change))
		runSame(t, w.s.Board[question].Rev, rev+1)
	}

	// 1: a closed entry does not change.
	runSame(t, w.refused("conflict", a, "put", w.again(question, bputF{"text": "reopened", "status": "open"})), "the entry is closed")

	// 4: what a person approved, an AI changes with a decided decision card only.
	theirs := w.add(a, boardAgreement, bputF{"card": decided})
	const bring = "a person approved this entry: bring the change to a person with request_decision"
	runSame(t, w.refused("forbidden", a, "put", w.again(theirs, bputF{"text": "x"})), bring)
	runSame(t, w.refused("forbidden", a, "put", w.again(theirs, bputF{"status": "closed"})), bring)
	runSame(t, strings.HasPrefix(w.refused("conflict", a, "put", w.again(theirs, bputF{"text": "x", "card": pending})), "card names no decision card"), true)
	w.ok(a, "put", w.again(theirs, bputF{"text": "x", "card": decided}))
	runSame(t, w.s.Board[theirs].OK, &proto.BoardApproval{By: bputBob, At: bputClock - 500, Card: decided})
	// An entry that no person approved needs no card.
	plain := w.add(a, boardAgreement, nil)
	w.ok(a, "put", w.again(plain, bputF{"text": "x"}))
	runSame(t, w.s.Board[plain].OK, (*proto.BoardApproval)(nil))

	// The order: 1 before 2, 2 before 3, 3 before 4, 4 before 5.
	b := bputAI(bputB)
	runSame(t, w.refused("conflict", b, "put", w.again(question, bputF{"text": "x"})), "the entry is closed")
	w.refused("forbidden", b, "put", w.again(claim, bputF{"kind": boardQuestion}))
	w.refused("bad_request", a, "put", w.again(theirs, bputF{"kind": boardQuestion}))
	runSame(t, w.refused("forbidden", a, "put", w.again(theirs, nil)), bring)
	runSame(t, strings.HasPrefix(w.refused("conflict", a, "put", w.again(theirs, bputF{"card": pending})), "card names"), true)
	runSame(t, w.refused("conflict", a, "put", w.again(theirs, bputF{"card": decided, "status": "waiting"})), "the put changes nothing")
	w.refused("bad_request", a, "put", w.again(theirs, bputF{"card": decided, "text": strings.Repeat("x", 1201)}))
}

// bputCell is one cell of the table of 5.2: who changes or closes whose entry.
type bputCell struct {
	who   Who
	entry string
	close bool
	code  string // "" when the home accepts
}

// Check 2 of a change, the table of 5.2: who may change and close what.
func TestBputLetsTheRightMembersChangeAndCloseAnEntry(t *testing.T) {
	w := bputNew(t)
	alex, bob, carol := bputPerson(bputAlex), bputPerson(bputBob), bputPerson(bputCarol)
	a, b, c, sec := bputAI(bputA), bputAI(bputB), bputAI(bputC), bputAI(bputSec)
	entries := map[string]func() string{
		"of the AI a":      func() string { return w.add(a, boardQuestion, nil) },
		"of Bob's AI c":    func() string { return w.add(c, boardQuestion, bputF{"req": bputReq2}) },
		"of Alex":          func() string { return w.add(alex, boardQuestion, nil) },
		"of Bob":           func() string { return w.add(bob, boardQuestion, nil) },
		"of the secretary": func() string { return w.add(sec, boardQuestion, nil) },
		"approved, of a": func() string {
			return w.add(a, boardAgreement, bputF{"card": w.card(cardKindDecision, cardStatusDecided)})
		},
		"approved, of Alex": func() string { return w.add(alex, boardAgreement, nil) },
	}
	const forbidden = "forbidden"
	for _, cell := range []bputCell{
		// The author changes and closes.
		{a, "of the AI a", false, ""}, {a, "of the AI a", true, ""},
		{bob, "of Bob", false, ""}, {bob, "of Bob", true, ""},
		{sec, "of the secretary", false, ""}, {sec, "of the secretary", true, ""},
		// The owner of the AI that wrote it changes and closes.
		{alex, "of the AI a", false, ""}, {alex, "of the AI a", true, ""},
		{bob, "of Bob's AI c", false, ""}, {bob, "of Bob's AI c", true, ""},
		// An admin changes and closes any entry.
		{alex, "of Bob", false, ""}, {alex, "of Bob", true, ""},
		{alex, "of Bob's AI c", false, ""}, {alex, "of Bob's AI c", true, ""},
		// Any other person does neither.
		{bob, "of Alex", false, forbidden}, {bob, "of Alex", true, forbidden},
		{bob, "of the AI a", false, forbidden}, {bob, "of the AI a", true, forbidden},
		{carol, "of Bob", false, forbidden}, {carol, "of Bob's AI c", true, forbidden},
		// The secretary closes an entry that no person approved, and changes none.
		{sec, "of the AI a", false, forbidden}, {sec, "of the AI a", true, ""},
		{sec, "of Bob", false, forbidden}, {sec, "of Bob", true, ""},
		{sec, "approved, of a", true, forbidden}, {sec, "approved, of Alex", true, forbidden},
		// Any other AI does neither, also one of the same owner.
		{b, "of the AI a", false, forbidden}, {b, "of the AI a", true, forbidden},
		{c, "of Bob", false, forbidden}, {a, "of Alex", true, forbidden},
		// The author of an approved entry is held by check 4, not by this one; a person is not held by it.
		{a, "approved, of a", true, forbidden}, {alex, "approved, of a", false, ""}, {alex, "approved, of Alex", true, ""},
	} {
		id := entries[cell.entry]()
		change := bputF{"text": "changed"}
		if cell.close {
			change = bputF{"status": "closed"}
		}
		_, refusal := w.send(cell.who, "put", w.again(id, change))
		code := ""
		if refusal != nil {
			code = refusal.Code
		}
		if code != cell.code {
			t.Errorf("%s %s, close %t: %q", w.name(cell.who), cell.entry, cell.close, code)
		}
		e := w.s.Board[id]
		if cell.code == "" && (e.Ed != cell.who.Member() || e.Rev != 2 || (e.Status == "closed") != cell.close) {
			t.Errorf("%s %s, close %t: version %d by %s, %s", w.name(cell.who), cell.entry, cell.close, e.Rev, e.Ed, e.Status)
		}
	}

	// The secretary's close changes no word: with one it is a change, which is not the secretary's,
	// and so is a put that does not close.
	id := entries["of the AI a"]()
	w.refused("forbidden", sec, "put", w.again(id, nil))
	w.refused("forbidden", sec, "put", w.again(id, bputF{"status": "closed", "text": "last word"}))
	w.refused("forbidden", sec, "put", w.again(id, bputF{"status": "closed", "refs": []string{bputTask1}}))
	w.refused("forbidden", sec, "put", w.again(id, bputF{"status": "closed", "to": []string{bputB}}))
	// With a decided card the secretary closes what a person approved.
	id = entries["approved, of Alex"]()
	w.ok(sec, "put", w.again(id, bputF{"status": "closed", "card": w.card(cardKindDecision, cardStatusDecided)}))
	runSame(t, w.s.Board[id].Status, "closed")
}

func (w *bputWorld) name(who Who) string {
	names := map[string]string{bputAlex: "Alex", bputBob: "Bob", bputCarol: "Carol", bputSec: "the secretary", bputA: "a", bputB: "b", bputC: "c", bputD: "d"}
	return names[who.Member()]
}

// What a change leaves: the ok of who changed it, and a status that only a
// close changes.
func TestBputLeavesTheStatusAndSetsTheApprovalOfAChange(t *testing.T) {
	w := bputNew(t)
	alex, bob, a, b := bputPerson(bputAlex), bputPerson(bputBob), bputAI(bputA), bputAI(bputB)

	// A person's change of an agreement or a decision approves it; of another kind it approves nothing.
	agreement := w.add(a, boardAgreement, nil)
	w.ok(alex, "put", w.again(agreement, bputF{"text": "as Alex wants it"}))
	runSame(t, w.s.Board[agreement].OK, &proto.BoardApproval{By: bputAlex, At: w.now})
	claim := w.add(a, boardClaim, nil)
	w.ok(alex, "put", w.again(claim, bputF{"text": "as Alex wants it"}))
	runSame(t, w.s.Board[claim].OK, (*proto.BoardApproval)(nil))

	// A waiting claim and a vetoed entry stay as they are when their words change.
	waiting := w.add(b, boardClaim, nil)
	w.ok(b, "put", w.again(waiting, bputF{"text": "still mine"}))
	e := w.s.Board[waiting]
	runSame(t, []any{e.Status, e.Wait, e.Rev, e.Text}, []any{"waiting", claim, 2, "still mine"})
	w.ok(bob, "veto", bputF{"id": waiting, "text": "no"})
	w.ok(b, "put", w.again(waiting, bputF{"text": "please"}))
	e = w.s.Board[waiting]
	runSame(t, []any{e.Status, e.Veto.By, e.Rev}, []any{"vetoed", bputBob, 4})

	// A close ends the wait and the veto of an entry.
	w.ok(b, "put", w.again(waiting, bputF{"status": "closed"}))
	e = w.s.Board[waiting]
	runSame(t, []any{e.Status, e.Wait, e.Veto, e.Rev}, []any{"closed", "", (*proto.BoardVetoInfo)(nil), 5})
	behind := w.add(b, boardClaim, nil)
	w.ok(b, "put", w.again(behind, bputF{"status": "closed"}))
	e = w.s.Board[behind]
	runSame(t, []any{e.Status, e.Wait}, []any{"closed", ""})
}

// board ok (4.1): what it does by the entry.
func TestBputOKApprovesAndLiftsAVeto(t *testing.T) {
	w := bputNew(t)
	alex, bob, carol, a := bputPerson(bputAlex), bputPerson(bputBob), bputPerson(bputCarol), bputAI(bputA)

	// Only a person; an entry the board has; not a closed one.
	agreement := w.add(a, boardAgreement, nil)
	runSame(t, w.refused("forbidden", a, "ok", bputF{"id": agreement}), "only a person approves or vetoes an entry")
	runSame(t, w.refused("not_found", bob, "ok", bputF{"id": bputID(99)}), "the board has no such entry")
	closed := w.add(a, boardAgreement, nil)
	w.ok(a, "put", w.again(closed, bputF{"status": "closed"}))
	runSame(t, w.refused("conflict", bob, "ok", bputF{"id": closed}), "the entry is closed")
	runSame(t, w.refused("forbidden", a, "ok", bputF{"id": bputID(99)}), "only a person approves or vetoes an entry")

	// An agreement or a decision that is not vetoed: ok is set to the person, in a version of theirs.
	w = bputNew(t)
	for _, kind := range []string{boardAgreement, boardDecision} {
		id := w.add(a, kind, nil)
		res := w.ok(bob, "ok", bputF{"id": id})
		e := w.s.Board[id]
		runSame(t, bputRows(res), []string{"board open v2", "rev 2"})
		runSame(t, []any{e.OK, e.Ed, e.At, e.Status}, []any{&proto.BoardApproval{By: bputBob, At: w.now}, bputBob, w.now, "open"})
		runSame(t, res.Rows[1].Value().(proto.RevRow).OK, &proto.BoardApproval{By: bputBob, At: w.now})
	}

	// Vetoed: who vetoed it, or an admin, lifts the veto as well; anyone else approves and it stays vetoed.
	for name, c := range map[string]struct {
		by     Who
		status string
	}{"the vetoer": {bob, "open"}, "an admin": {alex, "open"}, "another person": {carol, "vetoed"}} {
		id := w.add(a, boardDecision, nil)
		w.ok(bob, "veto", bputF{"id": id})
		w.ok(c.by, "ok", bputF{"id": id})
		e := w.s.Board[id]
		if e.Status != c.status || (e.Veto == nil) != (c.status == "open") || e.OK == nil || e.OK.By != c.by.Human || e.Rev != 3 {
			t.Errorf("%s: %s, veto %v, ok %v, version %d", name, e.Status, e.Veto, e.OK, e.Rev)
		}
	}

	// A claim, a blocked entry or a question is not approved: an ok lifts its veto, and does nothing else.
	const nothing, others = "the entry has nothing to approve and no veto to lift", "a veto is lifted by who gave it or by an admin"
	for _, kind := range []string{boardClaim, boardBlocked, boardQuestion} {
		more := bputF{"refs": []string{bputTask2}}
		if kind == boardClaim {
			more = bputF{"what": "ok.go"}
		}
		id := w.add(a, kind, more)
		runSame(t, w.refused("conflict", alex, "ok", bputF{"id": id}), nothing)
		w.ok(bob, "veto", bputF{"id": id})
		runSame(t, w.refused("forbidden", carol, "ok", bputF{"id": id}), others)
		w.ok(bob, "ok", bputF{"id": id})
		e := w.s.Board[id]
		runSame(t, []any{e.Status, e.Veto, e.OK, e.Ed}, []any{"open", (*proto.BoardVetoInfo)(nil), (*proto.BoardApproval)(nil), bputBob})
		w.ok(bob, "veto", bputF{"id": id})
		w.ok(alex, "ok", bputF{"id": id})
		runSame(t, []any{w.s.Board[id].Status, w.s.Board[id].Rev}, []any{"open", 5})
	}

	// A claim whose part another member holds by then waits when its veto is lifted.
	mine := w.add(a, boardClaim, bputF{"what": "shared.go"})
	w.ok(bob, "veto", bputF{"id": mine})
	theirs := w.add(bputAI(bputB), boardClaim, bputF{"what": "shared.go"})
	runSame(t, w.s.Board[theirs].Status, "open")
	w.ok(bob, "ok", bputF{"id": mine})
	e := w.s.Board[mine]
	runSame(t, []any{e.Status, e.Wait, e.Veto}, []any{"waiting", theirs, (*proto.BoardVetoInfo)(nil)})
}

// board veto (4.1).
func TestBputVetoMarksAnEntry(t *testing.T) {
	w := bputNew(t)
	alex, bob, a := bputPerson(bputAlex), bputPerson(bputBob), bputAI(bputA)
	id := w.add(a, boardDecision, bputF{"card": w.card(cardKindDecision, cardStatusDecided)})
	approved := w.s.Board[id].OK

	runSame(t, w.refused("forbidden", a, "veto", bputF{"id": id}), "only a person approves or vetoes an entry")
	runSame(t, w.refused("not_found", bob, "veto", bputF{"id": bputID(99)}), "the board has no such entry")
	runSame(t, w.refused("bad_request", bob, "veto", bputF{"id": id, "text": strings.Repeat("r", 301)}),
		"the bytes of the reason: 301, above the limit of 300")
	runSame(t, w.refused("bad_request", bob, "veto", bputF{"id": bputID(99), "text": strings.Repeat("r", 301)}),
		"the bytes of the reason: 301, above the limit of 300")
	runSame(t, w.refused("bad_request", bob, "veto", bputF{"id": "no id"}), "proto: not a random id")
	runSame(t, w.refused("bad_request", bob, "ok", bputF{"id": "no id"}), "proto: not a random id")
	_, refusal := w.apply(w.command(bob, "board", "put", bputF{"id": id}))
	runSame(t, refusal, &Refusal{"bad_request", "proto: a field that is always present is missing"})

	res := w.ok(bob, "veto", bputF{"id": id, "text": strings.Repeat("r", 300)})
	e := w.s.Board[id]
	runSame(t, bputRows(res), []string{"board vetoed v2", "rev 2"})
	runSame(t, []any{e.Status, e.Veto, e.OK, e.Ed, e.At},
		[]any{"vetoed", &proto.BoardVetoInfo{By: bputBob, At: w.now, Text: strings.Repeat("r", 300)}, approved, bputBob, w.now})
	runSame(t, res.Rows[1].Value().(proto.RevRow).Veto, e.Veto)
	runSame(t, w.refused("conflict", alex, "veto", bputF{"id": id}), "the entry is vetoed already")

	// A veto without a reason; a claim that waited waits for nothing once it is vetoed.
	w.add(a, boardClaim, nil)
	waiting := w.add(bputAI(bputB), boardClaim, nil)
	w.ok(alex, "veto", bputF{"id": waiting})
	e = w.s.Board[waiting]
	runSame(t, []any{e.Status, e.Wait, e.Veto}, []any{"vetoed", "", &proto.BoardVetoInfo{By: bputAlex, At: w.now}})

	closed := w.add(a, boardQuestion, nil)
	w.ok(a, "put", w.again(closed, bputF{"status": "closed"}))
	runSame(t, w.refused("conflict", bob, "veto", bputF{"id": closed}), "the entry is closed")
}

// The three commands are in the table of a node under their keys.
func TestBputCommandsAreInTheTable(t *testing.T) {
	for _, key := range []string{"board/put", "board/ok", "board/veto"} {
		if Commands[key] == nil {
			t.Errorf("no command under %s", key)
		}
	}
}
