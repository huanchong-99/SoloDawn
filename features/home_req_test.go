//go:build acceptance

package features

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The steps of home_req.feature: tasks in a requirement, on the home of the
// board fixture (home_board_steps_test.go). A task is "T-<num>" in these
// steps, and the fixture's own steps set a scene with "task <num>": the
// steps of home_task_test.go say "task <num> is ..." of another home.

func init() {
	stepSets["home_req"] = func(sc *godog.ScenarioContext, _ fixtures) {
		homeTaddSteps(sc, &homeTaddWorld{homeBoardWorld: homeBoard(sc), reports: map[int]string{}, reviews: map[int]string{}})
	}
}

// homeTaddWorld is the board home with what a scenario of tasks remembers:
// the newest report and the newest review of each task, by its number.
type homeTaddWorld struct {
	*homeBoardWorld
	reports map[int]string
	reviews map[int]string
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
	sc.Step(`^task (\d+) of General waits for the folder of "([^"]*)"$`, func(n int, ai string) error {
		return w.putTask(n, "", ai, "", "queued", func(t *proto.TaskRow) {
			t.Origin, t.Wait = "direct", &proto.TaskWait{Kind: "busy", Since: w.clock.Load()}
		})
	})
	sc.Step(`^(REQ-\d+) "([^"]*)" has the done task (\d+) of "([^"]*)" reviewed by "([^"]*)"$`,
		func(req, title string, n int, assignee, reviewer string) error {
			num, _ := strconv.Atoi(req[len("REQ-"):]) // the pattern gives digits
			if err := w.putReq(num, title, "ready", nil); err != nil {
				return err
			}
			return w.putTask(n, req, assignee, reviewer, "done", nil)
		})
	sc.Step(`^the secretary adds T-(\d+) "([^"]*)" to (REQ-\d+) for "([^"]*)" reviewed by "([^"]*)"(?: after T-(\d+))?( as the acceptance task)?(?: fixing T-(\d+))?$`, w.add)
	sc.Step(`^"([^"]*)" submits T-(\d+)(?: on branch "([^"]*)" at commit "([^"]*)")?$`, w.submit)
	sc.Step(`^"([^"]*)" reviews T-(\d+) with score (\d+)(?:, faulting T-(\d+))?$`, w.review)
	sc.Step(`^the secretary cancels T-(\d+)$`, func(n int) error { return w.command("secretary", "cancel", n) })
	sc.Step(`^(the secretary|Alex) resumes T-(\d+)$`, func(who string, n int) error {
		if who != "Alex" {
			who = "secretary"
		}
		return w.command(who, "resume", n)
	})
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
	sc.Step(`^T-(\d+) stores no depends$`, func(n int) error {
		t, err := w.task(n)
		if err == nil && (!bool(t.Accept) || len(t.Depends) != 0) {
			err = fmt.Errorf("T-%d has accept %t and depends %v", n, t.Accept, t.Depends)
		}
		return err
	})
	sc.Step(`^T-(\d+) takes the place of T-(\d+) as the acceptance task$`, w.replaced)
	sc.Step(`^T-(\d+) has branch "([^"]*)" and commit "([^"]*)"$`, w.where)
	sc.Step(`^T-(\d+) has neither branch nor commit$`, func(n int) error { return w.where(n, "", "") })
	sc.Step(`^T-(\d+) keeps the review score (\d+)$`, func(n, score int) error {
		t, err := w.task(n)
		if err != nil {
			return err
		}
		if t.Review == nil || t.Review.OK || t.Review.Score != score {
			return fmt.Errorf("T-%d has the review %+v", n, t.Review)
		}
		return nil
	})
	sc.Step(`^T-(\d+) stopped for "([^"]*)"$`, w.stopped)
	sc.Step(`^the "([^"]*)" item of "([^"]*)" for T-(\d+) names the review of T-(\d+)$`, w.itemNamesReview)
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
func (w *homeTaddWorld) add(n int, title, req, assignee, reviewer, after, accept, fixes string) error {
	p := proto.TaskAdd{
		TaskCommand: proto.TaskCommand{HomeCommand: w.header("task", "secretary"), Op: "add", ID: w.taskID(n)},
		Req:         proto.ID(w.id(req)), Title: title, Plan: "Plan: " + title,
		Assignee: proto.ID(w.id(assignee)), Reviewer: proto.ID(w.id(reviewer)), After: []proto.ID{}, Accept: accept != "",
	}
	if after != "" {
		p.After = []proto.ID{proto.ID(w.id("task " + after))}
	}
	if fixes != "" {
		p.Fixes = proto.ID(w.id("task " + fixes))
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
	if err := w.send(ai, p); err != nil {
		return err
	}
	if w.code == "" {
		w.reports[n] = string(h.Nonce)
	}
	return nil
}

// review is the review by an AI of the newest report of a task. A remark
// faults the part of another task when the step names one.
func (w *homeTaddWorld) review(ai string, n, score int, faulted string) error {
	h, thread := w.header("post", ai), w.taskID(n)
	items := []proto.ReviewItem{}
	if faulted != "" {
		items = append(items, proto.ReviewItem{Text: "This part does not do what the criteria ask.", Task: w.id("task " + faulted)})
	}
	p := proto.Post[proto.ReviewSigned]{
		HomeCommand: h, Kind: "review", Thread: &thread, Mentions: []proto.ID{},
		Body: proto.ReviewSigned{Task: thread, Report: proto.ID(w.reports[n]), Score: score, Items: items},
	}
	if err := w.send(ai, p); err != nil {
		return err
	}
	if w.code == "" {
		w.reviews[n] = string(h.Nonce)
	}
	return nil
}

// command is a task command that names its task and nothing else.
func (w *homeTaddWorld) command(who, op string, n int) error {
	return w.send(who, proto.TaskCommand{HomeCommand: w.header("task", who), Op: op, ID: w.taskID(n)})
}

// replaced finds the acceptance task that the latest command put in the
// place of an earlier one: its id follows from the command's nonce, and it
// has the number, and the title, plan and roles of the one it replaces. The
// steps name it T-<num> from then on.
func (w *homeTaddWorld) replaced(n, old int) error {
	sum := sha256.Sum256([]byte("SoloDawn acceptance again " + string(exampleID("board nonce "+strconv.Itoa(w.nonce)))))
	w.ids["task "+strconv.Itoa(n)] = base64.RawURLEncoding.EncodeToString(sum[:16])
	again, err := w.task(n)
	if err != nil {
		return err
	}
	was, err := w.task(old)
	if err != nil {
		return err
	}
	got := []any{again.Num, bool(again.Accept), again.Title, again.Plan, again.Assignee, again.Reviewer, again.Req}
	if want := []any{n, true, was.Title, was.Plan, was.Assignee, was.Reviewer, was.Req}; fmt.Sprint(got) != fmt.Sprint(want) {
		return fmt.Errorf("T-%d has num, accept, title, plan, roles and req %v; want %v", n, got, want)
	}
	return nil
}

func (w *homeTaddWorld) where(n int, branch, commit string) error {
	t, err := w.task(n)
	if err == nil && (t.Branch != branch || t.Commit != commit) {
		err = fmt.Errorf("T-%d has branch %q and commit %q", n, t.Branch, t.Commit)
	}
	return err
}

// stopped checks the system message that the newest review of a task wrote
// when it stopped the task: its id follows from the review's.
func (w *homeTaddWorld) stopped(n int, reason string) error {
	sum := sha256.Sum256([]byte("SoloDawn task_failed " + w.reviews[n]))
	msg, err := w.msg(base64.RawURLEncoding.EncodeToString(sum[:16]))
	if err != nil {
		return err
	}
	var body proto.TaskFailedBody
	if err := json.Unmarshal(msg.Body, &body); err != nil {
		return err
	}
	if body.Code != "task_failed" || body.Task != string(w.taskID(n)) || body.Reason != reason {
		return fmt.Errorf("the thread of T-%d holds the system message %s", n, msg.Body)
	}
	return nil
}

// queuedItems are the inbox items that no host has acknowledged, oldest
// first. Unlike the fixture's items it leaves every item for the next step.
func (w *homeTaddWorld) queuedItems() ([]proto.Item, error) {
	if err := w.settle(); err != nil {
		return nil, err
	}
	var queued []store.Item
	err := w.db.Write(func(tx *store.Tx) (err error) {
		queued, err = tx.Queued(w.group)
		return err
	})
	items := make([]proto.Item, len(queued))
	for i, q := range queued {
		err = errors.Join(err, json.Unmarshal(q.Env, &items[i]))
	}
	return items, err
}

// itemNamesReview checks a queued item of an AI about a task: its msg is
// the newest review of the other task.
func (w *homeTaddWorld) itemNamesReview(why, ai string, n, reviewed int) error {
	items, err := w.queuedItems()
	if err != nil {
		return err
	}
	want := proto.Item{AI: proto.ID(w.id(ai)), Why: why, Task: w.taskID(n), Msg: proto.ID(w.reviews[reviewed])}
	for _, it := range items {
		if it.AI == want.AI && it.Why == want.Why && it.Task == want.Task {
			want.Item, want.Code, want.Req = it.Item, it.Code, it.Req
			return homeTaddSame(fmt.Sprintf("the %s item of %s for T-%d", why, ai, n), it, want)
		}
	}
	return fmt.Errorf("the home has queued no %s item of %s for T-%d", why, ai, n)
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
