package host

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const boardFetchLimit = 50

// Schemas registered on Tools match internal/proto/testdata/tools.json.
// board_put and board_read require req in group sessions (secretary, group);
// mcp.go removes req from required for task and external sessions.
var (
	boardPutSchema = json.RawMessage(`{"type":"object","properties":{"card":{"type":"string"},"entry":{"type":"string"},"kind":{"type":"string","enum":["claim","agreement","blocked","question","decision"]},"refs":{"type":"array","items":{"type":"string"}},"req":{"type":"string"},"status":{"type":"string","enum":["open","closed"],"default":"open"},"text":{"type":"string"},"to":{"type":"array","items":{"type":"string"}},"what":{"type":"string"}},"required":["text","req"],"additionalProperties":false}`)

	boardReadSchema = json.RawMessage(`{"type":"object","properties":{"closed":{"type":"boolean","default":false},"entry":{"type":"string"},"req":{"type":"string"}},"required":["req"],"additionalProperties":false}`)

	meetingPassSchema = json.RawMessage(`{"type":"object","properties":{"ready":{"type":"boolean","default":false},"req":{"type":"string"}},"required":["req"],"additionalProperties":false}`)
)

func init() {
	Register(Tools, "board_put", Tool{
		Description: "Write a new entry on a requirement's section of the group board, or update or close a written entry (E-…). A task (T-…) is not changed here: it moves with the task tools, and refs can name it.",
		Schema:      boardPutSchema,
		Call:        callBoardPut,
	})
	Register(Tools, "board_read", Tool{
		Description: "Read a requirement's section of the group board, or one entry by its id: a written entry (E-…) with its version history, or a task (T-…).",
		Schema:      boardReadSchema,
		Call:        callBoardRead,
	})
	Register(Tools, "meeting_pass", Tool{
		Description: "End your turn in a running design meeting; set ready true when you have nothing more to add.",
		Schema:      meetingPassSchema,
		For:         forGroupSession,
		Call:        callMeetingPass,
	})
}

func forGroupSession(c Caller) bool {
	return c.Kind == GroupSession
}

type boardPutArgs struct {
	Kind   *string   `json:"kind,omitempty"`
	Text   string    `json:"text"`
	Entry  *string   `json:"entry,omitempty"`
	Status *string   `json:"status,omitempty"`
	What   *string   `json:"what,omitempty"`
	Refs   *[]string `json:"refs,omitempty"`
	To     *[]string `json:"to,omitempty"`
	Card   *string   `json:"card,omitempty"`
	Req    *string   `json:"req,omitempty"`
}

type boardPutResult struct {
	Entry  string `json:"entry"`
	Rev    int    `json:"rev"`
	Status string `json:"status"`
	Holder string `json:"holder,omitempty"`
}

type boardReadArgs struct {
	Req    *string `json:"req,omitempty"`
	Closed *bool   `json:"closed,omitempty"`
	Entry  *string `json:"entry,omitempty"`
}

type boardReadReq struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Stage string `json:"stage"`
}

type boardReadEntry struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Status   string   `json:"status"`
	Text     string   `json:"text"`
	By       string   `json:"by"`
	At       int64    `json:"at,omitempty"`
	Task     string   `json:"task,omitempty"`
	What     string   `json:"what,omitempty"`
	Refs     []string `json:"refs,omitempty"`
	To       []string `json:"to,omitempty"`
	Approved string   `json:"approved,omitempty"`
	Branch   string   `json:"branch,omitempty"`
	Commit   string   `json:"commit,omitempty"`
}

type boardReadResult struct {
	Req     boardReadReq     `json:"req"`
	Entries []boardReadEntry `json:"entries"`
}

type boardReadVersion struct {
	Rev    int    `json:"rev"`
	By     string `json:"by"`
	At     int64  `json:"at"`
	Status string `json:"status"`
	Text   string `json:"text"`
}

type boardEntryHistoryResult struct {
	Entry    boardReadEntry     `json:"entry"`
	Versions []boardReadVersion `json:"versions"`
}

type meetingPassArgs struct {
	Req   string `json:"req"`
	Ready *bool  `json:"ready,omitempty"`
}

func badBoardRequest(msg string) error {
	return &Error{Code: "bad_request", Message: msg}
}

