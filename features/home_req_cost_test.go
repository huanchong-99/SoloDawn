//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["home_req_cost"] = func(sc *godog.ScenarioContext, _ fixtures) { homeRcostSteps(sc, homeBoard(sc)) }
}

type homeRcostWorld struct {
	b       *homeBoardWorld
	entries map[string]int64
}

func homeRcostSteps(sc *godog.ScenarioContext, b *homeBoardWorld) {
	w := &homeRcostWorld{b: b, entries: map[string]int64{}}
	homeRcostCostSteps(sc, w)
	homeRcostSetSteps(sc, w)
	homeRcostArchiveSteps(sc, w)
}

func homeRcostCostSteps(sc *godog.ScenarioContext, w *homeRcostWorld) {
	sc.Step(`^a board home with requirement (REQ-\d+) in work whose cap is (\d+) and whose cost is "([^"]*)"$`, w.seedInWorkWithCost)
	sc.Step(`^(\S+) mentions "([^"]*)"(?: and "([^"]*)")? in (the thread of task \d+|the main line)$`, w.mentionTargets)
	sc.Step(`^"([^"]*)" submits task (\d+)$`, w.submitTask)
	sc.Step(`^a result with an item "([^"]*)" for "([^"]*)" and requirement (REQ-\d+) makes the cost "([^"]*)"$`, w.resultMeetCost)
	sc.Step(`^an item of a task without a requirement changes no cost$`, w.generalTaskNoCost)
	sc.Step(`^the cost of (REQ-\d+) is "([^"]*)"$`, w.checkCost)
	sc.Step(`^Alex skips the meeting of (REQ-\d+)$`, w.skipMeeting)
	sc.Step(`^(REQ-\d+) is (over|not over)$`, func(req, state string) error { return w.checkOver(req, state == "over") })
	sc.Step(`^the main line holds (one|two) "req_over" messages?(?: with n (\d+) and cap (\d+) that mentions (\S+))?$`, w.checkReqOverMsgs)
	sc.Step(`^(REQ-\d+) is over and the main line holds (one|two) "req_over" messages?$`, func(req, count string) error {
		if err := w.checkOver(req, true); err != nil {
			return err
		}
		return w.checkReqOverMsgs(count, "", "", "")
	})
	sc.Step(`^(REQ-\d+) is not over and further wake-ups write no "req_over" message$`, w.checkCapDisabled)
}

func homeRcostSetSteps(sc *godog.ScenarioContext, w *homeRcostWorld) {
	sc.Step(`^(\S+) sets the cap of (REQ-\d+) to (\d+)$`, w.setCap)
	sc.Step(`^(\S+) sets the title of (REQ-\d+) to "([^"]*)"$`, w.setTitle)
	sc.Step(`^"req set" of the cap by (?:"([^"]*)"|(\S+)) is refused with "([^"]*)"$`, func(q, u, code string) error {
		return w.refuseSet(homeRcostActor(q, u), func(p *proto.ReqSet) { p.Cap = new(10) }, code)
	})
	sc.Step(`^"req set" with no field is refused with "([^"]*)"$`, func(code string) error {
		return w.refuseSet("Alex", nil, code)
	})
	sc.Step(`^"req set" with a title of (\d+) characters is refused with "([^"]*)"$`, func(n int, code string) error {
		return w.refuseSet("Alex", func(p *proto.ReqSet) { p.Title = new(strings.Repeat("a", n)) }, code)
	})
	sc.Step(`^"req set" with a cap of (-?\d+) is refused with "([^"]*)"$`, func(cap int, code string) error {
		return w.refuseSet("Alex", func(p *proto.ReqSet) { p.Cap = new(cap) }, code)
	})
	sc.Step(`^(REQ-\d+) has the title "([^"]*)"$`, w.checkTitle)
}

