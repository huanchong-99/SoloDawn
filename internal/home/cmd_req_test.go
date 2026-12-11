package home_test

import (
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

var (
	rcmdReq1     = id(205)
	rcmdReq2     = id(206)
	rcmdAdminID  = id(207)
	rcmdMemberID = id(208)
	rcmdWorker   = id(209)
	rcmdReviewer = id(210)
	rcmdEntry1   = id(211)
	rcmdEntry2   = id(212)
	rcmdEntry3   = id(213)
	rcmdCardMeet = id(214)
	rcmdCardBrf  = id(215)
	rcmdAdminKey = device(20)
	rcmdMemKey   = device(21)
)

type rcmdDisk struct {
	disk
	notes []proto.NoteRow
}

func (d rcmdDisk) TypedNotes(noteType string) []proto.NoteRow {
	var out []proto.NoteRow
	for _, n := range d.notes {
		if n.NoteType == noteType {
			out = append(out, n)
		}
	}
	return out
}

func rcmdState(t *testing.T) (*home.State, rcmdDisk) {
	t.Helper()
	s := group(t)
	s.Logs[rcmdAdminKey.ID()] = logOf(t, rcmdAdminKey)
	s.Logs[rcmdMemKey.ID()] = logOf(t, rcmdMemKey)
	s.People[rcmdAdminID] = person(rcmdAdminID, rcmdAdminKey, "admin")
	s.People[rcmdMemberID] = person(rcmdMemberID, rcmdMemKey, "member")
	s.AIs[rcmdWorker] = ai(rcmdWorker, laptop)
	s.AIs[rcmdReviewer] = ai(rcmdReviewer, laptop)
	s.Reqs[rcmdReq1] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: rcmdReq1}, Pos: 3, Group: groupID, Num: 3, Title: "Show path",
		Stage: "working", Requester: rcmdMemberID, Cards: []string{rcmdCardMeet, rcmdCardBrf},
		Cost: []proto.ReqCost{{AI: rcmdWorker, Meet: 2, Work: 3}}, Cap: 5, Over: true, Created: clock - 1000,
	}
	s.Reqs[rcmdReq2] = proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: rcmdReq2}, Pos: 4, Group: groupID, Num: 4, Title: "Export CSV",
		Stage: "ready", Requester: ownerID, Cards: []string{}, Cost: []proto.ReqCost{}, Cap: 200, Created: clock - 500,
	}
	s.Board[rcmdEntry1] = proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: rcmdEntry1}, Group: groupID, Req: rcmdReq1, Kind: "agreement",
		Status: "open", Rev: 1, Text: "Use UTC timestamps.", By: rcmdWorker, Timestamp: clock, Ed: rcmdWorker, At: clock,
		Refs: []string{}, To: []string{},
	}
	s.Board[rcmdEntry2] = proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: rcmdEntry2}, Group: groupID, Req: rcmdReq1, Kind: "decision",
		Status: "vetoed", Rev: 1, Text: "Hide behind a flag.", By: rcmdWorker, Timestamp: clock, Ed: rcmdMemberID, At: clock,
		Refs: []string{}, To: []string{},
	}
	s.Board[rcmdEntry3] = proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: rcmdEntry3}, Group: groupID, Req: rcmdReq2, Kind: "question",
		Status: "open", Rev: 1, Text: "Which separator?", By: rcmdWorker, Timestamp: clock, Ed: rcmdWorker, At: clock,
		Refs: []string{}, To: []string{},
	}
	d := rcmdDisk{disk: disk{}}
	d.disk[rcmdCardMeet] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: rcmdCardMeet}, Kind: "meeting", State: &proto.CardState{Status: "ended"}}
	d.disk[rcmdCardBrf] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: rcmdCardBrf}, Kind: "brief", State: &proto.CardState{Status: "pending"}}
	return s, d
}

