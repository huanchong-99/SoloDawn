package home_test

import (
	"encoding/json"
	"fmt"
	"maps"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The seam of the group board (planning/contracts/board.md section 2): the
// keys of its commands, its rows in the state, in a push, in a read and in
// a fetch, and the finishers.

func boardReq(id, stage string) proto.ReqRow {
	return proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: id}, Group: groupID, Num: 1, Title: "Show the path",
		Stage: stage, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock}
}

func boardArchived(id string) proto.ReqRow {
	at := int64(clock)
	row := boardReq(id, "archived")
	row.Archived = &at
	return row
}

func boardEntry(id, req string) proto.BoardRow {
	return proto.BoardRow{RowHeader: proto.RowHeader{Type: "board", ID: id}, Group: groupID, Req: req, Kind: "claim", Status: "open",
		Rev: 1, Text: "mine", By: aiID, Timestamp: clock, Ed: aiID, At: clock, Refs: []string{}, To: []string{}, What: "a.go"}
}

func boardRev(entry, req string, n int) proto.RevRow {
	return proto.RevRow{RowHeader: proto.RowHeader{Type: "rev", ID: fmt.Sprintf("%s:%d", entry, n)}, Group: groupID, Entry: entry, Req: req,
		N: n, Kind: "claim", Status: "open", Text: "mine", By: aiID, Timestamp: clock, Refs: []string{}, To: []string{}, What: "a.go"}
}

// boardFinishers replaces the finishers of the package for one test. A test
// that starts a loop calls it first, so that the loop is closed before they
// are put back.
func boardFinishers(t *testing.T, set map[string]home.Finisher) {
	t.Helper()
	held := maps.Clone(home.Finishers)
	t.Cleanup(func() {
		clear(home.Finishers)
		maps.Copy(home.Finishers, held)
	})
	clear(home.Finishers)
	maps.Copy(home.Finishers, set)
}

func TestBoardCommandsAreFoundByTheirOp(t *testing.T) {
	for key, c := range map[string]struct{ t, more string }{
		"board/put":   {"board", `,"op":"put","kind":"claim"`},
		"board/veto":  {"board", `,"op":"veto","action":"x"`},
		"req/set":     {"req", `,"op":"set"`},
		"req/archive": {"req", `,"op":"archive","kind":"x"`},
	} {
		calls := 0
		table := home.Table{key: func(*home.State, home.Command) (home.Result, *home.Refusal) {
			calls++
			return home.Result{}, nil
		}}
		res := apply(t, table, group(t), receipts{}, signed(browser, c.t, 1, c.more))
		equal(t, []any{key, res.Answer, calls}, []any{key, store.Outcome{OK: true}, 1})
	}
	// Without its op a board or req payload names no command, whatever the table holds under its t.
	for _, typ := range []string{"board", "req"} {
		calls := 0
		f := func(*home.State, home.Command) (home.Result, *home.Refusal) {
			calls++
			return home.Result{}, nil
		}
		res := apply(t, home.Table{typ: f, typ + "/": f}, group(t), receipts{}, signed(browser, typ, 1, ``))
		equal(t, []any{res.Answer.Code, calls}, []any{"bad_request", 0})
	}
}

func TestCommitHoldsTheRowsOfTheBoard(t *testing.T) {
	s := group(t)
	equal(t, []any{s.Reqs, s.Board}, []any{map[string]proto.ReqRow{}, map[string]proto.BoardRow{}})
	open, filed := id(40), id(41)
	s.Commit(home.Result{Rows: []home.Row{
		home.RowOf(boardReq(open, "working")), home.RowOf(boardReq(filed, "working")),
		home.RowOf(boardEntry(id(50), open)), home.RowOf(boardRev(id(50), open, 1)),
		home.RowOf(boardEntry(id(51), filed)), home.RowOf(boardEntry(id(52), filed)),
		home.RowOf(boardEntry(id(53), groupID)),
	}})
	equal(t, []int{len(s.Reqs), len(s.Board)}, []int{2, 4})
	equal(t, []any{s.Reqs[open].Stage, s.Board[id(51)].Req, s.Board[id(53)].Req, s.Seq}, []any{"working", filed, groupID, int64(17)})

	// A new version takes the place of the entry.
	closed := boardEntry(id(50), open)
	closed.Status, closed.Rev = "closed", 2
	s.Commit(home.Result{Rows: []home.Row{home.RowOf(closed), home.RowOf(boardRev(id(50), open, 2))}})
	equal(t, []any{len(s.Board), s.Board[id(50)].Status, s.Board[id(50)].Rev}, []any{4, "closed", 2})

	// A requirement that arrives archived takes its entries out of the state, and no other's.
	s.Commit(home.Result{Rows: []home.Row{home.RowOf(boardArchived(filed))}})
	equal(t, []any{len(s.Reqs), s.Reqs[filed].Stage, *s.Reqs[filed].Archived}, []any{2, "archived", int64(clock)})
	equal(t, []int{len(s.Board), len(s.Tasks)}, []int{2, 0})
	equal(t, []string{s.Board[id(50)].Req, s.Board[id(53)].Req}, []string{open, groupID})

	// A requirement that is written again and is not archived keeps its entries.
	s.Commit(home.Result{Rows: []home.Row{home.RowOf(boardReq(open, "ready"))}})
	equal(t, []any{s.Reqs[open].Stage, len(s.Board)}, []any{"ready", 2})
}