func homeRcostArchiveSteps(sc *godog.ScenarioContext, w *homeRcostWorld) {
	sc.Step(`^a board home with requirement (REQ-\d+) whose task (\d+) and task (\d+) are done$`, w.openDoneReq)
	sc.Step(`^"([^"]*)" wrote an open agreement (E\d+) "([^"]*)" and an open decision (E\d+)$`, w.seedTwoEntries)
	sc.Step(`^"([^"]*)" wrote an open agreement (E\d+) "([^"]*)" on (REQ-\d+)$`, w.seedEntryOnReq)
	sc.Step(`^requirement (REQ-\d+) at stage "offered" with a pending meeting card$`, w.seedOfferedWithCard)
	sc.Step(`^requirement (REQ-\d+) with one task that is done$`, w.seedSingleDoneReq)
	sc.Step(`^requirement (REQ-\d+) with two done tasks and a done acceptance task$`, w.seedAcceptedReq)
	sc.Step(`^(REQ-\d+) has a pending brief (B\d+) and a revise brief (B\d+)$`, w.seedOpenBriefs)
	sc.Step(`^an archive of (REQ-\d+) by (?:"([^"]*)"|the (secretary)|(\S+)) is refused with "([^"]*)"$`, w.refuseArchive)
	sc.Step(`^an archive of (REQ-\d+) by the secretary keeping (E\d+) is refused with "([^"]*)"$`, w.refuseSecretaryKeep)
	sc.Step(`^(?:the (secretary)|(\S+)) archives (REQ-\d+) keeping (nothing|E\d+)$`, w.archiveReq)
	sc.Step(`^(REQ-\d+) is at stage "archived" with its archived time$`, w.checkArchivedWithTime)
	sc.Step(`^brief (B\d+) and brief (B\d+) are "([^"]*)"$`, w.checkBriefStatuses)
	sc.Step(`^confirming brief (B\d+) by (\S+) is refused with "([^"]*)"$`, w.refuseConfirmBrief)
	sc.Step(`^the board home holds a context note "([^"]*)" by (\S+)$`, w.checkContextNote)
	sc.Step(`^no row of (E\d+) or (E\d+) was written by the archive$`, w.checkEntriesUnchanged)
	sc.Step(`^the board home's state holds no entry of (REQ-\d+)$`, w.checkStateHasNoEntry)
	sc.Step(`^an archive that keeps an entry of another requirement is refused with "([^"]*)"$`, w.archiveOtherReqEntry)
}

func homeRcostActor(quoted, bare string) string {
	if quoted != "" {
		return quoted
	}
	return bare
}

func homeRcostParseCost(b *homeBoardWorld, spec string) ([]proto.ReqCost, error) {
	if spec == "" {
		return []proto.ReqCost{}, nil
	}
	var out []proto.ReqCost
	for _, part := range strings.Split(spec, ", ") {
		fields := strings.Fields(part)
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid cost item %q", part)
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, err
		}
		ai := b.id(fields[0])
		idx := slices.IndexFunc(out, func(c proto.ReqCost) bool { return c.AI == ai })
		if idx < 0 {
			out = append(out, proto.ReqCost{AI: ai})
			idx = len(out) - 1
		}
		switch fields[1] {
		case "meet":
			out[idx].Meet += n
		case "work":
			out[idx].Work += n
		default:
			return nil, fmt.Errorf("unknown cost kind %q", fields[1])
		}
	}
	return out, nil
}

func homeRcostFormatCost(b *homeBoardWorld, cost []proto.ReqCost) string {
	var parts []string
	for _, c := range cost {
		name := b.name(c.AI)
		if c.Meet > 0 {
			parts = append(parts, fmt.Sprintf("%s meet %d", name, c.Meet))
		}
		if c.Work > 0 {
			parts = append(parts, fmt.Sprintf("%s work %d", name, c.Work))
		}
	}
	return strings.Join(parts, ", ")
}

func (w *homeRcostWorld) seedInWorkWithCost(label string, cap int, costSpec string) error {
	if err := w.b.openInWork(); err != nil {
		return err
	}
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	cost, err := homeRcostParseCost(w.b, costSpec)
	if err != nil {
		return err
	}
	req.Cap, req.Cost = cap, cost
	return w.b.seed(home.RowOf(req))
}

