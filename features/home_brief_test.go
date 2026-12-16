//go:build acceptance

package features

import (
	"cmp"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["home_brief"] = func(sc *godog.ScenarioContext, _ fixtures) {
		homeBriefSteps(sc)
		homeBriefReqSteps(sc, &homeBriefReqWorld{homeBoardWorld: homeBoard(sc), briefs: map[string]proto.ID{}, acts: map[string]proto.ID{}})
	}
}

// homeBriefWorld is a group home driven through the command table of the
// node, home.Commands, which holds the functions of the brief. What lives on
// disk is a fake: the messages the commands wrote, and the receipts.
type homeBriefWorld struct {
	now      time.Time
	state    *home.State
	disk     homeBriefDisk
	receipts homeBriefReceipts
	members  map[string]string       // member ids by the names of the scenarios
	keys     map[string]identity.Key // by who owns the device
	brief    string                  // the id of the brief the scenario is about
	sent     proto.Envelope          // the last command sent
	answers  []home.Result
	items    []home.Item // every item queued, in order
	nonce    int
}

// homeBriefDisk is a home.Disk over the messages in memory.
type homeBriefDisk map[string]proto.MsgRow

func (d homeBriefDisk) Msg(id string) (proto.MsgRow, bool)        { m, ok := d[id]; return m, ok }
func (d homeBriefDisk) Note(string) (proto.NoteRow, bool)         { return proto.NoteRow{}, false }
func (d homeBriefDisk) TypedNotes(string) []proto.NoteRow         { return nil }
func (d homeBriefDisk) Thread(*string, int64, int) []proto.MsgRow { return nil }
func (d homeBriefDisk) Pending() []proto.MsgRow                   { return nil }
func (d homeBriefDisk) Asked(int64) []proto.MsgRow                { return nil }
func (d homeBriefDisk) Queued() []store.Item                      { return nil }
func (d homeBriefDisk) OtherMember(string) bool                   { return false }
func (d homeBriefDisk) DeviceLog(string) []proto.Envelope         { return nil }

// homeBriefReceipts is a home.Receipts in memory.
type homeBriefReceipts map[string]store.Outcome

func (r homeBriefReceipts) Receipt(signer, nonce string) (store.Outcome, error) {
	held, ok := r[signer+" "+nonce]
	if !ok {
		return store.Outcome{}, sql.ErrNoRows
	}
	return held, nil
}

func (r homeBriefReceipts) PutReceipt(signer, nonce string, _ int64, result store.Outcome) error {
	r[signer+" "+nonce] = result
	return nil
}

