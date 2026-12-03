package home_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// askDisk is a cardDisk whose asked cards are those the test lists, with the
// cut each read asked for, and with queued items.
type askDisk struct {
	cardDisk
	asked  []string
	cuts   *[]int64
	queued []store.Item
}

func (d askDisk) Asked(cut int64) []proto.MsgRow {
	*d.cuts = append(*d.cuts, cut)
	var out []proto.MsgRow
	for _, id := range d.asked {
		out = append(out, d.cardDisk[id])
	}
	return out
}

func (d askDisk) Queued() []store.Item { return d.queued }

// askPost posts a decision of cardA on the task, or in the main line, and
// commits it.
func askPost(t *testing.T, s *home.State, d cardDisk, n byte, task *string) proto.MsgRow {
	t.Helper()
	res := cardApply(t, s, d, receipts{}, laptop, briefSign(laptop, cardDecisionPost(n, cardA, cardDecisionBody(task))))
	equal(t, res.Answer, store.Outcome{OK: true})
	cardCommit(s, d, res)
	return d[id(n)]
}

func askAct(n byte, action, msg, extra string) proto.Envelope {
	return cardActEnv(laptop, n, action, msg, `,"as":"`+aiID+`"`+extra)
}

func askBody(t *testing.T, row proto.MsgRow) proto.DecisionBody {
	t.Helper()
	var body proto.DecisionBody
	equal(t, json.Unmarshal(row.Body, &body), nil)
	return body
}

// Rule 1: a card is created asked only when all four conditions hold; the
// secretary has it first and the task waits for the secretary.
func TestAskedCardIsCreatedWhenTheSecretaryMaySettleIt(t *testing.T) {
	t.Run("asked: the notice, the wait, and nothing of opinion or settled read from the post", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		post := cardDecisionPost(60, cardA, cardDecisionBody(&cardTaskID))
		post.Body.Opinion, post.Body.Settled = "Mine.", true
		res := cardApply(t, s, d, receipts{}, laptop, briefSign(laptop, post))
		card := res.Rows[0].Value().(proto.MsgRow)
		equal(t, card.State, &proto.CardState{Status: "asked"})
		equal(t, askBody(t, card), cardDecisionBody(&cardTaskID))
		equal(t, res.Rows[1].Value().(proto.TaskRow).Wait, &proto.TaskWait{Kind: "secretary", Msg: id(60), Since: cardPostTS})
		equal(t, res.Items, []home.Item{{AI: aiID, Why: "notice", Code: "decision_asked", Task: cardTaskID, Msg: id(60)}})
	})
	pending := func(t *testing.T, s *home.State, as string) {
		t.Helper()
		res := cardApply(t, s, cardDisk{}, receipts{}, laptop, briefSign(laptop, cardDecisionPost(60, as, cardDecisionBody(&cardTaskID))))
		equal(t, res.Rows[0].Value().(proto.MsgRow).State, &proto.CardState{Status: "pending"})
		equal(t, res.Rows[1].Value().(proto.TaskRow).Wait.Kind, "decision")
		equal(t, len(res.Items), 0)
	}
	t.Run("pending without a secretary", func(t *testing.T) {
		s := cardState(t)
		s.Group.Secretary = ""
		pending(t, s, cardA)
	})
	t.Run("pending when the secretary asks", func(t *testing.T) { pending(t, cardState(t), aiID) })
	for _, state := range []string{"offline", "limited"} {
		t.Run("pending when the secretary is "+state, func(t *testing.T) {
			s := cardState(t)
			sec := s.AIs[aiID]
			sec.State = state
			s.AIs[aiID] = sec
			pending(t, s, cardA)
		})
	}
	t.Run("pending when the secretary's owner is neither in to nor an admin", func(t *testing.T) {
		s := cardState(t)
		sec := s.AIs[aiID]
		sec.User = guest.ID()
		s.AIs[aiID] = sec
		pending(t, s, cardA)
	})
	t.Run("asked when the secretary's owner is an admin not in to", func(t *testing.T) {
		s := cardState(t)
		s.People[cardGuest] = person(cardGuest, guest, "admin")
		sec := s.AIs[aiID]
		sec.User = guest.ID()
		s.AIs[aiID] = sec
		res := cardApply(t, s, cardDisk{}, receipts{}, laptop, briefSign(laptop, cardDecisionPost(60, cardA, cardDecisionBody(&cardTaskID))))
		equal(t, res.Rows[0].Value().(proto.MsgRow).State.Status, "asked")
	})
}