func (w *homeRcostWorld) mentionTargets(who, first, second, where string) error {
	var thread *proto.ID
	if rest, ok := strings.CutPrefix(where, "the thread of task "); ok {
		tid := proto.ID(w.b.id("task " + rest))
		thread = &tid
	}
	mentions := []proto.ID{proto.ID(w.b.id(first))}
	if second != "" {
		mentions = append(mentions, proto.ID(w.b.id(second)))
	}
	cmd := proto.Post[proto.EmptyBody]{
		HomeCommand: w.b.header("post", who), Kind: "text", Thread: thread,
		Text: "Please check.", Mentions: mentions, Body: proto.EmptyBody{},
	}
	if err := w.b.send(who, cmd); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeRcostWorld) submitTask(ai string, num int) error {
	tid := proto.ID(w.b.id("task " + strconv.Itoa(num)))
	cmd := proto.Post[proto.EmptyBody]{
		HomeCommand: w.b.header("post", ai), Kind: "report", Thread: &tid,
		Text: "Done.", Mentions: []proto.ID{}, Body: proto.EmptyBody{},
	}
	if err := w.b.send(ai, cmd); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeRcostWorld) resultMeetCost(why, ai, req, want string) error {
	res := home.Result{Items: []home.Item{{AI: w.b.id(ai), Why: why, Req: w.b.id(req), Msg: w.b.id("brief " + req)}}}
	if err := w.b.result(res); err != nil {
		return err
	}
	return w.checkCost(req, want)
}

func (w *homeRcostWorld) generalTaskNoCost() error {
	if err := w.b.putTask(9, "", "ai-three", "ai-one", "active", nil); err != nil {
		return err
	}
	reqBefore, err := w.b.req("REQ-1")
	if err != nil {
		return err
	}
	if err := w.mentionTargets("Alex", "ai-three", "", "the thread of task 9"); err != nil {
		return err
	}
	items, err := w.b.items()
	if err != nil {
		return err
	}
	if len(items) == 0 || string(items[len(items)-1].Task) != w.b.id("task 9") {
		return fmt.Errorf("expected queued item for task 9; got %+v", items)
	}
	reqAfter, err := w.b.req("REQ-1")
	if err != nil {
		return err
	}
	if !slices.Equal(reqAfter.Cost, reqBefore.Cost) {
		return fmt.Errorf("REQ-1 cost changed to %+v", reqAfter.Cost)
	}
	return nil
}

// skipMeeting is Alex's skip of the meeting card that seedOfferedWithCard
// seeded for the requirement.
func (w *homeRcostWorld) skipMeeting(label string) error {
	if _, err := w.b.items(); err != nil {
		return err
	}
	h := w.b.header("act", "Alex")
	return w.b.send("Alex", proto.Act{HomeCommand: h, Msg: proto.ID(w.b.id("meeting " + label)), Action: "skip"})
}

func (w *homeRcostWorld) checkCost(label, want string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if got := homeRcostFormatCost(w.b, req.Cost); got != want {
		return fmt.Errorf("%s cost is %q; want %q", label, got, want)
	}
	return nil
}

func (w *homeRcostWorld) checkOver(label string, want bool) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Over != want {
		return fmt.Errorf("%s over is %t; want %t", label, req.Over, want)
	}
	return nil
}

