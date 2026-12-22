//go:build acceptance

package features

import (
	"cmp"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// A cliAct is one thing a scripted Claude Code does in a turn: words it prints, a file it writes, a command it says
// it ran, a file it waits for, or a tool of the node that it calls.
type cliAct struct {
	say       string
	file      string
	text      string // of the file, or what the command printed
	before    string // of a file that an earlier session wrote
	untold    bool   // the CLI reports nothing of the file
	run       string
	waitFor   string
	call      string
	arguments map[string]any
}

// A cliTurn is a turn of that session. It runs until it is interrupted, or ends by itself.
type cliTurn struct {
	acts        []cliAct
	interrupted bool
}

// cliScript is a session of a scripted Claude Code that works in folder, in the lines of the captures.
type cliScript struct {
	folder string
	steps  []string
	files  map[string]string // what it has written
	calls  int
}

func claudeWorkScript(folder string, turns ...cliTurn) string {
	s := &cliScript{folder: folder, files: map[string]string{}}
	for i, turn := range turns {
		s.steps = append(s.steps, m5ClaudeTurnStart(i)...)
		for _, act := range turn.acts {
			s.act(act)
		}
		result := map[string]any{"type": "result", "subtype": "success", "is_error": false, "session_id": "$session"}
		if turn.interrupted {
			s.step("stdin", map[string]any{"type": "control_request", "request": map[string]any{"subtype": "interrupt"}})
			result["subtype"], result["is_error"] = "error_during_execution", true
		}
		s.step("stdout", result)
	}
	return `{"steps":[` + strings.Join(s.steps, ",") + `]}`
}

func (s *cliScript) step(dir string, msg any) { s.steps = append(s.steps, m5StepJSON(dir, msg)) }

func (s *cliScript) message(role string, block, result map[string]any) {
	line := map[string]any{"type": role, "session_id": "$session", "message": map[string]any{"role": role, "content": []any{block}}}
	if result != nil {
		line["tool_use_result"] = result
	}
	s.step("stdout", line)
}

func (s *cliScript) act(act cliAct) {
	switch {
	case act.say != "":
		s.message("assistant", map[string]any{"type": "text", "text": act.say}, nil)
	case act.file != "":
		s.write(act)
	case act.run != "":
		s.tool("Bash", map[string]any{"command": act.run}, map[string]any{"stdout": act.text, "stderr": ""})
	case act.waitFor != "":
		s.step("wait", map[string]any{"path": act.waitFor, "seconds": 60})
	default:
		steps, _ := m5BuildMCPCallSteps([]m5ToolCallSpec{{Name: act.call, Args: act.arguments}}, 100+s.nextCall())
		s.steps = append(s.steps, steps...)
	}
}

func (s *cliScript) nextCall() int {
	s.calls++
	return s.calls
}

// tool is a call of one of the CLI's own tools; does is what it changes on the disk before it is reported.
func (s *cliScript) tool(name string, input, result map[string]any, does ...string) {
	id := fmt.Sprintf("toolu_%d", s.nextCall())
	s.message("assistant", map[string]any{"type": "tool_use", "id": id, "name": name, "input": input}, nil)
	s.steps = append(s.steps, does...)
	s.message("user", map[string]any{"type": "tool_result", "tool_use_id": id, "content": "ok"}, result)
}

func (s *cliScript) write(act cliAct) {
	onDisk := m5StepJSON("write", map[string]string{"path": act.file, "text": act.text})
	if act.untold {
		s.steps = append(s.steps, onDisk)
		return
	}
	path := filepath.Join(s.folder, filepath.FromSlash(act.file))
	before := cmp.Or(s.files[act.file], act.before)
	s.files[act.file] = act.text
	result := map[string]any{"type": "create", "filePath": path, "content": act.text, "structuredPatch": []any{}, "originalFile": nil}
	if before != "" {
		olds, news := signedLines("-", before), signedLines("+", act.text)
		result["type"], result["originalFile"] = "update", before
		result["structuredPatch"] = []any{map[string]any{"oldStart": 1, "oldLines": len(olds), "newStart": 1, "newLines": len(news), "lines": append(olds, news...)}}
	}
	s.tool("Write", map[string]any{"file_path": path, "content": act.text}, result, onDisk)
}

func signedLines(sign, text string) []string {
	var lines []string
	for line := range strings.Lines(text) {
		lines = append(lines, sign+strings.TrimSuffix(line, "\n"))
	}
	return lines
}

// liveLine is a step as a reader of a list of them sees it, with what the person reads in it.
func liveLine(s proto.LiveStep) string {
	switch {
	case s.Kind == "act" && s.Add != nil:
		return fmt.Sprintf("%s %s +%d -%d", s.Act, s.Text, *s.Add, *s.Del)
	case s.Kind == "act":
		return s.Act + " " + s.Text
	case s.Kind == "msg":
		return "msg " + string(s.Msg)
	case s.Kind == "end":
		return fmt.Sprintf("end %s, %d edits", s.Text, *s.Edits)
	default:
		return s.Kind + " " + s.Text
	}
}
