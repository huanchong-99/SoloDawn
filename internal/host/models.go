package host

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"reflect"
	"slices"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// agtModels lists the models of agent, and reports whether a turn can run:
// false is the answer of a CLI whose user has no credential for any model.
func agtModels(ctx context.Context, agent string) ([]proto.Model, bool) {
	switch driver := Drivers[agent].(type) {
	case interface {
		UsableModels(context.Context) ([]proto.Model, bool)
	}:
		return driver.UsableModels(ctx)
	case interface {
		Models(context.Context) []proto.Model
	}:
		return driver.Models(ctx), true
	}
	return []proto.Model{}, true
}

func probeModels(ctx context.Context, agent string, args []string, read func(*bufio.Reader, *json.Encoder) ([]proto.Model, error)) []proto.Model {
	if models, ok := probeCLI(ctx, agent, args, read); ok {
		return models
	}
	return []proto.Model{}
}

// probeCLI starts the CLI with args, has read talk to it over its standard
// input and output for at most the probe time, and waits for it to exit.
func probeCLI[T any](ctx context.Context, agent string, args []string, read func(*bufio.Reader, *json.Encoder) (T, error)) (T, bool) {
	ctx, cancel := context.WithTimeout(ctx, agtProbeSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, agent, args...)
	detachTerminal(cmd)
	cmd.WaitDelay = commandWaitDelay
	var got T
	in, out, err := startCodexCmd(cmd)
	if err != nil {
		return got, false
	}
	defer treeKiller(cmd)()
	stop := context.AfterFunc(ctx, func() { out.Close() })
	defer stop()
	got, err = read(bufio.NewReader(out), json.NewEncoder(in))
	if err != nil {
		cancel()
	}
	in.Close()
	waitErr := cmd.Wait()
	out.Close()
	return got, err == nil && waitErr == nil
}

type claudeModel struct {
	Value                 string   `json:"value"`
	DisplayName           string   `json:"displayName,omitempty"`
	ResolvedModel         string   `json:"resolvedModel,omitempty"`
	SupportsEffort        bool     `json:"supportsEffort,omitempty"`
	SupportedEffortLevels []string `json:"supportedEffortLevels,omitempty"`
	SupportsFastMode      bool     `json:"supportsFastMode,omitempty"`
}

func readClaudeModels(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
	err := to.Encode(claudeControlReq{"control_request", "models", claudeControlSubtype{"initialize"}})
	if err != nil {
		return nil, err
	}
	var reply struct {
		Type     string `json:"type"`
		Response struct {
			Subtype   string `json:"subtype"`
			RequestID string `json:"request_id"`
			Response  struct {
				Models []claudeModel `json:"models"`
			} `json:"response"`
		} `json:"response"`
	}
	if err := readModelFrame(from, &reply); err != nil {
		return nil, err
	}
	if reply.Type != "control_response" || reply.Response.Subtype != "success" || reply.Response.RequestID != "models" {
		return nil, errors.New("claude: invalid model listing response")
	}
	return claudeModelList(reply.Response.Response.Models)
}

func claudeModelList(list []claudeModel) ([]proto.Model, error) {
	models := []proto.Model{}
	if list == nil {
		return nil, errors.New("claude: missing model list")
	}
	for _, m := range list {
		if !validClaudeModel(m) {
			return nil, errors.New("claude: invalid model entry")
		}
		models = append(models, claudeListedModel(m))
	}
	return models, nil
}

func validClaudeModel(m claudeModel) bool {
	return m.Value != "" && (!m.SupportsEffort || m.SupportedEffortLevels != nil) && !slices.Contains(m.SupportedEffortLevels, "")
}

func claudeListedModel(m claudeModel) proto.Model {
	efforts := []string{}
	if m.SupportsEffort {
		efforts = append(efforts, m.SupportedEffortLevels...)
	}
	return proto.Model{Model: m.Value, Name: cmp.Or(m.DisplayName, m.Value), Efforts: efforts, Fast: proto.True(m.SupportsFastMode), Tier: modelTier(m.ResolvedModel)}
}