func (w *homeRcostWorld) reqOverMsgs() ([]proto.MsgRow, error) {
	if err := w.b.settle(); err != nil {
		return nil, err
	}
	var rawMsgs []json.RawMessage
	err := w.b.db.Write(func(tx *store.Tx) (err error) {
		rawMsgs, err = tx.Thread(w.b.group, nil, 0, 100)
		return err
	})
	if err != nil {
		return nil, err
	}
	var out []proto.MsgRow
	for _, raw := range rawMsgs {
		var m proto.MsgRow
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, err
		}
		if m.Kind == "system" {
			var sys proto.SystemCode
			if json.Unmarshal(m.Body, &sys) == nil && sys.Code == "req_over" {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

func (w *homeRcostWorld) checkReqOverMsgs(countWord, nStr, capStr, who string) error {
	want := 1
	if countWord == "two" {
		want = 2
	}
	msgs, err := w.reqOverMsgs()
	if err != nil {
		return err
	}
	if len(msgs) != want {
		return fmt.Errorf("main line has %d req_over messages; want %d", len(msgs), want)
	}
	if nStr == "" {
		return nil
	}
	nWant, _ := strconv.Atoi(nStr)
	capWant, _ := strconv.Atoi(capStr)
	last := msgs[0] // Thread returns newest first
	var body proto.ReqOverBody
	if err := json.Unmarshal(last.Body, &body); err != nil {
		return err
	}
	if body.N != nWant || body.Cap != capWant || !slices.Equal(last.Mentions, []string{w.b.id(who)}) {
		return fmt.Errorf("req_over message body=%+v mentions=%v; want n=%d cap=%d mentions=[%s]", body, last.Mentions, nWant, capWant, who)
	}
	return nil
}

func (w *homeRcostWorld) checkCapDisabled(label string) error {
	if err := w.checkOver(label, false); err != nil {
		return err
	}
	before, err := w.reqOverMsgs()
	if err != nil {
		return err
	}
	if err := w.mentionTargets("Alex", "ai-one", "", "the thread of task 1"); err != nil {
		return err
	}
	after, err := w.reqOverMsgs()
	if err != nil {
		return err
	}
	if len(after) != len(before) {
		return fmt.Errorf("req_over messages grew from %d to %d after cap 0", len(before), len(after))
	}
	return nil
}

func (w *homeRcostWorld) setCap(who, label string, cap int) error {
	cmd := proto.ReqSet{
		ReqCommand: proto.ReqCommand{HomeCommand: w.b.header("req", who), Op: "set", ID: proto.ID(w.b.id(label))},
		Cap:        &cap,
	}
	if err := w.b.send(who, cmd); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeRcostWorld) setTitle(who, label, title string) error {
	cmd := proto.ReqSet{
		ReqCommand: proto.ReqCommand{HomeCommand: w.b.header("req", who), Op: "set", ID: proto.ID(w.b.id(label))},
		Title:      &title,
	}
	if err := w.b.send(who, cmd); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeRcostWorld) refuseSet(who string, fill func(*proto.ReqSet), code string) error {
	cmd := proto.ReqSet{ReqCommand: proto.ReqCommand{HomeCommand: w.b.header("req", who), Op: "set", ID: proto.ID(w.b.id("REQ-1"))}}
	if fill != nil {
		fill(&cmd)
	}
	if err := w.b.send(who, cmd); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeRcostWorld) checkTitle(label, title string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Title != title {
		return fmt.Errorf("%s title is %q; want %q", label, req.Title, title)
	}
	return nil
}

func (w *homeRcostWorld) openDoneReq(_ string, first, second int) error {
	if err := w.b.openInWork(); err != nil {
		return err
	}
	if err := w.b.setTask(first, "done", 0, nil); err != nil {
		return err
	}
	return w.b.setTask(second, "done", 0, nil)
}

func (w *homeRcostWorld) seedTwoEntries(by, e1, text, e2 string) error {
	if err := w.b.putEntry(e1, by, "agreement", "open", func(e *proto.BoardRow) { e.Text = text }); err != nil {
		return err
	}
	return w.b.putEntry(e2, by, "decision", "open", nil)
}

func (w *homeRcostWorld) seedEntryOnReq(by, entry, text, label string) error {
	return w.b.putEntry(entry, by, "agreement", "open", func(e *proto.BoardRow) {
		e.Req = w.b.id(label)
		e.Text = text
	})
}

func (w *homeRcostWorld) seedOpenBriefs(label, b1, b2 string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	ms := w.b.clock.Load()
	body, err := marshalNoEscape(proto.BriefBody{
		Title: "Follow-up", Goal: "Finish.", Criteria: []string{"Works"},
		Scope: proto.BriefScope{In: []string{}, Out: []string{}},
		Tasks: []proto.BriefTask{{Title: "Do it", Assignee: w.b.id("ai-one"), Depends: []int{}}},
		Req:   req.ID, Requester: w.b.id("Alex"), Reason: "Single focused task.",
	})
	if err != nil {
		return err
	}
	revBy, revText := w.b.id("Alex"), "Split this into separate tasks."
	m1 := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: w.b.id(b1)}, Group: w.b.group,
		By: w.b.id("secretary"), Kind: "brief", Timestamp: ms, Mentions: []string{w.b.id("Alex")},
		Body: body, State: &proto.CardState{Status: "pending"},
	}
	m2 := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: w.b.id(b2)}, Group: w.b.group,
		By: w.b.id("secretary"), Kind: "brief", Timestamp: ms, Mentions: []string{w.b.id("Alex")},
		Body: body, State: &proto.CardState{Status: "revise", By: &revBy, At: &ms, Text: &revText},
	}
	req.Cards = append(slices.Clone(req.Cards), m1.ID, m2.ID)
	return w.b.seed(home.RowOf(m1), home.RowOf(m2), home.RowOf(req))
}