// Rule 3, settle: the secretary decides within its owner's authority.
func TestAskedCardSettledByTheSecretary(t *testing.T) {
	t.Run("in a task's thread: decided by the secretary, the body gets opinion and settled", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		card := askPost(t, s, d, 60, &cardTaskID)
		act := askAct(70, "settle", id(60), `,"arg":"B","text":"A badge is enough."`)
		res := cardApply(t, s, d, receipts{}, laptop, act)
		equal(t, res.Answer, store.Outcome{OK: true})
		body := cardDecisionBody(&cardTaskID)
		body.Opinion, body.Settled = "A badge is enough.", true
		by, at, choice := aiID, int64(clock), "B"
		card.Seq, card.Body = 13, briefRaw(t, body)
		card.State = &proto.CardState{Status: "decided", By: &by, At: &at, Choice: &choice, Act: &act}
		task := s.Tasks[cardTaskID]
		task.Seq, task.Wait = 14, nil
		equal(t, cardValues(res), []any{card, task})
		equal(t, *askBody(t, card).Recommended, "A")
		equal(t, res.Items, []home.Item{
			{AI: cardA, Why: "decided", Task: cardTaskID, Msg: id(60)},
		})
		var typed proto.MessageRow[proto.DecisionBody, proto.DecisionDecidedState]
		equal(t, proto.Decode(briefRaw(t, card), &typed), nil)
	})
	t.Run("the asking AI and the assignee are told", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		res := cardApply(t, s, d, receipts{}, laptop, briefSign(laptop, cardDecisionPost(60, cardC, cardDecisionBody(&cardTaskID))))
		cardCommit(s, d, res)
		res = cardApply(t, s, d, receipts{}, laptop, askAct(70, "settle", id(60), `,"arg":"A","text":"Header."`))
		equal(t, res.Items, []home.Item{
			{AI: cardC, Why: "decided", Task: cardTaskID, Msg: id(60)},
			{AI: cardA, Why: "decided", Task: cardTaskID, Msg: id(60)},
		})
	})
	t.Run("in the main line the asking AI is told", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		askPost(t, s, d, 60, nil)
		res := cardApply(t, s, d, receipts{}, laptop, askAct(70, "settle", id(60), `,"arg":"A","text":"`+strings.Repeat("x", 510)+`"`))
		equal(t, res.Answer, store.Outcome{OK: true})
		equal(t, len(res.Rows), 1)
		equal(t, res.Items, []home.Item{{AI: cardA, Why: "decided", Msg: id(60)}})
	})
}

func TestAskedCardSettleRefusals(t *testing.T) {
	for _, c := range []struct {
		name, code string
		act        func(card string) proto.Envelope
		change     func(s *home.State, d cardDisk)
	}{
		{name: "no text", code: "bad_request", act: func(m string) proto.Envelope { return askAct(70, "settle", m, `,"arg":"A"`) }},
		{name: "a text over 512 bytes", code: "bad_request", act: func(m string) proto.Envelope {
			return askAct(70, "settle", m, `,"arg":"A","text":"`+strings.Repeat("x", 511)+`"`)
		}},
		{name: "no arg", code: "bad_request", act: func(m string) proto.Envelope { return askAct(70, "settle", m, `,"text":"No option."`) }},
		{name: "an arg that is no option", code: "bad_request", act: func(m string) proto.Envelope {
			return askAct(70, "settle", m, `,"arg":"C","text":"Neither."`)
		}},
		{name: "no such card", code: "not_found", act: func(string) proto.Envelope { return askAct(70, "settle", id(99), `,"arg":"A","text":"Header."`) }},
		{name: "a working AI", code: "forbidden", act: func(m string) proto.Envelope {
			return cardActEnv(laptop, 70, "settle", m, `,"as":"`+cardB+`","arg":"A","text":"Header."`)
		}},
		{name: "a person", code: "forbidden", act: func(m string) proto.Envelope {
			return cardActEnv(browser, 70, "settle", m, `,"arg":"A","text":"Header."`)
		}},
		{name: "a member's own secretary on a card for the owner alone", code: "forbidden",
			act: func(m string) proto.Envelope { return askAct(70, "settle", m, `,"arg":"A","text":"Header."`) },
			change: func(s *home.State, _ cardDisk) {
				sec := s.AIs[aiID]
				sec.User = guest.ID()
				s.AIs[aiID] = sec
			}},
		{name: "a card that is pending", code: "conflict",
			act: func(m string) proto.Envelope { return askAct(70, "settle", m, `,"arg":"A","text":"Header."`) },
			change: func(_ *home.State, d cardDisk) {
				card := d[id(60)]
				card.State = &proto.CardState{Status: "pending"}
				d[id(60)] = card
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, d := cardState(t), cardDisk{}
			askPost(t, s, d, 60, &cardTaskID)
			if c.change != nil {
				c.change(s, d)
			}
			cardRefused(t, cardApply(t, s, d, receipts{}, laptop, c.act(id(60))), c.code)
		})
	}
	t.Run("an approval card", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		cardCommit(s, d, cardApply(t, s, d, receipts{}, laptop, briefSign(laptop, cardApprovalPost(61, cardApprovalBody()))))
		cardRefused(t, cardApply(t, s, d, receipts{}, laptop, askAct(70, "settle", id(61), `,"arg":"A","text":"Header."`)), "bad_request")
	})
}