func TestFinishersRunOnTheResultOfACommandInTheirOrder(t *testing.T) {
	var saw []string
	finisher := func(name string) home.Finisher {
		return func(s *home.State, c *home.Command, d home.Disk, at int64, res home.Result) home.Result {
			saw = append(saw, fmt.Sprintf("%s by=%t now=%t disk=%t rows=%d seq=%d", name, c.Who.Human == ownerID, at == clock, d != nil, len(res.Rows), s.Seq))
			res.Rows = append(res.Rows, home.RowOf(noteRow(name+"-note", 0, name, ownerID)))
			res.Items = append(res.Items, home.Item{AI: aiID, Why: "notice", Code: name})
			return res
		}
	}
	calls := 0
	table := home.Table{}
	table.Add("note", writeNote(&calls))

	boardFinishers(t, map[string]home.Finisher{
		"cost": finisher("cost"), "stage": finisher("stage"), "extra": finisher("extra"),
		"board": finisher("board"), "meeting": finisher("meeting"),
	})
	s := group(t)
	res := apply(t, table, s, receipts{}, signed(browser, "note", 1, `,"text":"x"`))
	equal(t, saw, []string{
		"board by=true now=true disk=true rows=1 seq=10", "meeting by=true now=true disk=true rows=2 seq=10",
		"stage by=true now=true disk=true rows=3 seq=10", "cost by=true now=true disk=true rows=4 seq=10",
	})
	equal(t, []any{res.Answer.OK, res.Answer.Code, len(res.Rows)}, []any{true, "", 5})
	last := res.Rows[4].Value().(proto.NoteRow)
	equal(t, []any{last.ID, last.Seq, last.Pos}, []any{"cost-note", int64(15), int64(15)})
	equal(t, res.Items, []home.Item{{AI: aiID, Why: "notice", Code: "board"}, {AI: aiID, Why: "notice", Code: "meeting"},
		{AI: aiID, Why: "notice", Code: "stage"}, {AI: aiID, Why: "notice", Code: "cost"}})

	// A name that nobody registered is passed over; a refused command reaches no finisher.
	saw = nil
	boardFinishers(t, map[string]home.Finisher{"cost": finisher("cost"), "board": finisher("board")})
	apply(t, table, group(t), receipts{}, signed(browser, "note", 2, `,"text":"x"`))
	equal(t, saw, []string{"board by=true now=true disk=true rows=1 seq=10", "cost by=true now=true disk=true rows=2 seq=10"})
	saw = nil
	refused := apply(t, table, group(t), receipts{}, signed(browser, "note", 3, `,"text":""`))
	equal(t, []any{refused.Answer.Code, len(saw)}, []any{"conflict", 0})
}

func TestFinishersRunOnTheResultOfATimerAndOfAnEvent(t *testing.T) {
	rec := &runRecord{}
	boardFinishers(t, map[string]home.Finisher{"stage": func(_ *home.State, c *home.Command, d home.Disk, at int64, res home.Result) home.Result {
		rec.add("command=%t disk=%t now=%d rows=%d", c != nil, d != nil, at-clock, len(res.Rows))
		for i, row := range res.Rows {
			if note, ok := row.Value().(proto.NoteRow); ok {
				res.Rows = append(res.Rows, home.RowOf(runNote(note.ID+"-finished", 0, fmt.Sprint(i))))
			}
		}
		return res
	}})
	tables := runTables()
	tables.Timers.Add("tick", func(_ *home.State, _ home.Disk, at int64) home.Result {
		if at != clock+5 {
			return home.Result{}
		}
		return home.Result{Rows: []home.Row{home.RowOf(runNote("timed", 0, "t"))}}
	})
	tables.Events.Add("happened", func(_ *home.State, _ home.Disk, _ int64, event any) home.Result {
		return home.Result{Rows: []home.Row{home.RowOf(runNote(event.(string), 0, "e"))}}
	})
	w, p := runFounded(t, tables)
	p.watch(groupID, false)

	w.loop.Tick(time.UnixMilli(clock + 5))
	p.gets(runRows(groupID, runNote("timed", 4, "t"), runNote("timed-finished", 5, "0")))
	w.clock.Store(clock + 9)
	equal(t, w.loop.Event("happened", "event"), true)
	p.gets(runRows(groupID, runNote("event", 6, "e"), runNote("event-finished", 7, "0")))
	w.loop.Tick(time.UnixMilli(clock + 6))
	w.idle()
	equal(t, rec.all(), []string{
		"command=true disk=true now=0 rows=3", "command=false disk=true now=5 rows=1",
		"command=false disk=true now=9 rows=1", "command=false disk=true now=6 rows=0",
	})
	equal(t, runQuery[string](t, w.db, "SELECT group_concat(id||' '||seq,',' ORDER BY seq) FROM row WHERE r='note'"),
		"timed 4,timed-finished 5,event 6,event-finished 7")
}

