package proto

import (
	"reflect"
	"testing"
)

var (
	reqID          = id("req")
	taskID2        = id("task 2")
	meetingID      = id("meeting")
	briefID        = id("brief")
	claimID        = id("board claim")
	claimWaitingID = id("board claim waiting")
	agreementID    = id("board agreement")
	blockedID      = id("board blocked")
	questionID     = id("board question")
	decisionID     = id("board decision")
	vetoedID       = id("board vetoed")
	decisionCardID = id("decision")
)

func boardEntry(entryID, kind, status, text, by, ed string, rev int) BoardRow {
	return BoardRow{
		RowHeader: RowHeader{"board", entryID, 930}, Pos: 812, Group: group, Req: reqID,
		Kind: kind, Status: status, Rev: rev, Text: text,
		By: by, Timestamp: ts + 1000, Ed: ed, At: ts + 1000,
		Refs: []string{}, To: []string{},
	}
}

func TestReqAndBoardGoldens(t *testing.T) {
	golden(t, "row-req", ReqRow{
		RowHeader: RowHeader{"req", reqID, 905}, Pos: 870, Group: group, Num: 3,
		Title: "Show the connection path; warn when relayed", Stage: "working",
		Requester: person, Cards: []string{meetingID, briefID},
		Cost: []ReqCost{{AI: agent, Meet: 1, Work: 4}}, Cap: 200, Over: false, Created: ts,
	})
	golden(t, "row-req-meeting", ReqRow{
		RowHeader: RowHeader{"req", id("req meeting"), 906}, Pos: 872, Group: group, Num: 4,
		Title: "Export board as CSV", Stage: "meeting",
		Requester: person, Cards: []string{id("meeting 4")},
		Meeting: &ReqMeeting{
			Card: id("meeting 4"), Attendees: []string{agent, reviewer},
			Round: 1, At: agent, Ready: []string{}, Since: ts + 500,
		},
		Cost: []ReqCost{}, Cap: 200, Over: false, Created: ts + 400,
	})

	claim := boardEntry(claimID, "claim", "open", "Emit a path event on every switch.", agent, agent, 1)
	claim.Task, claim.What = taskID, "internal/conn/switch.go"
	golden(t, "row-board-claim", claim)

	waiting := boardEntry(claimWaitingID, "claim", "waiting", "Update switch tests.", reviewer, reviewer, 1)
	waiting.Seq, waiting.Pos = 931, 813
	waiting.Task, waiting.What, waiting.Wait = taskID2, "internal/conn/switch.go", claimID
	golden(t, "row-board-claim-waiting", waiting)

	agreement := boardEntry(agreementID, "agreement", "open", "Path events use fields path, rtt_ms, since.", secretary, secretary, 2)
	agreement.Seq, agreement.Pos, agreement.At = 932, 814, ts+2000
	agreement.Refs, agreement.To = []string{questionID}, []string{agent, reviewer}
	agreement.OK = &BoardApproval{By: person, At: ts + 2000, Card: decisionCardID}
	golden(t, "row-board-agreement", agreement)

	blocked := boardEntry(blockedID, "blocked", "open", "Cannot wire the indicator before the event exists.", reviewer, reviewer, 1)
	blocked.Seq, blocked.Pos = 933, 815
	blocked.Task, blocked.Refs = taskID2, []string{claimID, taskID}
	golden(t, "row-board-blocked", blocked)

	question := boardEntry(questionID, "question", "open", "Which fields does the path event carry?", reviewer, reviewer, 1)
	question.Seq, question.Pos = 934, 816
	question.Task, question.To = taskID2, []string{agent}
	golden(t, "row-board-question", question)

	decision := boardEntry(decisionID, "decision", "open", "The relay notice goes under the top bar.", secretary, secretary, 1)
	decision.Seq, decision.Pos = 935, 817
	decision.Refs, decision.To = []string{questionID}, []string{agent}
	golden(t, "row-board-decision", decision)

	vetoed := boardEntry(vetoedID, "decision", "vetoed", "Put the relay notice inside the tray.", agent, person, 2)
	vetoed.Seq, vetoed.Pos, vetoed.At = 936, 818, ts+3000
	vetoed.Task, vetoed.To = taskID, []string{agent}
	vetoed.Veto = &BoardVetoInfo{By: person, At: ts + 3000, Text: "Too hidden."}
	golden(t, "row-board-vetoed", vetoed)

	golden(t, "row-rev", RevRow{
		RowHeader: RowHeader{"rev", claimID + ":2", 937}, Pos: 937, Group: group,
		Entry: claimID, Req: reqID, N: 2, Kind: "claim", Status: "closed",
		Text: "Emit a path event on every switch.", By: "system", Timestamp: ts + 4000,
		Refs: []string{}, To: []string{}, Task: taskID, What: "internal/conn/switch.go", Why: "released",
	})
}