func homeBriefSteps(sc *godog.ScenarioContext) {
	w := &homeBriefWorld{now: time.UnixMilli(1763600000000)}
	sc.Step(`^a group home with a secretary and three working AIs$`, w.start)
	sc.Step(`^a group home with only a secretary and no working AI$`, func() error {
		if err := w.start(); err != nil {
			return err
		}
		delete(w.state.AIs, w.members["ai-one"])
		delete(w.state.AIs, w.members["ai-two"])
		delete(w.state.AIs, w.members["ai-three"])
		return nil
	})
	sc.Step(`^the secretary posts a brief assigning "([^"]*)"$`, func(assignee string) error {
		a := w.members[assignee]
		if a == "" {
			a = assignee
		}
		return w.post(nil, []proto.BriefTask{{Title: "Report path changes", Assignee: a, Depends: []int{}}})
	})
	sc.Step(`^the home answers "([^"]*)" with "([^"]*)"$`, func(code, needle string) error {
		if err := w.answered(1, code); err != nil {
			return err
		}
		last := w.answers[len(w.answers)-1]
		if !strings.Contains(last.Msg, needle) {
			return fmt.Errorf("answer message %q missing %q", last.Msg, needle)
		}
		return nil
	})
	sc.Step(`^the CLI of "([^"]*)" lists "([^"]*)"$`, func(name, listed string) error {
		ai := w.state.AIs[w.members[name]]
		ai.Offers = homeOffers(listed)
		w.state.AIs[ai.ID] = ai
		return nil
	})
	sc.Step(`^the refusal says '(.*)'$`, func(part string) error {
		if msg := w.answers[len(w.answers)-1].Msg; !strings.Contains(msg, part) {
			return fmt.Errorf("the home said %q", msg)
		}
		return nil
	})
	sc.Step(`^the secretary posts a brief whose task for "([^"]*)" has model "([^"]*)" and effort "([^"]*)"$`, func(name, model, effort string) error {
		return w.post(nil, []proto.BriefTask{{Title: "Report path changes", Assignee: w.members[name], Depends: []int{}, Model: model, Effort: effort}})
	})
	sc.Step(`^the secretary (?:posts|has posted) the brief$`, func() error { return w.post(nil, w.dependentTasks()) })
	sc.Step(`^the secretary has posted a brief of two tasks for "([^"]*)"$`, w.postForOne)
	sc.Step(`^the secretary posts a brief that replaces it$`, func() error {
		replaced := w.brief
		return w.post(&replaced, w.dependentTasks())
	})
	sc.Step(`^the owner (?:confirms|has confirmed) the brief$`, func() error {
		return w.act(w.keys["the owner"], "confirm", "")
	})
	sc.Step(`^the owner sends the same confirm again$`, func() error { return w.send(w.sent) })
	sc.Step(`^the owner sends the brief back with the note "([^"]*)"$`, func(note string) error {
		return w.act(w.keys["the owner"], "revise", fmt.Sprintf(`,"text":%q`, note))
	})
	sc.Step(`^(the secretary, for itself|the owner's laptop, for "ai-one"|the owner, with an arg) sends "(confirm|revise)" on the brief$`, w.actAs)
	sc.Step(`^the home answers ok$`, func() error { return w.answered(1, "") })
	sc.Step(`^the home answers ok to both$`, func() error { return w.answered(2, "") })
	sc.Step(`^the home answers "([^"]*)"$`, func(code string) error { return w.answered(1, code) })
	sc.Step(`^the brief is "([^"]*)"$`, func(status string) error { return w.briefIs(status, nil) })
	sc.Step(`^the brief is "([^"]*)" with the note "([^"]*)"$`, func(status, note string) error { return w.briefIs(status, &note) })
	sc.Step(`^the home holds no task and has queued no item$`, func() error {
		if err := w.holds(0); err != nil {
			return err
		}
		return w.queued(nil)
	})
	sc.Step(`^the home holds no task$`, func() error { return w.holds(0) })
	sc.Step(`^the home holds (\d+) tasks$`, w.holds)
	sc.Step(`^task 1 is "active" and task 2 is "queued" until task 1 is done$`, w.dependent)
	sc.Step(`^task 1 is "active" and task 2 is "queued" waiting for "busy"$`, w.busyBehind)
	sc.Step(`^the home has queued "([^"]*)"$`, func(items string) error {
		return w.queued(strings.Split(items, ", "))
	})
	sc.Step(`^the secretary gives task 2 to "([^"]*)" while it is queued$`, w.reassign)
	sc.Step(`^task 2 is "queued" and the home has queued no work item$`, w.stillQueued)
	sc.Step(`^(\d+) minutes pass and task 1 is done$`, w.done)
	sc.Step(`^task 2 is "active", started when task 1 was done, and the home has queued "([^"]*)"$`, func(items string) error {
		if task := w.task(2); task.State != "active" || task.Wait != nil || task.Stats.Started != w.now.UnixMilli() {
			return fmt.Errorf("task 2 is %s, waiting for %+v, started at %d", task.State, task.Wait, task.Stats.Started)
		}
		return w.queued(strings.Split(items, ", "))
	})
}

// homeOffers reads what a CLI lists from its models with their levels in
// brackets, as the turn of the secretary shows them.
func homeOffers(listed string) []proto.ModelOffer {
	var offers []proto.ModelOffer
	for _, m := range regexp.MustCompile(`(\S+)(?: \(([^)]*)\))?`).FindAllStringSubmatch(listed, -1) {
		offer := proto.ModelOffer{Model: m[1], Name: m[1], Efforts: []string{}}
		if m[2] != "" {
			offer.Efforts = strings.Split(m[2], ", ")
		}
		offers = append(offers, offer)
	}
	return offers
}