// boardSeed is a command that writes the rows of the board in its payload.
func boardSeed(_ *home.State, c home.Command) (home.Result, *home.Refusal) {
	var p struct {
		Reqs    []proto.ReqRow   `json:"reqs"`
		Entries []proto.BoardRow `json:"entries"`
		Revs    []proto.RevRow   `json:"revs"`
	}
	json.Unmarshal([]byte(c.Env.Payload), &p)
	var rows []home.Row
	for _, row := range p.Reqs {
		rows = append(rows, home.RowOf(row))
	}
	for _, row := range p.Entries {
		rows = append(rows, home.RowOf(row))
	}
	for _, row := range p.Revs {
		rows = append(rows, home.RowOf(row))
	}
	return home.Result{Rows: rows}, nil
}

// boardProbe answers with how many requirements and entries the state holds.
func boardProbe(s *home.State, _ home.Command) (home.Result, *home.Refusal) {
	return home.Result{Answer: store.Outcome{Num: len(s.Reqs), ID: fmt.Sprint(len(s.Board))}}, nil
}

func boardTables() home.Tables {
	tables := runTables()
	tables.Commands["seed"] = boardSeed
	tables.Commands["probe"] = boardProbe
	return tables
}

// seeds sends the seed command and returns its answer, which follows the
// rows a peer that watches is pushed.
func (p *runPeer) seeds(reqs []proto.ReqRow, entries []proto.BoardRow, revs []proto.RevRow) (answer string) {
	p.w.t.Helper()
	raw, err := json.Marshal(map[string]any{"reqs": reqs, "entries": entries, "revs": revs})
	equal(p.w.t, err, nil)
	return fmt.Sprintf(`{"re":%d,"ok":true}`, p.send(groupID, "seed", ","+string(raw[1:len(raw)-1])))
}

func (p *runPeer) probes(reqs, entries int) {
	p.w.t.Helper()
	re := p.send(groupID, "probe", ``)
	p.gets(fmt.Sprintf(`{"re":%d,"ok":true,"num":%d,"id":"%d"}`, re, reqs, entries))
}

// A state_only reader is pushed and reads the requirement rows and the
// entries of every requirement that is not archived, and never a version; a
// full reader is pushed every row.
func TestBoardRowsReachAStateOnlyReaderWithoutVersions(t *testing.T) {
	w, owner := runFounded(t, boardTables())
	host := w.attach(laptop)
	open, filed := id(40), id(41)
	host.watch(groupID, true)
	owner.watch(groupID, false)

	answer := owner.seeds([]proto.ReqRow{boardReq(open, "working"), boardReq(filed, "working")},
		[]proto.BoardRow{boardEntry(id(50), open), boardEntry(id(51), filed)},
		[]proto.RevRow{boardRev(id(50), open, 1), boardRev(id(51), filed, 1)})
	pushed := func(p *runPeer) []string {
		t.Helper()
		var frame proto.Rows
		equal(t, json.Unmarshal([]byte(p.next()), &frame), nil)
		equal(t, frame.Type, "rows")
		return synIDs(t, frame.Rows)
	}
	equal(t, pushed(host), []string{open, filed, id(50), id(51)})
	equal(t, pushed(owner), []string{open, filed, id(50), id(51), id(50) + ":1", id(51) + ":1"})
	owner.gets(answer)
	owner.probes(2, 2)

	read := func(re, since int64) []string {
		w.loop.Sync(host.conn, proto.Sync{Request: proto.Request{ID: re}, Group: groupID, Since: since, StateOnly: true})
		return synCollect(t, host, re).ids
	}
	equal(t, read(40, 0), []string{groupID, ownerID, aiID, open, filed, id(50), id(51)})
	equal(t, read(41, 3), []string{open, filed, id(50), id(51)})

	// Archived: the row stays a state row, its entries are none any more, in a first read and from a cursor.
	answer = owner.seeds([]proto.ReqRow{boardArchived(filed)}, nil, nil)
	equal(t, pushed(host), []string{filed})
	equal(t, pushed(owner), []string{filed})
	owner.gets(answer)
	owner.probes(2, 1)
	equal(t, read(42, 0), []string{groupID, ownerID, aiID, open, id(50), filed})
	equal(t, read(43, 3), []string{open, id(50), filed})

	// A full reader's read from a cursor holds every row written since, versions included.
	w.loop.Sync(owner.conn, proto.Sync{Request: proto.Request{ID: 44}, Group: groupID, Since: 3})
	equal(t, synCollect(t, owner, 44).ids, []string{open, id(50), id(51), id(50) + ":1", id(51) + ":1", filed})

	// A home that starts again holds the requirements and the entries of those that are not archived.
	w.loop.Close()
	w = runStart(t, w.db, boardTables())
	w.nonce.Store(100)
	w.attach(browser).probes(2, 1)
}

