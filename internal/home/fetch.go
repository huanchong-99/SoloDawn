package home

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Fetch is a fetch request on ctl (planning/contracts/datachannel.md section 4):
// a page by kind (Kind), one live row (Row, RowID), or a page by thread or the
// main line (Thread). Of the board, kind board with Req is a page of the
// entries of that requirement, and kind rev with Entry one of the versions
// of that entry (planning/contracts/board.md 2.6).
type Fetch struct {
	proto.FetchPage
	Thread *string `json:"thread,omitempty"`
	Kind   string  `json:"kind,omitempty"`
	Query  *string `json:"q,omitempty"`
	Req    string  `json:"req,omitempty"`
	Entry  string  `json:"entry,omitempty"`
	Row    string  `json:"r,omitempty"`
	RowID  string  `json:"row,omitempty"`
}

// The two kinds of a fetch that read the board.
const (
	fetBoard = "board"
	fetRev   = "rev"
)

// Fetch answers req on c (planning/contracts/datachannel.md section 4). On the
// goroutine of the group it checks that the group exists and serves the device
// of c, pins and closes a store.Snapshot, reads and packs the answer, and
// queues the response frame on c.
//
// Fetch waits for the group and for the store's writer, as Sync does: it must
// not be called on the goroutine of a group or inside a transaction of the
// store.
func (l *Loop) Fetch(c *Conn, req Fetch) {
	read, ok := fetSelectRead(req)
	if !ok {
		if !l.replyMoved(c, req.ID, req.Group) && !l.replyDeleted(c, req.ID, req.Group) {
			c.send(runErr(req.ID, "bad_request", "a fetch has a limit of 1 to 100 and a before of at least 0, req exactly with kind board and entry exactly with kind rev"))
		}
		return
	}
	l.askHome(c, req.ID, req.Group, func(g *runGroup) {
		g.fetRun(c, req.ID, func(snap *store.Snapshot) (any, error) { return read(req, snap) })
	})
}

func fetSelectRead(req Fetch) (func(Fetch, *store.Snapshot) (proto.Fetched, error), bool) {
	if req.Query != nil {
		return fetPageRead, kbSearchOK(req)
	}
	if fetIsRow(req) {
		return fetOneRow, fetNamed(req)
	}
	return fetPageRead, fetPageOK(req)
}

func fetIsRow(req Fetch) bool {
	return req.Kind == "" && (req.Row != "" || req.RowID != "")
}

func fetPageOK(req Fetch) bool {
	return 1 <= req.Limit && req.Limit <= 100 && req.Before >= 0 && fetNamed(req)
}

// fetNamed reports whether a fetch names a requirement exactly with kind
// board, and an entry exactly with kind rev.
func fetNamed(req Fetch) bool {
	return (req.Kind == fetBoard) == (req.Req != "") && (req.Kind == fetRev) == (req.Entry != "")
}

// fetRun answers request re of c with the frame that read makes from a
// snapshot of the group.
func (g *runGroup) fetRun(c *Conn, re int64, read func(*store.Snapshot) (any, error)) {
	if !g.fetAdmit(c, re) {
		return
	}
	frame, err := g.fetRead(read)
	if err != nil {
		g.loop.cfg.Report(fmt.Errorf("group %s, a fetch of %s: %w", g.state.ID, c.device, err))
		c.send(runErr(re, "internal", "the home could not read the group; the cause is in its log"))
		return
	}
	c.send(frame)
}

func (g *runGroup) fetAdmit(c *Conn, re int64) bool {
	if g.seats[c] == nil {
		return false
	}
	refusal := runReader(g.state, c.device)
	if refusal != nil {
		c.send(runErr(re, refusal.Code, refusal.Msg))
		return false
	}
	return true
}

func (g *runGroup) fetRead(read func(*store.Snapshot) (any, error)) (any, error) {
	snap, err := g.loop.cfg.Store.Snapshot(g.state.ID)
	if err != nil {
		return nil, err
	}
	defer snap.Close()
	return read(snap)
}

func fetPageRead(req Fetch, snap *store.Snapshot) (proto.Fetched, error) {
	rows, err := fetQueryRows(req, snap)
	if err != nil {
		return proto.Fetched{}, err
	}
	return fetPack(req.ID, rows, req.Limit), nil
}

func fetQueryRows(req Fetch, snap *store.Snapshot) ([]json.RawMessage, error) {
	if req.Query != nil {
		return snap.SearchKB(*req.Query, req.Limit+1)
	}
	if req.Kind != "" {
		return fetKindRows(req, snap)
	}
	return snap.PageThread(req.Thread, req.Before, req.Limit+1)
}

func fetKindRows(req Fetch, snap *store.Snapshot) ([]json.RawMessage, error) {
	switch req.Kind {
	case fetBoard:
		return snap.PageBoard(req.Req, req.Before, req.Limit+1)
	case fetRev:
		return snap.PageRev(req.Entry, req.Before, req.Limit+1)
	}
	return snap.PageKind(req.Kind, req.Before, req.Limit+1)
}

func fetOneRow(req Fetch, snap *store.Snapshot) (proto.Fetched, error) {
	row, err := snap.Row(req.Row, req.RowID)
	if errors.Is(err, sql.ErrNoRows) {
		return fetFetched(req.ID, []json.RawMessage{}, false), nil
	}
	if err != nil {
		return proto.Fetched{}, err
	}
	// A stored row is at most 16 KiB (planning/contracts/conventions.md section 4),
	// so one row always fits in a 60 KiB ctl frame.
	return fetFetched(req.ID, []json.RawMessage{row}, false), nil
}

func fetPack(re int64, rows []json.RawMessage, limit int) proto.Fetched {
	page := fetCut(fetFetched(re, []json.RawMessage{}, true), rows, limit)
	return fetFetched(re, page, len(page) < len(rows))
}

// fetCut returns the first rows, at most limit, that fit the answer empty,
// which has no rows and "more":true.
func fetCut(empty any, rows []json.RawMessage, limit int) []json.RawMessage {
	frame, _ := runJSON(empty)
	// 61,440 bytes is the ctl message limit (planning/contracts/conventions.md section 4).
	room := 61_440 - len(frame)
	page := fetFirst(runBatches(rows[:min(len(rows), limit)], room))
	if len(page) == len(rows) {
		// "more":false is one byte longer than "more":true.
		page = fetFirst(runBatches(page, room-1))
	}
	return page
}

func fetFirst(batches [][]json.RawMessage) []json.RawMessage {
	if len(batches) == 0 {
		return []json.RawMessage{}
	}
	return batches[0]
}

func fetFetched(re int64, rows []json.RawMessage, more bool) proto.Fetched {
	return proto.Fetched{
		Type:    "fetched",
		Success: proto.Success{Re: re, OK: true},
		Rows:    rows,
		More:    more,
	}
}