// start makes a group whose owner has a browser, the node that is the home,
// and a laptop that hosts the secretary and the three working AIs.
func (w *homeBriefWorld) start() error {
	browser, node, laptop := exampleKey("brief browser"), exampleKey("brief node"), exampleKey("brief laptop")
	w.keys = map[string]identity.Key{"the owner": browser, "the owner's laptop": laptop}
	w.members = map[string]string{}
	for _, name := range []string{"owner", "secretary", "ai-one", "ai-two", "ai-three"} {
		w.members[name] = string(exampleID("brief " + name))
	}
	group := string(exampleID("brief group"))
	w.state = home.NewState(group, node.ID(), browser.ID())
	log, err := homeLog([]identity.Key{browser, node, laptop})
	if err != nil {
		return err
	}
	w.state.Logs[log.User] = log
	// The group, its owner and its AIs, as group create and member add_ai leave them.
	w.state.Group = proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: group}, Home: node.ID(), Secretary: w.members["secretary"],
		Limits: proto.Limits{Rounds: 10, Failures: 3}}
	owner := w.members["owner"]
	w.state.People[owner] = proto.HumanMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: owner}, Group: group, Kind: "human", User: browser.ID()}, Role: "owner"}
	for _, name := range []string{"secretary", "ai-one", "ai-two", "ai-three"} {
		id := w.members[name]
		w.state.AIs[id] = proto.AIMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, Group: group, Kind: "ai", User: browser.ID(), Name: name}, Host: laptop.ID(), Workspace: "/work/" + name}
	}
	w.state.Seq = 6
	w.disk, w.receipts, w.answers, w.items = homeBriefDisk{}, homeBriefReceipts{}, nil, nil
	return nil
}

// id is a fresh nonce.
func (w *homeBriefWorld) id() proto.ID {
	w.nonce++
	return exampleID("brief nonce " + strconv.Itoa(w.nonce))
}

// dependentTasks are the tasks of the brief of the feature.
func (w *homeBriefWorld) dependentTasks() []proto.BriefTask {
	m := w.members
	return []proto.BriefTask{
		{Title: "Report path changes", Assignee: m["ai-one"], Depends: []int{}},
		{Title: "Show the path", Assignee: m["ai-two"], Depends: []int{0}},
	}
}

// postForOne posts a brief of two tasks that depend on nothing, both for one AI.
func (w *homeBriefWorld) postForOne(assignee string) error {
	a := w.members[assignee]
	return w.post(nil, []proto.BriefTask{
		{Title: "Report path changes", Assignee: a, Depends: []int{}},
		{Title: "Show the path", Assignee: a, Depends: []int{}},
	})
}

// post sends the secretary's brief of these tasks, which replaces another when
// replaces is set.
func (w *homeBriefWorld) post(replaces *string, tasks []proto.BriefTask) error {
	m := w.members
	post := proto.Post[proto.BriefBody]{
		HomeCommand: proto.HomeCommand{Type: "post", Nonce: w.id(), Timestamp: w.now.UnixMilli() - 500, Group: proto.ID(w.state.ID), As: proto.ID(m["secretary"])},
		Kind:        "brief", Mentions: []proto.ID{},
		Body: proto.BriefBody{
			Title: "Show the connection path", Reason: "Two parts meet at the connection path.", Goal: "People see how a peer is connected.",
			Criteria: []string{"A path change shows within 1 s."}, Scope: proto.BriefScope{In: []string{"node events", "web indicator"}, Out: []string{}},
			Tasks: tasks, Requester: m["owner"], Replaces: replaces,
		},
	}
	payload, err := json.Marshal(post)
	if err != nil {
		return err
	}
	if replaces == nil {
		w.brief = string(post.Nonce)
	}
	laptop := w.keys["the owner's laptop"]
	return w.send(laptop.Sign(string(payload)))
}

// act sends an act on the brief, signed by a device; more holds further members.
func (w *homeBriefWorld) act(by identity.Key, action, more string) error {
	payload := fmt.Sprintf(`{"t":"act","n":%q,"ts":%d,"g":%q,"msg":%q,"action":%q%s}`, w.id(), w.now.UnixMilli()-1000, w.state.ID, w.brief, action, more)
	return w.send(by.Sign(payload))
}

