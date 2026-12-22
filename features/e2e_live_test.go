//go:build acceptance

package features

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() { stepSets["e2e_live"] = e2eLiveSteps }

const (
	e2eLiveRules  = "docs/rules.md"
	e2eLiveEvenly = "# Rules\n\nSplit the total evenly.\n"
	e2eLivePerson = "# Rules\n\nSplit the total by person.\n"
	e2eLiveGoOn   = "go-on" // Nova waits for the file with this name in its folder
)

// e2eLiveWait has room for the back-off of Alex's computer, up to 8 s, once Pat's is on again. Windows has no signal
// that stops a node, so there the suite kills it, and Alex's computer notices only when ICE gives up, after 31 s.
var e2eLiveWait = map[bool]time.Duration{false: 15 * time.Second, true: time.Minute}[runtime.GOOS == "windows"]

// e2eLiveWorld is the cast of s2_cast_test.go with Pat as P and Alex as Q. P1 is Pat's computer and keeps the group;
// Q1 is Alex's, where Nova runs.
type e2eLiveWorld struct {
	*s2ConfirmWorld
	folder string // Nova's
	pat    *livePage
	task   proto.ID // Nova's
	words  string   // of Pat's correction
}

// livePage is what one browser that shows the live work holds: the rows, and the steps it was sent, as they came.
type livePage struct {
	homeView
	bc    *peerBrowserConn
	steps []proto.LiveStep
}

func e2eLiveSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &e2eLiveWorld{}
	cleanup := afterScenario(sc)
	sc.Step(`^Pat's computer keeps a group with Alex, whose AI "Nova" runs on Alex's computer$`, func() error { return w.start(f, cleanup) })
	sc.Step(`^Pat watches the live work of the group$`, func() (err error) {
		w.pat, err = w.openPage("P")
		return err
	})
	submit := cliAct{call: "submit_task", arguments: map[string]any{"summary": "The rules are in docs/rules.md."}}
	rules := []cliAct{{say: "I write the rules."}, {file: e2eLiveRules, text: e2eLiveEvenly}}
	sc.Step(`^Alex has Nova start a task, in which it runs its program, writes down the rules and holds$`, func() error {
		return w.novaWorks(cliTurn{acts: []cliAct{{run: "node bill.js", text: "30 each\n"}, rules[0], rules[1],
			{waitFor: e2eLiveGoOn}, {say: "The rules are ready."}, submit}})
	})
	person := []cliAct{{file: e2eLiveRules, text: e2eLivePerson}}
	changed := cliAct{file: e2eLiveRules, text: e2eLivePerson, before: e2eLiveEvenly}
	goesOn := cliTurn{acts: []cliAct{{say: "I go on with the program."}, submit}}
	sc.Step(`^Alex has Nova start a task, in which it writes the rules and works on until it is interrupted$`, func() error {
		return w.novaWorks(cliTurn{acts: rules, interrupted: true}, cliTurn{acts: person}, goesOn)
	})
	twice := []cliTurn{{acts: rules, interrupted: true}, {acts: person, interrupted: true}}
	already := cliAct{say: "The rules say so already."}
	sc.Step(`^Alex has Nova start a task, in which it writes the rules, changes them for Pat and works on until it is interrupted again$`, func() error {
		return w.novaWorks(append(twice, cliTurn{acts: []cliAct{already}}, goesOn)...)
	})
	sc.Step(`^Alex has Nova start a task, in which it writes the rules, changes them for Pat and, interrupted again, finishes the task at once$`, func() error {
		return w.novaWorks(append(twice, cliTurn{acts: []cliAct{already, submit}})...)
	})
	sc.Step(`^Alex has Nova start a task, in which it writes the rules, and for Pat another one, in which it changes them and holds$`, func() error {
		changes := []cliAct{changed, {waitFor: e2eLiveGoOn}, submit}
		return w.novaStarts(novaTask{turns: []cliTurn{{acts: append(rules, submit)}}}, novaTask{turns: []cliTurn{{acts: changes}}})
	})
	sc.Step(`^Alex has Nova start a task, in which it writes the rules, and for Pat another one, which it changes them in after an interruption at its very start$`, func() error {
		return w.novaStarts(novaTask{turns: []cliTurn{{acts: append(rules, submit)}}},
			novaTask{plan: "Write: Split the total by person.", turns: []cliTurn{{interrupted: true}, {acts: []cliAct{changed, submit}}}}, novaTask{})
	})
	sc.Step(`^Alex has Nova start a task, in which it counts to four$`, func() error {
		return w.novaWorks(cliTurn{acts: []cliAct{{say: "One."}, {waitFor: "two"}, {say: "Two."}, {say: "Three."},
			{file: "three", text: "said", untold: true}, {waitFor: e2eLiveGoOn}, {say: "Four."}, submit}})
	})
	sc.Step(`^Nova goes on and ends its task$`, func() error { return errors.Join(w.sign(e2eLiveGoOn), w.taskEnds()) })
	sc.Step(`^Nova ends its task$`, w.taskEnds)
	sc.Step(`^Pat was sent this work of the task:$`, w.sent)
	sc.Step(`^Pat was sent this work of Nova's next task, and the correction is not done:$`, func(table *godog.Table) error {
		if err := errors.Join(w.nextTask(), w.sent(table)); err != nil {
			return err
		}
		fix, err := w.fix("correction", func(proto.Fix) bool { return true })
		return errors.Join(err, homeLiveSame(fix.Status, "got"))
	})
	sc.Step(`^Pat was sent this work of the task, while Nova still works on it:$`, func(table *godog.Table) error {
		if err := w.sent(table); err != nil {
			return err
		}
		return homeLiveSame(w.pat.aiByName["Nova"].State, "working")
	})
	sc.Step(`^Pat opens the document and reads "([^"]+)"$`, func(text string) error { return w.opens("doc "+e2eLiveRules, text) })
	sc.Step(`^Pat opens the document and reads "([^"]+)", and the program's output and reads "([^"]+)"$`, func(text, output string) error {
		return errors.Join(w.opens("doc "+e2eLiveRules, text), w.opens("run node bill.js", output))
	})
	sc.Step(`^Pat reads the same steps back$`, func() error { return w.readsBack(w.pat) })
	sc.Step(`^Alex, whose browser opens the page only now, reads the same steps back$`, func() error {
		page, err := w.openPage("Q")
		return errors.Join(err, w.readsBack(page))
	})
	e2eLiveCorrectSteps(sc, w)
	sc.Step(`^Pat's computer is off while Nova says two and three$`, w.patOff)
	sc.Step(`^Pat's computer is on again, and Pat's browser opens the page again and is sent what was said meanwhile$`, w.patOn)
	sc.Step(`^Pat has this work of the task:$`, func(table *godog.Table) error {
		return w.shows(table, func() []proto.LiveStep { return e2eLiveOnce(w.pat.steps) })
	})
}

