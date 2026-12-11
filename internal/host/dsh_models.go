package host

import (
	"bufio"
	"cmp"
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

// Models probes `dsh --profile acp` with session persistence redirected to a
// temporary directory so discovery reads the user's configured models without
// writing to ~/.dsh/sessions.
func (d dshDriver) Models(ctx context.Context) []proto.Model {
	dir, err := os.MkdirTemp("", "solodawn-dsh-probe-")
	if err != nil {
		return []proto.Model{}
	}
	defer os.RemoveAll(dir)
	patch := filepath.Join(dir, "patch.yml")
	os.WriteFile(patch, []byte(fmt.Sprintf("- id: session-persistence-jsonl\n  config:\n    root: %q\n", filepath.Join(dir, "sessions"))), 0o600)
	return probeModels(ctx, d.Binary(), []string{"--profile", "acp", "--patch", patch}, readDSHModels)
}

type dshConfigOption struct {
	ID           string            `json:"id"`
	CurrentValue string            `json:"currentValue"`
	Options      []json.RawMessage `json:"options"`
}

type dshSelectOption struct {
	Value   string            `json:"value"`
	Name    string            `json:"name"`
	Options []dshSelectOption `json:"options"`
}

func readDSHModels(from *bufio.Reader, to *json.Encoder) ([]proto.Model, error) {
	if err := dshProbeRPC(from, to, 1, "initialize", dshInitParams(), nil); err != nil {
		return nil, err
	}
	var created struct {
		SessionID     string            `json:"sessionId"`
		ConfigOptions []dshConfigOption `json:"configOptions"`
	}
	params := map[string]any{"cwd": os.TempDir(), "mcpServers": []any{}}
	if err := dshProbeRPC(from, to, 2, "session/new", params, &created); err != nil {
		return nil, err
	}
	models, nextID, err := dshModelsFromConfig(from, to, created.SessionID, created.ConfigOptions)
	if err != nil {
		return nil, err
	}
	_ = dshProbeRPC(from, to, nextID, "session/close", map[string]string{"sessionId": created.SessionID}, nil)
	return models, nil
}

func dshModelsFromConfig(from *bufio.Reader, to *json.Encoder, sid string, opts []dshConfigOption) ([]proto.Model, int64, error) {
	modelOpt, ok := dshFindConfig(opts, "model")
	if !ok {
		return nil, 0, errors.New("dsh: missing model config option")
	}
	entries := dshFlattenOptions(modelOpt.Options)
	currentEfforts := dshEffortValues(opts)
	models := []proto.Model{}
	id := int64(3)
	for _, entry := range entries {
		if dshAccountModel(entry.Value) {
			continue
		}
		efforts := currentEfforts
		if entry.Value != modelOpt.CurrentValue {
			efforts = dshQueryEfforts(from, to, id, sid, entry.Value)
			id++
		}
		models = append(models, proto.Model{
			Model:   entry.Value,
			Name:    cmp.Or(entry.Name, entry.Value),
			Efforts: efforts,
			Tier:    modelTier(entry.Value),
		})
	}
	return models, id, nil
}

func dshAccountModel(value string) bool {
	var pair []string
	return json.Unmarshal([]byte(value), &pair) == nil && len(pair) > 0 && pair[0] == "deepseek-account"
}

func dshQueryEfforts(from *bufio.Reader, to *json.Encoder, id int64, sid, model string) []string {
	var reply struct {
		ConfigOptions []dshConfigOption `json:"configOptions"`
	}
	params := map[string]string{"sessionId": sid, "configId": "model", "value": model}
	if err := dshProbeRPC(from, to, id, "session/set_config_option", params, &reply); err != nil {
		return []string{}
	}
	return dshEffortValues(reply.ConfigOptions)
}

func dshFindConfig(opts []dshConfigOption, id string) (dshConfigOption, bool) {
	for _, opt := range opts {
		if opt.ID == id {
			return opt, true
		}
	}
	return dshConfigOption{}, false
}

func dshEffortValues(opts []dshConfigOption) []string {
	opt, ok := dshFindConfig(opts, "reasoning_effort")
	if !ok {
		return []string{}
	}
	values := []string{}
	for _, entry := range dshFlattenOptions(opt.Options) {
		values = append(values, entry.Value)
	}
	return values
}

func dshFlattenOptions(raw []json.RawMessage) []dshSelectOption {
	var out []dshSelectOption
	for _, item := range raw {
		var entry dshSelectOption
		if json.Unmarshal(item, &entry) != nil {
			continue
		}
		if len(entry.Options) > 0 {
			out = append(out, dshValidEntries(entry.Options)...)
		} else if entry.Value != "" {
			out = append(out, entry)
		}
	}
	return out
}

func dshValidEntries(entries []dshSelectOption) []dshSelectOption {
	var out []dshSelectOption
	for _, e := range entries {
		if e.Value != "" {
			out = append(out, e)
		}
	}
	return out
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
