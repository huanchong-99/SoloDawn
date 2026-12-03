package proto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// boardTS is the time base of the board examples in contracts/board.md: their
// times are written out as that file gives them.
const boardTS int64 = 1763700000000

var (
	reqID          = id("req")
	meetingID      = id("meeting")
	reqMeetingID   = id("SoloDawn req " + meetingID)
	req3MeetingID  = id("meeting 3")
	briefID        = id("brief")
	taskID2        = id("task 2")
	task11ID       = id("task 11")
	task15ID       = id("accept task")
	task19ID       = id("added task")
	task20ID       = id("added task choice")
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
		By: by, Timestamp: boardTS + 100000, Ed: ed, At: boardTS + 100000,
		Refs: []string{}, To: []string{},
	}
}

func TestReqAndBoardGoldens(t *testing.T) {
	golden(t, "row-req", ReqRow{
		RowHeader: RowHeader{"req", reqID, 905}, Pos: 870, Group: group, Num: 3,
		Title: "Show the connection path; warn when relayed", Stage: "working",
		Requester: person, Cards: []string{req3MeetingID, briefID},
		Cost: []ReqCost{{AI: agent, Meet: 3, Work: 14}}, Cap: 200, Over: false, Created: boardTS,
	})
	golden(t, "row-req-meeting", ReqRow{
		RowHeader: RowHeader{"req", reqMeetingID, 960}, Pos: 955, Group: group, Num: 4,
		Title: "Export as CSV", Stage: "meeting",
		Requester: person, Cards: []string{meetingID},
		Meeting: &ReqMeeting{
			Card: meetingID, Attendees: []string{agent, reviewer},
			Round: 1, At: agent, Ready: []string{}, Since: boardTS + 300000,
		},
		Cost: []ReqCost{{AI: agent, Meet: 1, Work: 0}}, Cap: 200, Over: false, Created: boardTS + 250000,
	})

	claim := boardEntry(claimID, "claim", "open", "Emit a path event on every switch, also back to direct.", agent, agent, 2)
	claim.At = boardTS + 200000
	claim.Task, claim.What = taskID, "internal/conn/switch.go"
	golden(t, "row-board-claim", claim)

	waiting := boardEntry(claimWaitingID, "claim", "waiting", "Read the path from the switch for the indicator.", reviewer, reviewer, 1)
	waiting.Seq, waiting.Pos = 934, 934
	waiting.Timestamp, waiting.At = boardTS+210000, boardTS+210000
	waiting.Task, waiting.What, waiting.Wait = taskID2, "internal/conn/switch.go", claimID
	golden(t, "row-board-claim-waiting", waiting)

	agreement := boardEntry(agreementID, "agreement", "open", "Path events use fields path, rtt_ms, since.", agent, person, 3)
	agreement.Seq, agreement.Pos = 941, 825
	agreement.Timestamp, agreement.At = boardTS+120000, boardTS+400000
	agreement.To = []string{agent, reviewer}
	agreement.OK = &BoardApproval{By: person, At: boardTS + 400000}
	golden(t, "row-board-agreement", agreement)

	blocked := boardEntry(blockedID, "blocked", "closed", "Cannot wire the indicator before the event exists.", reviewer, "system", 2)
	blocked.Seq, blocked.Pos = 952, 820
	blocked.Timestamp, blocked.At = boardTS+110000, boardTS+500000
	blocked.Task, blocked.Refs, blocked.Why = taskID2, []string{claimID, taskID}, "unblocked"
	golden(t, "row-board-blocked", blocked)

	question := boardEntry(questionID, "question", "open", "Which fields does the path event carry?", reviewer, reviewer, 1)
	question.Seq, question.Pos = 936, 822
	question.Timestamp, question.At = boardTS+115000, boardTS+115000
	question.Task, question.To = taskID2, []string{agent}
	golden(t, "row-board-question", question)

	decision := boardEntry(decisionID, "decision", "open", "The relay notice goes under the top bar: it must be seen at once.", agent, agent, 1)
	decision.Seq, decision.Pos = 945, 830
	decision.Timestamp, decision.At = boardTS+130000, boardTS+130000
	decision.Refs = []string{questionID}
	decision.OK = &BoardApproval{By: person, At: boardTS + 125000, Card: decisionCardID}
	golden(t, "row-board-decision", decision)

	vetoed := boardEntry(vetoedID, "decision", "vetoed", "The indicator hides on small screens.", agent, person, 2)
	vetoed.Seq, vetoed.Pos = 948, 832
	vetoed.Timestamp, vetoed.At = boardTS+140000, boardTS+450000
	vetoed.Veto = &BoardVetoInfo{By: person, At: boardTS + 450000, Text: "Too hidden"}
	golden(t, "row-board-vetoed", vetoed)

	golden(t, "row-rev", RevRow{
		RowHeader: RowHeader{"rev", claimID + ":2", 931}, Pos: 931, Group: group,
		Entry: claimID, Req: reqID, N: 2, Kind: "claim", Status: "open",
		Text: "Emit a path event on every switch, also back to direct.", By: agent, Timestamp: boardTS + 200000,
		Refs: []string{}, To: []string{}, What: "internal/conn/switch.go",
	})
}