func callBoardPut(ctx context.Context, h *Host, c Caller, raw json.RawMessage) (any, error) {
	var a boardPutArgs
	if err := decodeTalkArgs(raw, &a); err != nil {
		return nil, err
	}
	if err := checkBoardPutSecrets(a); err != nil {
		return nil, err
	}
	cmd, err := prepareBoardPut(h, c, a)
	if err != nil {
		return nil, err
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(cmd)); err != nil {
		return nil, err
	}
	return readBoardPutResult(h, c.Group, string(cmd.ID))
}

func checkBoardPutSecrets(a boardPutArgs) error {
	if err := CheckOutboundSecret(a.Text); err != nil {
		return err
	}
	if a.What != nil {
		return CheckOutboundSecret(*a.What)
	}
	return nil
}

func prepareBoardPut(h *Host, c Caller, a boardPutArgs) (proto.BoardPut, error) {
	if c.Kind == GroupSession && a.Req == nil {
		return proto.BoardPut{}, badBoardRequest("board_put requires req in a group session")
	}
	if a.Entry != nil {
		return prepareBoardChange(h, c, a)
	}
	return prepareBoardNew(h, c, a)
}

func prepareBoardNew(h *Host, c Caller, a boardPutArgs) (proto.BoardPut, error) {
	if a.Kind == nil {
		return proto.BoardPut{}, badBoardRequest("board_put requires kind or entry")
	}
	reqRow, err := resolveBoardTargetReq(h, c, a.Req)
	if err != nil {
		return proto.BoardPut{}, err
	}
	refs, to, err := resolveBoardRefsAndTo(h, c.Group, a.Refs, a.To, nil, nil)
	if err != nil {
		return proto.BoardPut{}, err
	}
	return buildBoardNewCmd(h, c, reqRow.ID, a, refs, to), nil
}

func buildBoardNewCmd(h *Host, c Caller, reqID string, a boardPutArgs, refs, to []proto.ID) proto.BoardPut {
	cmd := proto.BoardPut{
		BoardCommand: proto.BoardCommand{HomeCommand: secHomeHeader(h, c, "board"), Op: "put", ID: proto.NewNonce()},
		Req:          proto.ID(reqID),
		Kind:         *a.Kind,
		Text:         a.Text,
		Status:       boardPutStatus(a.Status),
		Refs:         refs,
		To:           to,
		What:         derefStr(a.What),
		Card:         proto.ID(derefStr(a.Card)),
	}
	if c.Kind != GroupSession {
		cmd.Task = proto.ID(c.Task)
	}
	return cmd
}

func prepareBoardChange(h *Host, c Caller, a boardPutArgs) (proto.BoardPut, error) {
	existing, err := resolveBoardEntry(h, c.Group, *a.Entry)
	if err != nil {
		return proto.BoardPut{}, err
	}
	refs, to, err := resolveBoardRefsAndTo(h, c.Group, a.Refs, a.To, existing.Refs, existing.To)
	if err != nil {
		return proto.BoardPut{}, err
	}
	return proto.BoardPut{
		BoardCommand: proto.BoardCommand{HomeCommand: secHomeHeader(h, c, "board"), Op: "put", ID: proto.ID(existing.ID)},
		Req:          proto.ID(existing.Req),
		Kind:         existing.Kind,
		Text:         a.Text,
		Status:       boardPutStatus(a.Status),
		Refs:         refs,
		To:           to,
		Task:         proto.ID(existing.Task),
		What:         existing.What,
		Card:         proto.ID(derefStr(a.Card)),
	}, nil
}

