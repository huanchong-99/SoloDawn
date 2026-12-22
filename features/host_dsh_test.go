//go:build acceptance

package features

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["host_dsh"] = hostDSHSteps
	host.Register(host.Listeners, "dsh_heard", func(_ *host.Host, _ host.SessionKey, e host.Event) {
		if hear := dshHeard.Load(); hear != nil {
			(*hear)(e)
		}
	})
}

var (
	fakeDSHOnce sync.Once
	fakeDSHDir  string
	fakeDSHErr  error
)

// TestMain removes the fake DSH after every test of the process. The helper
// re-executions of this binary leave from init, before it, and make nothing.
func TestMain(m *testing.M) {
	code := m.Run()
	if fakeDSHDir != "" {
		os.RemoveAll(fakeDSHDir)
	}
	os.Exit(code)
}

// ensureFakeDSH builds the fake DSH once for the process, since a second test
// of it (-count, or another top-level test) needs the binary the first built.
func ensureFakeDSH() (string, error) {
	fakeDSHOnce.Do(func() {
		dir, err := os.MkdirTemp("", "solodawn-fake-dsh-")
		if err != nil {
			fakeDSHErr = err
			return
		}
		fakeDSHDir = dir
		bin := filepath.Join(dir, hostAgentsExe("dsh"))
		if out, err := exec.Command("go", "build", "-o", bin, "../internal/host/fakecli/dsh").CombinedOutput(); err != nil {
			fakeDSHErr = fmt.Errorf("build fake dsh: %w\n%s", err, out)
		}
	})
	return fakeDSHDir, fakeDSHErr
}

type hostDSHWorld struct {
	cleanup  func(func())
	dir      string
	logPath  string
	found    []proto.HostAgent
	events   []host.Event
	eventsB  []host.Event
	sessionA string
	ask      *host.Ask
	group    *m3World
	task     string
}

func (w *hostDSHWorld) setupEnv(script string) error {
	binDir, err := ensureFakeDSH()
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "solodawn-dsh-acc-")
	if err != nil {
		return err
	}
	w.dir = dir
	w.logPath = filepath.Join(dir, "log")
	w.cleanup(func() { os.RemoveAll(dir) })
	scriptPath := filepath.Join(dir, "dsh.json")
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	w.setEnv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	w.setEnv("SOLODAWN_FAKE_DSH_SCRIPT", scriptPath)
	w.setEnv("SOLODAWN_FAKECLI_LOG", w.logPath)
	return nil
}

func (w *hostDSHWorld) setEnv(key, value string) {
	prev, had := os.LookupEnv(key)
	os.Setenv(key, value)
	w.cleanup(func() {
		if had {
			os.Setenv(key, prev)
			return
		}
		os.Unsetenv(key)
	})
}

func (w *hostDSHWorld) setScript(script string) error {
	return os.WriteFile(filepath.Join(w.dir, "dsh.json"), []byte(script), 0o600)
}

func hostDSHSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &hostDSHWorld{}
	sc.After(func(ctx context.Context, _ *godog.Scenario, _ error) (context.Context, error) {
		if w.group != nil && w.group.activeHost != nil {
			waitHostDormant(w.group.activeHost)
		}
		return ctx, nil
	})
	w.cleanup = afterScenario(sc)

	sc.Step(`^a group with the DSH member "([^"]+)"$`, func(name string) error { return w.givenGroupMember(f, name) })
	sc.Step(`^the group runs its sessions read only$`, w.givenReadOnlyGroup)
	sc.Step(`^"([^"]+)" is given a task, writes "([^"]+)" and submits the task$`, w.whenTaskWritesFile)
	sc.Step(`^"([^"]+)" in the workspace of "([^"]+)" says "([^"]+)"$`, w.givenFile)
	sc.Step(`^"([^"]+)" is given a task, says "([^"]+)", runs "([^"]+)" without success, changes "([^"]+)" to "([^"]+)" and submits the task$`, w.whenTaskWorks)
	sc.Step(`^the home has these steps of the task of "([^"]+)":$`, w.thenSteps)
	sc.Step(`^"([^"]+)" is "([^"]+)" because DSH had no API key$`, w.givenSignInFailed)
	sc.Step(`^"([^"]+)" is given a task, submits it and is closed before its turn ends$`, w.whenClosedAfterSubmit)
	sc.Step(`^the task is done and "([^"]+)" is "([^"]+)"$`, w.thenDoneInState)
	sc.Step(`^"([^"]+)" is given a task and asks to run a command outside its sandbox$`, w.whenTaskAsksForMore)
	sc.Step(`^the task is done, "([^"]+)" is in the workspace of "([^"]+)" and nobody was asked for permission$`, w.thenTaskDone)
	sc.Step(`^DSH is told no, "([^"]+)" goes on and nobody was asked for permission$`, w.thenRefusedQuietly)

	sc.Step(`^a fake DSH binary on PATH advertising its models$`, w.givenModels)
	sc.Step(`^the host probes its agents$`, w.whenProbeAgents)
	sc.Step(`^DSH is discovered with version "([^"]+)", api_key only, takeover none, and (\d+) models$`, w.thenDiscovered)

	sc.Step(`^a fake DSH binary on PATH with an account sign-in and no API key$`, w.givenAccount)
	sc.Step(`^DSH offers "([^"]+)" and is reported as usable$`, w.thenUsableWith)

	sc.Step(`^a fake DSH binary on PATH without a sign-in and without an API key$`, w.givenNotSignedIn)
	sc.Step(`^DSH offers no model and is reported as not usable$`, w.thenNotUsable)

	sc.Step(`^a fake DSH session that has lost its sign-in and its API key$`, w.givenLostSignIn)
	sc.Step(`^a turn runs with the model "([^"]+)"$`, w.whenChosenModel)
	sc.Step(`^the turn is refused as a sign-in problem$`, w.thenLoginInvalid)

	sc.Step(`^a fake DSH session that worked with "DeepSeek-V4-Pro"$`, w.givenOtherModel)
	sc.Step(`^the session goes on with the model left to DSH$`, w.whenDefaultModel)
	sc.Step(`^the turn runs with the first model that DSH lists$`, w.thenResumed)

	sc.Step(`^a fake DSH binary on PATH for two members in one group$`, w.givenTwoMembers)
	sc.Step(`^the two DSH members run turns with different models and Chinese text$`, w.whenTwoMembersRun)
	sc.Step(`^both DSH turns complete with their own model, thinking level and intact UTF-8 text$`, w.thenTwoMembersComplete)

	sc.Step(`^a fake DSH binary on PATH for a first start and a resume$`, w.givenResume)
	sc.Step(`^the DSH session runs a turn, closes, and starts again$`, w.whenResume)
	sc.Step(`^the second start resumes the same DSH session id and completes$`, w.thenResumed)

	sc.Step(`^a fake DSH binary on PATH that accepts cancellation$`, w.givenCancel)
	sc.Step(`^a DSH turn is interrupted$`, w.whenInterrupted)
	sc.Step(`^the DSH turn ends with status "([^"]+)"$`, w.thenEndedWithStatus)

	sc.Step(`^a fake DSH binary on PATH that asks permission for a bash command$`, w.givenPermission)
	sc.Step(`^the DSH turn triggers a permission request and the host allows it$`, w.whenPermissionAllowed)
	sc.Step(`^the host received the command to decide on and the DSH turn completes$`, w.thenPermissionCompleted)

	sc.Step(`^a fake DSH binary on PATH expecting secretary instructions$`, w.givenSecretary)
	sc.Step(`^a DSH secretary session runs its first turn$`, w.whenSecretaryRuns)
	sc.Step(`^the DSH secretary receives the secretary instructions and completes$`, w.thenSecretaryCompleted)
}

// dshListed is what DSH lists for a user with a key, and dshAccountListed what
// it lists for one with an account. The model that a session is started with is
// in neither list.
const (
	dshListed        = `{"value":"[\"deepseek-official\",\"deepseek-flash\"]","name":"DeepSeek-V4.1-Flash"},{"value":"[\"deepseek-official\",\"deepseek-v4-pro\"]","name":"DeepSeek-V4-Pro"}`
	dshAccountListed = `{"value":"[\"deepseek-account\",\"deepseek-flash\"]","name":"DeepSeek-V4.1-Flash"}`
)