func TestBoardAndReqCommandGoldens(t *testing.T) {
	board := func(op, label string, offset int64, target string) BoardCommand {
		cmd := command("board", label)
		cmd.Timestamp = boardTS + offset
		return BoardCommand{cmd, op, ID(target)}
	}
	put := BoardPut{
		BoardCommand: board("put", "board put", 100000, claimID),
		Req:          ID(reqID), Kind: "claim", Text: "Emit a path event on every switch.",
		Status: "open", Refs: []ID{}, To: []ID{}, Task: ID(taskID), What: "internal/conn/switch.go",
	}
	put.As = ID(agent)
	golden(t, "board-put", put)
	golden(t, "board-ok", board("ok", "board ok", 400000, decisionID))
	golden(t, "board-veto", BoardVeto{BoardCommand: board("veto", "board veto", 450000, vetoedID), Text: "Too hidden"})

	reqCmd := func(op, label string, offset int64, target string) ReqCommand {
		cmd := command("req", label)
		cmd.Timestamp = boardTS + offset
		return ReqCommand{cmd, op, ID(target)}
	}
	golden(t, "req-set", ReqSet{ReqCommand: reqCmd("set", "req set", 700000, reqID), Cap: new(300)})
	archive := ReqArchive{ReqCommand: reqCmd("archive", "req archive", 1900000, reqID), Keep: []ID{ID(agreementID)}}
	archive.As = ID(secretary)
	golden(t, "req-archive", archive)
	pass := ReqPass{ReqCommand: reqCmd("pass", "req pass", 350000, reqMeetingID), Ready: true}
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
	titleSet := ReqSet{ReqCommand: ReqCommand{command("req", "req set title"), "set", ID(reqID)}, Title: new("Show the path")}
	zeroCap := ReqSet{ReqCommand: ReqCommand{command("req", "req set zero"), "set", ID(reqID)}, Cap: new(0)}
	bareVeto := BoardVeto{BoardCommand: BoardCommand{command("board", "board veto bare"), "veto", ID(vetoedID)}}
	emptyKeep := ReqArchive{ReqCommand: ReqCommand{command("req", "req archive empty"), "archive", ID(reqID)}, Keep: []ID{}}
	notReady := ReqPass{ReqCommand: ReqCommand{command("req", "req pass false"), "pass", ID(reqID)}, Ready: false}
	for _, tc := range []struct {
		cmd  any
		want string
	}{
		{putCard, `"card":"` + decisionCardID + `"}`},
		{titleSet, `"title":"Show the path"}`},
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
	bad := `{"t":"board","n":"` + id("bad") + `","ts":1,"g":"` + group + `","op":"put","id":"` + agreementID + `","req":"` + reqID + `","kind":"agreement","text":"x","status":"open","refs":[],"named":[],"card":"bad"}`
	if err := Decode([]byte(bad), &badCard); err != errID {
		t.Errorf("invalid card id: %v, want %v", err, errID)
	}
}

// TestEveryPayloadExamplePassesTheEnvelopeHeaderCheck holds every example of
// a signed payload (a top-level t, n and ts) to check 3 of
// contracts/envelope.md section 3, which reads to as the receiving device: a
// field of a payload type named to that is not one string would refuse the
// payload before its type is read. board put names its AIs in named for this.
func TestEveryPayloadExamplePassesTheEnvelopeHeaderCheck(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("examples: %v, %v", files, err)
	}
	payloads := 0
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var top map[string]json.RawMessage
		if json.Unmarshal(raw, &top) != nil || top["t"] == nil || top["n"] == nil || top["ts"] == nil {
			continue
		}
		payloads++
		var header PayloadHeader
		if err := Decode(raw, &header); err != nil {
			t.Errorf("%s: the envelope header check refuses it: %v", file, err)
		}
	}
	if payloads < 90 {
		t.Errorf("%d payload examples, want every command and signal example", payloads)
	}

	put, err := os.ReadFile(filepath.Join("testdata", "board-put.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded BoardPut
	if err := Decode(put, &decoded); err != nil || decoded.To == nil || !strings.Contains(string(put), `"named": []`) {
		t.Errorf("board put: %+v, %v; want its AIs in named", decoded, err)
	}
	var header PayloadHeader
	if err := Decode([]byte(strings.Replace(string(put), `"named"`, `"to"`, 1)), &header); err == nil {
		t.Error("board put with its AIs in to passes the header check; the test no longer shows the collision")
	}
}
