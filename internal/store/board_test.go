package store

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The rows of the group board in the store (planning/contracts/board.md 2.6):
// the columns Put derives, the state rows, the pages of fetch and retention.

func boardReq(group, id string, seq int64, archived int64, cards ...string) proto.ReqRow {
	row := proto.ReqRow{RowHeader: header("req", id, seq), Pos: seq, Group: group, Stage: "working", Cards: cards, Created: 5}
	if archived != 0 {
		row.Stage, row.Archived = "archived", &archived
	}
	return row
}

func boardEntry(group, id, req, status string, seq, pos int64) proto.BoardRow {
	return proto.BoardRow{RowHeader: header("board", id, seq), Pos: pos, Group: group, Req: req, Kind: "claim", Status: status,
		Rev: 1, Timestamp: 7, Refs: []string{}, To: []string{}}
}

func boardRev(group, entry, req string, n int, seq int64) proto.RevRow {
	return proto.RevRow{RowHeader: header("rev", fmt.Sprintf("%s:%d", entry, n), seq), Pos: seq, Group: group, Entry: entry, Req: req,
		N: n, Kind: "claim", Status: "open", Timestamp: 8, Refs: []string{}, To: []string{}}
}

func boardLeft(t *testing.T, s *Store, group string) string {
	t.Helper()
	return scalar[string](t, s.db, "SELECT coalesce(group_concat(id,',' ORDER BY seq),'') FROM row WHERE g=?", group)
}

func TestBoardRowsRoundTripAsStored(t *testing.T) {
	roundTripGolden[proto.ReqRow](t, "req")
	roundTripGolden[proto.ReqRow](t, "req-meeting")
	roundTripGolden[proto.BoardRow](t, "board-claim")
	roundTripGolden[proto.BoardRow](t, "board-vetoed")
	roundTripGolden[proto.RevRow](t, "rev")
}

func TestBoardColumns(t *testing.T) {
	s := openDB(t, ":memory:")
	put(t, s, "g", 10, boardReq("g", "open", 1, 0))
	put(t, s, "g", 10, boardReq("g", "filed", 2, 99))
	put(t, s, "g", 10, boardEntry("g", "e1", "open", "open", 3, 3))
	put(t, s, "g", 10, boardRev("g", "e1", "open", 1, 4))
	put(t, s, "g", 10, proto.TaskRow{RowHeader: header("task", "t1", 5), State: "done"})
	put(t, s, "g", 10, proto.TaskRow{RowHeader: header("task", "t2", 6), State: "active"})
	equal(t, scalar[string](t, s.db, "SELECT group_concat(id||' '||final,',' ORDER BY seq) FROM row WHERE g='g'"),
		"open 0,filed 1,e1 0,e1:1 0,t1 1,t2 0")
	equal(t, scalar[string](t, s.db, "SELECT group_concat(id||' '||pos||' '||ts,',' ORDER BY seq) FROM row WHERE g='g' AND r IN ('req','board','rev')"),
		"open 1 5,filed 2 5,e1 3 7,e1:1 4 8")
	equal(t, scalar[int](t, s.db, "SELECT sum(keep+pending+in_main+gone)+count(thread) FROM row WHERE g='g'"), 0)

	// A new version keeps the entry's pos and its first time, and moves its seq.
	next := boardEntry("g", "e1", "open", "closed", 7, 3)
	next.Timestamp = 70
	put(t, s, "g", 20, next)
	equal(t, scalar[string](t, s.db, "SELECT seq||' '||pos||' '||ts||' '||mt FROM row WHERE g='g' AND id='e1'"), "7 3 7 20")
}