func rcmdSetCmd(n byte, reqID string, title *string, cap *int) proto.ReqSet {
	return proto.ReqSet{
		ReqCommand: proto.ReqCommand{
			HomeCommand: proto.HomeCommand{Type: "req", Nonce: proto.ID(id(n)), Timestamp: clock, Group: proto.ID(groupID)},
			Op:          "set", ID: proto.ID(reqID),
		},
		Title: title, Cap: cap,
	}
}

func rcmdArchiveCmd(n byte, reqID string, keep ...string) proto.ReqArchive {
	ids := make([]proto.ID, len(keep))
	for i, k := range keep {
		ids[i] = proto.ID(k)
	}
	return proto.ReqArchive{
		ReqCommand: proto.ReqCommand{
			HomeCommand: proto.HomeCommand{Type: "req", Nonce: proto.ID(id(n)), Timestamp: clock, Group: proto.ID(groupID)},
			Op:          "archive", ID: proto.ID(reqID),
		},
		Keep: ids,
	}
}

func rcmdApply(t *testing.T, s *home.State, d home.Disk, r home.Receipts, by identity.Key, payload any) home.Result {
	t.Helper()
	res, err := home.Commands.Apply(s, d, r, briefSign(by, payload), now)
	equal(t, err, nil)
	return res
}

func rcmdApplyRaw(t *testing.T, s *home.State, d home.Disk, by identity.Key, raw string) home.Result {
	t.Helper()
	res, err := home.Commands.Apply(s, d, receipts{}, by.Sign(raw), now)
	equal(t, err, nil)
	return res
}

func TestRcmdSetUpdatesTitleCapAndOver(t *testing.T) {
	maxTitle := strings.Repeat("é", 120)
	for name, tc := range map[string]struct {
		by   identity.Key
		set  func(*proto.ReqSet)
		want func(*proto.ReqRow)
	}{
		"requester sets one-rune title leaving over unchanged": {
			by:   rcmdMemKey,
			set:  func(p *proto.ReqSet) { v := "a"; p.Title = &v },
			want: func(r *proto.ReqRow) { r.Title = "a" },
		},
		"admin sets 120-rune title": {
			by:   rcmdAdminKey,
			set:  func(p *proto.ReqSet) { p.Title = &maxTitle },
			want: func(r *proto.ReqRow) { r.Title = maxTitle },
		},
		"cap 0 clears over": {
			by:   rcmdMemKey,
			set:  func(p *proto.ReqSet) { v := 0; p.Cap = &v },
			want: func(r *proto.ReqRow) { r.Cap, r.Over = 0, false },
		},
		"cap strictly above spent clears over": {
			by:   rcmdMemKey,
			set:  func(p *proto.ReqSet) { v := 6; p.Cap = &v },
			want: func(r *proto.ReqRow) { r.Cap, r.Over = 6, false },
		},
		"cap equal to spent keeps over": {
			by:   rcmdMemKey,
			set:  func(p *proto.ReqSet) { v := 5; p.Cap = &v },
			want: func(r *proto.ReqRow) { r.Cap = 5 },
		},
		"cap below spent keeps over": {
			by:   rcmdMemKey,
			set:  func(p *proto.ReqSet) { v := 4; p.Cap = &v },
			want: func(r *proto.ReqRow) { r.Cap = 4 },
		},
		"title and cap together by owner": {
			by:   browser,
			set:  func(p *proto.ReqSet) { t, c := "New title", 10; p.Title, p.Cap = &t, &c },
			want: func(r *proto.ReqRow) { r.Title, r.Cap, r.Over = "New title", 10, false },
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := rcmdState(t)
			r := receipts{}
			cmd := rcmdSetCmd(220, rcmdReq1, nil, nil)
			tc.set(&cmd)
			want := s.Reqs[rcmdReq1]
			want.Seq = 11
			tc.want(&want)

			res := rcmdApply(t, s, d, r, tc.by, cmd)
			equal(t, res.Answer, store.Outcome{OK: true})
			equal(t, briefRows(res), []any{want})
			rcostCheckNulls(t, res.Rows[0].Value(), "/meeting", "/archived")

			again := rcmdApply(t, s, d, r, tc.by, cmd)
			equal(t, again, home.Result{Answer: store.Outcome{OK: true}})
		})
	}
}