type codexModel struct {
	Model                     string `json:"model"`
	DisplayName               string `json:"displayName,omitempty"`
	SupportedReasoningEfforts []struct {
		ReasoningEffort string `json:"reasoningEffort"`
	} `json:"supportedReasoningEfforts"`
	ServiceTiers []json.RawMessage `json:"serviceTiers"`
}

func readCodexModels(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
	if err := codexInitialize(from, to); err != nil {
		return nil, err
	}
	return codexModelPages(from, to)
}

// codexInitialize opens a conversation with Codex's app server, as request 1.
func codexInitialize(from *bufio.Reader, to *json.Encoder) error {
	init := codexRPCRequest{ID: 1, Method: "initialize", Params: map[string]any{"clientInfo": map[string]string{"name": "solodawn", "version": "1"}}}
	var initialized map[string]json.RawMessage
	if err := modelRPC(from, to, init, &initialized); err != nil {
		return err
	}
	return to.Encode(map[string]string{"method": "initialized"})
}

func codexModelPages(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
	models := []proto.Model{}
	params := map[string]any{"includeHidden": false}
	for id := int64(2); ; id++ {
		var page struct {
			Data       []codexModel `json:"data"`
			NextCursor *string      `json:"nextCursor"`
		}
		if err := modelRPC(from, to, codexRPCRequest{ID: id, Method: "model/list", Params: params}, &page); err != nil {
			return nil, err
		}
		if err := checkCodexModels(page.Data); err != nil {
			return nil, err
		}
		for _, m := range page.Data {
			models = append(models, codexListedModel(m))
		}
		if page.NextCursor == nil {
			return models, nil
		}
		params["cursor"] = *page.NextCursor
	}
}

func checkCodexModels(models []codexModel) error {
	if models == nil {
		return errors.New("codex: missing model list")
	}
	for _, m := range models {
		if !validCodexModel(m) {
			return errors.New("codex: invalid model entry")
		}
	}
	return nil
}

func validCodexModel(m codexModel) bool {
	if m.Model == "" || m.SupportedReasoningEfforts == nil || m.ServiceTiers == nil {
		return false
	}
	for _, level := range m.SupportedReasoningEfforts {
		if level.ReasoningEffort == "" {
			return false
		}
	}
	return true
}

func codexListedModel(m codexModel) proto.Model {
	efforts := []string{}
	for _, level := range m.SupportedReasoningEfforts {
		efforts = append(efforts, level.ReasoningEffort)
	}
	return proto.Model{Model: m.Model, Name: cmp.Or(m.DisplayName, m.Model), Efforts: efforts, Fast: proto.True(len(m.ServiceTiers) > 0), Tier: modelTier(m.Model)}
}

func modelRPC(from *bufio.Reader, to *json.Encoder, request codexRPCRequest, result any) error {
	if err := to.Encode(request); err != nil {
		return err
	}
	return readModelRPC(from, request.ID, result)
}

func readModelRPC(from *bufio.Reader, id int64, result any) error {
	for {
		var reply struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Result json.RawMessage `json:"result"`
		}
		if err := readModelFrame(from, &reply); err != nil {
			return err
		}
		if reply.Method != "" {
			continue
		}
		if reply.ID == nil || *reply.ID != id {
			return errors.New("codex: invalid model listing response id")
		}
		return json.Unmarshal(reply.Result, result)
	}
}

func readModelFrame(from *bufio.Reader, result any) error {
	line, err := from.ReadBytes('\n')
	if err != nil {
		return err
	}
	return json.Unmarshal(line, result)
}

// The bounds of a member row's offers (contracts/rows.md section 2) and of
// a member's model and effort (contracts/step-3/profiles.md section 1).
const (
	maxOffers       = 24
	maxOfferEfforts = 8
	maxOfferName    = 100
	maxModelRunes   = 100
	maxEffortRunes  = 32
)