func TestBoardStateRows(t *testing.T) {
	s := openDB(t, ":memory:")
	put(t, s, "g", 10, proto.GroupRow{RowHeader: header("group", "g", 1)})
	put(t, s, "g", 10, boardReq("g", "open", 2, 0))
	put(t, s, "g", 10, boardReq("g", "filed", 3, 99))
	put(t, s, "g", 10, boardEntry("g", "e-open", "open", "open", 4, 4))
	put(t, s, "g", 10, boardEntry("g", "e-filed", "filed", "open", 5, 5))
	put(t, s, "g", 10, boardRev("g", "e-open", "open", 1, 6))
	put(t, s, "g", 10, boardEntry("g", "e-general", "g", "closed", 7, 7))
	put(t, s, "g", 10, boardEntry("g", "e-gone", "open", "open", 8, 8))
	put(t, s, "g", 20, proto.GoneRow{RowHeader: header("board", "e-gone", 9), Gone: true})
	put(t, s, "g", 10, msg("m10", 10, nil, true, "text"))
	// Another group archived a requirement of the same id: that is not this group's.
	put(t, s, "other", 10, boardReq("other", "open", 1, 99))
	put(t, s, "other", 10, boardEntry("other", "e-other", "open", "open", 2, 2))

	rows, err := within(t, s, func(tx *Tx) ([]json.RawMessage, error) { return tx.StateRows("g") })
	equal(t, ids(t, rows, err), []string{"g", "open", "filed", "e-open", "e-general"})
	rows, err = within(t, s, func(tx *Tx) ([]json.RawMessage, error) { return tx.StateRows("other") })
	equal(t, ids(t, rows, err), []string{"open"})

	v := snapshot(t, s, "g")
	rows, err = v.StateRows()
	equal(t, ids(t, rows, err), []string{"g", "open", "filed", "e-open", "e-general"})
	rows, err = v.StateAfter(0, 10)
	equal(t, ids(t, rows, err), []string{"g", "open", "filed", "e-open", "e-general", "e-gone"})
	rows, err = v.StateAfter(4, 7)
	equal(t, ids(t, rows, err), []string{"e-general"})
	rows, err = v.StateAfter(3, 4)
	equal(t, ids(t, rows, err), []string{"e-open"})
	rows, err = v.StateAfter(9, 10)
	emptyJSON(t, rows, err)
}

func TestBoardPages(t *testing.T) {
	s := openDB(t, ":memory:")
	put(t, s, "g", 10, boardReq("g", "r1", 1, 99))
	for i, id := range []string{"a", "b", "c"} {
		put(t, s, "g", 10, boardEntry("g", id, "r1", "open", int64(10+i), int64(2+i)))
	}
	put(t, s, "g", 10, boardEntry("g", "elsewhere", "r2", "open", 20, 5))
	put(t, s, "other", 10, boardEntry("other", "foreign", "r1", "open", 1, 1))
	for n := 1; n <= 3; n++ {
		put(t, s, "g", 10, boardRev("g", "a", "r1", n, int64(30+n)))
	}
	put(t, s, "g", 10, boardRev("g", "b", "r1", 1, 40))
	put(t, s, "other", 10, boardRev("other", "a", "r1", 9, 2))

	v := snapshot(t, s, "g")
	rows, err := v.PageBoard("r1", 0, 10)
	equal(t, ids(t, rows, err), []string{"c", "b", "a"})
	rows, err = v.PageBoard("r1", 0, 2)
	equal(t, ids(t, rows, err), []string{"c", "b"})
	rows, err = v.PageBoard("r1", 3, 10)
	equal(t, ids(t, rows, err), []string{"a"})
	rows, err = v.PageBoard("none", 0, 10)
	emptyJSON(t, rows, err)

	rows, err = v.PageRev("a", 0, 10)
	equal(t, ids(t, rows, err), []string{"a:3", "a:2", "a:1"})
	rows, err = v.PageRev("a", 0, 1)
	equal(t, ids(t, rows, err), []string{"a:3"})
	rows, err = v.PageRev("a", 32, 10)
	equal(t, ids(t, rows, err), []string{"a:1"})
	rows, err = v.PageRev("none", 0, 10)
	emptyJSON(t, rows, err)
}

