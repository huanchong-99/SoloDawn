//go:build acceptance

package features

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	ossignal "os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestTrailCutsToTheLastTwenty(t *testing.T) {
	var tr trail
	for i := 1; i <= 25; i++ {
		tr.see(fmt.Sprintf("v%d", i))
	}
	got := tr.timedOut(10*time.Second, "the thing").Error()
	want := "timed out after 10s waiting for the thing; saw 25: v6, v7, v8, v9, v10, v11, v12, v13, v14, v15, v16, v17, v18, v19, v20, v21, v22, v23, v24, v25"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestWaitUntilReturnsWhenTheCheckPasses(t *testing.T) {
	if err := waitUntil(time.Second, "now", func() error { return nil }); err != nil {
		t.Fatalf("a passing check failed the wait: %v", err)
	}
}

func TestWaitUntilListsAReadingOnce(t *testing.T) {
	err := waitUntil(time.Millisecond, "a value", func() error { return errors.New("x=1") })
	if want := "timed out after 1ms waiting for a value; saw 1: x=1"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestWaitUntilListsEachNewReading(t *testing.T) {
	calls := 0
	err := waitUntil(time.Millisecond, "a count", func() error {
		calls++
		return fmt.Errorf("%d", calls)
	})
	list := make([]string, calls)
	for i := range list {
		list[i] = fmt.Sprint(i + 1)
	}
	want := fmt.Sprintf("timed out after 1ms waiting for a count; saw %d: %s", calls, strings.Join(list, ", "))
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestWaitUntilEndsAtOnceOnAbort(t *testing.T) {
	boom := errors.New("boom")
	if err := waitUntil(time.Hour, "never", func() error { return abort(boom) }); err != boom {
		t.Fatalf("got %v, want %v", err, boom)
	}
}

func TestRecvWait(t *testing.T) {
	ch := make(chan string, 1)
	ch <- "x"
	w := newWait(time.Second, "a string", nil)
	defer w.stop()
	if got, err := recvWait(w, ch); got != "x" || err != nil {
		t.Fatalf("got %q, %v", got, err)
	}
	var seen trail
	seen.see("t=rows g=g1 seq=1-2")
	late := newWait(time.Millisecond, "a frame", &seen)
	defer late.stop()
	_, err := recvWait(late, ch)
	if want := "timed out after 1ms waiting for a frame; saw 1: t=rows g=g1 seq=1-2"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestFrameBrief(t *testing.T) {
	for raw, want := range map[string]string{
		`{"t":"synced","re":3,"ok":true,"g":"g1","seq":9}`:   "t=synced re=3 g=g1 seq=9",
		`{"t":"rows","g":"g1","rows":[{"seq":4},{"seq":6}]}`: "t=rows g=g1 seq=4-6",
		`{"t":"welcome","re":0}`:                             "t=welcome re=0",
		`not json`:                                           `"not json"`,
		strings.Repeat("x", 100):                             `"` + strings.Repeat("x", 60) + `"`,
	} {
		if got := frameBrief([]byte(raw)); got != want {
			t.Errorf("frameBrief(%.30q) = %q, want %q", raw, got, want)
		}
	}
}

// TestDiagChildNode is the node that TestFailedScenarioLeavesDiagnostics
// starts as a child process; run by itself it does nothing.
func TestDiagChildNode(t *testing.T) {
	data := os.Getenv("SOLODAWN_DIAG_CHILD")
	if data == "" {
		return
	}
	if err := os.WriteFile(filepath.Join(data, "logs", "node.log"), []byte("node line\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stop := make(chan os.Signal, 1)
	ossignal.Notify(stop, os.Interrupt)
	fmt.Fprintln(os.Stderr, "child up")
	<-stop
}

// startDiagChild starts TestDiagChildNode as a node of the scenario.
func startDiagChild(t *testing.T, scratch string, stderr *syncBuffer) error {
	cmd := exec.Command(os.Args[0], "-test.run=^TestDiagChildNode$")
	cmd.Env = append(os.Environ(), "SOLODAWN_DIAG_CHILD="+scratch, fakeCLILog+"="+filepath.Join(scratch, "child.log"))
	cmd.Stderr = stderr
	if _, err := startNodeCmd(t, nil, cmd, "node", scratch, stderr); err != nil {
		return err
	}
	return waitUntil(10*time.Second, "the child node to start", func() error {
		if !strings.Contains(stderr.String(), "child up") {
			return fmt.Errorf("stderr = %q", stderr.String())
		}
		return nil
	})
}

// runDiagSuite runs one scenario that passes and one that fails with a child
// node, and returns what godog printed.
func runDiagSuite(t *testing.T, scratch string) string {
	var out bytes.Buffer
	var stderr syncBuffer
	suite := godog.TestSuite{
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			diagHooks(sc)
			sc.Step(`^the process logs "([^"]*)"$`, func(line string) { log.Print(line) })
			sc.Step(`^a node runs$`, func() error { return startDiagChild(t, scratch, &stderr) })
			sc.Step(`^the scenario fails$`, func() error { return errors.New("boom") })
		},
		Options: &godog.Options{
			Format: "pretty", NoColors: true, Output: &out, Strict: true, Concurrency: 1,
			FeatureContents: []godog.Feature{{Name: "dump.feature", Contents: []byte(`Feature: dump
  Scenario: passes
    Given the process logs "first line"

  Scenario: fails with a node
    Given the process logs "second line"
    And a node runs
    When the scenario fails
`)}},
		},
	}
	if suite.Run() == 0 {
		t.Fatal("the failing scenario passed")
	}
	return out.String()
}

// diagScratch sets up the folders and the fake CLI logs of the child node.
func diagScratch(t *testing.T) (artifacts, scratch string) {
	artifacts, scratch = t.TempDir(), t.TempDir()
	t.Setenv(artifactsIn, artifacts)
	t.Setenv(fakeCLILog, filepath.Join(scratch, "process.log"))
	for path, text := range map[string]string{"process.log": "start claude 1\n", "child.log": "start codex 2\n"} {
		if err := os.WriteFile(filepath.Join(scratch, path), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(scratch, "logs"), 0o700); err != nil {
		t.Fatal(err)
	}
	return artifacts, scratch
}

func TestFailedScenarioLeavesDiagnostics(t *testing.T) {
	artifacts, scratch := diagScratch(t)
	defer diagCapture()()

	printed := runDiagSuite(t, scratch)

	entries, err := os.ReadDir(artifacts)
	if err != nil || len(entries) != 1 || !strings.HasPrefix(entries[0].Name(), "scenario-fails-with-a-node-") {
		t.Fatalf("folders = %v, %v; want the one of the failed scenario", entries, err)
	}
	if !strings.Contains(printed, "diagnostics are in "+artifacts) {
		t.Errorf("the failure does not name the folder:\n%s", printed)
	}
	checkDiagFolder(t, filepath.Join(artifacts, entries[0].Name()))
}

// childDump is what the node's standard error holds: on Windows only what it
// wrote, elsewhere the goroutine dump of the SIGQUIT.
func childDump() string {
	if runtime.GOOS == "windows" {
		return "child up"
	}
	return "SIGQUIT: quit"
}

func checkDiagFolder(t *testing.T, dir string) {
	t.Helper()
	nodes := readFile(t, dir, "nodes.log")
	if !strings.Contains(nodes, "second line") || strings.Contains(nodes, "first line") || !strings.Contains(nodes, "/") {
		t.Errorf("nodes.log = %q, want the lines of the failed scenario with their time", nodes)
	}
	if !regexp.MustCompile(`step passed after \d+m?s: a node runs\n`).MatchString(nodes) || !regexp.MustCompile(`step failed after \d+m?s: the scenario fails\n`).MatchString(nodes) {
		t.Errorf("nodes.log = %q, want each step's time and result", nodes)
	}
	for file, want := range map[string]string{
		"goroutines.txt":       "goroutine ",
		"fakecli.log":          "start claude 1\n",
		"node-0/logs/node.log": "node line\n",
		"node-0/fakecli.log":   "start codex 2\n",
		"node-0/stderr.txt":    childDump(),
	} {
		if got := readFile(t, dir, file); !strings.Contains(got, want) {
			t.Errorf("%s = %q, want it to hold %q", file, got, want)
		}
	}
}

func readFile(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if err != nil {
		t.Error(err)
	}
	return string(raw)
}

func TestRecvCtx(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ch := make(chan int, 1)
		ch <- 7
		if got, err := recvCtx(t.Context(), ch, "a number", nil); got != 7 || err != nil {
			t.Fatalf("got %d, %v", got, err)
		}
		var seen trail
		seen.see("t=rows seq=1")
		late, cancelLate := context.WithTimeout(t.Context(), 50*time.Millisecond)
		defer cancelLate()
		_, err := recvCtx(late, ch, "a number", &seen)
		if want := "timed out after 100ms waiting for a number; saw 1: t=rows seq=1"; err == nil || err.Error() != want {
			t.Fatalf("got %v, want %q", err, want)
		}
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := recvCtx(gone, ch, "a number", nil); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want the cancellation", err)
		}
	})
}

func TestRecvFrameListsTheFramesTaken(t *testing.T) {
	ch := make(chan any, 2)
	ch <- map[string]any{"t": "rows", "g": "g1"}
	var seen trail
	if _, err := recvFrame(ch, time.Second, &seen, briefAny); err != nil {
		t.Fatal(err)
	}
	_, err := recvFrame(ch, time.Millisecond, &seen, briefAny)
	if want := "timed out after 1ms waiting for a frame; saw 1: t=rows g=g1"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestWaitUntilCtx(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		still := func() error { return errors.New("n") }
		if err := waitUntilCtx(t.Context(), time.Millisecond, "x", func() error { return nil }); err != nil {
			t.Fatalf("a passing check failed the wait: %v", err)
		}
		gone, cancel := context.WithCancel(t.Context())
		cancel()
		if err := waitUntilCtx(gone, time.Millisecond, "x", still); !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want the cancellation", err)
		}
		short, cancelShort := context.WithTimeout(t.Context(), 30*time.Millisecond)
		defer cancelShort()
		want := "timed out after 30ms waiting for x; saw 1: n"
		if err := waitUntilCtx(short, time.Millisecond, "x", still); err == nil || err.Error() != want {
			t.Fatalf("got %v, want %q", err, want)
		}
	})
}

