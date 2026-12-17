package home_test

import (
	"fmt"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The models of the assignee in these tests.
var offersCodex = []proto.ModelOffer{
	{Model: "gpt-5.4", Name: "GPT-5.4", Efforts: []string{"low", "medium"}},
	{Model: "gpt-5.4-mini", Name: "GPT-5.4 mini", Efforts: []string{}},
}

// offersLong is a list of n models of which none is called "opus".
func offersLong(n int) []proto.ModelOffer {
	list := make([]proto.ModelOffer, n)
	for i := range list {
		list[i] = proto.ModelOffer{Model: fmt.Sprintf("model-%02d", i), Efforts: []string{"low"}}
	}
	return list
}

// offersState gives an AI a name, a model of its own and what its CLI lists.
func offersState(s *home.State, ai, own string, offers []proto.ModelOffer) {
	row := s.AIs[ai]
	row.Name, row.Model, row.Offers = "Codex", own, offers
	s.AIs[ai] = row
}

// step-3/profiles.md section 9: what the secretary chooses for an added task
// is on the list of the assignee's CLI, word for word, or holds an id of it.
func TestOffersOfATaskAdd(t *testing.T) {
	claude := []proto.ModelOffer{{Model: "default", Efforts: []string{"low"}}, {Model: "opus", Efforts: []string{"low"}}}
	for name, tc := range map[string]struct {
		offers        []proto.ModelOffer
		own           string
		model, effort string
		msg           string
	}{
		"a model that is not listed": {
			offers: offersCodex, model: "opus", effort: "low",
			msg: `"Codex" does not offer the model "opus". It offers ["gpt-5.4" "gpt-5.4-mini"]: take one of these, or leave model out for the AI's default`,
		},
		"a model in other letters": {
			offers: offersCodex, model: "GPT-5.4",
			msg: `"Codex" does not offer the model "GPT-5.4". It offers ["gpt-5.4" "gpt-5.4-mini"]: take one of these, or leave model out for the AI's default`,
		},
		"a part of a listed model": {
			offers: offersCodex[:1], model: "gpt-5",
			msg: `"Codex" does not offer the model "gpt-5". It offers ["gpt-5.4"]: take one of these, or leave model out for the AI's default`,
		},
		"an effort the model does not take": {
			offers: offersCodex, model: "gpt-5.4", effort: "high",
			msg: `"Codex" does not offer the effort "high" for the model "gpt-5.4". It offers ["low" "medium"]: take one of these, or leave effort out for the AI's default`,
		},
		"an effort for a model without any": {
			offers: offersCodex, model: "gpt-5.4-mini", effort: "low",
			msg: `"Codex" does not offer the effort "low" for the model "gpt-5.4-mini". It offers []: take one of these, or leave effort out for the AI's default`,
		},
		"an effort the AI's own model does not take": {
			offers: offersCodex, own: "gpt-5.4", effort: "high",
			msg: `"Codex" does not offer the effort "high" for the model "gpt-5.4". It offers ["low" "medium"]: take one of these, or leave effort out for the AI's default`,
		},
		"an effort the CLI's default does not take": {
			offers: claude, effort: "high",
			msg: `"Codex" does not offer the effort "high" for the model "default". It offers ["low"]: take one of these, or leave effort out for the AI's default`,
		},

		"nothing chosen":                         {offers: offersCodex},
		"a listed model":                         {offers: offersCodex, model: "gpt-5.4-mini"},
		"a listed model and effort":              {offers: offersCodex, own: "gpt-5.4-mini", model: "gpt-5.4", effort: "medium"},
		"a full name that holds a listed id":     {offers: claude, model: "claude-opus-5-5", effort: "ultra"},
		"an effort while the own model is unset": {offers: offersCodex, effort: "ultra"},
		"a list that is not known":               {model: "opus", effort: "ultra"},
		"a full list, which may be cut":          {offers: offersLong(24), model: "opus", effort: "ultra"},
	} {
		t.Run(name, func(t *testing.T) {
			s, d := taddState(t)
			offersState(s, tskC, tc.own, tc.offers)
			res := taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) { p.Model, p.Effort = tc.model, tc.effort }))
			if tc.msg == "" {
				equal(t, res.Answer, store.Outcome{OK: true, Num: 5})
				return
			}
			briefRefused(t, res, "conflict")
			equal(t, res.Msg, tc.msg)
		})
	}

	t.Run("a list below its bound is whole", func(t *testing.T) {
		s, d := taddState(t)
		offersState(s, tskC, "", offersLong(23))
		briefRefused(t, taddSend(t, s, d, laptop, taddCmd(130, func(p *proto.TaskAdd) { p.Model = "opus" })), "conflict")
	})
}