// dshModelOption is the model option of a session that uses current.
func dshModelOption(current, listed, account string) string {
	return fmt.Sprintf(`{"id":"model","currentValue":%q,"options":[
		{"group":"deepseek-official","name":"DeepSeek API","options":[%s]},
		{"group":"deepseek-account","name":"DeepSeek Account","options":[%s]}
	]}`, current, listed, account)
}

// dshSetSteps is DSH told to use value, with option as its models afterwards.
func dshSetSteps(value, option, efforts string) string {
	return fmt.Sprintf(`{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"model","value":%q}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[%s,{"id":"reasoning_effort","currentValue":"high","options":[%s]}]}}},`,
		value, option, efforts)
}

func dshSetModelSteps(value, efforts string) string {
	return dshSetSteps(value, dshModelOption(value, dshListed, dshAccountListed), efforts)
}

// dshProbeScript is DSH asked for its models, which lists those of listed and
// account.
func dshProbeScript(listed, account, sets string) string {
	const none = `["deepseek-official","none"]`
	option := dshModelOption(none, `{"value":"[\"deepseek-official\",\"none\"]","name":"none"}`+listed, account)
	return `{"session":"dsh-models","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[` + option + `]}}},
		` + dshSetSteps(none, option, "") + sets + `
		{"dir":"stdin","msg":{"method":"session/close","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{}}},
		{"dir":"eof"}
	]}`
}

func (w *hostDSHWorld) givenModels() error {
	return w.setupEnv(dshProbeScript(","+dshListed, "",
		dshSetModelSteps(`["deepseek-official","deepseek-flash"]`, `{"value":"off"},{"value":"max"}`)+
			dshSetModelSteps(`["deepseek-official","deepseek-v4-pro"]`, `{"value":"low"},{"value":"high"},{"value":"max"}`)))
}

func (w *hostDSHWorld) givenAccount() error {
	return w.setupEnv(dshProbeScript("", dshAccountListed, dshSetModelSteps(`["deepseek-account","deepseek-flash"]`, `{"value":"max"}`)))
}

func (w *hostDSHWorld) givenNotSignedIn() error { return w.setupEnv(dshProbeScript("", "", "")) }

func (w *hostDSHWorld) thenUsableWith(model string) error { return w.offers(true, model) }

func (w *hostDSHWorld) thenNotUsable() error { return w.offers(false) }

// offers checks whether DSH is reported as usable and which models it offers.
func (w *hostDSHWorld) offers(usable bool, models ...string) error {
	for _, a := range w.found {
		if a.Agent == "dsh" && a.LoginOK == usable && slices.EqualFunc(a.Models, models, func(m proto.Model, id string) bool { return m.Model == id }) {
			return nil
		}
	}
	return fmt.Errorf("want dsh usable=%t with the models %q, got %+v", usable, models, w.found)
}

func (w *hostDSHWorld) whenProbeAgents() error {
	h, err := w.newHost()
	if err != nil {
		return err
	}
	w.found, err = h.Agents(context.Background(), true)
	return err
}

func (w *hostDSHWorld) newHost() (*host.Host, error) {
	db, err := store.Open(":memory:")
	if err != nil {
		return nil, err
	}
	w.cleanup(func() { db.Close() })
	key := identity.Key(ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize)))
	h, _, err := host.New(db, key, time.Now)
	if err != nil {
		return nil, err
	}
	w.cleanup(func() { h.Settle() })
	return h, nil
}

func (w *hostDSHWorld) thenDiscovered(version string, count int) error {
	i := slices.IndexFunc(w.found, func(a proto.HostAgent) bool { return a.Agent == "dsh" })
	if i < 0 {
		return fmt.Errorf("dsh not found in %+v", w.found)
	}
	a := w.found[i]
	if a.CLIVersion != version || !slices.Equal(a.Driver.Accounts, []string{"api_key"}) || a.Driver.Takeover != "none" || len(a.Models) != count || !a.LoginOK {
		return fmt.Errorf("unexpected dsh agent: %+v", a)
	}
	return nil
}

func dshSimpleTurnScript(sid, model, effort, text string) string {
	const current = `["deepseek-official","deepseek-v4-flash"]`
	return fmt.Sprintf(`{"session":%q,"steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[%s]}}},
		%s
		{"dir":"stdin","msg":{"method":"session/set_config_option","params":{"configId":"reasoning_effort","value":%q}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session","prompt":[{"type":"text","text":%q}]}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"收到"}}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":6,"result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`, sid, dshModelOption(current, dshListed, dshAccountListed), dshSetModelSteps(current, "")+dshSetModelSteps(model, ""), effort, text)
}