func (w *homeBriefWorld) actAs(who, action string) error {
	more := map[string]string{
		"the secretary, for itself":        `,"as":"` + w.members["secretary"] + `"`,
		`the owner's laptop, for "ai-one"`: `,"as":"` + w.members["ai-one"] + `"`,
		"the owner, with an arg":           `,"arg":"A"`,
	}[who]
	by := w.keys["the owner"]
	if strings.Contains(more, `"as"`) {
		by = w.keys["the owner's laptop"]
	}
	return w.act(by, action, more)
}

// send applies a command as the run loop of a home does: in a transaction,
// whose messages land on disk, and whose result the state then commits.
func (w *homeBriefWorld) send(env proto.Envelope) error {
	res, err := home.Commands.Apply(w.state, w.disk, w.receipts, env, w.now)
	if err != nil {
		return err
	}
	for _, row := range res.Rows {
		if msg, ok := row.Value().(proto.MsgRow); ok {
			w.disk[msg.ID] = msg
		}
	}
	w.state.Commit(res)
	w.sent, w.answers, w.items = env, append(w.answers, res), append(w.items, res.Items...)
	return nil
}

// answered checks the last n answers: ok, or refused with that code.
func (w *homeBriefWorld) answered(n int, code string) error {
	if len(w.answers) < n {
		return fmt.Errorf("%d answers", len(w.answers))
	}
	for _, res := range w.answers[len(w.answers)-n:] {
		if res.Answer.Code != code || res.Answer.OK != (code == "") {
			return fmt.Errorf("answered %+v: %s", res.Answer, res.Msg)
		}
	}
	return nil
}

// briefIs checks the state of the brief on disk.
func (w *homeBriefWorld) briefIs(status string, note *string) error {
	card := w.disk[w.brief]
	if card.State == nil || card.State.Status != status || !reflect.DeepEqual(card.State.Note, note) {
		got, _ := json.Marshal(card.State)
		return fmt.Errorf("the brief's state is %s", got)
	}
	return nil
}

func (w *homeBriefWorld) holds(n int) error {
	if len(w.state.Tasks) != n {
		return fmt.Errorf("the home holds %d tasks", len(w.state.Tasks))
	}
	return nil
}

// task is a task of the brief by its entry, counted from 1.
func (w *homeBriefWorld) task(entry int) proto.TaskRow {
	for _, task := range w.state.Tasks {
		if task.Brief == w.brief && task.Num == entry {
			return task
		}
	}
	return proto.TaskRow{}
}

// dependent checks that task 2 depends on task 1 and waits for it.
func (w *homeBriefWorld) dependent() error {
	one, two := w.task(1), w.task(2)
	if one.State != "active" || one.Wait != nil || len(one.Depends) != 0 {
		return fmt.Errorf("task 1 is %s, waits for %+v, depends on %v", one.State, one.Wait, one.Depends)
	}
	if two.State != "queued" || two.Wait == nil || two.Wait.Kind != "depends" || !slices.Equal(two.Depends, []string{one.ID}) {
		return fmt.Errorf("task 2 is %s, waits for %+v, depends on %v", two.State, two.Wait, two.Depends)
	}
	if msg, ok := w.disk[two.ID]; !ok || msg.Kind != "task" || msg.By != "system" {
		return fmt.Errorf("task 2 has no task message: %+v", msg)
	}
	return nil
}

// busyBehind checks that task 2 depends on nothing and waits for the folder
// that task 1 holds.
func (w *homeBriefWorld) busyBehind() error {
	one, two := w.task(1), w.task(2)
	got := fmt.Sprintf("task 1 is %s waiting for %s; task 2 is %s waiting for %s, depending on %v", one.State, briefWait(one.Wait), two.State, briefWait(two.Wait), two.Depends)
	if want := "task 1 is active waiting for nothing; task 2 is queued waiting for busy, depending on []"; got != want {
		return errors.New(got)
	}
	return nil
}

func briefWait(wait *proto.TaskWait) string {
	if wait == nil {
		return "nothing"
	}
	return wait.Kind
}

