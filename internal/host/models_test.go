package host

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func TestModelTiers(t *testing.T) {
	for id, want := range map[string]string{
		"gemini-3-pro": "standard", "gpt-6-mini": "light", "MINI.opus": "light",
		"minimax": "standard", "claude/OPUS_5": "strong", "fable": "strong",
		"haiku": "light", "nano": "light", "flash": "light", "lite": "light", "": "standard",
		"émini": "standard", "opus²": "strong",
	} {
		agtEqual(t, modelTier(id), want)
	}
	for _, row := range modelTiers {
		agtEqual(t, row.source, "planning/contracts/step-3/drivers.md#102-the-suggested-tier")
	}
}

func modelReader(text string) *bufio.Reader { return bufio.NewReader(strings.NewReader(text)) }

const claudeModelReply = `{"type":"control_response","response":{"subtype":"success","request_id":"models","response":{"models":[{"value":"default","resolvedModel":"claude-opus-5","displayName":"Default","supportsEffort":true,"supportedEffortLevels":["low","high"],"supportsFastMode":true},{"value":"haiku","resolvedModel":"claude-haiku-5","displayName":"Haiku","supportsEffort":false}]}}}`

func modelWantClaude() []proto.Model {
	return []proto.Model{{Model: "default", Name: "Default", Efforts: []string{"low", "high"}, Fast: true, Tier: "strong"}, {Model: "haiku", Name: "Haiku", Efforts: []string{}, Tier: "light"}}
}

func modelWantCodex() []proto.Model {
	return []proto.Model{{Model: "gpt-6-mini", Name: "Mini", Efforts: []string{"medium", "high"}, Fast: true, Tier: "light"}, {Model: "gpt-6-luna", Name: "Luna", Efforts: []string{}, Tier: "standard"}}
}

func TestClaudeModelsReadFieldsAndDefaults(t *testing.T) {
	var sent bytes.Buffer
	got, err := readClaudeModels(modelReader(claudeModelReply+"\n"), json.NewEncoder(&sent))
	agtCheck(t, err)
	agtEqual(t, got, modelWantClaude())
	agtEqual(t, sent.String(), "{\"type\":\"control_request\",\"request_id\":\"models\",\"request\":{\"subtype\":\"initialize\"}}\n")
	got, err = claudeModelList([]claudeModel{{Value: "id", SupportedEffortLevels: []string{"ignored"}}})
	agtCheck(t, err)
	agtEqual(t, got, []proto.Model{{Model: "id", Name: "id", Efforts: []string{}, Tier: "standard"}})
	got, err = claudeModelList([]claudeModel{})
	agtCheck(t, err)
	agtEqual(t, got, []proto.Model{})
}