// Rule 3, refer: the card goes to the people with the secretary's opinion.
func TestAskedCardReferredByTheSecretary(t *testing.T) {
	t.Run("in a task's thread", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		card := askPost(t, s, d, 60, &cardTaskID)
		res := cardApply(t, s, d, receipts{}, laptop, askAct(70, "refer", id(60), `,"text":"I would take B."`))
		equal(t, res.Answer, store.Outcome{OK: true})
		body := cardDecisionBody(&cardTaskID)
		body.Opinion = "I would take B."
		card.Seq, card.Body, card.State = 13, briefRaw(t, body), &proto.CardState{Status: "pending"}
		task := s.Tasks[cardTaskID]
		task.Seq = 14
		task.Wait = &proto.TaskWait{Kind: "decision", Msg: id(60), Who: []string{browser.ID()}, Since: cardPostTS}
		equal(t, cardValues(res), []any{card, task})
		equal(t, len(res.Items), 0)
	})
	t.Run("in the main line", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		askPost(t, s, d, 60, nil)
		res := cardApply(t, s, d, receipts{}, laptop, askAct(70, "refer", id(60), `,"text":"Yours."`))
		equal(t, len(res.Rows), 1)
		equal(t, askBody(t, res.Rows[0].Value().(proto.MsgRow)).Opinion, "Yours.")
	})
	for _, c := range []struct {
		name, code string
		act        proto.Envelope
	}{
		{"an arg", "bad_request", askAct(70, "refer", id(60), `,"arg":"A","text":"Header."`)},
		{"no text", "bad_request", askAct(70, "refer", id(60), ``)},
		{"a working AI", "forbidden", cardActEnv(laptop, 70, "refer", id(60), `,"as":"`+cardB+`","text":"Header."`)},
		{"a person", "forbidden", cardActEnv(browser, 70, "refer", id(60), `,"text":"Header."`)},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, d := cardState(t), cardDisk{}
			askPost(t, s, d, 60, &cardTaskID)
			cardRefused(t, cardApply(t, s, d, receipts{}, laptop, c.act), c.code)
		})
	}
	t.Run("a card referred already", func(t *testing.T) {
		s, d := cardState(t), cardDisk{}
		askPost(t, s, d, 60, &cardTaskID)
		cardCommit(s, d, cardApply(t, s, d, receipts{}, laptop, askAct(70, "refer", id(60), `,"text":"Yours."`)))
		cardRefused(t, cardApply(t, s, d, receipts{}, laptop, askAct(71, "refer", id(60), `,"text":"Again."`)), "conflict")
	})
}

// Rule 5: a person answers an asked card at once, and the secretary's answer
// then comes too late.
func TestAskedCardAnsweredByAPerson(t *testing.T) {
	s, d := cardState(t), cardDisk{}
	askPost(t, s, d, 60, &cardTaskID)
	res := cardApply(t, s, d, receipts{}, browser, cardActEnv(browser, 70, "choose", id(60), `,"arg":"A"`))
	equal(t, res.Answer, store.Outcome{OK: true})
	card := res.Rows[0].Value().(proto.MsgRow)
	equal(t, []any{card.State.Status, *card.State.By, askBody(t, card)}, []any{"decided", ownerID, cardDecisionBody(&cardTaskID)})
	equal(t, res.Rows[1].Value().(proto.TaskRow).Wait == nil, true)
	cardCommit(s, d, res)
	cardRefused(t, cardApply(t, s, d, receipts{}, laptop, askAct(71, "settle", id(60), `,"arg":"A","text":"Header."`)), "conflict")
	cardRefused(t, cardApply(t, s, d, receipts{}, laptop, askAct(72, "refer", id(60), `,"text":"Yours."`)), "conflict")
}