func (w *homeRcostWorld) refuseSecretaryKeep(label, entry, code string) error {
	if err := w.sendArchive("secretary", label, entry); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeRcostWorld) checkBriefStatuses(b1, b2, status string) error {
	for _, label := range []string{b1, b2} {
		msg, err := w.b.msg(w.b.id(label))
		if err != nil {
			return err
		}
		if msg.State == nil || msg.State.Status != status {
			return fmt.Errorf("brief %s state = %+v; want status %q", label, msg.State, status)
		}
	}
	return nil
}

func (w *homeRcostWorld) refuseConfirmBrief(label, who, code string) error {
	cmd := proto.Act{HomeCommand: w.b.header("act", who), Msg: proto.ID(w.b.id(label)), Action: "confirm"}
	if err := w.b.send(who, cmd); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeRcostWorld) seedOfferedWithCard(label string) error {
	num, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-"))
	if err := w.b.putReq(num, "Export CSV", "offered", nil); err != nil {
		return err
	}
	ms := w.b.clock.Load()
	cardID := w.b.id("meeting " + label)
	body, err := marshalNoEscape(proto.MeetingBody{
		Req: w.b.id(label), Title: "Export CSV", Topic: "Columns",
		Attendees: []string{w.b.id("ai-one")}, Requester: w.b.id("Alex"),
	})
	if err != nil {
		return err
	}
	card := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID}, Group: w.b.group, Main: true,
		By: w.b.id("secretary"), Kind: "meeting", Timestamp: ms, Mentions: []string{w.b.id("Alex")},
		Body: body, State: &proto.CardState{Status: "pending"},
	}
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	req.Cards = []string{cardID}
	return w.b.seed(home.RowOf(card), home.RowOf(req))
}

func (w *homeRcostWorld) seedSingleDoneReq(label string) error {
	num, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-"))
	if err := w.b.putReq(num, "Single task", "ready", nil); err != nil {
		return err
	}
	return w.b.putTask(3, label, "ai-one", "ai-two", "done", nil)
}

func (w *homeRcostWorld) seedAcceptedReq(label string) error {
	num, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-"))
	if err := w.b.putReq(num, "Accepted req", "accepted", nil); err != nil {
		return err
	}
	for _, n := range []int{4, 5} {
		if err := w.b.putTask(n, label, "ai-one", "ai-two", "done", nil); err != nil {
			return err
		}
	}
	return w.b.putTask(6, label, "ai-three", "ai-one", "done", nil)
}

