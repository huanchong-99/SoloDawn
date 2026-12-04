//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["home_secretary"] = func(sc *godog.ScenarioContext, _ fixtures) { homeSecSteps(sc, homeBoard(sc)) }
}

func homeSecSteps(sc *godog.ScenarioContext, w *homeBoardWorld) {
	sc.Step(`^"([^"]*)" asks the decision (D\d+) on task (\d+) for "([^"]*)"$`, func(who, label string, n int, to string) error {
		return homeSecAsk(w, who, label, n, to)
	})
	sc.Step(`^"([^"]*)" has asked the decision (D\d+) on task (\d+) for "([^"]*)"$`, func(who, label string, n int, to string) error {
		if err := homeSecAsk(w, who, label, n, to); err != nil {
			return err
		}
		_, err := w.items()
		return err
	})
	sc.Step(`^"([^"]*)" (pauses|resumes) the group$`, func(who, op string) error {
		return w.send(who, proto.GroupCommand{HomeCommand: w.header("group", who), Op: op[:len(op)-1]})
	})
	sc.Step(`^"([^"]*)" settles (D\d+) with option "([^"]*)" saying "([^"]*)"$`, func(who, label, arg, text string) error {
		return w.send(who, proto.Act{HomeCommand: w.header("act", who), Msg: proto.ID(w.id(label)), Action: "settle", Arg: arg, Text: text})
	})
	sc.Step(`^"([^"]*)" refers (D\d+) saying "([^"]*)"$`, func(who, label, text string) error {
		return w.send(who, proto.Act{HomeCommand: w.header("act", who), Msg: proto.ID(w.id(label)), Action: "refer", Text: text})
	})
	sc.Step(`^"([^"]*)" chooses option "([^"]*)" on (D\d+)$`, func(who, arg, label string) error {
		return w.send(who, proto.Act{HomeCommand: w.header("act", who), Msg: proto.ID(w.id(label)), Action: "choose", Arg: arg})
	})
	sc.Step(`^the secretary now belongs to "([^"]*)"$`, func(owner string) error {
		var sec proto.AIMemberRow
		if err := w.row("member", w.id("secretary"), &sec); err != nil {
			return err
		}
		sec.User = w.keys[owner].ID()
		return w.seed(home.RowOf(sec))
	})
	sc.Step(`^(D\d+) is "([^"]*)"$`, func(label, status string) error {
		_, err := homeSecCard(w, label, status)
		return err
	})
	sc.Step(`^(D\d+) is "([^"]*)" and task (\d+) waits for "([^"]*)"$`, func(label, status string, n int, wait string) error {
		return homeSecWaits(w, label, status, n, wait)
	})
	sc.Step(`^(D\d+) is decided "([^"]*)" by "([^"]*)" with the opinion "([^"]*)" settled$`, func(label, choice, by, opinion string) error {
		return homeSecDecided(w, label, choice, by, proto.DecisionBody{Opinion: opinion, Settled: true})
	})
	sc.Step(`^(D\d+) is decided "([^"]*)" by "([^"]*)" with no opinion$`, func(label, choice, by string) error {
		return homeSecDecided(w, label, choice, by, proto.DecisionBody{})
	})
	sc.Step(`^(D\d+) has the opinion "([^"]*)" and recommends "([^"]*)"$`, func(label, opinion, rec string) error {
		body, err := homeSecBody(w, label)
		if err == nil && (body.Opinion != opinion || *body.Recommended != rec || body.Settled) {
			err = fmt.Errorf("%s has the body %+v", label, body)
		}
		return err
	})
	sc.Step(`^the secretary adds task (\d+) to (REQ-\d+) for "([^"]*)" with model "([^"]*)", check "([^"]*)" and why "([^"]*)"$`,
		func(n int, req, assignee, model, check, why string) error {
			return homeSecAdd(w, n, req, assignee, model, check, why)
		})
	sc.Step(`^task (\d+) has model "([^"]*)" and check "([^"]*)"$`, func(n int, model, check string) error {
		task, err := w.task(n)
		if err == nil && (task.Model != model || task.Check != check || task.Effort != "") {
			err = fmt.Errorf("task %d has model %q, effort %q and check %q", n, task.Model, task.Effort, task.Check)
		}
		return err
	})
	sc.Step(`^the report of task (\d+) follows its task message, with model "([^"]*)" and why "([^"]*)"$`, func(n int, model, why string) error {
		return homeSecReport(w, n, model, why)
	})
}