// The same holds for each task of a brief when it is posted, and not for what
// a person chooses at the confirm (commands.md 1.4).
func TestOffersOfABrief(t *testing.T) {
	s := briefState(t)
	offersState(s, briefB, "", offersCodex)
	body := briefBody()
	body.Tasks[0].Model, body.Tasks[1].Model = "opus", "opus"
	res := briefApply(t, s, disk{}, receipts{}, laptop, briefSign(laptop, briefPost(40, body)))
	briefRefused(t, res, "conflict")
	equal(t, res.Msg, `task 1 of the brief: "Codex" does not offer the model "opus". It offers ["gpt-5.4" "gpt-5.4-mini"]: take one of these, or leave model out for the AI's default`)

	body.Tasks[1].Model = "gpt-5.4"
	card, d := briefPosted(t, s, body)
	arg := `,"arg":"[{\"model\":\"\",\"effort\":\"\"},{\"model\":\"opus\",\"effort\":\"\"}]"`
	res = briefApply(t, s, d, receipts{}, browser, briefAct(browser, 50, "confirm", card.ID, arg))
	equal(t, res.Answer, store.Outcome{OK: true})
	equal(t, res.Rows[3].Value().(proto.TaskRow).Model, "opus")
}

// Row 11 of the task machine: a task that gets another assignee keeps of its
// model and effort what the new one offers. tskA has the task, tskC gets it.
func TestOffersOfAHandOver(t *testing.T) {
	claude := []proto.ModelOffer{{Model: "default", Efforts: []string{"low"}}, {Model: "opus", Efforts: []string{"low"}}}
	type choice struct{ model, effort string }
	for name, tc := range map[string]struct {
		same   bool // both AIs run one CLI
		offers []proto.ModelOffer
		own    string
		has    choice
		keeps  choice
	}{
		"another CLI without the model: the effort goes with its model": {
			offers: offersCodex, own: "gpt-5.4", has: choice{"opus", "low"},
		},
		"another CLI that lists both": {
			offers: offersCodex, has: choice{"gpt-5.4", "low"}, keeps: choice{"gpt-5.4", "low"},
		},
		"another CLI that lists the model without the effort": {
			offers: offersCodex, has: choice{"gpt-5.4", "high"}, keeps: choice{"gpt-5.4", ""},
		},
		"another CLI that lists only an id within the model": {
			offers: claude, has: choice{"anthropic/claude-opus-5-5", "low"},
		},
		"another CLI whose list is not known": {has: choice{"opus", "low"}},
		"another CLI whose list is cut":       {offers: offersLong(24), has: choice{"opus", "low"}},

		"an effort alone that the own model takes": {
			offers: offersCodex, own: "gpt-5.4", has: choice{"", "low"}, keeps: choice{"", "low"},
		},
		"an effort alone that the own model does not take": {
			offers: offersCodex, own: "gpt-5.4", has: choice{"", "high"},
		},
		"an effort alone for a default that another CLI does not list": {
			offers: offersCodex, has: choice{"", "low"},
		},

		"the same CLI that lists both": {
			same: true, offers: claude, has: choice{"opus", "low"}, keeps: choice{"opus", "low"},
		},
		"the same CLI without the model": {same: true, offers: claude[:1], has: choice{"opus", "low"}},
		"the same CLI that lists an id within the model": {
			same: true, offers: claude, has: choice{"claude-opus-5-5", "high"}, keeps: choice{"claude-opus-5-5", "high"},
		},
		"the same CLI whose list is not known": {
			same: true, has: choice{"opus", "low"}, keeps: choice{"opus", "low"},
		},
		"the same CLI whose list is cut": {
			same: true, offers: offersLong(24), has: choice{"opus", "low"}, keeps: choice{"opus", "low"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := tskState(t)
			offersState(s, tskC, tc.own, tc.offers)
			if !tc.same {
				from := s.AIs[tskA]
				from.CLI = "another"
				s.AIs[tskA] = from
			}
			task := tskActive(id(77), 7)
			task.Model, task.Effort = tc.has.model, tc.has.effort
			s.Tasks[task.ID] = task
			res := tskSend(t, s, tskDisk{}, receipts{}, laptop, tskAssignCmd(7, aiID, task.ID, tskC))
			equal(t, res.Answer, store.Outcome{OK: true})
			want, record := tskHandedOver(task, 11, 7, aiID, tskC)
			want.Model, want.Effort = tc.keeps.model, tc.keeps.effort
			equal(t, briefRows(res), []any{want, record})
		})
	}

	t.Run("assigned to the AI that has it, the task keeps what a person chose", func(t *testing.T) {
		s := tskState(t)
		offersState(s, tskA, "", offersCodex)
		task := tskActive(id(77), 7)
		task.State, task.Model, task.Effort = "failed", "opus", "high"
		s.Tasks[task.ID] = task
		res := tskSend(t, s, tskDisk{}, receipts{}, browser, tskAssignCmd(7, "", task.ID, tskA))
		want := task
		want.Seq, want.State = 11, "active"
		equal(t, briefRows(res), []any{want})
	})
}