func e2eLiveCorrectSteps(sc *godog.ScenarioContext, w *e2eLiveWorld) {
	sc.Step(`^Pat corrects "([^"]+)" in the document with "([^"]+)"$`, func(quote, words string) error {
		w.words = words
		return errors.Join(w.corrects("P", "correction", 1, quote, words), w.asksAlex())
	})
	sc.Step(`^Nova has changed the document, and Alex corrects "([^"]+)" in it with "([^"]+)"$`, func(quote, words string) error {
		return w.corrects("Q", "Alex's correction", 2, quote, words)
	})
	sc.Step(`^Nova is given the task "([^"]+)", and Alex corrects "([^"]+)" in the document with "([^"]+)"$`, func(plan, quote, words string) error {
		err := waitUntil(e2eLiveWait, "Nova to be given its next task", func() error {
			_, err := w.taskTurns(plan)
			return err
		})
		return errors.Join(err, w.corrects("Q", "Alex's correction", 1, quote, words), w.nextTask())
	})
	sc.Step(`^Nova was told "([^"]+)" again in the turn that goes on$`, func(plan string) error {
		turns, err := w.taskTurns(plan)
		if err != nil || len(turns) != 2 || !strings.HasPrefix(turns[1], turns[0]) || !strings.HasSuffix(turns[1], "Continue the task.") {
			return errors.Join(err, fmt.Errorf("Nova was told %q", turns))
		}
		return nil
	})
	sc.Step(`^Alex is asked, and Nova has not been given the correction$`, w.waitsForAlex)
	sc.Step(`^Alex agrees$`, func() error { return w.confirm("Q", "card") })
	sc.Step(`^Alex refuses$`, func() error { return errors.Join(w.act("Q", "deny", "card"), w.answer("ok")) })
	sc.Step(`^(?:the )?(correction|Alex's correction) is done with (\d+) edits?$`, func(name string, edits int) error {
		fix, err := w.fix(name, func(fix proto.Fix) bool { return fix.Status == "done" })
		return errors.Join(err, homeLiveSame(fmt.Sprint(fix.Edits), fmt.Sprint(edits)))
	})
	sc.Step(`^Nova was given the correction in a turn that reads:$`, func(want *godog.DocString) error {
		turns, err := w.turnsWithWords()
		if err != nil || len(turns) != 1 {
			return errors.Join(err, fmt.Errorf("%d turns hold the correction: %q", len(turns), turns))
		}
		_, items, _ := strings.Cut(turns[0], "\n")
		return homeLiveSame(items, want.Content)
	})
	sc.Step(`^Nova was given nothing of the correction, and the correction says nothing of Nova$`, w.notGiven)
}