func runOneDSHTurn(l host.Launch, text string) ([]host.Event, error) {
	proc, err := host.Drivers["dsh"].Start(context.Background(), l)
	if err != nil {
		return nil, err
	}
	if err := proc.Turn(text); err != nil {
		proc.Close()
		return nil, err
	}
	var evs []host.Event
	for e := range proc.Events() {
		evs = append(evs, e)
		if e.Kind == host.TurnEnded {
			proc.Close()
		}
	}
	return evs, nil
}

func (w *hostDSHWorld) givenTwoMembers() error {
	return w.setupEnv(dshSimpleTurnScript("dsh-m1", `["deepseek-official","deepseek-flash"]`, "low", "你好，请分析代码"))
}

func (w *hostDSHWorld) whenTwoMembersRun() error {
	var err error
	w.events, err = runOneDSHTurn(host.Launch{
		Folder: w.dir, Level: 1, Shim: []string{"solodawn", "mcp"},
		Model: "deepseek-official/deepseek-flash", Effort: "low",
	}, "你好，请分析代码")
	if err != nil {
		return err
	}
	if err := w.setScript(dshSimpleTurnScript("dsh-m2", `["deepseek-official","deepseek-v4-pro"]`, "max", "请复核方案")); err != nil {
		return err
	}
	w.eventsB, err = runOneDSHTurn(host.Launch{
		Folder: w.dir, Level: 1, Shim: []string{"solodawn", "mcp"},
		Model: "deepseek-official/deepseek-v4-pro", Effort: "max",
	}, "请复核方案")
	return err
}

func (w *hostDSHWorld) thenTwoMembersComplete() error {
	if !hasEnded(w.events, "completed") || !hasEnded(w.eventsB, "completed") {
		return fmt.Errorf("turns did not complete: A=%+v B=%+v", w.events, w.eventsB)
	}
	return nil
}

func (w *hostDSHWorld) givenResume() error {
	return w.setupEnv(`{"session":"dsh-persist-1","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`)
}

func (w *hostDSHWorld) whenResume() error {
	first, err := runOneDSHTurn(host.Launch{Folder: w.dir, Level: 1, Shim: []string{"solodawn", "mcp"}}, "turn 1")
	if err != nil {
		return err
	}
	for _, e := range first {
		if e.Kind == host.Ready {
			w.sessionA = e.Session
		}
	}
	if err := w.setScript(`{"session":"dsh-persist-1","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/resume","params":{"sessionId":"dsh-persist-1"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"dsh-persist-1"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`); err != nil {
		return err
	}
	w.events, err = runOneDSHTurn(host.Launch{Folder: w.dir, Session: w.sessionA, Level: 1, Shim: []string{"solodawn", "mcp"}}, "turn 2")
	return err
}

func (w *hostDSHWorld) thenResumed() error {
	if w.sessionA != "dsh-persist-1" || !hasEnded(w.events, "completed") {
		return fmt.Errorf("resume failed: sid=%q events=%+v", w.sessionA, w.events)
	}
	return nil
}

func (w *hostDSHWorld) givenOtherModel() error {
	const flash, pro = `["deepseek-official","deepseek-flash"]`, `["deepseek-official","deepseek-v4-pro"]`
	w.sessionA = "dsh-persist-1"
	return w.setupEnv(`{"session":"dsh-persist-1","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/resume","params":{"sessionId":"dsh-persist-1"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"configOptions":[` + dshModelOption(pro, dshListed, dshAccountListed) + `]}}},
		` + dshSetModelSteps(pro, "") + dshSetModelSteps(flash, "") + dshSetModelSteps(flash, "") + `
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"dsh-persist-1"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`)
}

func (w *hostDSHWorld) whenDefaultModel() (err error) {
	w.events, err = runOneDSHTurn(host.Launch{Folder: w.dir, Session: w.sessionA, Level: 1, Shim: []string{"solodawn", "mcp"}}, "turn 2")
	return err
}

