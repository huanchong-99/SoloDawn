package home

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Requirement wake-up cost accounting and cap reminder
// (planning/contracts/board.md section 12, 4.2 and 4.3).

func init() {
	Finishers.Add("cost", rcostFinish)
}

const (
	rcostOverCode   = "req_over"
	rcostKindSystem = "system"
)

// rcostFinish counts every queued item that belongs to a requirement or a task
// of one, writes the updated requirement rows, and emits one req_over
// reminder when a requirement reaches its wake-up cap.
func rcostFinish(s *State, c *Command, d Disk, now int64, res Result) Result {
	if len(res.Items) == 0 {
		return res
	}
	view := stateAfter(s, res.Rows)
	touched := rcostCount(view, d, res.Items)
	if len(touched) == 0 {
		return res
	}
	return rcostApply(s, c, touched, now, res)
}

func rcostCount(view *State, d Disk, items []Item) map[string]proto.ReqRow {
	touched := map[string]proto.ReqRow{}
	for _, it := range items {
		req, ok := rcostReq(view, d, touched, it)
		if !ok {
			continue
		}
		rcostAdd(&req, it.AI, it.Why)
		touched[req.ID] = req
	}
	return touched
}

// rcostReq is the requirement an item counts for: its req, else that of its
// task, else that of the card it names (rcostCardReq).
func rcostReq(view *State, d Disk, touched map[string]proto.ReqRow, it Item) (proto.ReqRow, bool) {
	id := cmp.Or(it.Req, view.Tasks[it.Task].Req)
	if id == "" {
		id = rcostCardReq(d, it.Msg)
	}
	if id == view.ID {
		return proto.ReqRow{}, false // General is no requirement and has no cost
	}
	if req, ok := touched[id]; ok {
		return req, true
	}
	req, ok := view.Reqs[id]
	return req, ok
}

// rcostCardReq is the requirement of the card a message is, or "": a meeting
// card and a brief hold it in their bodies, and a confirm card is about the
// card it answers. So the secretary's confirmed item of a meeting card or a
// brief of a requirement counts for it, and so does its notice of a confirm
// card for a meeting. A brief without req is General's, and a message the
// disk does not hold has no body.
func rcostCardReq(d Disk, id string) string {
	msg, _ := d.Msg(id)
	if msg.Kind == cfmKind && msg.Re != nil {
		msg, _ = d.Msg(*msg.Re)
	}
	var body struct {
		Req string `json:"req"`
	}
	json.Unmarshal(msg.Body, &body) // a body without req, or no body, is no card of a requirement
	return body.Req
}

func rcostAdd(req *proto.ReqRow, ai, why string) {
	req.Cost = slices.Clone(req.Cost)
	i := slices.IndexFunc(req.Cost, func(c proto.ReqCost) bool { return c.AI == ai })
	if i < 0 {
		req.Cost = append(req.Cost, proto.ReqCost{AI: ai})
		i = len(req.Cost) - 1
	}
	if why == boardMeetWhy {
		req.Cost[i].Meet++
		return
	}
	req.Cost[i].Work++
}

func rcostApply(s *State, c *Command, touched map[string]proto.ReqRow, now int64, res Result) Result {
	for _, id := range slices.Sorted(maps.Keys(touched)) {
		req := touched[id]
		if rcostOver(req) {
			res = s.rcostNotify(c, &req, now, res)
		}
		reqPut(&res, req)
	}
	return res
}

func rcostOver(req proto.ReqRow) bool {
	return !req.Over && req.Cap > 0 && rcostSpent(req) >= req.Cap
}

func rcostSpent(req proto.ReqRow) (total int) {
	for _, c := range req.Cost {
		total += c.Meet + c.Work
	}
	return total
}

func (s *State) rcostNotify(c *Command, req *proto.ReqRow, now int64, res Result) Result {
	n := rcostSpent(*req)
	req.Over = true
	msg := rcostOverMsg(s, c, *req, n, now)
	res.Rows = append(res.Rows, RowOf(msg))
	notices := s.reqNotice(Item{Code: rcostOverCode, Req: req.ID, Msg: msg.ID})
	res.Items = append(res.Items, notices...)
	for _, it := range notices {
		rcostAdd(req, it.AI, it.Why)
	}
	return res
}

func rcostOverMsg(s *State, c *Command, req proto.ReqRow, n int, now int64) proto.MsgRow {
	body := proto.ReqOverBody{SystemCode: proto.SystemCode{Code: rcostOverCode}, Req: req.ID, N: n, Cap: req.Cap}
	return proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: rcostOverID(s, c, req.ID)},
		Group:     s.ID, By: boardSystem, Kind: rcostKindSystem, Timestamp: now,
		Mentions: []string{req.Requester}, Body: briefJSON(body),
	}
}

func rcostOverID(s *State, c *Command, reqID string) string {
	var nonce proto.ID
	if c != nil {
		nonce = c.Nonce
	}
	return revDerivedID("SoloDawn req_over "+reqID+" "+strconv.FormatInt(int64(s.Seq), 10)+" ", nonce)
}