func (w *homeRcostWorld) sendArchive(who, label string, keep ...string) error {
	ids := make([]proto.ID, len(keep))
	for i, k := range keep {
		ids[i] = proto.ID(w.b.id(k))
	}
	cmd := proto.ReqArchive{
		ReqCommand: proto.ReqCommand{HomeCommand: w.b.header("req", who), Op: "archive", ID: proto.ID(w.b.id(label))},
		Keep:       ids,
	}
	return w.b.send(who, cmd)
}

func (w *homeRcostWorld) refuseArchive(label, quoted, sec, bare, code string) error {
	who := homeRcostActor(quoted, homeRcostActor(sec, bare))
	if err := w.sendArchive(who, label); err != nil {
		return err
	}
	return w.b.answered(code)
}

func (w *homeRcostWorld) archiveReq(sec, bare, label, what string) error {
	who := homeRcostActor(sec, bare)
	for _, entry := range []string{"E5", "E7"} {
		if row, err := w.b.entry(entry); err == nil {
			w.entries[entry] = row.Seq
		}
	}
	var keep []string
	if what != "nothing" {
		keep = []string{what}
	}
	if err := w.sendArchive(who, label, keep...); err != nil {
		return err
	}
	return w.b.answered("")
}

func (w *homeRcostWorld) checkArchivedWithTime(label string) error {
	req, err := w.b.req(label)
	if err != nil {
		return err
	}
	if req.Stage != "archived" || req.Archived == nil || *req.Archived != w.b.clock.Load() {
		return fmt.Errorf("%s stage=%q archived=%v; want archived at %d", label, req.Stage, req.Archived, w.b.clock.Load())
	}
	return nil
}

func (w *homeRcostWorld) checkContextNote(text, who string) error {
	if err := w.b.settle(); err != nil {
		return err
	}
	var rawNotes []json.RawMessage
	err := w.b.db.Write(func(tx *store.Tx) error {
		rows, err := tx.Query("SELECT data FROM row WHERE g=? AND r='note' AND gone=0", w.b.group)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			rawNotes = append(rawNotes, json.RawMessage(s))
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for _, raw := range rawNotes {
		var n proto.NoteRow
		if json.Unmarshal(raw, &n) == nil && n.Text == text && n.By == w.b.id(who) && n.Task == nil && n.NoteType == "" && n.Name == "" {
			return nil
		}
	}
	return fmt.Errorf("no context note %q by %s found in %d notes", text, who, len(rawNotes))
}

func (w *homeRcostWorld) checkEntriesUnchanged(e1, e2 string) error {
	for _, label := range []string{e1, e2} {
		row, err := w.b.entry(label)
		if err != nil {
			return err
		}
		if row.Seq != w.entries[label] || row.Rev != 1 {
			return fmt.Errorf("%s changed: seq=%d (was %d), rev=%d", label, row.Seq, w.entries[label], row.Rev)
		}
		hasV2, err := w.b.holds(label + ":2")
		if err != nil || hasV2 {
			return fmt.Errorf("%s:2 exists=%t (%v)", label, hasV2, err)
		}
	}
	return nil
}

func (w *homeRcostWorld) checkStateHasNoEntry(req string) error {
	_, got, err := w.b.read("laptop", 0, true)
	if err != nil {
		return err
	}
	reqID := w.b.id(req)
	for _, raw := range got.rows {
		var row proto.BoardRow
		if json.Unmarshal(raw, &row) == nil && row.Type == "board" && row.Req == reqID {
			return fmt.Errorf("state sync for %s still holds entry %s", req, w.b.name(row.ID))
		}
	}
	return nil
}

func (w *homeRcostWorld) archiveOtherReqEntry(code string) error {
	if err := w.b.putReq(2, "Ready req", "ready", nil); err != nil {
		return err
	}
	if err := w.b.putReq(9, "Other req", "working", nil); err != nil {
		return err
	}
	if err := w.b.putEntry("E8", "ai-one", "agreement", "open", func(e *proto.BoardRow) { e.Req = w.b.id("REQ-9") }); err != nil {
		return err
	}
	if err := w.sendArchive("Alex", "REQ-2", "E8"); err != nil {
		return err
	}
	return w.b.answered(code)
}
