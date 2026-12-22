package fakecli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// dshWrite is one call of DSH's write tool, with the outcome that DSH 0.3.0-rc.2
// gave it under each permission preset: read-only refuses it, workspace-write
// (the default) allows a path inside the session's folder, danger-full-access
// allows every path. DSH asks for no permission in any of them. It names the
// call, makes the file some milliseconds later and then tells the result; with
// After, the file is made when that address has answered.
func (p *process) dshWrite(msg []byte) error {
	var call struct{ Path, Text, After string }
	if err := json.Unmarshal(msg, &call); err != nil {
		return err
	}
	if err := p.dshUpdate(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "write-1", "title": "write", "kind": "other", "status": "in_progress",
		"rawInput": map[string]string{"file_path": call.Path, "content": call.Text}}); err != nil {
		return err
	}
	if call.After != "" {
		res, err := http.Get(call.After)
		if err != nil {
			return err
		}
		res.Body.Close()
	}
	patch, _ := os.ReadFile(value(p.args, "--patch"))
	_, preset, _ := strings.Cut(string(patch), "defaultPreset: ")
	preset, _, _ = strings.Cut(preset, "\n")
	mode := cmp.Or(preset, "workspace-write")
	status, text := "failed", fmt.Sprintf("Error: [sandbox: file access denied under %s mode]", mode)
	if mode == "danger-full-access" || mode == "workspace-write" && filepath.IsLocal(call.Path) {
		if err := os.WriteFile(call.Path, []byte(call.Text), 0o600); err != nil {
			return err
		}
		status, text = "completed", "Created file"
	}
	return p.dshUpdate(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "write-1", "status": status,
		"content": []any{map[string]any{"type": "content", "content": map[string]string{"type": "text", "text": text}}}})
}

func (p *process) dshUpdate(update map[string]any) error {
	frame, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "session/update",
		"params": map[string]any{"sessionId": json.RawMessage(p.session), "update": update}})
	return send(p.stdout, frame)
}

// dshEarly is msg as DSH 0.3.0-rc.3 sends it. It answers session/new and
// session/resume before its account service is up, so those answers lack the
// models of the account, and every later one has them.
func (p *process) dshEarly(msg []byte) []byte {
	if p.vendor != "dsh" || p.method != "session/new" && p.method != "session/resume" {
		return msg
	}
	var frame map[string]json.RawMessage
	var result struct {
		SessionID     string           `json:"sessionId,omitempty"`
		ConfigOptions []map[string]any `json:"configOptions"`
	}
	json.Unmarshal(msg, &frame)
	if json.Unmarshal(frame["result"], &result) != nil {
		return msg
	}
	for _, option := range result.ConfigOptions {
		groups, _ := option["options"].([]any)
		option["options"] = slices.DeleteFunc(groups, func(group any) bool { return group.(map[string]any)["group"] == "deepseek-account" })
	}
	frame["result"], _ = json.Marshal(result)
	msg, _ = json.Marshal(frame)
	return msg
}
