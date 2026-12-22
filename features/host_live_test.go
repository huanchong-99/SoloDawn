//go:build acceptance

package features

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() { stepSets["host_live"] = hostLiveSteps }

// liveHome is a home that takes live.put, as answer says.
type liveHome struct {
	*hlHome
	puts   []proto.LivePut
	answer func() (json.RawMessage, error)
}

func newLiveHome() *liveHome {
	taken := func() (json.RawMessage, error) { return json.RawMessage(`{"re":1,"ok":true}`), nil }
	return &liveHome{hlHome: newHLHome(3), answer: taken}
}

func (l *liveHome) Request(ctx context.Context, build func(int64) any) (json.RawMessage, error) {
	put, ok := build(1).(proto.LivePut)
	if !ok {
		return l.hlHome.Request(ctx, build)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.puts = append(l.puts, put)
	return l.answer()
}

func (l *liveHome) steps() []proto.LiveStep {
	l.mu.Lock()
	defer l.mu.Unlock()
	var steps []proto.LiveStep
	for _, put := range l.puts {
		steps = append(steps, put.Steps...)
	}
	return steps
}

func (l *liveHome) asked() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.puts)
}

// liveScene is one AI whose CLI is the test. folder is as the test made it;
// the host has it with its symbolic links resolved.
type liveScene struct {
	h          *host.Host
	drv        *hlDriver
	device     string
	home, back *liveHome // back is the home after it has connected again
	folder     string
	task       string // the task whose session did reports for, "" for the group session
}

