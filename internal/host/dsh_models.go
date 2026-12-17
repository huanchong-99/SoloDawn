package host

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/host/workspaces"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// dshProbePatch keeps a probe's session out of the user's DSH, and starts it
// with a model that no provider has: DSH adds the model in use to its list when
// the list lacks it, and lists a provider's own only with a credential for it.
const dshProbePatch = `- id: session-persistence-jsonl
  config:
    root: %q
- id: acp
  config:
    provider: deepseek-official
    model: none
`

// UsableModels asks DSH for the models that its user has a credential for, and
// reports whether there are any: without one no turn can run. They count as
// there when DSH does not answer.
func (d dshDriver) UsableModels(ctx context.Context) ([]proto.Model, bool) {
	dir, err := os.MkdirTemp("", "solodawn-dsh-probe-")
	if err != nil {
		return []proto.Model{}, true
	}
	defer os.RemoveAll(dir)
	patch := filepath.Join(dir, "patch.yml")
	os.WriteFile(patch, []byte(fmt.Sprintf(dshProbePatch, filepath.Join(dir, "sessions"))), 0o600)
	models, ok := probeCLI(ctx, d.Binary(), []string{"--profile", "acp", "--patch", patch}, readDSHModels)
	if !ok {
		return []proto.Model{}, true
	}
	return models, len(models) > 0
}

type dshConfigOption struct {
	ID           string            `json:"id"`
	CurrentValue string            `json:"currentValue"`
	Options      []dshSelectOption `json:"options"`
}

// dshSelectOption is a value, or a group of them: the models come by provider.
type dshSelectOption struct {
	Value   string            `json:"value"`
	Name    string            `json:"name"`
	Options []dshSelectOption `json:"options"`
}

type dshConfigReply struct {
	SessionID     string            `json:"sessionId"`
	ConfigOptions []dshConfigOption `json:"configOptions"`
}

// dshModel is a model as DSH lists it. SoloDawn knows it by its id,
// <provider>/<model>, and DSH by value, a JSON array of the two as text.
type dshModel struct {
	id, value, name, provider string
}

// dshList has DSH list the models of a session, by setting the one in use,
// current, again. The answer to session/new and session/resume is not read for
// them: DSH takes requests before its account service is up, and that answer
// then lacks the models of the account.
func dshList(opts []dshConfigOption, set func(model string) (dshConfigReply, error)) (models []dshModel, current string, err error) {
	current = dshFindConfig(opts, "model").CurrentValue
	if current == "" {
		return nil, "", nil
	}
	reply, err := set(current)
	return dshModels(reply.ConfigOptions), current, err
}

// dshModels lists the models of a session's configuration, the one in use among
// them, of every provider: how its user is signed in there is DSH's own matter.
func dshModels(opts []dshConfigOption) (models []dshModel) {
	for _, provider := range dshFindConfig(opts, "model").Options {
		for _, m := range provider.Options {
			var route [2]string
			_ = json.Unmarshal([]byte(m.Value), &route)
			models = append(models, dshModel{id: route[0] + "/" + route[1], value: m.Value, name: m.Name, provider: provider.Name})
		}
	}
	return models
}

func readDSHModels(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
	if err := dshProbeRPC(from, to, 1, "initialize", dshInitParams(), nil); err != nil {
		return nil, err
	}
	var created dshConfigReply
	params := map[string]any{"cwd": os.TempDir(), "mcpServers": []any{}}
	if err := dshProbeRPC(from, to, 2, "session/new", params, &created); err != nil {
		return nil, err
	}
	id := int64(2)
	set := func(model string) (reply dshConfigReply, err error) {
		id++
		err = dshProbeRPC(from, to, id, "session/set_config_option", dshSetParams(created.SessionID, "model", model), &reply)
		return reply, err
	}
	listed, current, err := dshList(created.ConfigOptions, set)
	if err != nil {
		return nil, err
	}
	if current == "" {
		return nil, errors.New("dsh: missing model config option")
	}
	listed = slices.DeleteFunc(listed, func(m dshModel) bool { return m.value == current })
	dshTellApart(listed)
	models := []proto.Model{}
	for _, m := range listed {
		reply, _ := set(m.value) // refused, it has no levels to offer
		models = append(models, proto.Model{Model: m.id, Name: m.name, Efforts: dshEfforts(reply), Tier: modelTier(m.id)})
	}
	_ = dshProbeRPC(from, to, id+1, "session/close", map[string]string{"sessionId": created.SessionID}, nil)
	return models, nil
}

// dshTellApart adds the provider to a name that two of them offer.
func dshTellApart(models []dshModel) {
	names := map[string]int{}
	for _, m := range models {
		names[m.name]++
	}
	for i, m := range models {
		if names[m.name] > 1 {
			models[i].name += " · " + m.provider
		}
	}
}

func dshEfforts(reply dshConfigReply) []string {
	efforts := []string{}
	for _, effort := range dshFindConfig(reply.ConfigOptions, "reasoning_effort").Options {
		efforts = append(efforts, effort.Value)
	}
	// An empty value is DSH's "Provider default", which leaving the level out means.
	return slices.DeleteFunc(efforts, func(effort string) bool { return effort == "" })
}

func dshSetParams(sid, option, value string) map[string]string {
	return map[string]string{"sessionId": sid, "configId": option, "value": value}
}

func dshFindConfig(opts []dshConfigOption, id string) dshConfigOption {
	for _, opt := range opts {
		if opt.ID == id {
			return opt
		}
	}
	return dshConfigOption{}
}

func dshProbeRPC(from *bufio.Reader, to *json.Encoder, id int64, method string, params, result any) error {
	if err := to.Encode(dshRPCRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}); err != nil {
		return err
	}
	raw, err := dshReadReply(from, id)
	if err != nil || result == nil {
		return err
	}
	return json.Unmarshal(raw, result)
}

func dshWorkspaces(ctx context.Context) iter.Seq[workspaces.Folder] {
	folders, _ := probeCLI(ctx, dshDriver{}.Binary(), []string{"--profile", "acp"}, readDSHSessions)
	return slices.Values(folders)
}

func readDSHSessions(from *bufio.Reader, to *json.Encoder) ([]workspaces.Folder, error) {
	if err := dshProbeRPC(from, to, 1, "initialize", dshInitParams(), nil); err != nil {
		return nil, err
	}
	id := int64(1)
	call := func(method string, params any) ([]byte, error) {
		id++
		var result json.RawMessage
		err := dshProbeRPC(from, to, id, method, params, &result)
		return result, err
	}
	return slices.Collect(workspaces.DSH(call)), nil
}
