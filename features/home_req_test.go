//go:build acceptance

package features

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The steps of home_req.feature: tasks in a requirement, on the home of the
// board fixture (home_board_steps_test.go). A task is "T-<num>" in these
// steps, and the fixture's own steps set a scene with "task <num>": the
// steps of home_task_test.go say "task <num> is ..." of another home.

func init() {
	stepSets["home_req"] = func(sc *godog.ScenarioContext, _ fixtures) {
		homeTaddSteps(sc, &homeTaddWorld{homeBoardWorld: homeBoard(sc)})
	}
}

// homeTaddWorld is the board home for task-in-requirement scenarios.
type homeTaddWorld struct {
	*homeBoardWorld
}

func homeTaddSteps(sc *godog.ScenarioContext, w *homeTaddWorld) {
	sc.Step(`^Bob has the working AI "([^"]*)"$`, w.bobsAI)
	sc.Step(`^the group has the shared repository "([^"]*)"$`, func(repo string) error {
		var group proto.GroupRow
		if err := w.row("group", w.group, &group); err != nil {
			return err
		}
		group.Repo = repo
		return w.seed(home.RowOf(group))
	})
	sc.Step(`^the secretary adds T-(\d+) "([^"]*)" to (REQ-\d+) for "([^"]*)"(?: after T-(\d+))?(?: with model "([^"]*)")?$`, w.add)
	sc.Step(`^in the board home the CLI of "([^"]*)" lists "([^"]*)"$`, func(name, listed string) error {
		var ai proto.AIMemberRow
		if err := w.row("member", w.id(name), &ai); err != nil {
			return err
		}
		ai.Offers = homeOffers(listed)
		return w.seed(home.RowOf(ai))
	})
	sc.Step(`^the board home says '(.*)'$`, func(part string) error {
		if !strings.Contains(w.said, part) {
			return fmt.Errorf("the board home said %q", w.said)
		}
		return nil
	})
	sc.Step(`^"([^"]*)" submits T-(\d+)(?: on branch "([^"]*)" at commit "([^"]*)")?$`, w.submit)
	sc.Step(`^T-(\d+) is "([^"]*)"(?: with wait "([^"]*)")?$`, func(n int, state, wait string) error {
		t, err := w.task(n)
		if err != nil {
			return err
		}
		kind := ""
		if t.Wait != nil {
			kind = t.Wait.Kind
		}
		if t.State != state || kind != wait {
			return fmt.Errorf("T-%d is %q with wait %q", n, t.State, kind)
		}
		return nil
	})
	sc.Step(`^T-(\d+) was added to (REQ-\d+) under its brief with the plan "([^"]*)"$`, func(n int, req, plan string) error {
		t, err := w.task(n)
		if err != nil {
			return err
		}
		got := []string{t.Origin, t.Req, t.Brief, t.Plan}
		if want := []string{"added", w.id(req), w.id("brief " + req), plan}; fmt.Sprint(got) != fmt.Sprint(want) {
			return fmt.Errorf("T-%d has origin, req, brief and plan %q; want %q", n, got, want)
		}
		return nil
	})
	sc.Step(`^T-(\d+) has branch "([^"]*)" and commit "([^"]*)"$`, w.where)
	sc.Step(`^T-(\d+) has neither branch nor commit$`, func(n int) error { return w.where(n, "", "") })
	sc.Step(`^Bob is asked to confirm the role of "([^"]*)" in T-(\d+)$`, w.bobAsked)
}

func (w *homeTaddWorld) taskID(n int) proto.ID { return proto.ID(w.id("task " + strconv.Itoa(n))) }

// bobsAI seeds a working AI of Bob in a folder of its own on the laptop.
func (w *homeTaddWorld) bobsAI(name string) error {
	ms := w.clock.Load()
	return w.seed(home.RowOf(proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: w.id(name)}, Group: w.group, Kind: "ai",
			User: w.keys["Bob"].ID(), Name: name, LastSeen: ms},
		CLI: "claude", Host: w.keys["laptop"].ID(), HostName: "laptop", Workspace: "/work/" + name,
		Account: "personal", Allow: []string{}, Approvers: []string{w.keys["Bob"].ID()}, State: "waiting", Since: ms, Path: "direct",
		Profile: proto.Profile{Tier: "standard"},
	}))
}

// add is task add by the secretary. An answer that is ok must number the
// task as the step names it.
func (w *homeTaddWorld) add(n int, title, req, assignee, after, model string) error {
	p := proto.TaskAdd{
		TaskCommand: proto.TaskCommand{HomeCommand: w.header("task", "secretary"), Op: "add", ID: w.taskID(n)},
		Req:         proto.ID(w.id(req)), Title: title, Plan: "Plan: " + title,
		Assignee: proto.ID(w.id(assignee)), After: []proto.ID{}, Model: model,
	}
	if after != "" {
		p.After = []proto.ID{proto.ID(w.id("task " + after))}
	}
	if err := w.send("secretary", p); err != nil {
		return err
	}
	if w.code == "" && w.num != n {
		return fmt.Errorf("the home numbered the task T-%d; the step names it T-%d", w.num, n)
	}
	return nil
}

// submit is the report of an AI in the thread of a task, with the branch
// and the commit of its work when the step gives them.
func (w *homeTaddWorld) submit(ai string, n int, branch, commit string) error {
	h, thread := w.header("post", ai), w.taskID(n)
	p := proto.Post[proto.ReportBody]{
		HomeCommand: h, Kind: "report", Thread: &thread, Text: "Done.", Mentions: []proto.ID{},
		Body: proto.ReportBody{Branch: branch, Commit: commit},
	}
	return w.send(ai, p)
}

func (w *homeTaddWorld) where(n int, branch, commit string) error {
	t, err := w.task(n)
	if err == nil && (t.Branch != branch || t.Commit != commit) {
		err = fmt.Errorf("T-%d has branch %q and commit %q", n, t.Branch, t.Commit)
	}
	return err
}

// bobAsked checks that a role of Bob's AI in a task waits for Bob: the
// task's wait is a pending confirm card for him, whose request is the brief
// of the task.
func (w *homeTaddWorld) bobAsked(ai string, n int) error {
	t, err := w.task(n)
	if err != nil {
		return err
	}
	if t.Wait == nil || t.Wait.Kind != "confirm" {
		return fmt.Errorf("T-%d is %q with the wait %+v", n, t.State, t.Wait)
	}
	card, err := w.msg(t.Wait.Msg)
	if err != nil {
		return err
	}
	want, err := marshalNoEscape(proto.ConfirmBody{What: "direct", AI: w.id(ai), To: []string{w.keys["Bob"].ID()}})
	if err != nil {
		return err
	}
	got := []any{string(card.Body), card.Re, card.State}
	return homeTaddSame(fmt.Sprintf("the card T-%d waits for", n), got, []any{string(want), &t.Brief, &proto.CardState{Status: "pending"}})
}

// homeTaddSame is an error unless got and want are the same as JSON.
func homeTaddSame(what string, got, want any) error {
	g, err := marshalNoEscape(got)
	if err != nil {
		return err
	}
	w, err := marshalNoEscape(want)
	if err != nil {
		return err
	}
	if string(g) != string(w) {
		return fmt.Errorf("%s is %s; want %s", what, g, w)
	}
	return nil
}