func TestRcmdSetRefusals(t *testing.T) {
	general := proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: groupID}, Group: groupID, Title: "General", Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}}
	for name, tc := range map[string]struct {
		by    identity.Key
		raw   string
		state func(*home.State)
		set   func(*proto.ReqSet)
		code  string
	}{
		"wrong type for cap": {
			by:   rcmdMemKey,
			raw:  `{"t":"req","n":"` + id(221) + `","ts":1763600000000,"g":"` + groupID + `","op":"set","id":"` + rcmdReq1 + `","cap":"bad"}`,
			code: "bad_request",
		},
		"null cap": {
			by:   rcmdMemKey,
			raw:  `{"t":"req","n":"` + id(221) + `","ts":1763600000000,"g":"` + groupID + `","op":"set","id":"` + rcmdReq1 + `","cap":null}`,
			code: "bad_request",
		},
		"no field": {
			by: rcmdMemKey, set: func(*proto.ReqSet) {}, code: "bad_request",
		},
		"empty title": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { v := ""; p.Title = &v }, code: "bad_request",
		},
		"121-rune title": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { v := strings.Repeat("é", 121); p.Title = &v }, code: "bad_request",
		},
		"title with newline": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { v := "a\nb"; p.Title = &v }, code: "bad_request",
		},
		"title with carriage return": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { v := "a\rb"; p.Title = &v }, code: "bad_request",
		},
		"negative cap": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { v := -1; p.Cap = &v }, code: "bad_request",
		},
		"missing requirement": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { p.ID = proto.ID(id(229)); v := 10; p.Cap = &v }, code: "not_found",
		},
		"by non-admin non-requester": {
			by: rcmdMemKey, set: func(p *proto.ReqSet) { p.ID = proto.ID(rcmdReq2); v := 10; p.Cap = &v }, code: "forbidden",
		},
		"by working AI on requester's host": {
			by: laptop, set: func(p *proto.ReqSet) { p.As = proto.ID(rcmdWorker); v := 10; p.Cap = &v }, code: "forbidden",
		},
		"by secretary AI": {
			by: laptop, set: func(p *proto.ReqSet) { p.As = proto.ID(aiID); v := 10; p.Cap = &v }, code: "forbidden",
		},
		"archived requirement": {
			by:    browser,
			state: func(s *home.State) { r := s.Reqs[rcmdReq2]; r.Stage = "archived"; s.Reqs[rcmdReq2] = r },
			set:   func(p *proto.ReqSet) { p.ID = proto.ID(rcmdReq2); v := 10; p.Cap = &v },
			code:  "conflict",
		},
		"General standing section": {
			by:    browser,
			state: func(s *home.State) { s.Reqs[groupID] = general },
			set:   func(p *proto.ReqSet) { p.ID = proto.ID(groupID); v := 10; p.Cap = &v },
			code:  "conflict",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := rcmdState(t)
			if tc.state != nil {
				tc.state(s)
			}
			if tc.raw != "" {
				briefRefused(t, rcmdApplyRaw(t, s, d, tc.by, tc.raw), tc.code)
				return
			}
			cmd := rcmdSetCmd(222, rcmdReq1, nil, nil)
			tc.set(&cmd)
			briefRefused(t, rcmdApply(t, s, d, receipts{}, tc.by, cmd), tc.code)
		})
	}
}