func TestBoardAndReqCommandGoldens(t *testing.T) {
	board := func(op, label string) BoardCommand {
		return BoardCommand{command("board", label), op, ID(claimID)}
	}
	put := BoardPut{
		BoardCommand: board("put", "board put"),
		Req:          ID(reqID), Kind: "claim", Text: "Emit a path event on every switch.",
		Status: "open", Refs: []ID{}, To: []ID{}, Task: ID(taskID), What: "internal/conn/switch.go",
	}
	put.As = ID(agent)
	golden(t, "board-put", put)
	golden(t, "board-ok", BoardCommand{command("board", "board ok"), "ok", ID(decisionID)})
	golden(t, "board-veto", BoardVeto{BoardCommand: BoardCommand{command("board", "board veto"), "veto", ID(vetoedID)}, Text: "Too hidden."})

	reqCmd := func(op, label string) ReqCommand {
		return ReqCommand{command("req", label), op, ID(reqID)}
	}
	golden(t, "req-set", ReqSet{ReqCommand: reqCmd("set", "req set"), Title: new("Show the path"), Cap: new(300)})
	golden(t, "req-archive", ReqArchive{ReqCommand: reqCmd("archive", "req archive"), Keep: []ID{ID(agreementID)}})
	pass := ReqPass{ReqCommand: reqCmd("pass", "req pass"), Ready: true}
	pass.As = ID(agent)
	golden(t, "req-pass", pass)
}

func TestBoardCommandOptionalAndZeroValues(t *testing.T) {
	putCard := BoardPut{
		BoardCommand: BoardCommand{command("board", "board put card"), "put", ID(agreementID)},
		Req:          ID(reqID), Kind: "agreement", Text: "Use UTC timestamps.",
		Status: "open", Refs: []ID{}, To: []ID{ID(agent)}, Card: ID(decisionCardID),
	}
	putCard.As = ID(agent)
	zeroCap := ReqSet{ReqCommand: ReqCommand{command("req", "req set zero"), "set", ID(reqID)}, Cap: new(0)}
	bareVeto := BoardVeto{BoardCommand: BoardCommand{command("board", "board veto bare"), "veto", ID(vetoedID)}}
	emptyKeep := ReqArchive{ReqCommand: ReqCommand{command("req", "req archive empty"), "archive", ID(reqID)}, Keep: []ID{}}
	notReady := ReqPass{ReqCommand: ReqCommand{command("req", "req pass false"), "pass", ID(reqID)}, Ready: false}
	for _, tc := range []struct {
		cmd  any
		want string
	}{
		{putCard, `"card":"` + decisionCardID + `"}`},
		{zeroCap, `"cap":0}`},
		{bareVeto, `"id":"` + vetoedID + `"}`},
		{emptyKeep, `"keep":[]}`},
		{notReady, `"ready":false}`},
	} {
		encoded := wireJSON(t, tc.cmd)
		if got := string(encoded[len(encoded)-len(tc.want):]); got != tc.want {
			t.Errorf("%T ends on %s, want %s", tc.cmd, got, tc.want)
		}
		got := reflect.New(reflect.TypeOf(tc.cmd))
		if err := Decode(encoded, got.Interface()); err != nil || !reflect.DeepEqual(got.Elem().Interface(), tc.cmd) {
			t.Errorf("decode %s: %+v, %v", encoded, got.Elem(), err)
		}
	}
	var badCard BoardPut
	bad := `{"t":"board","n":"` + id("bad") + `","ts":1,"g":"` + group + `","op":"put","id":"` + agreementID + `","req":"` + reqID + `","kind":"agreement","text":"x","status":"open","refs":[],"to":[],"card":"bad"}`
	if err := Decode([]byte(bad), &badCard); err != errID {
		t.Errorf("invalid card id: %v, want %v", err, errID)
	}
}