func TestClaudeModelsRejectUnknownShapes(t *testing.T) {
	for _, raw := range []string{
		"", "{}\n", "{\n", claudeModelReply,
		strings.Replace(claudeModelReply, "control_response", "other", 1) + "\n",
		strings.Replace(claudeModelReply, "success", "error", 1) + "\n",
		strings.Replace(claudeModelReply, `"request_id":"models"`, `"request_id":"other"`, 1) + "\n",
		`{"type":"control_response","response":{"subtype":"success","request_id":"models","response":{}}}` + "\n",
		strings.Replace(claudeModelReply, `"value":"default"`, `"value":null`, 1) + "\n",
		strings.Replace(claudeModelReply, `"supportsEffort":true`, `"supportsEffort":"yes"`, 1) + "\n",
		strings.Replace(claudeModelReply, `"supportedEffortLevels":["low","high"]`, `"supportedEffortLevels":null`, 1) + "\n",
		strings.Replace(claudeModelReply, `"supportedEffortLevels":["low","high"]`, `"supportedEffortLevels":[null]`, 1) + "\n",
	} {
		_, err := readClaudeModels(modelReader(raw), json.NewEncoder(io.Discard))
		if err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
}

type modelWriteError struct{}

func (modelWriteError) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

type modelFailAfter struct{ left int }

func (w *modelFailAfter) Write(b []byte) (int, error) {
	if w.left == 0 {
		return 0, io.ErrClosedPipe
	}
	w.left--
	return len(b), nil
}

func TestModelRequestWriteFailures(t *testing.T) {
	_, err := readClaudeModels(modelReader(""), json.NewEncoder(modelWriteError{}))
	agtEqual(t, err, io.ErrClosedPipe)
	_, err = readCodexModels(modelReader(""), json.NewEncoder(modelWriteError{}))
	agtEqual(t, err, io.ErrClosedPipe)
	_, err = readCodexModels(modelReader("{\"id\":1,\"result\":{}}\n"), json.NewEncoder(&modelFailAfter{left: 1}))
	agtEqual(t, err, io.ErrClosedPipe)
}

func TestCodexModelShapes(t *testing.T) {
	for _, raw := range []string{
		"", "{}\n", "{\n", `{"id":9,"result":{}}` + "\n", `{"id":2,"error":{"message":"no"}}` + "\n",
		`{"id":2,"result":{}}` + "\n", `{"id":2,"result":{"data":[{}],"nextCursor":null}}` + "\n",
		`{"id":2,"result":{"data":[{"model":"id","serviceTiers":[]}],"nextCursor":null}}` + "\n",
		`{"id":2,"result":{"data":[{"model":"id","supportedReasoningEfforts":[]}],"nextCursor":null}}` + "\n",
		`{"id":2,"result":{"data":[{"model":"id","supportedReasoningEfforts":[{}],"serviceTiers":[]}],"nextCursor":null}}` + "\n",
	} {
		_, err := codexModelPages(modelReader(raw), json.NewEncoder(io.Discard))
		if err == nil {
			t.Fatalf("accepted %q", raw)
		}
	}
	got, err := codexModelPages(modelReader(`{"id":2,"result":{"data":[],"nextCursor":null}}`+"\n"), json.NewEncoder(io.Discard))
	agtCheck(t, err)
	agtEqual(t, got, []proto.Model{})
	agtEqual(t, codexListedModel(codexModel{Model: "id"}), proto.Model{Model: "id", Name: "id", Efforts: []string{}, Tier: "standard"})
}

func TestCodexModelNotificationsAndSecondPageFailure(t *testing.T) {
	var got map[string]string
	err := readModelRPC(modelReader("{\"method\":\"notice\"}\n{\"id\":3,\"result\":{\"status\":\"ok\"}}\n"), 3, &got)
	agtCheck(t, err)
	agtEqual(t, got, map[string]string{"status": "ok"})
	page := `{"id":2,"result":{"data":[{"model":"gpt-6-mini","supportedReasoningEfforts":[],"serviceTiers":[]}],"nextCursor":"next"}}`
	models, err := codexModelPages(modelReader(page+"\n{\"id\":3,\"result\":{}}\n"), json.NewEncoder(io.Discard))
	agtErrText(t, err, "codex: missing model list")
	agtEqual(t, models, []proto.Model(nil))
}

func TestModelProbeCancellationWhileReading(t *testing.T) {
	modelBinaries(t)
	modelScript(t, "claude", `{"session":"models","steps":[{"dir":"stdin","msg":{"type":"control_request"}},{"dir":"stdin","msg":{"wait":true}}]}`)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	read := func(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
		cancel()
		return readClaudeModels(from, to)
	}
	agtEqual(t, probeModels(ctx, "claude", nil, read), []proto.Model{})
	agtEqual(t, ctx.Err(), context.Canceled)
}

func modelBinaries(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	out, err := exec.Command("go", "build", "-o", dir+string(os.PathSeparator), "./fakecli/claude", "./fakecli/codex").CombinedOutput()
	if err != nil {
		t.Fatalf("build fake CLIs: %s: %v", out, err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("SOLODAWN_FAKECLI_LOG", filepath.Join(t.TempDir(), "log"))
	return dir
}

func modelScript(t *testing.T, agent, text string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "script.json")
	agtCheck(t, os.WriteFile(path, []byte(text), 0600))
	t.Setenv("SOLODAWN_FAKE_"+strings.ToUpper(agent)+"_SCRIPT", path)
}

func TestModelDiscoveryWithFakeCLIs(t *testing.T) {
	modelBinaries(t)
	for agent, want := range map[string][]proto.Model{"claude": modelWantClaude(), "codex": modelWantCodex()} {
		t.Setenv("SOLODAWN_FAKE_"+strings.ToUpper(agent)+"_SCRIPT", filepath.Join("fakecli", "testdata", agent+"-models.json"))
		agtEqual(t, agtModels(t.Context(), agent), want)
		modelScript(t, agent, `{"session":"models","steps":[],"exit":1}`)
		agtEqual(t, agtModels(t.Context(), agent), []proto.Model{})
	}
	modelScript(t, "claude", `{"session":"models","steps":[{"dir":"stdout","msg":`+claudeModelReply+`},{"dir":"stdin","msg":{"type":"control_request"}},{"dir":"eof"}],"exit":1}`)
	agtEqual(t, agtModels(t.Context(), "claude"), []proto.Model{})
	agtEqual(t, agtModels(t.Context(), "opencode"), []proto.Model{})
	agtEqual(t, agtModels(t.Context(), "qwen"), []proto.Model{})
	agtEqual(t, agtModels(t.Context(), "absent"), []proto.Model{})
}

func TestModelProbeFailures(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()
	agtEqual(t, probeModels(ctx, "absent-model-cli", nil, readClaudeModels), []proto.Model{})
	modelBinaries(t)
	modelScript(t, "claude", `{"session":"models","steps":[{"dir":"eof"}]}`)
	readFail := func(*bufio.Reader, *json.Encoder) ([]proto.Model, error) { return nil, errors.New("read failed") }
	agtEqual(t, probeModels(t.Context(), "claude", nil, readFail), []proto.Model{})
}

func TestModelDiscoveryCacheAndRefresh(t *testing.T) {
	dir := modelBinaries(t)
	t.Setenv("PATH", agtIsolatedPath(dir))
	modelScript(t, "claude", `{"session":"models","steps":[{"dir":"stdin","msg":{"type":"control_request"}},{"dir":"stdout","msg":`+claudeModelReply+`},{"dir":"eof"}]}`)
	modelScript(t, "codex", `{"session":"models","exit":1}`)
	h, _ := seamHost(t, seamStore(t))
	now := time.UnixMilli(1763600000000)
	h.Now = func() time.Time { return now }
	first, err := h.Agents(t.Context(), false)
	agtCheck(t, err)
	agtEqual(t, first[0].Models, modelWantClaude())
	modelScript(t, "claude", `{"session":"models","exit":1}`)
	now = now.Add(59 * time.Second)
	cached, err := h.Agents(t.Context(), false)
	agtCheck(t, err)
	agtEqual(t, cached, first)
	fresh, err := h.Agents(t.Context(), true)
	agtCheck(t, err)
	first[0].Models = []proto.Model{}
	agtEqual(t, fresh, first)
	now = now.Add(time.Minute)
	again, err := h.Agents(t.Context(), false)
	agtCheck(t, err)
	agtEqual(t, again, fresh)
	h.Settle()
}

// The host cuts what a CLI lists to the bounds of a member row's offers before
// it sends them: an id or a level too long to name anything is left out before
// the counting, a name is cut (contracts/commands.md 1.9).
func TestCutOffersToTheBounds(t *testing.T) {
	efforts := []string{strings.Repeat("e", 33), strings.Repeat("e", 32), "1", "2", "3", "4", "5", "6", "7", "8"}
	models := []proto.Model{
		{Model: strings.Repeat("m", 101), Name: "too long", Efforts: []string{}},
		{Model: strings.Repeat("é", 100), Name: strings.Repeat("ñ", 101), Efforts: efforts},
	}
	for i := range 30 {
		models = append(models, proto.Model{Model: fmt.Sprintf("model-%d", i), Name: "Model", Efforts: nil})
	}
	offers := cutOffers(models)
	agtEqual(t, len(offers), maxOffers)
	agtEqual(t, offers[0], proto.ModelOffer{Model: strings.Repeat("é", 100), Name: strings.Repeat("ñ", 100), Efforts: append([]string{strings.Repeat("e", 32)}, efforts[2:9]...)})
	agtEqual(t, offers[1], proto.ModelOffer{Model: "model-0", Name: "Model", Efforts: []string{}})
	agtEqual(t, offers[23].Model, "model-22")
	agtEqual(t, cutOffers(nil), []proto.ModelOffer{})
}

// offers go with the first member status of each AI after each hello to its
// home, once the CLI has been probed, and again when the list changed.
func TestOffersGoWithTheFirstStatusOfEachConnection(t *testing.T) {
	h, rh, _, _ := setupRunEnv(t)
	for _, member := range []string{runAI1, runAI2} {
		agtCheck(t, h.Sessions.Create(makeRunSession(SessionKey{Group: runGroup1, Member: member}, GroupSession, runFolder("repo"))))
	}
	status := func(member string) *[]proto.ModelOffer {
		t.Helper()
		agtCheck(t, sendMemberStatus(t.Context(), h, nil, "home-dev", runGroup1, member, nil))
		var got proto.MemberStatus[any]
		agtCheck(t, proto.Decode([]byte(rh.waitCmd(t).raw), &got))
		return got.Offers
	}
	agtEqual(t, status(runAI1), (*[]proto.ModelOffer)(nil))
	Part[agtPart](h).storeCache(h.Now().Add(time.Minute), []agtFound{{agent: "claude", models: []proto.Model{{Model: "opus", Name: "Opus", Efforts: []string{"high"}}}}})
	want := &[]proto.ModelOffer{{Model: "opus", Name: "Opus", Efforts: []string{"high"}}}
	agtEqual(t, status(runAI1), want)
	agtEqual(t, status(runAI1), (*[]proto.ModelOffer)(nil))
	agtEqual(t, status(runAI2), want)
	Part[agtPart](h).storeCache(h.Now().Add(time.Minute), []agtFound{{agent: "claude", models: []proto.Model{}}})
	agtEqual(t, status(runAI1), &[]proto.ModelOffer{})
	agtEqual(t, status(runAI1), (*[]proto.ModelOffer)(nil))
	again := newRunHome("local")
	agtEqual(t, memberOffers(h, again, "home-dev", runGroup1, runAI1), &[]proto.ModelOffer{})
	agtEqual(t, memberOffers(h, again, "home-dev", runGroup1, runAI1), (*[]proto.ModelOffer)(nil))
	agtEqual(t, memberOffers(h, again, "home-other", runGroup1, runAI1), &[]proto.ModelOffer{})
}

// A CLI whose model list changes on a manual refresh or a background reprobe
// sends a member status with the new offers for each of its local AIs, and
// none for an AI whose CLI did not change (contracts/commands.md 1.9).
func TestOffersPushOnRefreshAndReprobe(t *testing.T) {
	h, rh, _, _ := setupRunEnv(t)
	Drivers = map[string]Driver{"claude": claudeDriver{}, "codex": codexDriver{}}
	dir := modelBinaries(t)
	t.Setenv("PATH", agtIsolatedPath(dir))
	claudeWith := `{"session":"models","steps":[{"dir":"stdin","msg":{"type":"control_request"}},{"dir":"stdout","msg":` + claudeModelReply + `},{"dir":"eof"}]}`
	modelScript(t, "claude", claudeWith)
	modelScript(t, "codex", `{"session":"models","exit":1}`)
	s1 := makeRunSession(SessionKey{Group: runGroup1, Member: runAI1}, GroupSession, runFolder("repo"))
	s2 := makeRunSession(SessionKey{Group: runGroup1, Member: runAI2}, GroupSession, runFolder("repo"))
	s2.Agent = "codex"
	agtCheck(t, h.Sessions.Create(s1))
	agtCheck(t, h.Sessions.Create(s2))
	now := time.UnixMilli(1763600000000)
	h.Now = func() time.Time { return now }
	readStatus := func() proto.MemberStatus[any] {
		t.Helper()
		var got proto.MemberStatus[any]
		agtCheck(t, proto.Decode([]byte(rh.waitCmd(t).raw), &got))
		return got
	}
	wantClaude := cutOffers(modelWantClaude())
	// The first probe (prev == nil) pushes no member status: the first status
	// after hello already carries offers.
	_, err := h.Agents(t.Context(), false)
	agtCheck(t, err)
	Part[agtPart](h).wg.Wait()
	agtEqual(t, len(rh.cmds), 0)
	// Unchanged refresh sends no member status.
	_, err = h.Agents(t.Context(), true)
	agtCheck(t, err)
	Part[agtPart](h).wg.Wait()
	agtEqual(t, len(rh.cmds), 0)
	// Changed list on refresh pushes only the changed CLI's AI.
	modelScript(t, "claude", `{"session":"models","exit":1}`)
	_, err = h.Agents(t.Context(), true)
	agtCheck(t, err)
	Part[agtPart](h).wg.Wait()
	st := readStatus()
	agtEqual(t, st.ID, proto.ID(runAI1))
	agtEqual(t, st.Offers, &[]proto.ModelOffer{})
	agtEqual(t, len(rh.cmds), 1)
	// Changed list on background reprobe after 60 s pushes only the changed CLI's AI.
	modelScript(t, "claude", claudeWith)
	now = now.Add(time.Minute)
	_, err = h.Agents(t.Context(), false)
	agtCheck(t, err)
	Part[agtPart](h).wg.Wait()
	st = readStatus()
	agtEqual(t, st.ID, proto.ID(runAI1))
	agtEqual(t, st.Offers, &wantClaude)
	agtEqual(t, len(rh.cmds), 2)
	// An agent absent from prev is treated as changed.
	agtEqual(t, modelsEqual([]agtFound{{agent: "codex"}}, agtFound{agent: "claude"}), false)
	// After Settle, neither reprobe nor a changed refresh starts background work.
	h.Settle()
	Part[agtPart](h).start(h, "after_settle", func() { t.Error("started after settle") })
	modelScript(t, "claude", `{"session":"models","exit":1}`)
	_, err = h.Agents(t.Context(), true)
	agtCheck(t, err)
	now = now.Add(time.Minute)
	_, err = h.Agents(t.Context(), false)
	agtCheck(t, err)
	agtEqual(t, len(rh.cmds), 2)
}

// memberOffers reads probedModels and updates offersPart atomically so a
// concurrent probe update cannot let an older offers list overwrite a newer one.
func TestMemberOffersSnapshotAndChangedAreAtomic(t *testing.T) {
	h, _, _, _ := setupRunEnv(t)
	agtCheck(t, h.Sessions.Create(makeRunSession(SessionKey{Group: runGroup1, Member: runAI1}, GroupSession, runFolder("repo"))))
	home := newRunHome("local")
	oldModels := []proto.Model{{Model: "opus", Name: "Opus", Efforts: []string{"high"}}}
	newModels := []proto.Model{{Model: "sonnet", Name: "Sonnet", Efforts: []string{"medium"}}}
	Part[agtPart](h).storeCache(h.Now().Add(time.Minute), []agtFound{{agent: "claude", models: oldModels}})

	gotOld := make(chan struct{})
	proceed := make(chan struct{})
	paused := false
	prevRead := readProbedModels
	t.Cleanup(func() { readProbedModels = prevRead })
	readProbedModels = func(h *Host, agent string) ([]proto.Model, bool) {
		models, ok := prevRead(h, agent)
		if !paused {
			paused = true
			close(gotOld)
			<-proceed
		}
		return models, ok
	}

	var got1 *[]proto.ModelOffer
	done1 := make(chan struct{})
	go func() {
		defer close(done1)
		got1 = memberOffers(h, home, "home-dev", runGroup1, runAI1)
	}()
	<-gotOld
	Part[agtPart](h).storeCache(h.Now().Add(2*time.Minute), []agtFound{{agent: "claude", models: newModels}})

	var got2 *[]proto.ModelOffer
	done2 := make(chan struct{})
	p := Part[offersPart](h)
	if p.mu.TryLock() {
		p.mu.Unlock()
		got2 = memberOffers(h, home, "home-dev", runGroup1, runAI1)
		close(done2)
		close(proceed)
	} else {
		go func() {
			defer close(done2)
			got2 = memberOffers(h, home, "home-dev", runGroup1, runAI1)
		}()
		close(proceed)
	}
	<-done1
	<-done2

	wantOld := cutOffers(oldModels)
	wantNew := cutOffers(newModels)
	agtEqual(t, got1, &wantOld)
	agtEqual(t, got2, &wantNew)
	agtEqual(t, memberOffers(h, home, "home-dev", runGroup1, runAI1), (*[]proto.ModelOffer)(nil))
}
