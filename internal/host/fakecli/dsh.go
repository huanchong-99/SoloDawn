package fakecli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// dshWrite is one call of DSH's write tool, with the outcome that DSH 0.3.0-rc.2
// gave it under each permission preset: read-only refuses it, workspace-write
// (the default) allows a path inside the session's folder, danger-full-access
// allows every path. DSH asks for no permission in any of them.
func (p *process) dshWrite(msg []byte) error {
	var call struct{ Path, Text string }
	if err := json.Unmarshal(msg, &call); err != nil {
		return err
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
	if err := p.dshUpdate(map[string]any{"sessionUpdate": "tool_call", "toolCallId": "write-1", "title": "write", "kind": "other", "status": "in_progress",
		"rawInput": map[string]string{"file_path": call.Path, "content": call.Text}}); err != nil {
		return err
	}
	return p.dshUpdate(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": "write-1", "status": status,
		"content": []any{map[string]any{"type": "content", "content": map[string]string{"type": "text", "text": text}}}})
}

func (p *process) dshUpdate(update map[string]any) error {
	frame, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "session/update",
		"params": map[string]any{"sessionId": json.RawMessage(p.session), "update": update}})
	return send(p.stdout, frame)
}