func TestRcmdArchiveWritesNotesAndDropsStateEntries(t *testing.T) {
	t.Run("requester archives with kept entries and drops section entries on commit", func(t *testing.T) {
		s, d := rcmdState(t)
		// Another requirement's active task and a cancelled/done task in REQ-1 do not block archiving.
		s.Tasks[id(223)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(223)}, Group: groupID, Req: rcmdReq1, State: "done"}
		s.Tasks[id(224)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(224)}, Group: groupID, Req: rcmdReq1, State: "cancelled"}
		s.Tasks[id(225)] = proto.TaskRow{RowHeader: proto.RowHeader{Type: "task", ID: id(225)}, Group: groupID, Req: rcmdReq2, State: "active"}
		req := s.Reqs[rcmdReq1]
		req.Cards = append(req.Cards, id(226)) // missing message in cards does not block
		s.Reqs[rcmdReq1] = req

		r := receipts{}
		cmd := rcmdArchiveCmd(227, rcmdReq1, rcmdEntry1, rcmdEntry2)
		res := rcmdApply(t, s, d, r, rcmdMemKey, cmd)
		equal(t, res.Answer, store.Outcome{OK: true})
		equal(t, len(res.Rows), 4)
		sup := res.Rows[3].Value().(proto.MsgRow)
		equal(t, []any{sup.ID, sup.State.Status}, []any{rcmdCardBrf, "superseded"})

		archived := res.Rows[0].Value().(proto.ReqRow)
		at := int64(clock)
		wantReq := req
		wantReq.Seq, wantReq.Stage, wantReq.Archived = 11, "archived", &at
		equal(t, archived, wantReq)
		rcostCheckNulls(t, archived, "/meeting")

		n1 := res.Rows[1].Value().(proto.NoteRow)
		n2 := res.Rows[2].Value().(proto.NoteRow)
		equal(t, []any{n1.Seq, n1.Pos, n1.Group, n1.Task, n1.Text, n1.By, n1.Timestamp},
			[]any{int64(12), int64(12), groupID, (*string)(nil), "REQ-3: Use UTC timestamps.", rcmdMemberID, int64(clock)})
		equal(t, []any{n2.Seq, n2.Pos, n2.Text, n2.By, n1.ID != n2.ID},
			[]any{int64(13), int64(13), "REQ-3: Hide behind a flag.", rcmdMemberID, true})
		rcostCheckNulls(t, n1, "/task")
		rcostCheckNulls(t, n2, "/task")

		s.Commit(res)
		equal(t, len(s.Board), 1)
		equal(t, s.Board[rcmdEntry3].Req, rcmdReq2)

		again := rcmdApply(t, s, d, r, rcmdMemKey, cmd)
		equal(t, again, home.Result{Answer: store.Outcome{OK: true}})
	})

	t.Run("secretary archives when all tasks are final", func(t *testing.T) {
		for name, tasks := range map[string][]proto.TaskRow{
			"all cancelled": {
				{RowHeader: proto.RowHeader{Type: "task", ID: id(228)}, Req: rcmdReq1, State: "cancelled"},
			},
			"one done and one cancelled": {
				{RowHeader: proto.RowHeader{Type: "task", ID: id(228)}, Req: rcmdReq1, State: "done"},
				{RowHeader: proto.RowHeader{Type: "task", ID: id(229)}, Req: rcmdReq1, State: "cancelled"},
			},
			"two done tasks": {
				{RowHeader: proto.RowHeader{Type: "task", ID: id(228)}, Req: rcmdReq1, State: "done"},
				{RowHeader: proto.RowHeader{Type: "task", ID: id(229)}, Req: rcmdReq1, State: "done"},
			},
		} {
			t.Run(name, func(t *testing.T) {
				s, d := rcmdState(t)
				for _, task := range tasks {
					s.Tasks[task.ID] = task
				}
				cmd := rcmdArchiveCmd(231, rcmdReq1)
				cmd.As = proto.ID(aiID)
				res := rcmdApply(t, s, d, receipts{}, laptop, cmd)
				equal(t, res.Answer, store.Outcome{OK: true})
				equal(t, res.Rows[0].Value().(proto.ReqRow).Stage, "archived")
			})
		}
	})
}