func derefStr(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func boardPutStatus(p *string) string {
	if p == nil {
		return "open"
	}
	return *p
}

func resolveBoardRefsAndTo(h *Host, group string, refsArg, toArg *[]string, fallbackRefs, fallbackTo []string) ([]proto.ID, []proto.ID, error) {
	refs, err := resolveBoardRefsArg(h, group, refsArg, fallbackRefs)
	if err != nil {
		return nil, nil, err
	}
	to, err := resolveBoardToArg(h, group, toArg, fallbackTo)
	if err != nil {
		return nil, nil, err
	}
	return refs, to, nil
}

func resolveBoardRefsArg(h *Host, group string, arg *[]string, fallback []string) ([]proto.ID, error) {
	if arg == nil {
		return toProtoIDs(fallback), nil
	}
	out := make([]proto.ID, 0, len(*arg))
	for _, ref := range *arg {
		id, err := resolveBoardRef(h, group, ref)
		if err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, nil
}

func resolveBoardRef(h *Host, group, ref string) (proto.ID, error) {
	if strings.HasPrefix(ref, "E-") {
		row, err := resolveBoardEntry(h, group, ref)
		return proto.ID(row.ID), err
	}
	if isTaskLabel(ref) {
		return resolveTaskID(h, group, ref)
	}
	return "", missingTargetError("ref", ref, validBoardRefs(h, group))
}

func validBoardRefs(h *Host, group string) []string {
	var valid []string
	boards, _, _ := loadLiveBoards(h.Rows, group)
	for _, b := range boards {
		valid = append(valid, entryLabel(b.Pos))
	}
	for _, t := range liveTasks(h, group) {
		valid = append(valid, taskLabel(t.Num))
	}
	return valid
}

func resolveBoardToArg(h *Host, group string, arg *[]string, fallback []string) ([]proto.ID, error) {
	if arg == nil {
		return toProtoIDs(fallback), nil
	}
	byName, valid := liveAIMembers(h.Rows, group)
	out := make([]proto.ID, 0, len(*arg))
	for _, name := range *arg {
		id, ok := byName[name]
		if !ok {
			return nil, missingTargetError("AI member", name, valid)
		}
		out = append(out, proto.ID(id))
	}
	return out, nil
}

func liveAIMembers(rows *Rows, group string) (map[string]string, []string) {
	byName := map[string]string{}
	var valid []string
	for _, m := range liveMembers(rows, group) {
		if m.Kind == "ai" {
			byName[m.Name] = m.ID
			valid = append(valid, m.Name)
		}
	}
	slices.Sort(valid)
	return byName, valid
}

func toProtoIDs(ids []string) []proto.ID {
	out := make([]proto.ID, len(ids))
	for i, id := range ids {
		out[i] = proto.ID(id)
	}
	return out
}

func readBoardPutResult(h *Host, group, id string) (boardPutResult, error) {
	row, ok := lookupRow[proto.BoardRow](h, group, "board", id)
	if !ok {
		return boardPutResult{}, &Error{Code: "not_found", Message: "entry row not pushed by home"}
	}
	res := boardPutResult{
		Entry:  entryLabel(row.Pos),
		Rev:    row.Rev,
		Status: row.Status,
	}
	if row.Status == "waiting" {
		res.Holder = waitingClaimHolder(h, group, row.Wait)
	}
	return res, nil
}

func waitingClaimHolder(h *Host, group, waitID string) string {
	holder, ok := lookupRow[proto.BoardRow](h, group, "board", waitID)
	if !ok {
		return ""
	}
	return cmp.Or(memberNamesByID(h, group)[holder.By], holder.By)
}

func callBoardRead(ctx context.Context, h *Host, c Caller, raw json.RawMessage) (any, error) {
	var a boardReadArgs
	if err := decodeTalkArgs(raw, &a); err != nil {
		return nil, err
	}
	reqRow, err := resolveBoardReadReq(h, c, a.Req)
	if err != nil {
		return nil, err
	}
	if a.Entry != nil {
		return readBoardEntryHistory(ctx, h, c, reqRow, *a.Entry)
	}
	return readBoardSection(ctx, h, c, reqRow, a.Closed != nil && *a.Closed)
}

func resolveBoardReadReq(h *Host, c Caller, explicit *string) (proto.ReqRow, error) {
	if c.Kind == GroupSession && explicit == nil {
		return proto.ReqRow{}, badBoardRequest("board_read requires req in a group session")
	}
	return resolveBoardTargetReq(h, c, explicit)
}

func readBoardSection(ctx context.Context, h *Host, c Caller, reqRow proto.ReqRow, includeClosed bool) (boardReadResult, error) {
	entries, err := loadSectionEntries(ctx, h, c, reqRow, includeClosed)
	if err != nil {
		return boardReadResult{}, err
	}
	out := make([]boardReadEntry, len(entries))
	for i, e := range entries {
		out[i] = toBoardReadEntry(e)
	}
	return boardReadResult{
		Req:     boardReadReq{ID: reqLabel(reqRow.Num), Title: reqRow.Title, Stage: reqRow.Stage},
		Entries: out,
	}, nil
}

func loadSectionEntries(ctx context.Context, h *Host, c Caller, reqRow proto.ReqRow, includeClosed bool) ([]boardEntry, error) {
	if reqRow.Stage == "archived" {
		boards, err := fetchArchivedBoard(ctx, h, c, reqRow.ID)
		if err != nil {
			return nil, err
		}
		return boardEntriesWithBoards(h, c.Group, reqRow.ID, boards, includeClosed), nil
	}
	if includeClosed {
		return boardEntriesAll(h, c.Group, reqRow.ID), nil
	}
	return boardEntries(h, c.Group, reqRow.ID), nil
}

func readBoardEntryHistory(ctx context.Context, h *Host, c Caller, reqRow proto.ReqRow, label string) (boardEntryHistoryResult, error) {
	if isTaskLabel(label) {
		return readTaskAsEntry(h, c.Group, label)
	}
	row, err := resolveHistoryTarget(ctx, h, c, reqRow, label)
	if err != nil {
		return boardEntryHistoryResult{}, err
	}
	versions, err := fetchBoardRevs(ctx, h, c, row.ID)
	if err != nil {
		return boardEntryHistoryResult{}, err
	}
	snap := loadBoardSnapshot(h, c.Group, nil, false)
	entry := mapBoardRow(snap, row)
	return boardEntryHistoryResult{
		Entry:    toBoardReadEntry(entry),
		Versions: versions,
	}, nil
}

// readTaskAsEntry answers board_read for a task's label ("T-<num>"): the task
// as its section shows it (contracts/board.md 3.1), with no versions, as a
// task row keeps none.
func readTaskAsEntry(h *Host, group, label string) (boardEntryHistoryResult, error) {
	id, err := resolveTaskID(h, group, label)
	if err != nil {
		return boardEntryHistoryResult{}, err
	}
	snap := loadBoardSnapshot(h, group, nil, false)
	return boardEntryHistoryResult{
		Entry:    toBoardReadEntry(mapTaskEntry(snap, snap.tasksByID[string(id)])),
		Versions: []boardReadVersion{},
	}, nil
}

func resolveHistoryTarget(ctx context.Context, h *Host, c Caller, reqRow proto.ReqRow, label string) (proto.BoardRow, error) {
	row, err := resolveBoardEntry(h, c.Group, label)
	if err == nil || reqRow.Stage != "archived" {
		return row, err
	}
	boards, err := fetchArchivedBoard(ctx, h, c, reqRow.ID)
	if err != nil {
		return proto.BoardRow{}, err
	}
	return findBoardByLabel(boards, label)
}

func fetchArchivedBoard(ctx context.Context, h *Host, c Caller, reqID string) ([]proto.BoardRow, error) {
	var boards []proto.BoardRow
	var before int64
	for {
		page, err := fetchBoardPage(ctx, h, c, "board", reqID, "", before)
		if err != nil {
			return nil, err
		}
		var next int64
		boards, next = appendFetchedBoards(boards, page.Rows)
		if !page.More {
			return boards, nil
		}
		before = next
	}
}

func appendFetchedBoards(dst []proto.BoardRow, rawRows []json.RawMessage) ([]proto.BoardRow, int64) {
	var last int64
	for _, raw := range rawRows {
		var row proto.BoardRow
		if proto.Decode(raw, &row) == nil {
			last = row.Pos
			dst = append(dst, row)
		}
	}
	return dst, last
}

func fetchBoardRevs(ctx context.Context, h *Host, c Caller, entryID string) ([]boardReadVersion, error) {
	names := memberNamesByID(h, c.Group)
	versions := []boardReadVersion{}
	var before int64
	for {
		page, err := fetchBoardPage(ctx, h, c, "rev", "", entryID, before)
		if err != nil {
			return nil, err
		}
		var next int64
		versions, next = appendFetchedRevs(versions, page.Rows, names)
		if !page.More {
			return versions, nil
		}
		before = next
	}
}

func appendFetchedRevs(dst []boardReadVersion, rawRows []json.RawMessage, names map[string]string) ([]boardReadVersion, int64) {
	var last int64
	for _, raw := range rawRows {
		var row proto.RevRow
		if proto.Decode(raw, &row) == nil {
			last = row.Pos
			dst = append(dst, boardReadVersion{
				Rev:    row.N,
				By:     cmp.Or(names[row.By], row.By),
				At:     row.Timestamp,
				Status: row.Status,
				Text:   row.Text,
			})
		}
	}
	return dst, last
}

func fetchBoardPage(ctx context.Context, h *Host, c Caller, kind, reqID, entryID string, before int64) (proto.Fetched, error) {
	build := func(id int64) any {
		return proto.FetchKind{
			FetchPage: proto.FetchPage{Request: proto.Request{Type: "fetch", ID: id}, Group: c.Group, Before: before, Limit: boardFetchLimit},
			Kind:      kind,
			Req:       reqID,
			Entry:     entryID,
		}
	}
	return fetchFrom(ctx, h, c.Home, build)
}

func toBoardReadEntry(e boardEntry) boardReadEntry {
	return boardReadEntry{
		ID:       e.ID,
		Kind:     e.Kind,
		Status:   e.Status,
		Text:     e.Text,
		By:       e.By,
		At:       e.At,
		Task:     e.Task,
		What:     e.What,
		Refs:     e.Refs,
		To:       e.To,
		Approved: e.Approved,
		Branch:   e.Branch,
		Commit:   e.Commit,
	}
}

func callMeetingPass(ctx context.Context, h *Host, c Caller, raw json.RawMessage) (any, error) {
	var a meetingPassArgs
	if err := decodeTalkArgs(raw, &a); err != nil {
		return nil, err
	}
	reqRow, err := resolveReq(h, c.Group, a.Req)
	if err != nil {
		return nil, err
	}
	cmd := proto.ReqPass{
		ReqCommand: proto.ReqCommand{HomeCommand: secHomeHeader(h, c, "req"), Op: "pass", ID: proto.ID(reqRow.ID)},
		Ready:      a.Ready != nil && *a.Ready,
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(cmd)); err != nil {
		return nil, err
	}
	return secOKReply{OK: true}, nil
}

func resolveBoardTargetReq(h *Host, c Caller, explicit *string) (proto.ReqRow, error) {
	if explicit != nil {
		return resolveReq(h, c.Group, *explicit)
	}
	task, ok := lookupTaskRow(h, c.Group, c.Task)
	if !ok {
		return proto.ReqRow{}, &Error{Code: "not_found", Message: "session task is not loaded"}
	}
	if task.Req == "" {
		reqs, _ := loadReqRows(h.Rows, c.Group)
		return generalReqRow(reqs, c.Group), nil
	}
	row, ok := lookupRow[proto.ReqRow](h, c.Group, "req", task.Req)
	if !ok {
		return proto.ReqRow{}, &Error{Code: "not_found", Message: "requirement row is not loaded"}
	}
	return row, nil
}

// resolveReq finds a live requirement by label ("General" or "REQ-<num>").
func resolveReq(h *Host, group, ref string) (proto.ReqRow, error) {
	reqs, _ := loadReqRows(h.Rows, group)
	if ref == "General" {
		return generalReqRow(reqs, group), nil
	}
	valid := []string{"General"}
	for _, r := range reqs {
		if r.Num > 0 {
			lbl := reqLabel(r.Num)
			valid = append(valid, lbl)
			if lbl == ref {
				return r, nil
			}
		}
	}
	return proto.ReqRow{}, missingTargetError("requirement", ref, valid)
}

func generalReqRow(reqs []proto.ReqRow, group string) proto.ReqRow {
	for _, r := range reqs {
		if r.Num == 0 {
			return r
		}
	}
	return proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: group},
		Num:       0,
		Title:     "General",
		Stage:     "open",
		Cards:     []string{},
		Cost:      []proto.ReqCost{},
	}
}

// resolveBoardEntry finds a live written board entry by label ("E-<pos>"). A
// task's label names no written entry: it is refused as such, so that an AI
// that read it on the board learns what to use instead.
func resolveBoardEntry(h *Host, group, ref string) (proto.BoardRow, error) {
	if isTaskLabel(ref) {
		return proto.BoardRow{}, badBoardRequest(fmt.Sprintf("entry %q is a task, not a written entry: a task changes only through the task tools (submit_task ends your own), and refs can name it; entry takes the E-… of a written entry", ref))
	}
	rows, _, _ := loadLiveBoards(h.Rows, group)
	return findBoardByLabel(rows, ref)
}

func isTaskLabel(ref string) bool {
	return strings.HasPrefix(ref, "T-")
}

func findBoardByLabel(boards []proto.BoardRow, label string) (proto.BoardRow, error) {
	valid := make([]string, len(boards))
	for i, b := range boards {
		valid[i] = entryLabel(b.Pos)
		if valid[i] == label {
			return b, nil
		}
	}
	return proto.BoardRow{}, missingTargetError("entry", label, valid)
}