// Rule 4: the timer hands on the cards the store finds asked for 5 minutes,
// never while the group is paused, and at once when it resumes.
func TestAskedCardsAreHandedOnAfterFiveMinutes(t *testing.T) {
	timer := home.Timers["asked"]
	setup := func(t *testing.T) (*home.State, askDisk) {
		s, d := cardState(t), cardDisk{}
		askPost(t, s, d, 60, &cardTaskID)
		askPost(t, s, d, 61, &cardTaskID)
		askPost(t, s, d, 62, nil)
		return s, askDisk{cardDisk: d, asked: []string{id(60), id(61), id(62)}, cuts: new([]int64)}
	}
	t.Run("every card, its task once with the oldest card's wait", func(t *testing.T) {
		s, d := setup(t)
		res := timer(s, d, clock)
		equal(t, *d.cuts, []int64{clock - 300_000})
		var statuses []string
		for _, row := range res.Rows[:3] {
			statuses = append(statuses, row.Value().(proto.MsgRow).State.Status)
		}
		equal(t, statuses, []string{"pending", "pending", "pending"})
		equal(t, askBody(t, res.Rows[0].Value().(proto.MsgRow)), cardDecisionBody(&cardTaskID))
		equal(t, len(res.Rows), 4)
		equal(t, res.Rows[3].Value().(proto.TaskRow).Wait, &proto.TaskWait{Kind: "decision", Msg: id(60), Who: []string{browser.ID()}, Since: cardPostTS})
	})
	t.Run("a task that is paused keeps its wait", func(t *testing.T) {
		s, d := setup(t)
		task := s.Tasks[cardTaskID]
		task.State, task.Wait = "paused", &proto.TaskWait{Kind: "manual", Since: clock}
		s.Tasks[cardTaskID] = task
		equal(t, len(timer(s, d, clock).Rows), 3)
	})
	t.Run("silent while the group is paused", func(t *testing.T) {
		s, d := setup(t)
		s.Group.Paused = &proto.GroupPause{By: ownerID, At: clock}
		equal(t, timer(s, d, clock), home.Result{})
		equal(t, len(*d.cuts), 0)
	})
	t.Run("handed on in the transaction of the resume", func(t *testing.T) {
		s, d := setup(t)
		s.Group.Paused = &proto.GroupPause{By: ownerID, At: clock}
		resume := pauCmd(browser, "resume", 80, "")
		res, err := home.Commands.Apply(s, d, receipts{}, resume, now)
		equal(t, err, nil)
		equal(t, res.Answer, store.Outcome{OK: true})
		equal(t, *d.cuts, []int64{clock - 300_000})
		var kinds []string
		for _, row := range res.Rows {
			if msg, ok := row.Value().(proto.MsgRow); ok && msg.Kind == "decision" {
				kinds = append(kinds, msg.State.Status)
			}
		}
		equal(t, kinds, []string{"pending", "pending", "pending"})
	})
}

// A queued decision_asked notice goes when its card leaves asked.
func TestAskedNoticeIsRetiredWhenItsCardLeavesAsked(t *testing.T) {
	s, d := cardState(t), cardDisk{}
	askPost(t, s, d, 60, &cardTaskID)
	askPost(t, s, d, 61, &cardTaskID)
	m60, m61 := id(60), id(61)
	queued := []store.Item{
		{ID: 1, AI: aiID, Why: "notice", Msg: &m60}, {ID: 2, AI: aiID, Why: "notice", Msg: &m61},
		{ID: 3, AI: cardA, Why: "decided", Msg: &m60}, {ID: 4, AI: aiID, Why: "notice"},
	}
	ad := askDisk{cardDisk: d, cuts: new([]int64), queued: queued}
	res, err := home.Commands.Apply(s, ad, receipts{}, cardActEnv(browser, 70, "choose", id(60), `,"arg":"A"`), now)
	equal(t, err, nil)
	equal(t, res.Retire, []int64{1})
	res, err = home.Commands.Apply(s, ad, receipts{}, briefSign(laptop, cardDecisionPost(62, cardA, cardDecisionBody(&cardTaskID))), now)
	equal(t, err, nil)
	equal(t, len(res.Retire), 0)
}

// An asked card is a pending card of its task: cancelling the task expires
// it, and its notice goes.
func TestAskedCardExpiresWithItsTask(t *testing.T) {
	s, d := cardState(t), cardDisk{}
	askPost(t, s, d, 60, &cardTaskID)
	m60 := id(60)
	ad := askDisk{cardDisk: d, cuts: new([]int64), queued: []store.Item{{ID: 7, AI: aiID, Why: "notice", Msg: &m60}}}
	cancel := proto.TaskCommand{
		HomeCommand: proto.HomeCommand{Type: "task", Nonce: proto.ID(id(70)), Timestamp: clock, Group: proto.ID(groupID), As: proto.ID(aiID)},
		Op:          "cancel", ID: proto.ID(cardTaskID),
	}
	res, err := home.Commands.Apply(s, ad, receipts{}, briefSign(laptop, cancel), now)
	equal(t, err, nil)
	equal(t, res.Answer, store.Outcome{OK: true})
	var statuses []string
	for _, row := range res.Rows {
		if msg, ok := row.Value().(proto.MsgRow); ok && msg.ID == m60 {
			statuses = append(statuses, msg.State.Status)
		}
	}
	equal(t, statuses, []string{"expired"})
	equal(t, res.Retire, []int64{7})
}