// offersPart remembers, per home device, the connection the host last sent
// offers on and what it sent there for each AI.
type offersPart struct {
	mu   sync.Mutex
	sent map[string]offersSent
}

type offersSent struct {
	home Home
	ais  map[aiGroupKey][]proto.ModelOffer
}

// changed reports whether key has had other offers, or none, on this
// connection to device, and notes these as sent.
func (p *offersPart) changed(device string, home Home, key aiGroupKey, offers []proto.ModelOffer) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sent == nil {
		p.sent = map[string]offersSent{}
	}
	sent := p.sent[device]
	if sent.home != home {
		sent = offersSent{home: home, ais: map[aiGroupKey][]proto.ModelOffer{}}
		p.sent[device] = sent
	}
	last, was := sent.ais[key]
	sent.ais[key] = offers
	return !was || !reflect.DeepEqual(last, offers)
}

// memberOffers is what a member status of an AI carries: what its CLI lists,
// cut to the bounds, with the first status after each hello to its home and
// when the list changed since (contracts/commands.md 1.9). nil when the CLI
// has not been probed yet.
func memberOffers(h *Host, home Home, device, group, member string) *[]proto.ModelOffer {
	models, ok := probedModels(h, memberAgent(h, group, member))
	if !ok {
		return nil
	}
	offers := cutOffers(models)
	if !Part[offersPart](h).changed(device, home, aiGroupKey{group, member}, offers) {
		return nil
	}
	return &offers
}

func probedModels(h *Host, agent string) ([]proto.Model, bool) {
	p := Part[agtPart](h)
	p.mu.Lock()
	defer p.mu.Unlock()
	i := slices.IndexFunc(p.found, func(f agtFound) bool { return f.agent == agent })
	if i < 0 {
		return nil, false
	}
	return p.found[i].models, true
}

func cutOffers(models []proto.Model) []proto.ModelOffer {
	offers := []proto.ModelOffer{}
	for _, m := range models {
		if len(offers) < maxOffers && utf8.RuneCountInString(m.Model) <= maxModelRunes {
			offers = append(offers, proto.ModelOffer{Model: m.Model, Name: cutRunes(m.Name, maxOfferName), Efforts: cutEfforts(m.Efforts)})
		}
	}
	return offers
}

func cutEfforts(efforts []string) []string {
	out := []string{}
	for _, e := range efforts {
		if len(out) < maxOfferEfforts && utf8.RuneCountInString(e) <= maxEffortRunes {
			out = append(out, e)
		}
	}
	return out
}

func cutRunes(s string, n int) string {
	runes := []rune(s)
	return string(runes[:min(n, len(runes))])
}

// pushChangedOffers sends a member status for each local AI whose CLI's
// probed model list changed since the previous probe (contracts/commands.md
// 1.9). The first probe (prev == nil) pushes nothing: the first status after
// hello already carries offers.
func pushChangedOffers(h *Host, part *agtPart, prev, found []agtFound) {
	if prev == nil {
		return
	}
	slots := changedOfferSlots(h, prev, found)
	if len(slots) == 0 {
		return
	}
	part.start(h, "offers_status", func() {
		for _, slot := range slots {
			sendMemberStatus(context.Background(), h, stateOf(h), slot.home, slot.group, slot.member, nil)
		}
	})
}

func changedOfferSlots(h *Host, prev, found []agtFound) []memberHomeSlot {
	var slots []memberHomeSlot
	for _, f := range found {
		if !modelsEqual(prev, f) {
			slots = append(slots, hostedSlots(h, f.agent)...)
		}
	}
	return slots
}

func modelsEqual(list []agtFound, f agtFound) bool {
	i := slices.IndexFunc(list, func(x agtFound) bool { return x.agent == f.agent })
	return i >= 0 && reflect.DeepEqual(list[i].models, f.models)
}