// A wait that begins after its deadline says so, instead of a bare "after
// 0s" (A8.1 on Windows, issues.md 2026-12-03).
func TestWaitsThatBeganWithNoTimeLeft(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		spent, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		time.Sleep(1200 * time.Millisecond)
		cases := []struct {
			want  string
			check func() error
		}{
			{"timed out after 0s waiting for a dial: no time was left, its deadline had passed 200ms before the wait began; saw 0: ", func() error {
				return ctxCallErr(spent, time.Now(), "a dial", nil, context.DeadlineExceeded)
			}},
			{"timed out after 0s waiting for a number: no time was left, its deadline had passed 200ms before the wait began; saw 0: ", func() error {
				_, err := recvCtx(spent, make(chan int), "a number", nil)
				return err
			}},
			// waitUntilCtx checks once before it waits.
			{"timed out after 0s waiting for x: no time was left, its deadline had passed 200ms before the wait began; saw 1: n", func() error {
				return waitUntilCtx(spent, time.Millisecond, "x", func() error { return errors.New("n") })
			}},
			{"timed out after 0s waiting for the answer to t=sync re=5: no time was left, its deadline had passed 200ms before the wait began; saw 0: ", func() error {
				_, err := requestWait(spent, timeoutRequester{}, nil, func(id int64) any { return proto.Sync{Request: proto.Request{Type: "sync", ID: id}} })
				return err
			}},
		}
		for _, tc := range cases {
			if err := tc.check(); err == nil || err.Error() != tc.want {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		}
	})
}

