//go:build acceptance

package features

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/node"
	"github.com/huanchong-99/SoloDawn/internal/node/nodetest"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// A liveWorkCLI is a CLI that the run may start, and the model it asks for; "" leaves that to the CLI.
type liveWorkCLI struct{ agent, account, model string }

var liveWorkCLIs = []liveWorkCLI{
	{"claude", "personal", ""},
	{"dsh", "api_key", "deepseek-flash"}, // each turn costs money: the cheap model
	{"codex", "personal", ""},
}

const (
	liveWorkDefault = "claude,dsh"
	liveWorkLimit   = 5 * time.Minute // then the test stops the CLI, wherever it is

	liveWorkSentence   = "Split the total evenly between everyone."
	liveWorkCorrection = "No. Everyone pays for what they ordered, and only the tip is split evenly. Change this rule and whatever follows from it."
	liveWorkTask       = "Please start a task for this and do it there. First write docs/rules.md: at most ten lines with the rules for splitting a restaurant bill between friends. One line reads exactly: " +
		liveWorkSentence + "\nThen write split.py, a short Python 3 program that follows these rules, run it once with an example, and submit the task."
)

// TestLiveWork has each CLI do one small task, corrects it once, and reports what of its work a watcher got.
func TestLiveWork(t *testing.T) {
	folder := os.Getenv("SOLODAWN_LIVE_WORK")
	if folder == "" {
		t.Skip("set SOLODAWN_LIVE_WORK to a folder for the run, with the real CLIs signed in; see live_work_live.md")
	}
	clis, err := liveWorkChosen(cmp.Or(os.Getenv("SOLODAWN_LIVE_WORK_CLIS"), liveWorkDefault))
	if err != nil {
		t.Fatal(err)
	}
	for _, cli := range clis {
		t.Run(cli.agent, func(t *testing.T) {
			w, missing, err := startLiveWork(t, folder, "", cli)
			if err != nil {
				t.Fatal(err)
			}
			if missing != "" {
				t.Skip(missing)
			}
			worked := w.work(liveWorkLimit)
			table, err := w.save(folder)
			fmt.Printf("\n%s\n", table)
			if err := errors.Join(worked, err); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func liveWorkChosen(names string) ([]liveWorkCLI, error) {
	var chosen []liveWorkCLI
	for _, name := range strings.Split(names, ",") {
		i := slices.IndexFunc(liveWorkCLIs, func(c liveWorkCLI) bool { return c.agent == name })
		if i < 0 {
			return nil, fmt.Errorf("SOLODAWN_LIVE_WORK_CLIS names %q; the run knows %+v", name, liveWorkCLIs)
		}
		chosen = append(chosen, liveWorkCLIs[i])
	}
	return chosen, nil
}

// liveWork is a group whose home is on one node and whose AI Nova is on another, both in this process so that the
// frames between them can be counted. The CLI has the environment of the test, its HOME included.
type liveWork struct {
	*m5World
	cli    liveWorkCLI
	put    *countedLink
	seen   *liveWatcher
	nova   string
	fix    string // the id of the correction
	quote  string
	sentAt time.Time
	ended  string // how the work ended
}

// countedLink is the connection of Nova's host to the home. It counts the bytes of the steps.
type countedLink struct {
	*node.LocalLink
	bytes atomic.Int64
}

func (l *countedLink) Request(ctx context.Context, build func(int64) any) (json.RawMessage, error) {
	return l.LocalLink.Request(ctx, func(id int64) any {
		frame := build(id)
		if put, ok := frame.(proto.LivePut); ok {
			l.bytes.Add(int64(len(mustMarshalNoEscape(put))))
		}
		return frame
	})
}

// liveWatcher is the connection of one browser that watches the group.
type liveWatcher struct {
	mu    sync.Mutex
	bytes int64
	steps []seenStep
}

type seenStep struct {
	proto.LiveStep
	at time.Time // when it reached the watcher
}

func (s *liveWatcher) Done() <-chan struct{} { return nil }

func (s *liveWatcher) Send(frame any) error {
	live, ok := frame.(proto.Live)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bytes += int64(len(mustMarshalNoEscape(live)))
	for _, step := range live.Steps {
		s.steps = append(s.steps, seenStep{step, time.Now()})
	}
	return nil
}

func (s *liveWatcher) all() []seenStep {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.steps)
}

// startLiveWork makes the group in a new folder below folder, which is deleted at the end. fakes is the folder of the
// scripted CLIs, "" for the real ones. missing says why the CLI cannot be tried here.
func startLiveWork(t *testing.T, folder, fakes string, cli liveWorkCLI) (w *liveWork, missing string, err error) {
	root, err := os.MkdirTemp(folder, cli.agent+"-")
	if err != nil {
		return nil, "", err
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(name, root)
	}
	caps := host.DriverCaps
	t.Cleanup(func() { host.DriverCaps = caps })
	host.DriverCaps = map[string]host.Capabilities{cli.agent: caps[cli.agent]}

	w = &liveWork{m5World: emptyM5World(fixtures{t: t}), cli: cli, seen: &liveWatcher{}}
	w.cleanup = t.Cleanup
	w.cluster = nodetest.Start(t, nodetest.Config{Root: root, BinDir: cmp.Or(fakes, root), Nodes: 2})
	if err := w.startMCPBridge(); err != nil {
		return nil, "", err
	}
	agents, err := w.cluster.Nodes[1].Host.Agents(t.Context(), true)
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(agents, func(a proto.HostAgent) bool { return a.Agent == cli.agent })
	if i < 0 {
		return nil, cli.agent + " is not installed here", nil
	}
	if !agents[i].LoginOK {
		return nil, cli.agent + " is not signed in here", nil
	}
	return w, "", w.join(agents[i])
}

func (w *liveWork) join(agent proto.HostAgent) error {
	n0, n1 := w.cluster.Nodes[0], w.cluster.Nodes[1]
	link := node.AttachLocalAs(n1.Host, n0.Key.ID(), n0.Home, func(l *node.LocalLink) host.Home {
		w.put = &countedLink{LocalLink: l}
		return w.put
	})
	w.cleanup(func() { link.Close() })
	if err := w.createGroup(); err != nil {
		return err
	}
	folder, err := aiWorkspace(w.cluster.Root, proto.ID(w.groupID), "Nova")
	if err != nil {
		return err
	}
	w.workspaces["Nova"] = folder
	if out, err := exec.Command("git", "init", "-q", folder).CombinedOutput(); err != nil {
		return fmt.Errorf("git init: %w: %s", err, out)
	}
	join := map[string]any{"g": w.groupID, "home": n0.Key.ID(), "agent": w.cli.agent, "name": "Nova", "secretary": false, "workspace": folder}
	if w.cli.model != "" {
		// DSH puts the provider before the name.
		i := slices.IndexFunc(agent.Models, func(m proto.Model) bool { return path.Base(m.Model) == w.cli.model })
		if i < 0 {
			return fmt.Errorf("%s offers no %s, only %+v", w.cli.agent, w.cli.model, agent.Models)
		}
		w.cli.model = agent.Models[i].Model
		join["model"] = w.cli.model
	}
	if err := errors.Join(
		w.sendHostCommandOn(n1, link, "agent.set", map[string]any{"agent": w.cli.agent, "account": w.cli.account}),
		w.sendHostCommandOn(n1, link, "host.join", join),
	); err != nil {
		return err
	}
	watching := n0.Home.Attach(w.cluster.Owner.ID(), w.seen)
	w.cleanup(func() { n0.Home.Detach(watching) })
	n0.Home.LiveWatch(watching, proto.LiveWatch{Request: proto.Request{Type: "live.watch", ID: 1}, Group: proto.ID(w.groupID), On: true})
	return w.waitFor("Nova in the group", func() bool {
		w.nova = w.findMemberByName("Nova")
		_, known := n1.Host.Rows.Get(w.groupID, "member", w.nova)
		return w.nova != "" && known
	})
}

// work gives Nova the task, corrects the first document it writes, and returns when the work has ended or limit is
// over. The CLI is stopped with the nodes, at the end of the test.
func (w *liveWork) work(limit time.Duration) error {
	if err := w.ownerPostMain(liveWorkTask, []string{w.nova}); err != nil {
		return err
	}
	for start := time.Now(); w.ended == ""; time.Sleep(20 * time.Millisecond) {
		if time.Since(start) > limit {
			w.ended = fmt.Sprintf("stopped by the test after %v; %s", limit, w.tasksBrief())
			return nil
		}
		if err := w.correct(); err != nil {
			return err
		}
		w.ended = w.end()
	}
	return nil
}

// correct corrects the sentence of the task's text in the first document, once; or another line when the document
// does not have it.
func (w *liveWork) correct() error {
	steps := w.seen.all()
	i := slices.IndexFunc(steps, func(s seenStep) bool { return s.Kind == "doc" })
	if i < 0 || w.fix != "" {
		return nil
	}
	text, err := w.readStep(steps[i].N)
	if err != nil {
		return err
	}
	w.quote = liveWorkSentence
	if !strings.Contains(text, w.quote) {
		lines := strings.Split(strings.TrimSpace(text), "\n")
		w.quote = lines[len(lines)-1]
	}
	at := proto.TextAt{N: steps[i].N, Doc: steps[i].Text, Quote: w.quote}
	w.sentAt = time.Now()
	if err := w.ownerPostBody(liveWorkCorrection, string(steps[i].Task), []string{w.nova}, proto.TextBody{At: &at}); err != nil {
		return err
	}
	return w.waitFor("the correction to show", func() bool {
		w.fix = w.message(func(m proto.MsgRow) bool { return m.Text == liveWorkCorrection }).ID
		return w.fix != ""
	})
}

func (w *liveWork) readStep(n int64) (string, error) {
	re, ch := w.browser.openRequest()
	w.cluster.Nodes[0].Home.LiveRead(w.browser.conn, proto.LiveRead{Request: proto.Request{Type: "live.read", ID: re},
		Group: proto.ID(w.groupID), AI: proto.ID(w.nova), N: n, Limit: 1})
	wt := newWait(10*time.Second, "the document of the first doc step", nil)
	defer wt.stop()
	raw, err := recvWait(wt, ch)
	if err != nil {
		return "", err
	}
	var page proto.LiveSteps
	if err := proto.Decode(raw, &page); err != nil || len(page.Steps) != 1 {
		return "", fmt.Errorf("the home answered %s: %w", raw, err)
	}
	return page.Steps[0].More, nil
}

func (w *liveWork) message(match func(proto.MsgRow) bool) proto.MsgRow {
	msgs := w.browserMessages()
	if i := slices.IndexFunc(msgs, match); i >= 0 {
		return msgs[i]
	}
	return proto.MsgRow{}
}

// end says how the work ended, or "" while it goes on.
func (w *liveWork) end() string {
	w.browser.mu.Lock()
	raw := w.browser.rows["member"][w.nova]
	w.browser.mu.Unlock()
	var nova proto.AIMemberRow
	if err := json.Unmarshal(raw, &nova); err != nil {
		return "Nova's row: " + err.Error()
	}
	if nova.State == "offline" || nova.State == "limited" {
		return fmt.Sprintf("the AI is %s: %s", nova.State, w.lastSystem())
	}
	steps := w.seen.all()
	if len(steps) == 0 || steps[len(steps)-1].Kind != "end" || nova.State == "working" {
		return ""
	}
	if fix := w.fixRow(); w.fix != "" && (fix == nil || fix.Status != "done") {
		return ""
	}
	tasks := w.browserTasks()
	if len(tasks) == 0 {
		return fmt.Sprintf("none: the AI's turn ended as %s before it started one", steps[len(steps)-1].Text)
	}
	if slices.ContainsFunc(tasks, func(t proto.TaskRow) bool { return !slices.Contains([]string{"done", "failed", "cancelled"}, t.State) }) {
		return ""
	}
	return w.tasksBrief()
}

// lastSystem is the newest line that the node wrote itself.
func (w *liveWork) lastSystem() string {
	msgs := w.browserMessages()
	for _, m := range slices.Backward(msgs) {
		if m.Kind == "system" {
			return string(m.Body)
		}
	}
	return "no reason was given"
}

func (w *liveWork) fixRow() *proto.Fix {
	return w.message(func(m proto.MsgRow) bool { return m.ID == w.fix }).Fix
}

// save writes the table of what was measured to folder, and below it each step without its more. It returns the table.
func (w *liveWork) save(folder string) (string, error) {
	table := w.table()
	var out strings.Builder
	fmt.Fprintf(&out, "%s\nThe correction: %s\n\n", table, liveWorkCorrection)
	steps := w.seen.all()
	for _, s := range steps {
		place := "group"
		if s.Task != "" {
			place = "task "
		}
		fmt.Fprintf(&out, "%7.1fs  %s  %s\n", s.at.Sub(steps[0].at).Seconds(), place, strings.ReplaceAll(liveLine(s.LiveStep), "\n", "\n"+strings.Repeat(" ", 17)))
	}
	return table, os.WriteFile(filepath.Join(folder, "live-work-"+w.cli.agent+".md"), []byte(out.String()), 0o600)
}

func (w *liveWork) table() string {
	steps := w.seen.all()
	said, acts, docs := 0, map[string]int{}, map[string]int{}
	for _, s := range steps {
		switch s.Kind {
		case "say":
			said++
		case "act":
			acts[s.Act]++
		case "doc":
			docs[s.Text]++
		}
	}
	rows := [][2]string{
		{w.cli.agent, cmp.Or(w.cli.model, "its own model")},
		{"---", "---"},
		{"paragraphs of words", fmt.Sprint(said)},
		{"actions", liveCounts(acts)},
		{"versions of documents", liveCounts(docs)},
		{"corrected words", cmp.Or(w.quote, "none: no document came, so there was nothing to correct")},
		{"from the correction to the change", w.after(w.changed)},
		{"from the correction to `done`", w.after(w.done)},
		{"the task", w.ended},
	}
	if said+len(acts)+len(docs) == 0 {
		rows = append(rows, [2]string{"NOTE", "only `msg` and `end` steps came: the driver of " + w.cli.agent + " hands on no words and no actions, or the AI did nothing"})
	}
	var span time.Duration
	if len(steps) > 0 {
		span = steps[len(steps)-1].at.Sub(steps[0].at)
	}
	w.seen.mu.Lock()
	pushed := w.seen.bytes
	w.seen.mu.Unlock()
	rows = append(rows,
		[2]string{"from the first step to the last", span.Round(100 * time.Millisecond).String()},
		[2]string{"`live.put` to the home", liveWeight(w.put.bytes.Load(), span)},
		[2]string{"pushes to one watcher", liveWeight(pushed, span)})
	var out strings.Builder
	for _, row := range rows {
		fmt.Fprintf(&out, "| %-33s | %s |\n", row[0], row[1])
	}
	return out.String()
}

func liveCounts(counts map[string]int) string {
	var parts []string
	for _, name := range slices.Sorted(maps.Keys(counts)) {
		parts = append(parts, fmt.Sprintf("%s %d", name, counts[name]))
	}
	return cmp.Or(strings.Join(parts, ", "), "0")
}

func liveWeight(bytes int64, span time.Duration) string {
	if span < 100*time.Millisecond { // too short for a rate
		return fmt.Sprintf("%d bytes", bytes)
	}
	return fmt.Sprintf("%d bytes, %.0f kB an hour", bytes, float64(bytes)/1000/span.Hours())
}

// after is how long after the correction the watcher got the step that match finds.
func (w *liveWork) after(match func(seenStep) bool) string {
	steps := w.seen.all()
	i := slices.IndexFunc(steps, match)
	if w.fix == "" || i < 0 {
		return "it did not come"
	}
	return fmt.Sprintf("%.1f s", steps[i].at.Sub(w.sentAt).Seconds())
}

// changed is the first document sent after Nova was given the correction.
func (w *liveWork) changed(s seenStep) bool {
	steps := w.seen.all()
	given := slices.IndexFunc(steps, func(s seenStep) bool { return s.Kind == "msg" && string(s.Msg) == w.fix })
	return given >= 0 && s.Kind == "doc" && s.N > steps[given].N
}

func (w *liveWork) done(s seenStep) bool {
	fix := w.fixRow()
	return fix != nil && fix.Status == "done" && s.N == fix.N
}