func synIDs(t *testing.T, rows []json.RawMessage) []string {
	t.Helper()
	ids := []string{}
	for _, raw := range rows {
		var h proto.RowHeader
		equal(t, json.Unmarshal(raw, &h), nil)
		ids = append(ids, h.ID)
	}
	return ids
}

func fetBoard(id int64, kind, req, entry string, before int64, limit int) home.Fetch {
	f := fetKind(id, groupID, kind, before, limit)
	f.Req, f.Entry = req, entry
	return f
}

func TestFetchPagesTheEntriesOfARequirementAndTheVersionsOfAnEntry(t *testing.T) {
	_, p := runFounded(t, boardTables())
	open, filed := id(40), id(41)
	p.gets(p.seeds([]proto.ReqRow{boardReq(open, "working"), boardArchived(filed)},
		[]proto.BoardRow{boardEntry(id(50), filed), boardEntry(id(51), filed), boardEntry(id(52), filed), boardEntry(id(53), open)},
		[]proto.RevRow{boardRev(id(50), filed, 1), boardRev(id(50), filed, 2), boardRev(id(51), filed, 1)}))
	page := func(req home.Fetch) (ids []string, more bool) {
		t.Helper()
		return fetParsed(t, req.ID, fetCall(p, req))
	}

	// The entries of an archived requirement, newest first, page by page.
	ids, more := page(fetBoard(1, "board", filed, "", 0, 2))
	equal(t, []any{ids, more}, []any{[]string{id(52), id(51)}, true})
	ids, more = page(fetBoard(2, "board", filed, "", 7, 2))
	equal(t, []any{ids, more}, []any{[]string{id(50)}, false})
	ids, more = page(fetBoard(3, "board", open, "", 0, 10))
	equal(t, []any{ids, more}, []any{[]string{id(53)}, false})
	ids, more = page(fetBoard(4, "board", id(49), "", 0, 10))
	equal(t, []any{ids, more}, []any{[]string{}, false})

	// The versions of one entry, newest first.
	ids, more = page(fetBoard(5, "rev", "", id(50), 0, 1))
	equal(t, []any{ids, more}, []any{[]string{id(50) + ":2"}, true})
	ids, more = page(fetBoard(6, "rev", "", id(50), 11, 5))
	equal(t, []any{ids, more}, []any{[]string{id(50) + ":1"}, false})
	ids, more = page(fetBoard(7, "rev", "", id(53), 0, 5))
	equal(t, []any{ids, more}, []any{[]string{}, false})

	// req is there exactly with kind board, and entry exactly with kind rev.
	row := fetRow(0, groupID, "req", open)
	row.Req = open
	for i, req := range []home.Fetch{
		fetBoard(0, "board", "", "", 0, 10), fetBoard(0, "board", filed, id(50), 0, 10), fetBoard(0, "board", "", id(50), 0, 10),
		fetBoard(0, "rev", "", "", 0, 10), fetBoard(0, "rev", filed, id(50), 0, 10), fetBoard(0, "rev", filed, "", 0, 10),
		fetBoard(0, "note", filed, "", 0, 10), fetBoard(0, "note", "", id(50), 0, 10), fetBoard(0, "", filed, "", 0, 10),
		fetBoard(0, "", "", id(50), 0, 10), fetBoard(0, "board", filed, "", 0, 0), fetBoard(0, "rev", "", id(50), -1, 10), row,
	} {
		req.ID = int64(20 + i)
		fetError(t, req.ID, fetCall(p, req), "bad_request")
	}
	ids, more = page(fetRow(40, groupID, "req", open))
	equal(t, []any{ids, more}, []any{[]string{open}, false})
}