func (w *e2eLiveWorld) start(f fixtures, cleanup func(func())) error {
	c, err := startS2Cast(f.t, cleanup, f, s2CastConfig{})
	if err != nil {
		return err
	}
	c.P.Name, c.Q.Name = "Pat", "Alex"
	gid, err := c.CreateGroup(c.P, c.P1, "Bill")
	if err != nil {
		return err
	}
	w.s2ConfirmWorld = &s2ConfirmWorld{cast: c, gid: gid, ids: map[string]string{}, ais: map[string]proto.AIMemberRow{},
		browsers: map[string]*peerBrowserConn{"P": c.P.Conns[c.P1.ID()]}, actors: map[string]*s2Person{"P": c.P, "Q": c.Q}}
	if err := w.admitQ(); err != nil {
		return err
	}
	if err := w.joinAI(c.Q1, s2QTeamCLI, "Nova", false); err != nil {
		return err
	}
	w.folder, err = c.Workspace(c.Q1, gid, "Nova")
	return err
}

// openPage does what a browser does that opens the page (contracts/live.md section 3): it watches, and then it reads
// the rows and the steps that are there.
func (w *e2eLiveWorld) openPage(actor string) (*livePage, error) {
	page := &livePage{homeView: newHomeView(), bc: w.browsers[actor]}
	_, err := e2eLiveAsk[proto.LiveWatching](w, page, func(id int64) any {
		return proto.LiveWatch{Request: proto.Request{Type: "live.watch", ID: id}, Group: w.gid, On: true}
	})
	if err != nil {
		return nil, err
	}
	if err := w.cast.syncGroup(page.bc.conn, w.gid); err != nil {
		return nil, err
	}
	return page, w.await(page, "the rows of the group", func() bool { return page.aiByName["Nova"].ID != "" })
}

func e2eLiveAsk[T any](w *e2eLiveWorld, page *livePage, build func(int64) any) (answer T, err error) {
	raw, err := page.bc.request(w.cast.Ctx, build)
	if err != nil {
		return answer, err
	}
	if err := proto.Decode(raw, &answer); err != nil {
		return answer, fmt.Errorf("%s is no %T: %w", raw, answer, err)
	}
	return answer, nil
}

// read asks for steps of Nova.
func (w *e2eLiveWorld) read(page *livePage, req proto.LiveRead) ([]proto.LiveStep, error) {
	answer, err := e2eLiveAsk[proto.LiveSteps](w, page, func(id int64) any {
		req.Request, req.Group, req.AI = proto.Request{Type: "live.read", ID: id}, w.gid, proto.ID(w.ids["Nova"])
		return req
	})
	return answer.Steps, err
}

// await takes what the page is sent until done holds.
func (w *e2eLiveWorld) await(page *livePage, what string, done func() bool) error {
	ctx, cancel := context.WithTimeout(w.cast.Ctx, e2eLiveWait)
	defer cancel()
	for !done() {
		raw, err := page.bc.nextPush(ctx)
		if err != nil {
			return fmt.Errorf("%s: %w; the work is %q", what, err, w.lines(page.steps))
		}
		applyRowsFrame(&page.homeView, raw)
		var live proto.Live
		if proto.Decode(raw, &live) == nil && live.Type == "live" {
			page.steps = append(page.steps, live.Steps...)
		}
	}
	return nil
}

// ofTask is the steps of Nova's task among steps, those of its group session left out.
func (w *e2eLiveWorld) ofTask(steps []proto.LiveStep) []proto.LiveStep {
	return slices.DeleteFunc(slices.Clone(steps), func(s proto.LiveStep) bool { return s.Task != w.task })
}

func (w *e2eLiveWorld) lines(steps []proto.LiveStep) []string {
	var lines []string
	for _, step := range w.ofTask(steps) {
		line := liveLine(step)
		switch string(step.Msg) {
		case "":
		case w.ids["correction"]:
			line = "msg the correction"
		case w.ids["Alex's correction"]:
			line = "msg Alex's correction"
		}
		lines = append(lines, line)
	}
	return lines
}