// queued checks the items queued since the last check, written as "why
// member [task n]".
func (w *homeBriefWorld) queued(want []string) error {
	var got []string
	for _, it := range w.items {
		words := []string{it.Why, w.name(it.AI)}
		if it.Task != "" {
			words = append(words, "task", strconv.Itoa(w.state.Tasks[it.Task].Num))
		}
		got = append(got, strings.Join(words, " "))
	}
	if !slices.Equal(got, want) {
		return fmt.Errorf("queued %q", got)
	}
	w.items = nil
	return nil
}

// name is the name of a member in the scenarios.
func (w *homeBriefWorld) name(member string) string {
	for name, id := range w.members {
		if id == member {
			return name
		}
	}
	return member
}

// reassign is task assign by the secretary, through the task machine: the
// command is unit HM-9's, the row it moves is one this unit created.
func (w *homeBriefWorld) reassign(name string) error {
	w.items = nil
	task := w.task(2)
	moved, fx, err := home.Step(task, home.Event{Kind: home.OnAssign, By: home.BySecretary, Member: w.members["secretary"], Now: w.now.UnixMilli(), Assignee: w.members[name]})
	if err != nil {
		return err
	}
	w.state.Tasks[moved.ID] = moved
	for _, it := range fx.Items {
		w.items = append(w.items, home.Item{AI: it.AI, Why: it.Why, Task: moved.ID})
	}
	return nil
}

// stillQueued checks that task 2 is queued and that no work item was queued.
func (w *homeBriefWorld) stillQueued() error {
	if task := w.task(2); task.State != "queued" || task.Assignee != w.members["ai-three"] {
		return fmt.Errorf("task 2 is %s for %s", task.State, w.name(task.Assignee))
	}
	for _, it := range w.items {
		if slices.Contains([]string{"assign", "reviewed", "review", "resume"}, it.Why) {
			return fmt.Errorf("queued %+v", it)
		}
	}
	return nil
}

// done lets the clock run, then task 1's assignee submits a report.
func (w *homeBriefWorld) done(minutes int) error {
	w.now = w.now.Add(time.Duration(minutes) * time.Minute)
	task, laptop := w.task(1), w.keys["the owner's laptop"]
	tid, report := proto.ID(task.ID), w.id()
	header := func(nonce proto.ID, as string) proto.HomeCommand {
		return proto.HomeCommand{Type: "post", Nonce: nonce, Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID), As: proto.ID(as)}
	}
	w.items = nil
	submit := proto.Post[proto.EmptyBody]{HomeCommand: header(report, task.Assignee), Kind: "report", Thread: &tid, Text: "Done.", Mentions: []proto.ID{}, Body: proto.EmptyBody{}}
	if err := w.signed(laptop, submit); err != nil {
		return err
	}
	return w.answered(1, "")
}

func (w *homeBriefWorld) signed(by identity.Key, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return w.send(by.Sign(string(raw)))
}

// homeBriefReqWorld is the board home (home_board_steps_test.go) with what a
// scenario of a brief in a requirement remembers: the id of each brief it
// posted, "B1", and the nonce of the act that confirmed it, which the ids of
// its tasks and of its agreements follow from.
type homeBriefReqWorld struct {
	*homeBoardWorld
	briefs map[string]proto.ID
	acts   map[string]proto.ID
}