func (w *hostDSHWorld) givenLostSignIn() error {
	const leftover = `["deepseek-official","deepseek-v4-flash"]`
	option := dshModelOption(leftover, `{"value":"[\"deepseek-official\",\"deepseek-v4-flash\"]","name":"deepseek-v4-flash"}`, "")
	return w.setupEnv(`{"session":"dsh-signed-out","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[` + option + `]}}},
		` + dshSetSteps(leftover, option, "") + `
		{"dir":"eof"}
	]}`)
}

func (w *hostDSHWorld) whenChosenModel(model string) error {
	proc, err := host.Drivers["dsh"].Start(context.Background(), host.Launch{Folder: w.dir, Level: 1, Model: model, Shim: []string{"solodawn", "mcp"}})
	if err != nil {
		return err
	}
	if err := proc.Turn("hello"); err == nil {
		return fmt.Errorf("the turn began without a sign-in")
	}
	for e := range proc.Events() {
		w.events = append(w.events, e)
	}
	return nil
}

func (w *hostDSHWorld) thenLoginInvalid() error {
	if len(w.events) != 1 || w.events[0].Kind != host.LoginInvalid {
		return fmt.Errorf("the sign-in is not blamed: %+v", w.events)
	}
	return nil
}

func (w *hostDSHWorld) givenCancel() error {
	return w.setupEnv(`{"session":"dsh-cancel","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session"}}},
		{"dir":"stdin","msg":{"method":"session/cancel","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"cancelled"}}},
		{"dir":"eof"}
	]}`)
}

func (w *hostDSHWorld) whenInterrupted() error {
	proc, err := host.Drivers["dsh"].Start(context.Background(), host.Launch{Folder: w.dir, Level: 1, Shim: []string{"solodawn", "mcp"}})
	if err != nil {
		return err
	}
	if err := proc.Turn("long task"); err != nil {
		return err
	}
	if err := proc.Interrupt(); err != nil {
		return err
	}
	for e := range proc.Events() {
		w.events = append(w.events, e)
		if e.Kind == host.TurnEnded {
			proc.Close()
		}
	}
	return nil
}

func (w *hostDSHWorld) thenEndedWithStatus(status string) error {
	if !hasEnded(w.events, status) {
		return fmt.Errorf("expected status %q, got %+v", status, w.events)
	}
	return nil
}

func (w *hostDSHWorld) givenPermission() error {
	return w.setupEnv(`{"session":"dsh-perm","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session"}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"$session","update":{"sessionUpdate":"tool_call","toolCallId":"call-1","title":"bash","rawInput":{"command":"touch /tmp/out"}}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":42,"method":"session/request_permission","params":{"sessionId":"$session","toolCall":{"toolCallId":"call-1"},"options":[{"optionId":"allow-once","kind":"allow_once"},{"optionId":"reject-once","kind":"reject_once"}]}}},
		{"dir":"stdin","msg":{"jsonrpc":"2.0","id":42,"result":{"outcome":{"outcome":"selected","optionId":"allow-once"}}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`)
}

func (w *hostDSHWorld) whenPermissionAllowed() error {
	proc, err := host.Drivers["dsh"].Start(context.Background(), host.Launch{Folder: w.dir, Level: 1, Shim: []string{"solodawn", "mcp"}})
	if err != nil {
		return err
	}
	if err := proc.Turn("write file"); err != nil {
		return err
	}
	return w.collectPermission(proc)
}

func (w *hostDSHWorld) collectPermission(proc host.Process) error {
	for e := range proc.Events() {
		w.events = append(w.events, e)
		if e.Kind == host.Asked {
			w.ask = e.Ask
			if err := proc.Answer(e.Ask.ID, true); err != nil {
				return err
			}
		}
		if e.Kind == host.TurnEnded {
			proc.Close()
		}
	}
	return nil
}

func (w *hostDSHWorld) thenPermissionCompleted() error {
	if w.ask == nil || w.ask.Category != "command" || w.ask.Command != "touch /tmp/out" || !hasEnded(w.events, "completed") {
		return fmt.Errorf("permission flow failed: ask=%+v events=%+v", w.ask, w.events)
	}
	return nil
}