// novaTask is what Nova does in a turn of its group session: it starts a task with this plan and these turns, or none
// when there are no turns.
type novaTask struct {
	plan  string
	turns []cliTurn
}

// novaWorks has Alex ask Nova, and Nova start a task with these turns.
func (w *e2eLiveWorld) novaWorks(turns ...cliTurn) error { return w.novaStarts(novaTask{turns: turns}) }

// novaStarts has Alex ask Nova, and Nova start a task in each turn of its group session, with the turns of that task.
// A script is read when a CLI starts, so the group session itself puts that of the task session in place before it
// starts the task.
func (w *e2eLiveWorld) novaStarts(tasks ...novaTask) error {
	c := w.cast
	var group []cliTurn
	for _, task := range tasks {
		if len(task.turns) == 0 {
			group = append(group, cliTurn{acts: []cliAct{{say: "The rules say so soon."}}})
			continue
		}
		group = append(group, cliTurn{acts: []cliAct{
			{file: filepath.Join(c.Q1.Root, s2QTeamCLI+".json"), text: claudeWorkScript(w.folder, task.turns...), untold: true},
			{call: "start_task", arguments: map[string]any{"title": "Split the bill", "plan": cmp.Or(task.plan, "Write the rules, then the program.")}},
		}})
	}
	if err := c.WriteScript(c.Q1, s2QTeamCLI, claudeWorkScript(w.folder, group...)); err != nil {
		return err
	}
	if err := w.mention("Q", "Nova", "main", "Write a program that splits a bill.", "asked"); err != nil {
		return err
	}
	return w.nextTask()
}

// nextTask goes on to the task of Nova that is not over.
func (w *e2eLiveWorld) nextTask() error {
	return w.await(w.pat, "Nova's task", func() bool {
		for id, task := range w.pat.tasks {
			if task.State != "done" {
				w.task = proto.ID(id)
				return true
			}
		}
		return false
	})
}

func (w *e2eLiveWorld) sign(name string) error {
	return os.WriteFile(filepath.Join(w.folder, name), nil, 0o600)
}

func (w *e2eLiveWorld) taskEnds() error {
	return w.await(w.pat, "the end of the task", func() bool {
		lines := w.lines(w.pat.steps)
		return w.pat.tasks[string(w.task)].State == "done" && len(lines) > 0 && strings.HasPrefix(lines[len(lines)-1], "end completed")
	})
}

func (w *e2eLiveWorld) sent(table *godog.Table) error {
	return w.shows(table, func() []proto.LiveStep { return w.pat.steps })
}

// shows waits until Pat has as many steps of the task as the table, which have to be those of the table.
func (w *e2eLiveWorld) shows(table *godog.Table, steps func() []proto.LiveStep) error {
	var want []string
	for _, row := range table.Rows[1:] {
		want = append(want, row.Cells[0].Value)
	}
	err := w.await(w.pat, "the work of the task", func() bool { return len(w.lines(steps())) >= len(want) })
	return errors.Join(err, homeLiveSame(strings.Join(w.lines(steps()), "\n"), strings.Join(want, "\n")))
}

// opens reads the last step with that line whole.
func (w *e2eLiveWorld) opens(line, text string) error {
	steps := slices.DeleteFunc(w.ofTask(w.pat.steps), func(s proto.LiveStep) bool { return liveLine(s) != line })
	whole, err := w.read(w.pat, proto.LiveRead{N: steps[len(steps)-1].N, Limit: 1})
	if err != nil || len(whole) != 1 || !strings.Contains(whole[0].More, text) {
		return errors.Join(err, fmt.Errorf("%s reads %s; want %q in it", line, accJSON(whole), text))
	}
	return nil
}

func (w *e2eLiveWorld) readsBack(page *livePage) error {
	steps, err := w.read(page, proto.LiveRead{Task: w.task, Limit: 100})
	slices.Reverse(steps)
	return errors.Join(err, homeLiveSame(accJSON(steps), accJSON(w.ofTask(w.pat.steps))))
}

// corrects has a person correct Nova at that version of the document, once Pat was sent it.
func (w *e2eLiveWorld) corrects(actor, name string, version int, quote, words string) error {
	var docs []proto.LiveStep
	err := w.await(w.pat, "the document", func() bool {
		docs = slices.DeleteFunc(w.ofTask(w.pat.steps), func(s proto.LiveStep) bool { return s.Kind != "doc" })
		return len(docs) == version
	})
	if err != nil {
		return err
	}
	doc := docs[version-1]
	err = w.send(actor, name, map[string]any{
		"t": "post", "kind": "text", "thread": w.task, "main": false, "text": words, "mentions": []string{w.ids["Nova"]},
		"re": w.task, "body": proto.TextBody{At: &proto.TextAt{N: doc.N, Doc: doc.Text, Quote: quote}},
	})
	return errors.Join(err, w.answer("ok"))
}