// A requirement that is not archived loses nothing, whatever its age, and
// keeps the messages in its cards.
func TestRetentionKeepsAnOpenRequirement(t *testing.T) {
	s := openDB(t, ":memory:")
	now := time.Date(2026, 5, 6, 1, 0, 0, 0, time.UTC)
	old := now.AddDate(0, 0, -2).UnixMilli() - 1
	card := func(id string, seq int64) {
		row := msg(id, seq, nil, true, "brief")
		row.Timestamp = old
		put(t, s, "g", old, row)
	}
	put(t, s, "g", old, boardReq("g", "open", 1, 0, "pinned", "second"))
	put(t, s, "g", old, boardReq("g", "filed", 2, old, "unpinned"))
	put(t, s, "other", old, boardReq("other", "foreign", 1, 0, "loose"))
	card("pinned", 3)
	card("second", 4)
	card("unpinned", 5)
	card("loose", 6)
	put(t, s, "g", old, boardEntry("g", "closed", "open", "closed", 7, 7))
	put(t, s, "g", old, boardRev("g", "closed", "open", 1, 8))
	retain := func() { check(t, s.Write(func(tx *Tx) error { return tx.Retain(now, 2) })) }

	retain()
	equal(t, boardLeft(t, s, "g"), "open,pinned,second,closed,closed:1")

	put(t, s, "g", old, boardReq("g", "open", 9, old, "pinned", "second"))
	retain()
	equal(t, boardLeft(t, s, "g"), "")
}

// An archived requirement leaves in two steps: its entries and versions once
// it has been archived for the retention period, its row once no task names
// it.
func TestRetentionOfAnArchivedRequirement(t *testing.T) {
	s := openDB(t, ":memory:")
	now := time.Date(2026, 5, 6, 1, 0, 0, 0, time.UTC)
	cut := now.AddDate(0, 0, -2).UnixMilli()
	old := cut - 1
	seq := int64(0)
	next := func() int64 { seq++; return seq }
	section := func(group, id string, archived int64) {
		put(t, s, group, old, boardReq(group, id, next(), archived))
		put(t, s, group, old, boardEntry(group, id+"-e", id, "open", next(), seq))
		put(t, s, group, old, boardRev(group, id+"-e", id, 1, next()))
	}
	section("g", "aged", old)
	section("g", "edge", cut)
	section("g", "named", old)
	section("other", "aged", cut)
	put(t, s, "g", cut, proto.TaskRow{RowHeader: header("task", "part", next()), Group: "g", State: "done", Req: "named"})
	put(t, s, "other", cut, proto.TaskRow{RowHeader: header("task", "far", next()), Group: "other", State: "done", Req: "aged"})
	retain := func() { check(t, s.Write(func(tx *Tx) error { return tx.Retain(now, 2) })) }

	retain()
	equal(t, boardLeft(t, s, "g"), "edge,edge-e,edge-e:1,named,part")
	equal(t, boardLeft(t, s, "other"), "aged,aged-e,aged-e:1,far")

	check(t, s.Write(func(tx *Tx) error {
		_, err := tx.Exec("DELETE FROM row WHERE g='g' AND id='part'")
		return err
	}))
	retain()
	equal(t, boardLeft(t, s, "g"), "edge,edge-e,edge-e:1")
}

// Of General, whose id is the group's, a closed entry leaves with its
// versions once its last change is older than the retention period.
func TestRetentionOfGeneral(t *testing.T) {
	s := openDB(t, ":memory:")
	now := time.Date(2026, 5, 6, 1, 0, 0, 0, time.UTC)
	cut := now.AddDate(0, 0, -2).UnixMilli()
	old := cut - 1
	seq := int64(0)
	entry := func(id, req, status string, mt int64) {
		seq += 2
		put(t, s, "g", mt, boardEntry("g", id, req, status, seq-1, seq-1))
		put(t, s, "g", old, boardRev("g", id, req, 1, seq))
	}
	put(t, s, "g", old, proto.ReqRow{RowHeader: header("req", "g", 100), Pos: 100, Group: "g", Stage: "open", Cards: []string{}})
	put(t, s, "g", old, boardReq("g", "open", 101, 0))
	entry("closed-old", "g", "closed", old)
	entry("closed-edge", "g", "closed", cut)
	entry("open-old", "g", "open", old)
	entry("vetoed-old", "g", "vetoed", old)
	entry("closed-of-req", "open", "closed", old)

	check(t, s.Write(func(tx *Tx) error { return tx.Retain(now, 2) }))
	equal(t, boardLeft(t, s, "g"),
		"closed-edge,closed-edge:1,open-old,open-old:1,vetoed-old,vetoed-old:1,closed-of-req,closed-of-req:1,g,open")
}