// givenGroupMember adds DSH to a group the way a person does: the node finds the
// CLI, then the member joins. Nobody is asked for its account type, since its
// driver allows only one. The turns of these scenarios start in
// the host runtime, which picks the level; the others here start the driver.
func (w *hostDSHWorld) givenGroupMember(f fixtures, name string) error {
	dir, err := ensureFakeDSH()
	if err != nil {
		return err
	}
	f.fakeCLIs = dir
	w.group = &m3World{f: f, cleanup: w.cleanup, tb: scenarioTB{TB: f.t, cleanup: w.cleanup}, groups: map[string]string{}, homeView: newHomeView()}
	caps := &hostCapsWorld{f: f, cleanup: w.cleanup, m3: w.group}
	return s3Run(
		w.group.startCluster,
		func() error { return w.group.createGroup("Website") },
		func() error { return caps.joinAI(name, "dsh") },
	)
}

func (w *hostDSHWorld) givenReadOnlyGroup() error { return w.group.writeSetting("default_level", "1") }

// dshOpenSteps opens a new DSH session up to its first prompt, which has id 3.
func dshOpenSteps() []map[string]any {
	result := func(res any) map[string]any {
		return map[string]any{"dir": "stdout", "msg": map[string]any{"jsonrpc": "2.0", "id": "$id", "result": res}}
	}
	request := func(method string) map[string]any {
		return map[string]any{"dir": "stdin", "msg": map[string]any{"method": method}}
	}
	return slices.Concat([]map[string]any{
		request("initialize"), result(map[string]any{"protocolVersion": 1}),
		request("session/new"), result(map[string]any{"sessionId": "$session", "configOptions": []any{}}),
	}, claudeInitMCP(0), []map[string]any{request("session/prompt")})
}

// startTask gives name a task whose one turn makes the steps of body.
func (w *hostDSHWorld) startTask(name string, body ...map[string]any) error {
	m := w.group
	steps := slices.Concat(dshOpenSteps(), body, []map[string]any{
		{"dir": "stdout", "msg": map[string]any{"jsonrpc": "2.0", "id": 3, "result": map[string]any{"stopReason": "end_turn"}}},
	})
	if err := m.setScript("dsh", map[string]any{"session": "dsh-group", "steps": steps}); err != nil {
		return err
	}
	m4 := &m4World{cluster: m.cluster, activeHost: m.activeHost, ids: m.ids, groupID: proto.ID(m.groups["Website"]), b1: &m4Client{homeView: m.homeView}}
	var err error
	w.task, err = m4.startTaskFor(name, "Write the page", "Write the file and submit the task")
	return err
}

func (w *hostDSHWorld) whenTaskWritesFile(name, file string) error {
	return w.startTask(name, append([]map[string]any{
		{"dir": "dsh-write", "msg": map[string]string{"path": file, "text": "Written by DSH."}},
	}, mcpCallSteps(1, "submit_task", map[string]any{"summary": "Wrote " + file + "."}, map[string]any{"isError": false})...)...)
}

func (w *hostDSHWorld) givenFile(file, name, text string) error {
	workspace, err := aiWorkspace(w.group.root, proto.ID(w.group.groups["Website"]), name)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(workspace, file), []byte(text), 0o600)
}

// whenTaskWorks has the fake DSH make its change when the driver has reported
// that the change is named: the real one leaves the driver a few milliseconds
// to read the file as it was.
func (w *hostDSHWorld) whenTaskWorks(name, words, command, file, text string) error {
	named := make(chan struct{})
	ran := false
	hear := func(e host.Event) {
		switch {
		case e.Kind == host.Did:
			ran = true
		case ran && e.Kind == host.Active:
			ran = false
			close(named)
		}
	}
	dshHeard.Store(&hear)
	w.cleanup(func() { dshHeard.Store(nil) })
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-named:
		case <-r.Context().Done():
		}
	}))
	w.cleanup(server.Close)
	return w.startTask(name, append([]map[string]any{
		dshUpdateStep(map[string]any{"sessionUpdate": "agent_message_chunk", "content": dshText(words)}),
		dshUpdateStep(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "run-1", "title": "bash", "rawInput": map[string]string{"command": command}}),
		dshUpdateStep(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "run-1", "status": "completed",
			"content": []any{map[string]any{"type": "content", "content": dshText("FAIL\n[exit code: 1]")}}}),
		{"dir": "dsh-write", "msg": map[string]string{"path": file, "text": text, "after": server.URL}},
	}, mcpCallSteps(1, "submit_task", map[string]any{"summary": "Changed " + file + "."}, map[string]any{"isError": false})...)...)
}