// homeSecAsk posts a decision of who on task n, with the options A and B
// and the recommendation A, for one person.
func homeSecAsk(w *homeBoardWorld, who, label string, n int, to string) error {
	task := w.id(fmt.Sprintf("task %d", n))
	h := w.header("post", who)
	w.ids[label] = string(h.Nonce)
	rec, thread := "A", proto.ID(task)
	return w.send(who, proto.Post[proto.DecisionBody]{
		HomeCommand: h, Kind: "decision", Thread: &thread, Main: true, Text: "Where should the path appear?", Mentions: []proto.ID{},
		Body: proto.DecisionBody{
			Task: &task, Question: "Where should the path appear?", Recommended: &rec, To: []string{w.keys[to].ID()},
			Options: []proto.DecisionOption{{ID: "A", Label: "Header", Effect: "Always visible."}, {ID: "B", Label: "Badge", Effect: "Quiet."}},
		},
	})
}

func homeSecCard(w *homeBoardWorld, label, status string) (proto.MsgRow, error) {
	card, err := w.msg(w.id(label))
	if err == nil && (card.State == nil || card.State.Status != status) {
		err = fmt.Errorf("%s has the state %+v; want %q", label, card.State, status)
	}
	return card, err
}

func homeSecBody(w *homeBoardWorld, label string) (body proto.DecisionBody, err error) {
	card, err := w.msg(w.id(label))
	if err != nil {
		return body, err
	}
	return body, json.Unmarshal(card.Body, &body)
}

func homeSecWaits(w *homeBoardWorld, label, status string, n int, wait string) error {
	if _, err := homeSecCard(w, label, status); err != nil {
		return err
	}
	task, err := w.task(n)
	if err != nil {
		return err
	}
	got := "nothing"
	if task.Wait != nil {
		got = task.Wait.Kind
	}
	if got != wait || (task.Wait != nil && task.Wait.Msg != w.id(label)) {
		return fmt.Errorf("task %d waits with %+v; want %q on %s", n, task.Wait, wait, label)
	}
	return nil
}

// homeSecDecided checks a decided card, its choice and who decided it, and
// what the home added to its body.
func homeSecDecided(w *homeBoardWorld, label, choice, by string, added proto.DecisionBody) error {
	card, err := homeSecCard(w, label, "decided")
	if err != nil {
		return err
	}
	body, err := homeSecBody(w, label)
	if err != nil {
		return err
	}
	if *card.State.Choice != choice || *card.State.By != w.id(by) || body.Opinion != added.Opinion || body.Settled != added.Settled {
		return fmt.Errorf("%s is decided %q by %s with the body %+v", label, *card.State.Choice, w.name(*card.State.By), body)
	}
	return nil
}

func homeSecAdd(w *homeBoardWorld, n int, req, assignee, model, check, why string) error {
	h := w.header("task", "secretary")
	return w.send("secretary", proto.TaskAdd{
		TaskCommand: proto.TaskCommand{HomeCommand: h, Op: "add", ID: proto.ID(w.id(fmt.Sprintf("task %d", n)))},
		Req:         proto.ID(w.id(req)), Title: "Docs: the path event", Plan: "Describe the path event.",
		Assignee: proto.ID(w.id(assignee)), Reviewer: proto.ID(w.id("ai-one")), After: []proto.ID{},
		Model: model, Check: check, Why: why,
	})
}

// homeSecReport checks that the store holds the report of the added task
// in the main line, with the sequence number after its task message's: one
// transaction wrote both.
func homeSecReport(w *homeBoardWorld, n int, model, why string) error {
	task := w.id(fmt.Sprintf("task %d", n))
	msg, err := w.msg(task)
	if err != nil {
		return err
	}
	var rows []json.RawMessage
	_, read, err := w.read("Alex", 0, false)
	if err != nil {
		return err
	}
	rows = read.rows
	for _, raw := range rows {
		var report proto.MsgRow
		var body proto.AddedSummaryBody
		if json.Unmarshal(raw, &report) != nil || report.Kind != "summary" || json.Unmarshal(report.Body, &body) != nil || body.Added != task {
			continue
		}
		want := proto.AddedSummaryBody{Added: task, Model: model, Why: why}
		if body != want || report.Seq != msg.Seq+1 || !report.Main || report.By != "system" || report.Thread != nil || report.Env != nil {
			return fmt.Errorf("the report is %s; the task message has seq %d", raw, msg.Seq)
		}
		return nil
	}
	return fmt.Errorf("Alex read no report of task %d", n)
}