func TestRcmdArchiveRefusals(t *testing.T) {
	general := proto.ReqRow{RowHeader: proto.RowHeader{Type: "req", ID: groupID}, Group: groupID, Title: "General", Stage: "open", Cards: []string{}, Cost: []proto.ReqCost{}}
	for name, tc := range map[string]struct {
		by    identity.Key
		raw   string
		setup func(*home.State, rcmdDisk)
		cmd   func(*proto.ReqArchive)
		code  string
	}{
		"missing keep": {
			by:   rcmdMemKey,
			raw:  `{"t":"req","n":"` + id(232) + `","ts":1763600000000,"g":"` + groupID + `","op":"archive","id":"` + rcmdReq1 + `"}`,
			code: "bad_request",
		},
		"missing requirement": {
			by: rcmdMemKey, cmd: func(p *proto.ReqArchive) { p.ID = proto.ID(id(233)) }, code: "not_found",
		},
		"by working AI": {
			by: laptop, cmd: func(p *proto.ReqArchive) { p.As = proto.ID(rcmdWorker) }, code: "forbidden",
		},
		"by non-admin non-requester": {
			by: rcmdMemKey, cmd: func(p *proto.ReqArchive) { p.ID = proto.ID(rcmdReq2) }, code: "forbidden",
		},
		"secretary with non-empty keep": {
			by: laptop,
			cmd: func(p *proto.ReqArchive) {
				p.As = proto.ID(aiID)
				p.Keep = []proto.ID{proto.ID(rcmdEntry1)}
			},
			code: "forbidden",
		},
		"already archived": {
			by:    browser,
			setup: func(s *home.State, _ rcmdDisk) { r := s.Reqs[rcmdReq2]; r.Stage = "archived"; s.Reqs[rcmdReq2] = r },
			cmd:   func(p *proto.ReqArchive) { p.ID = proto.ID(rcmdReq2) },
			code:  "conflict",
		},
		"General section": {
			by:    browser,
			setup: func(s *home.State, _ rcmdDisk) { s.Reqs[groupID] = general },
			cmd:   func(p *proto.ReqArchive) { p.ID = proto.ID(groupID) },
			code:  "conflict",
		},
		"pending meeting card": {
			by: rcmdMemKey,
			setup: func(_ *home.State, d rcmdDisk) {
				d.disk[rcmdCardMeet] = proto.MsgRow{RowHeader: proto.RowHeader{Type: "msg", ID: rcmdCardMeet}, Kind: "meeting", State: &proto.CardState{Status: "pending"}}
			},
			code: "conflict",
		},
		"non-final task": {
			by:    rcmdMemKey,
			setup: func(s *home.State, _ rcmdDisk) { s.Tasks[id(234)] = proto.TaskRow{Req: rcmdReq1, State: "active"} },
			code:  "conflict",
		},
		"missing entry in keep": {
			by:   rcmdMemKey,
			cmd:  func(p *proto.ReqArchive) { p.Keep = []proto.ID{proto.ID(id(237))} },
			code: "not_found",
		},
		"entry of another requirement in keep": {
			by:   rcmdMemKey,
			cmd:  func(p *proto.ReqArchive) { p.Keep = []proto.ID{proto.ID(rcmdEntry3)} },
			code: "not_found",
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := rcmdState(t)
			if tc.setup != nil {
				tc.setup(s, d)
			}
			if tc.raw != "" {
				briefRefused(t, rcmdApplyRaw(t, s, d, tc.by, tc.raw), tc.code)
				return
			}
			cmd := rcmdArchiveCmd(238, rcmdReq1)
			if tc.cmd != nil {
				tc.cmd(&cmd)
			}
			briefRefused(t, rcmdApply(t, s, d, receipts{}, tc.by, cmd), tc.code)
		})
	}
}