// homeBriefReqSteps are the steps of a brief in a requirement of the group
// board. They say "the board brief" and "the board home": "the brief" and
// "the home" are the steps above, of another home.
func homeBriefReqSteps(sc *godog.ScenarioContext, w *homeBriefReqWorld) {
	sc.Step(`^the board home has the requirement (REQ-\d+) at stage "([^"]*)"$`, func(label, stage string) error {
		num, _ := strconv.Atoi(strings.TrimPrefix(label, "REQ-")) // the pattern gives digits
		return w.putReq(num, "Show the connection path", stage, nil)
	})
	sc.Step(`^"([^"]*)" works on the computer "([^"]*)"$`, func(name, computer string) error {
		var ai proto.AIMemberRow
		if err := w.row("member", w.id(name), &ai); err != nil {
			return err
		}
		ai.Host, ai.HostName = exampleKey("board "+computer).ID(), computer
		return w.seed(home.RowOf(ai))
	})
	sc.Step(`^the group of the board home declares the repository "([^"]*)"$`, func(repo string) error {
		var group proto.GroupRow
		if err := w.row("group", w.group, &group); err != nil {
			return err
		}
		group.Repo = repo
		return w.seed(home.RowOf(group))
	})
	sc.Step(`^(REQ-\d+) has a pre-upgrade pending brief (B\d+) without reason or card entry$`, w.seedPreUpgradeBrief)
	sc.Step(`^the secretary adds a task "([^"]*)" to (REQ-\d+)$`, w.addTaskToReq)
	sc.Step(`^the secretary posts the board brief (B\d+) for (REQ-\d+|no requirement)(?: with the agreement "([^"]*)" for "([^"]*)")?(?: (?:and|with) the entry (E\d+))?(?: whose first task comes after task (\d+))?$`, w.post)
	sc.Step(`^the secretary posts the board brief (B\d+) replacing (B\d+)$`, w.postReplacing)
	sc.Step(`^Alex confirms the board brief (B\d+)$`, func(label string) error {
		h := w.header("act", "Alex")
		w.acts[label] = h.Nonce
		return w.send("Alex", proto.Act{HomeCommand: h, Msg: w.briefs[label], Action: "confirm"})
	})
	sc.Step(`^Alex sends the board brief (B\d+) back with the note "([^"]*)"$`, func(label, note string) error {
		h := w.header("act", "Alex")
		return w.send("Alex", proto.Act{HomeCommand: h, Msg: w.briefs[label], Action: "revise", Text: note})
	})
	sc.Step(`^the board brief (B\d+) is "([^"]*)"$`, func(label, status string) error {
		msg, err := w.msg(string(w.briefs[label]))
		if err != nil {
			return err
		}
		if msg.State == nil || msg.State.Status != status {
			return fmt.Errorf("board brief %s state = %+v; want %q", label, msg.State, status)
		}
		return nil
	})
	sc.Step(`^the work of task (\d+) is submitted in the board home$`, w.pass)
	sc.Step(`^the board brief was refused with "([^"]*)"$`, func(sentence string) error {
		if w.said != sentence {
			return fmt.Errorf("the board home said %q", w.said)
		}
		return nil
	})
	sc.Step(`^the board brief (B\d+) left the agreement "([^"]*)" of the secretary for "([^"]*)", approved by Alex$`, w.left)
	sc.Step(`^the board brief (B\d+) approved (E\d+) for Alex as its version (\d+), with its words as "([^"]*)" wrote them$`, w.approved)
	sc.Step(`^the tasks of the board brief (B\d+) belong to (REQ-\d+|no requirement)$`, func(label, req string) error {
		for entry := 1; entry <= 2; entry++ {
			task, err := w.briefTask(label, entry)
			if err == nil && task.Req != w.ids[req] {
				err = fmt.Errorf("task %d of the board brief %s belongs to the requirement %q", entry, label, w.name(task.Req))
			}
			if err != nil {
				return err
			}
		}
		return nil
	})
	sc.Step(`^the board brief (B\d+) is the newest card of (REQ-\d+)$`, func(label, name string) error {
		req, err := w.req(name)
		if err == nil && (len(req.Cards) != 2 || req.Cards[1] != string(w.briefs[label])) {
			err = fmt.Errorf("the cards of %s are %q", name, req.Cards)
		}
		return err
	})
	sc.Step(`^task (\d+) of the board brief (B\d+) is "([^"]*)"(?: waiting for "([^"]*)")?(?: behind task (\d+))?$`, w.taskIs)
}

// post is the secretary's post of the board brief of the feature, for a
// requirement or for none, with what the step adds to it.
func (w *homeBriefReqWorld) post(label, req, agreement, to, entry, after string) error {
	three, one := w.id("ai-three"), w.id("ai-one")
	body := proto.BriefBody{
		Title: "Show the connection path", Reason: "Two parts meet at the connection path.", Goal: "People see how a peer is connected.",
		Criteria: []string{"A path change shows within 1 s."}, Scope: proto.BriefScope{In: []string{"node events"}, Out: []string{}},
		Tasks: []proto.BriefTask{
			{Title: "Report path changes", Assignee: three, Depends: []int{}},
			{Title: "Show the path", Assignee: one, Depends: []int{0}},
		},
		Requester: w.id("Alex"), Req: w.ids[req],
	}
	if agreement != "" {
		body.Agreements = append(body.Agreements, proto.BriefAgreement{Text: agreement, To: &[]string{w.id(to)}})
	}
	if entry != "" {
		body.Agreements = append(body.Agreements, proto.BriefAgreement{Entry: w.id(entry)})
	}
	if after != "" {
		body.Tasks[0].After = []string{w.id("task " + after)}
	}
	h := w.header("post", "secretary")
	w.briefs[label] = h.Nonce
	if err := w.send("secretary", proto.Post[proto.BriefBody]{HomeCommand: h, Kind: "brief", Mentions: []proto.ID{}, Body: body}); err != nil {
		return err
	}
	if req == "no requirement" && w.code == "" {
		return w.recordOpenedReq(string(h.Nonce))
	}
	return nil
}