// A wait that had a little time and used it says how long, not "0s".
func TestShortCtxWaitIsNotZero(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		short, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
		defer cancel()
		_, err := recvCtx(short, make(chan int), "a number", nil)
		if want := "timed out after 20ms waiting for a number; saw 0: "; err == nil || err.Error() != want {
			t.Fatalf("got %v, want %q", err, want)
		}
	})
}

// A wait given a time already spent says so.
func TestWaitGivenNoTime(t *testing.T) {
	err := waitUntil(-300*time.Millisecond, "y", func() error { return errors.New("n") })
	if want := "timed out after 0s waiting for y: no time was left, its deadline had passed 300ms before the wait began; saw 1: n"; err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

type timeoutRequester struct{}

func (timeoutRequester) Request(ctx context.Context, build func(int64) any) (json.RawMessage, error) {
	build(5)
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestRequestBriefAndCtxCallErr(t *testing.T) {
	checkRequestBrief(t)
	checkCtxCallErr(t)
}

func checkRequestBrief(t *testing.T) {
	cases := []struct {
		sent any
		want string
	}{
		{proto.Hello{Request: proto.Request{Type: "hello", ID: 3}}, "t=hello re=3"},
		{proto.Sync{Request: proto.Request{Type: "sync", ID: 4}, Group: "g1"}, "t=sync re=4 g=g1"},
		{proto.Cmd{Request: proto.Request{Type: "cmd", ID: 9}, Env: proto.Envelope{Payload: `{"t":"group","op":"create","g":"g2"}`}}, "t=cmd/group/create re=9 g=g2"},
		{"raw", `"\"raw\""`},
	}
	for _, tc := range cases {
		if got := requestBrief(tc.sent); got != tc.want {
			t.Errorf("requestBrief(%#v) = %q, want %q", tc.sent, got, tc.want)
		}
	}
}

func checkCtxCallErr(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seen trail
		seen.see("t=rows seq=1")
		late, cancelLate := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancelLate()
		<-late.Done()
		err := ctxCallErr(late, time.Now().Add(-50*time.Millisecond), "the answer to t=sync", &seen, context.DeadlineExceeded)
		if want := "timed out after 100ms waiting for the answer to t=sync; saw 1: t=rows seq=1"; err == nil || err.Error() != want {
			t.Fatalf("got %v, want %q", err, want)
		}
		if got := ctxCallErr(t.Context(), time.Now(), "ok", nil, errors.New("other")); got == nil || got.Error() != "other" {
			t.Fatalf("got %v, want original error", got)
		}
	})
}

func TestRequestWaitTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var seen trail
		seen.see("t=rows seq=1")
		short, cancel := context.WithTimeout(t.Context(), 60*time.Millisecond)
		defer cancel()
		_, err := requestWait(short, timeoutRequester{}, &seen, func(id int64) any {
			return proto.Cmd{Request: proto.Request{Type: "cmd", ID: id}, Env: proto.Envelope{Payload: `{"t":"post","g":"g1"}`}}
		})
		want := "timed out after 100ms waiting for the answer to t=cmd/post re=5 g=g1; saw 1: t=rows seq=1"
		if err == nil || err.Error() != want {
			t.Fatalf("requestWait = %v, want %q", err, want)
		}
	})
}

// The ports of one pick are distinct: Pebble's DNS server and the rendezvous
// were once handed the same port (issues.md).
func TestFreePortsDistinct(t *testing.T) {
	ports, err := freePorts(600)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, port := range ports {
		if seen[port] {
			t.Fatalf("port %s picked twice", port)
		}
		seen[port] = true
	}
}

// When -run skips a scenario subtest, godog still calls ScenarioInitializer
// without running After hooks; homeBoardWorlds must not retain skipped contexts.
func TestHomeBoardDropsSkippedScenarioContext(t *testing.T) {
	var out bytes.Buffer
	initOnly := func(drop bool) {
		godog.TestSuite{
			ScenarioInitializer: func(sc *godog.ScenarioContext) {
				if homeBoard(sc) != homeBoard(sc) {
					t.Fatal("homeBoard returned different worlds for one ScenarioContext")
				}
				if drop {
					dropHomeBoard(sc)
				}
			},
			Options: &godog.Options{Format: "pretty", ShowStepDefinitions: true, NoColors: true, Output: &out},
		}.Run()
	}
	initOnly(false)
	initOnly(false)
	homeBoardMu.Lock()
	kept := len(homeBoardWorlds)
	homeBoardMu.Unlock()
	if kept != 1 {
		t.Fatalf("homeBoardWorlds kept %d skipped contexts without drop, want 1", kept)
	}
	initOnly(true)
	homeBoardMu.Lock()
	after := len(homeBoardWorlds)
	homeBoardMu.Unlock()
	if after != 0 {
		t.Fatalf("homeBoardWorlds kept %d contexts after dropHomeBoard, want 0", after)
	}
}