func hostLiveSteps(sc *godog.ScenarioContext, f fixtures) {
	cleanup := afterScenario(sc)
	s := &liveScene{}
	sc.Step(`^an AI works in its folder and its home takes live work$`, func() error { return s.start(f.t, cleanup) })
	sc.Step(`^the connection breaks while the home takes the next steps$`, func() {
		s.home.answer = func() (json.RawMessage, error) {
			s.home.stop()
			return nil, errors.New("the connection ended")
		}
	})
	sc.Step(`^the home of the AI refuses live work$`, func() {
		s.home.answer = func() (json.RawMessage, error) {
			return json.RawMessage(accJSON(proto.ErrorResponse{Re: 1, Err: proto.WireError{Code: "bad_request", Message: "unknown request"}})), nil
		}
	})
	sc.Step(`^the home gives the working AI a message$`, func() error {
		pushHLMention(s.h, s.device, hlAI1, 1)
		return s.wait("the turn", func() bool { return s.drv.turnCount() == 1 })
	})
	sc.Step(`^the AI says "([^"]+)", edits "([^"]+)" and runs "([^"]+)" without success$`, func(words, file, command string) {
		s.did(host.Event{Kind: host.Said, Words: words},
			s.edit(file, "even\n", "@@ -1 +1 @@\n-even\n+own\n"),
			host.Event{Kind: host.Did, Action: &host.Action{Act: "run", Name: command, Out: "FAIL\n"}})
	})
	sc.Step(`^the turn of the AI ends "([^"]+)"$`, func(status string) {
		s.drv.proc(0).emit(host.Event{Kind: host.TurnEnded, Status: status})
	})
	sc.Step(`^the AI changes its document "([^"]+)" from "([^"]+)" to "([^"]+)"$`, func(name, before, after string) error {
		err := s.write(name, after)
		s.did(s.edit(name, before, "@@ -1 +1 @@\n-"+before+"\n+"+after+"\n"))
		return err
	})
	sc.Step(`^the AI works on a task, and its folder holds the documents "([^"]+)" and "([^"]+)"$`, s.startTask)
	sc.Step(`^a command of the AI writes "([^"]+)", changes "([^"]+)" and moves "([^"]+)" to "([^"]+)"$`, func(written, changed, from, to string) error {
		err := errors.Join(s.write(written, "Written."), s.write(changed, "Changed."),
			os.Rename(filepath.Join(s.folder, from), filepath.Join(s.folder, to)))
		s.did(host.Event{Kind: host.Did, Action: &host.Action{Act: "run", Name: "make docs", OK: true}})
		return err
	})
	sc.Step(`^a command of the AI checks out "([^"]+)" and (\d+) documents more$`, func(name string, more int) error {
		// The edit before it is sent first: of two versions within half a second only the later one would be.
		err := s.wait("the edit", func() bool { return len(s.home.steps()) == 3 })
		err = errors.Join(err, s.write(name, "Checked out."))
		for i := range more {
			err = errors.Join(err, s.write(fmt.Sprintf("%d.md", i), "Checked out."))
		}
		s.did(host.Event{Kind: host.Did, Action: &host.Action{Act: "run", Name: "git checkout", OK: true}})
		return err
	})
	sc.Step(`^the turn of the task ends$`, func() { s.did(host.Event{Kind: host.TurnEnded, Status: "completed"}) })
	sc.Step(`^the last step counts (\d+) edits$`, func(edits int) error {
		steps := s.home.steps()
		return homeLiveSame(fmt.Sprint(*steps[len(steps)-1].Edits), fmt.Sprint(edits))
	})
	sc.Step(`^the AI runs a command that prints an access key, and changes the file "([^"]+)"$`, func(file string) {
		key := "sk-" + strings.Repeat("a1", 16)
		s.did(host.Event{Kind: host.Did, Action: &host.Action{Act: "run", Name: "show-key", OK: true, Out: "key: " + key + "\n"}},
			s.edit(file, "", "+KEY="+key+"\n"))
	})
	sc.Step(`^the AI runs a command with (\d+) lines of output, once with success and once without$`, func(lines int) {
		for _, ok := range []bool{true, false} {
			s.did(host.Event{Kind: host.Did, Action: &host.Action{Act: "run", Name: "make", OK: ok, Out: strings.Repeat("ok\n", lines) + "end"}})
		}
	})
	sc.Step(`^the outputs the home has are the last (\d+) and the last (\d+) bytes$`, s.hasOutputs)
	sc.Step(`^the AI says "([^"]+)"$`, func(words string) {
		s.did(host.Event{Kind: host.Said, Words: words})
		time.Sleep(time.Second) // twice as long as a step waits
	})
	sc.Step(`^the home of the AI is connected again$`, func() {
		s.back = newLiveHome()
		s.h.Attach(s.device, s.back)
	})
	sc.Step(`^the home has these steps of the AI, each later than the one before:$`, s.hasSteps)
	sc.Step(`^the last step names that message and counts 1 edit$`, func() error {
		steps := s.home.steps()
		given, end := steps[0], steps[len(steps)-1]
		if len(end.Msgs) != 1 || given.Msg == "" || end.Msgs[0] != given.Msg || *end.Edits != 1 {
			return fmt.Errorf("the message is %q, the end %s", given.Msg, accJSON(end))
		}
		return nil
	})
	sc.Step(`^the home has the step "([^"]+)" once from each connection, as the same step$`, func(words string) error {
		if err := s.wait("the step again", func() bool { return s.back.asked() == 1 }); err != nil {
			return err
		}
		first, again := accJSON(s.home.steps()), accJSON(s.back.steps())
		if first != again || len(s.back.steps()) != 1 || s.back.steps()[0].Text != words {
			return fmt.Errorf("first %s, then %s", first, again)
		}
		return nil
	})
	sc.Step(`^the home was asked once$`, func() error {
		if n := s.home.asked(); n != 1 {
			return fmt.Errorf("the home was asked %d times", n)
		}
		return nil
	})
	sc.Step(`^the home that is back has only "([^"]+)"$`, func(words string) error {
		if steps := s.back.steps(); len(steps) != 1 || steps[0].Text != words {
			return fmt.Errorf("steps %s", accJSON(steps))
		}
		return nil
	})
}