func (w *homeBriefReqWorld) postReplacing(label, oldLabel string) error {
	three, one := w.id("ai-three"), w.id("ai-one")
	replaces := string(w.briefs[oldLabel])
	body := proto.BriefBody{
		Title: "Show the connection path", Reason: "Kept as one requirement after revise.", Goal: "People see how a peer is connected.",
		Criteria: []string{"A path change shows within 1 s."}, Scope: proto.BriefScope{In: []string{"node events"}, Out: []string{}},
		Tasks: []proto.BriefTask{
			{Title: "Report path changes", Assignee: three, Depends: []int{}},
			{Title: "Show the path", Assignee: one, Depends: []int{0}},
		},
		Requester: w.id("Alex"), Replaces: &replaces,
	}
	h := w.header("post", "secretary")
	w.briefs[label] = h.Nonce
	return w.send("secretary", proto.Post[proto.BriefBody]{HomeCommand: h, Kind: "brief", Mentions: []proto.ID{}, Body: body})
}

func (w *homeBriefReqWorld) seedPreUpgradeBrief(reqLabel, label string) error {
	req, err := w.req(reqLabel)
	if err != nil {
		return err
	}
	three, one := w.id("ai-three"), w.id("ai-one")
	body, err := marshalNoEscape(proto.BriefBody{
		Title: "Show the connection path", Goal: "People see how a peer is connected.",
		Criteria: []string{"A path change shows within 1 s."}, Scope: proto.BriefScope{In: []string{"node events"}, Out: []string{}},
		Tasks: []proto.BriefTask{
			{Title: "Report path changes", Assignee: three, Depends: []int{}},
			{Title: "Show the path", Assignee: one, Depends: []int{0}},
		},
		Requester: w.id("Alex"), Req: req.ID,
	})
	if err != nil {
		return err
	}
	cardID := w.id("legacy " + label)
	w.briefs[label] = proto.ID(cardID)
	msg := proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: cardID}, Group: w.group,
		By: w.id("secretary"), Kind: "brief", Timestamp: w.clock.Load(), Mentions: []string{w.id("Alex")},
		Body: body, State: &proto.CardState{Status: "pending"},
	}
	return w.seed(home.RowOf(msg))
}

func (w *homeBriefReqWorld) addTaskToReq(title, reqLabel string) error {
	cmd := proto.TaskAdd{
		TaskCommand: proto.TaskCommand{HomeCommand: w.header("task", "secretary"), Op: "add", ID: proto.ID(w.id("added " + title))},
		Req:         proto.ID(w.ids[reqLabel]),
		Title:       title,
		Plan:        "Handle follow-up detail.",
		Assignee:    proto.ID(w.id("ai-one")),
		After:       []proto.ID{},
		Why:         "Routine follow-up.",
	}
	return w.send("secretary", cmd)
}

func (w *homeBriefReqWorld) recordOpenedReq(cardID string) error {
	card, err := w.msg(cardID)
	if err != nil {
		return err
	}
	var body proto.BriefBody
	if err := json.Unmarshal(card.Body, &body); err != nil {
		return err
	}
	var req proto.ReqRow
	if err := w.row("req", body.Req, &req); err != nil {
		return err
	}
	w.ids[fmt.Sprintf("REQ-%d", req.Num)] = req.ID
	return nil
}