// dshHeard hears the events of the DSH member of the running scenario.
var dshHeard atomic.Pointer[func(host.Event)]

func dshText(text string) map[string]string { return map[string]string{"type": "text", "text": text} }

func dshUpdateStep(update map[string]any) map[string]any {
	return map[string]any{"dir": "stdout", "msg": map[string]any{"jsonrpc": "2.0", "method": "session/update",
		"params": map[string]any{"sessionId": "$session", "update": update}}}
}

// thenSteps reads the steps from the group's home as a browser does, until it
// has the end of the turn.
func (w *hostDSHWorld) thenSteps(name string, table *godog.Table) error {
	var want []string
	for _, row := range table.Rows[1:] {
		var cells []string
		for _, cell := range row.Cells {
			cells = append(cells, strings.ReplaceAll(cell.Value, "\n", `\n`))
		}
		want = append(want, strings.Join(cells, " | "))
	}
	return waitUntil(10*time.Second, "the steps", func() error {
		got, err := w.liveSteps(name)
		if err == nil && !slices.Equal(got, want) {
			err = fmt.Errorf("the home has\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		return err
	})
}

// liveSteps is every step of the task, the oldest first. Each is asked for on
// its own: only that answer holds the output, the diff or the document.
func (w *hostDSHWorld) liveSteps(name string) ([]string, error) {
	ai := proto.ID(w.group.aiByName[name].ID)
	page, err := w.readLive(proto.LiveRead{AI: ai, Task: proto.ID(w.task), Limit: 100})
	var lines []string
	for _, step := range page {
		one, oneErr := w.readLive(proto.LiveRead{AI: ai, N: step.N, Limit: 1})
		if err = errors.Join(err, oneErr); err != nil {
			return nil, err
		}
		worked := ""
		if step.OK != nil {
			worked = fmt.Sprint(*step.OK)
		}
		lines = append(lines, strings.Join([]string{step.Kind, step.Act, step.Text, worked, strings.ReplaceAll(one[0].More, "\n", `\n`)}, " | "))
	}
	slices.Reverse(lines)
	return lines, err
}

func (w *hostDSHWorld) readLive(req proto.LiveRead) ([]proto.LiveStep, error) {
	m := w.group
	m.nextReq++
	req.Request, req.Group = proto.Request{Type: "live.read", ID: m.nextReq}, proto.ID(m.groups["Website"])
	m.node().Home.LiveRead(m.browserConn, req)
	var answer proto.LiveSteps
	err := m.drainBrowserUntil(5*time.Second, func() bool { return answer.Re == req.ID }, func(raw json.RawMessage) {
		if answer.Re != req.ID {
			json.Unmarshal(raw, &answer)
		}
	})
	return answer.Steps, err
}

func (w *hostDSHWorld) givenSignInFailed(name, state string) error {
	steps := append(dshOpenSteps(), map[string]any{"dir": "stdout", "msg": map[string]any{"jsonrpc": "2.0", "id": 3, "error": map[string]any{"code": -32603, "message": "Internal error: turn failed: llm-deepseek: no API key for provider route"}}})
	if err := w.group.setScript("dsh", map[string]any{"session": "dsh-group", "steps": steps}); err != nil {
		return err
	}
	if err := w.group.whenOwnerPosts("@"+name+" hello", "Website"); err != nil {
		return err
	}
	return w.group.thenAIHasState(name, state, "Website")
}

// whenClosedAfterSubmit lets DSH end the turn only after the host has closed it.
func (w *hostDSHWorld) whenClosedAfterSubmit(name string) error {
	return w.startTask(name, append(mcpCallSteps(1, "submit_task", map[string]any{"summary": "Done."}, map[string]any{"isError": false}), map[string]any{"dir": "eof"})...)
}

func (w *hostDSHWorld) thenDoneInState(name, state string) error {
	done := func() bool { return w.group.tasks[w.task].State == "done" && w.group.aiByName[name].State == state }
	if err := w.group.drainBrowserUntil(10*time.Second, done, nil); err != nil {
		return fmt.Errorf("task is %q and %s is %q: %w", w.group.tasks[w.task].State, name, w.group.aiByName[name].State, err)
	}
	return nil
}

func (w *hostDSHWorld) whenTaskAsksForMore(name string) error {
	return w.startTask(name, append([]map[string]any{
		{"dir": "stdout", "msg": map[string]any{"jsonrpc": "2.0", "id": 42, "method": "session/request_permission", "params": map[string]any{
			"sessionId": "$session", "toolCall": map[string]string{"toolCallId": "call-1"},
			"options": []map[string]string{{"optionId": "allow-once", "kind": "allow_once"}, {"optionId": "reject-once", "kind": "reject_once"}}}}},
		{"dir": "stdin", "msg": map[string]any{"id": 42, "result": map[string]any{"outcome": map[string]string{"outcome": "selected", "optionId": "reject-once"}}}},
	}, mcpPostSteps(1, "I may only read here.")...)...)
}

func (w *hostDSHWorld) thenTaskDone(file, name string) error {
	m := w.group
	if err := m.drainBrowserUntil(10*time.Second, func() bool { return m.tasks[w.task].State == "done" }, nil); err != nil {
		return fmt.Errorf("task is %q: %w", m.tasks[w.task].State, err)
	}
	workspace, err := aiWorkspace(m.root, proto.ID(m.groups["Website"]), name)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(filepath.Join(workspace, file))
	if err != nil {
		return err
	}
	if string(data) != "Written by DSH." {
		return fmt.Errorf("%s holds %q", file, data)
	}
	return w.noApprovalCard()
}

func (w *hostDSHWorld) thenRefusedQuietly(name string) error {
	if err := w.group.thenAIPosts(name, "I may only read here.", "Website"); err != nil {
		return err
	}
	return w.noApprovalCard()
}

func (w *hostDSHWorld) noApprovalCard() error {
	for id, m := range w.group.msgs {
		if m.Kind == "approval" {
			return fmt.Errorf("unexpected approval card %s", id)
		}
	}
	return nil
}

func (w *hostDSHWorld) givenSecretary() error {
	inst := host.Instructions(host.Session{Secretary: true})
	if !strings.Contains(inst, "secretary") {
		return fmt.Errorf("unexpected secretary instructions: %q", inst)
	}
	return w.setupEnv(fmt.Sprintf(`{"session":"dsh-sec","steps":[
		{"dir":"stdin","msg":{"method":"initialize"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"protocolVersion":1}}},
		{"dir":"stdin","msg":{"method":"session/new"}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":"$id","result":{"sessionId":"$session","configOptions":[]}}},
		{"dir":"stdin","msg":{"method":"session/prompt","params":{"sessionId":"$session","prompt":[{"type":"text","text":%q}]}}},
		{"dir":"stdout","msg":{"jsonrpc":"2.0","id":3,"result":{"stopReason":"end_turn"}}},
		{"dir":"eof"}
	]}`, inst+"\nassign task"))
}

func (w *hostDSHWorld) whenSecretaryRuns() error {
	h, err := w.newHost()
	if err != nil {
		return err
	}
	ended := make(chan host.Event, 1)
	hear := func(e host.Event) {
		if e.Kind == host.TurnEnded {
			ended <- e
		}
	}
	dshHeard.Store(&hear)
	w.cleanup(func() { dshHeard.Store(nil) })
	key := host.SessionKey{Group: "g1", Member: "m1"}
	s := host.Session{SessionKey: key, Kind: host.GroupSession, Folder: w.dir, Agent: "dsh", Secretary: true}
	if err := errors.Join(h.Sessions.Create(s), host.Runner.Turn(context.Background(), h, key, "assign task", host.Turn{Kind: host.ItemsTurn})); err != nil {
		return err
	}
	select {
	case e := <-ended:
		w.events = []host.Event{e}
	case <-time.After(10 * time.Second):
		err = errors.New("the secretary's turn has no end after 10 s")
	}
	return err
}

func (w *hostDSHWorld) thenSecretaryCompleted() error {
	if !hasEnded(w.events, "completed") {
		return fmt.Errorf("secretary turn failed: %+v", w.events)
	}
	return nil
}

func hasEnded(evs []host.Event, status string) bool {
	return slices.ContainsFunc(evs, func(e host.Event) bool {
		return e.Kind == host.TurnEnded && e.Status == status
	})
}