func (s *liveScene) start(suiteT *testing.T, cleanup func(func())) error {
	cleanup(saveHLHooks())
	s.drv = &hlDriver{}
	installHLHooks(s.drv)
	db, h, _, homeKey, err := openHLHost(suiteT.TempDir(), time.Now, 60)
	if err != nil {
		return err
	}
	cleanup(func() { db.Close() })
	s.h, s.device, s.home, s.folder = h, homeKey.ID(), newLiveHome(), suiteT.TempDir()
	cleanup(func() {
		s.home.stop()
		h.Settle()
	})
	folder, err := filepath.EvalSymlinks(s.folder)
	if err != nil {
		return err
	}
	h.Attach(s.device, s.home)
	key := host.SessionKey{Group: hlGroup, Member: hlAI1}
	return h.Sessions.Create(host.Session{SessionKey: key, Kind: host.GroupSession, Folder: folder, Agent: "claude", Home: s.device, Name: "Claude Code"})
}

// startTask begins a turn of a task session of the AI, with these documents in its folder.
func (s *liveScene) startTask(first, second string) error {
	s.task = hlTask1
	group, _ := s.h.Sessions.Get(host.SessionKey{Group: hlGroup, Member: hlAI1})
	group.Task, group.Kind = s.task, host.TaskSession
	err := errors.Join(s.write(first, first+" as it was."), s.write(second, second+" as it was."), s.h.Sessions.Create(group))
	s.did(host.Event{Kind: host.TurnBegan})
	return err
}

func (s *liveScene) write(name, text string) error {
	return os.WriteFile(filepath.Join(s.folder, name), []byte(text), 0o600)
}

// did reports events of the AI as its driver's process would.
func (s *liveScene) did(events ...host.Event) {
	for _, e := range events {
		s.h.Report(host.SessionKey{Group: hlGroup, Member: hlAI1, Task: s.task}, e)
	}
}

func (s *liveScene) edit(name, before, diff string) host.Event {
	return host.Event{Kind: host.Did, Action: &host.Action{Act: "edit", Path: filepath.Join(s.folder, name), OK: true, Before: before, Diff: diff}}
}

func (s *liveScene) wait(what string, done func() bool) error {
	return waitUntil(10*time.Second, what, func() error {
		if !done() {
			return fmt.Errorf("steps %s", accJSON(s.home.steps()))
		}
		return nil
	})
}

// hasOutputs counts an output in bytes of JSON text. A line counts 4 bytes
// there, so a cut between two characters may leave out up to 3.
func (s *liveScene) hasOutputs(worked, failed int) error {
	if err := s.wait("the two commands", func() bool { return len(s.home.steps()) == 2 }); err != nil {
		return err
	}
	for i, limit := range []int{worked, failed} {
		more := s.home.steps()[i].More
		if n := len(accJSON(more)); n > limit || n < limit-3 || !strings.HasSuffix(more, "ok\nend") {
			return fmt.Errorf("output %d has %d bytes, want %d: %.20q", i+1, n, limit, more)
		}
	}
	return nil
}

func (s *liveScene) hasSteps(table *godog.Table) error {
	rows := table.Rows[1:]
	if err := s.wait("the steps", func() bool { return len(s.home.steps()) >= len(rows) }); err != nil {
		return err
	}
	last := int64(0)
	for i, step := range s.home.steps() {
		got := strings.Join([]string{step.Kind, step.Act, step.Text, strings.ReplaceAll(step.More, "\n", `\n`)}, " | ")
		want := ""
		if i < len(rows) {
			cells := rows[i].Cells
			want = strings.Join([]string{cells[0].Value, cells[1].Value, cells[2].Value, strings.ReplaceAll(cells[3].Value, "\n", `\n`)}, " | ")
		}
		if got != want || step.N <= last || step.AI != hlAI1 {
			return fmt.Errorf("step %d is %q at %d of %s, want %q after %d", i+1, got, step.N, step.AI, want, last)
		}
		last = step.N
	}
	return nil
}