// fix waits until Pat was sent how far Nova is with a correction, and that is as wanted.
func (w *e2eLiveWorld) fix(name string, wanted func(proto.Fix) bool) (fix proto.Fix, err error) {
	err = w.await(w.pat, "how far "+name+" is", func() bool {
		if noted := w.pat.msgs[w.ids[name]].Fix; noted != nil {
			fix = *noted
		}
		return fix.Status != "" && wanted(fix)
	})
	return fix, err
}

func (w *e2eLiveWorld) asksAlex() error {
	return w.await(w.pat, "the card for Alex", func() bool {
		for id, m := range w.pat.msgs {
			if m.Kind == "confirm" && m.Re != nil && *m.Re == w.ids["correction"] {
				w.ids["card"] = id
			}
		}
		return w.ids["card"] != ""
	})
}

func (w *e2eLiveWorld) waitsForAlex() error {
	card := w.pat.msgs[w.ids["card"]]
	if card.State.Status != "pending" || !strings.Contains(string(card.Body), w.cast.Q.ID()) {
		return fmt.Errorf("the card is %s with %s", card.State.Status, card.Body)
	}
	return w.notGiven()
}

func (w *e2eLiveWorld) notGiven() error {
	turns, err := w.turnsWithWords()
	if fix := w.pat.msgs[w.ids["correction"]].Fix; err != nil || len(turns) != 0 || fix != nil || slices.Contains(w.lines(w.pat.steps), "msg the correction") {
		return errors.Join(err, fmt.Errorf("Nova read %q, the correction says %+v, and the work is %q", turns, fix, w.lines(w.pat.steps)))
	}
	return nil
}

// turnsWithWords is the texts that a CLI was given with the words of the correction in them.
func (w *e2eLiveWorld) turnsWithWords() ([]string, error) { return w.turnsWith(w.words) }

func (w *e2eLiveWorld) turnsWith(words string) ([]string, error) {
	logs, err := w.cast.CLILogs()
	var turns []string
	for _, entry := range logs {
		if strings.Contains(entry.Text, words) {
			turns = append(turns, entry.Text)
		}
	}
	return turns, err
}

// taskTurns is the texts with a plan in them, of which there is one at least.
func (w *e2eLiveWorld) taskTurns(plan string) ([]string, error) {
	turns, err := w.turnsWith(plan)
	if err == nil && len(turns) == 0 {
		err = fmt.Errorf("Nova was never given %q", plan)
	}
	return turns, err
}

func (w *e2eLiveWorld) patOff() error {
	c := w.cast
	c.P1.Stop()
	if err := errors.Join(codeAwaitOffline(c.Ctx, c.RVURL, c.P1.ID()), w.sign("two")); err != nil {
		return err
	}
	return waitUntil(e2eLiveWait, "Nova to say three", func() error {
		_, err := os.Stat(filepath.Join(w.folder, "three"))
		return err
	})
}

func (w *e2eLiveWorld) patOn() error {
	c := w.cast
	if err := c.startNode(c.F.t, c.P1); err != nil {
		return err
	}
	if err := c.P.Browser.waitOnline(c.Ctx, c.P1.ID()); err != nil {
		return err
	}
	if err := c.openOwnerCtl(c.P, c.P.Browser, c.P1.ID()); err != nil {
		return err
	}
	w.browsers["P"] = c.P.Conns[c.P1.ID()]
	var err error
	if w.pat, err = w.openPage("P"); err != nil {
		return err
	}
	steps, err := w.read(w.pat, proto.LiveRead{Limit: 100})
	if err != nil {
		return err
	}
	w.pat.steps = append(w.pat.steps, steps...)
	return w.await(w.pat, "what Nova said meanwhile", func() bool { return slices.Contains(w.lines(w.pat.steps), "say Three.") })
}

// e2eLiveOnce is the steps of one AI as the page shows them: in the order of n, and one that came twice once.
func e2eLiveOnce(steps []proto.LiveStep) []proto.LiveStep {
	steps = slices.SortedFunc(slices.Values(steps), func(a, b proto.LiveStep) int { return int(a.N - b.N) })
	return slices.CompactFunc(steps, func(a, b proto.LiveStep) bool { return a.N == b.N })
}