func TestRcmdArchiveSkipsExistingAndDuplicateKeepNotes(t *testing.T) {
	t.Run("skips existing context note, ignores typed notes, deduplicates repeated keep entries", func(t *testing.T) {
		s, d := rcmdState(t)
		d.notes = []proto.NoteRow{
			{RowHeader: proto.RowHeader{Type: "note", ID: id(240)}, Group: groupID, Text: "REQ-3: Use UTC timestamps."},
			{RowHeader: proto.RowHeader{Type: "note", ID: id(241)}, Group: groupID, NoteType: "kb", Name: "Flag rule", Text: "REQ-3: Hide behind a flag."},
		}

		cmd := rcmdArchiveCmd(242, rcmdReq1, rcmdEntry1, rcmdEntry2, rcmdEntry2)
		res := rcmdApply(t, s, d, receipts{}, rcmdMemKey, cmd)
		equal(t, res.Answer, store.Outcome{OK: true})
		equal(t, len(res.Rows), 3)
		sup := res.Rows[2].Value().(proto.MsgRow)
		equal(t, []any{sup.ID, sup.State.Status}, []any{rcmdCardBrf, "superseded"})

		archived := res.Rows[0].Value().(proto.ReqRow)
		equal(t, archived.Stage, "archived")

		kept := res.Rows[1].Value().(proto.NoteRow)
		equal(t, []any{kept.Seq, kept.Pos, kept.Group, kept.Task, kept.NoteType, kept.Text, kept.By, kept.Timestamp},
			[]any{int64(12), int64(12), groupID, (*string)(nil), "", "REQ-3: Hide behind a flag.", rcmdMemberID, int64(clock)})
	})

	t.Run("validation still checks keep IDs after a skipped entry", func(t *testing.T) {
		for name, badID := range map[string]string{
			"unknown entry after skipped":           id(243),
			"other requirement entry after skipped": rcmdEntry3,
		} {
			t.Run(name, func(t *testing.T) {
				s, d := rcmdState(t)
				d.notes = []proto.NoteRow{
					{RowHeader: proto.RowHeader{Type: "note", ID: id(240)}, Group: groupID, Text: "REQ-3: Use UTC timestamps."},
				}
				cmd := rcmdArchiveCmd(244, rcmdReq1, rcmdEntry1, badID)
				briefRefused(t, rcmdApply(t, s, d, receipts{}, rcmdMemKey, cmd), "not_found")
			})
		}
	})
}

func TestRcmdArchiveSupersedesOpenBriefs(t *testing.T) {
	s, d := rcmdState(t)
	pendingID, reviseID, confirmedID := id(245), id(246), id(247)
	revText := "Split this into separate tasks."
	revBy := rcmdMemberID
	revAt := int64(clock - 10)
	d.disk[pendingID] = proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: pendingID}, Group: groupID, Kind: "brief",
		Body:  briefRaw(t, proto.BriefBody{Requester: rcmdMemberID}),
		State: &proto.CardState{Status: "pending"},
	}
	d.disk[reviseID] = proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: reviseID}, Group: groupID, Kind: "brief",
		State: &proto.CardState{Status: "revise", By: &revBy, At: &revAt, Text: &revText},
	}
	d.disk[confirmedID] = proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: confirmedID}, Group: groupID, Kind: "brief",
		State: &proto.CardState{Status: "confirmed"},
	}
	req := s.Reqs[rcmdReq1]
	req.Cards = []string{rcmdCardMeet, pendingID, reviseID, confirmedID}
	s.Reqs[rcmdReq1] = req

	res := rcmdApply(t, s, d, receipts{}, rcmdMemKey, rcmdArchiveCmd(248, rcmdReq1))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, len(res.Rows), 3)
	equal(t, res.Rows[0].Value().(proto.ReqRow).Stage, "archived")

	supPending := res.Rows[1].Value().(proto.MsgRow)
	equal(t, []any{supPending.ID, supPending.State.Status}, []any{pendingID, "superseded"})
	supRevise := res.Rows[2].Value().(proto.MsgRow)
	equal(t, []any{supRevise.ID, supRevise.State.Status, *supRevise.State.By, *supRevise.State.At, *supRevise.State.Text},
		[]any{reviseID, "superseded", revBy, revAt, revText})

	// Commit and verify confirming the superseded brief is refused with conflict.
	s.Commit(res)
	d.disk[pendingID] = supPending
	confirm := proto.Act{
		HomeCommand: proto.HomeCommand{Type: "act", Nonce: proto.ID(id(249)), Timestamp: clock + 1, Group: proto.ID(groupID)},
		Msg:         proto.ID(pendingID), Action: "confirm",
	}
	briefRefused(t, rcmdApply(t, s, d, receipts{}, rcmdMemKey, confirm), "conflict")
}