// homeBriefReqID is the id that the home gives what a confirmed brief
// makes, a task or an agreement: it follows from the nonce of the act.
func homeBriefReqID(what string, act proto.ID, n int) string {
	h := sha256.Sum256(fmt.Appendf(nil, "SoloDawn brief %s %s %d", what, act, n))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// briefTask reads the task of an entry of a confirmed board brief, counted
// from 1.
func (w *homeBriefReqWorld) briefTask(label string, entry int) (t proto.TaskRow, err error) {
	return t, w.row("task", homeBriefReqID("task", w.acts[label], entry-1), &t)
}

func (w *homeBriefReqWorld) taskIs(entry int, label, state, wait, behind string) error {
	task, err := w.briefTask(label, entry)
	if err != nil {
		return err
	}
	got := fmt.Sprintf("%s waiting for %s", task.State, briefWait(task.Wait))
	if want := fmt.Sprintf("%s waiting for %s", state, cmp.Or(wait, "nothing")); got != want {
		return fmt.Errorf("task %d of the board brief %s is %s", entry, label, got)
	}
	if behind != "" && !slices.Equal(task.Depends, []string{w.id("task " + behind)}) {
		return fmt.Errorf("task %d of the board brief %s depends on %q", entry, label, task.Depends)
	}
	return nil
}

// pass submits the completion report of a task's assignee to the board home.
func (w *homeBriefReqWorld) pass(n int) error {
	task, err := w.task(n)
	if err != nil {
		return err
	}
	thread, report := proto.ID(task.ID), w.header("post", w.name(task.Assignee))
	submit := proto.Post[proto.EmptyBody]{HomeCommand: report, Kind: "report", Thread: &thread, Text: "Done.", Mentions: []proto.ID{}}
	return errors.Join(w.send(w.name(task.Assignee), submit), w.answered(""))
}

// left checks the entry that the first agreement of a confirmed board brief
// became, and its version: an open agreement of the brief's requirement,
// which the secretary wrote and Alex approved when the brief was confirmed.
func (w *homeBriefReqWorld) left(label, text, to string) error {
	id := homeBriefReqID("agreement", w.acts[label], 0)
	var brief proto.MsgRow
	var entry proto.BoardRow
	var version proto.RevRow
	if err := errors.Join(w.row("msg", string(w.briefs[label]), &brief), w.row("board", id, &entry), w.row("rev", id+":1", &version)); err != nil {
		return err
	}
	var body proto.BriefBody
	json.Unmarshal(brief.Body, &body) // a body the home wrote
	secretary, at := w.id("secretary"), *brief.State.At
	ok := &proto.BoardApproval{By: w.id("Alex"), At: at}
	want := proto.BoardRow{
		RowHeader: proto.RowHeader{Type: "board", ID: id, Seq: entry.Seq}, Pos: entry.Pos, Group: w.group, Req: body.Req,
		Kind: "agreement", Status: "open", Rev: 1, Text: text, By: secretary, Timestamp: at, Ed: secretary, At: at,
		Refs: []string{}, To: []string{w.id(to)}, OK: ok,
	}
	got := []any{entry, version.N, version.Text, version.By, version.OK}
	if !reflect.DeepEqual(got, []any{want, 1, text, secretary, ok}) {
		return fmt.Errorf("the board brief %s left the entry %+v, approved %+v, with the version %+v", label, entry, entry.OK, version)
	}
	return nil
}

// approved checks that a confirmed board brief approved an entry as it
// stood: the version is Alex's, who confirmed, and says what its author
// wrote.
func (w *homeBriefReqWorld) approved(label, name string, rev int, author string) error {
	brief, err := w.msg(string(w.briefs[label]))
	if err != nil {
		return err
	}
	entry, err := w.entry(name)
	if err != nil {
		return err
	}
	version, err := w.rev(name, rev)
	if err != nil {
		return err
	}
	alex, ok := w.id("Alex"), proto.BoardApproval{By: w.id("Alex"), At: *brief.State.At}
	got := []any{entry.Rev, entry.Status, entry.Text, entry.By, entry.Ed, entry.At, *entry.OK, version.By, *version.OK}
	if want := []any{rev, "open", name, w.id(author), alex, ok.At, ok, alex, ok}; !reflect.DeepEqual(got, want) {
		return fmt.Errorf("%s stands as %v; want %v", name, got, want)
	}
	return nil
}
