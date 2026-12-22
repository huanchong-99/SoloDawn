package host

import (
	"context"
	"encoding/json"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var (
	tskStartSchema  = json.RawMessage(`{"type":"object","properties":{"plan":{"type":"string"},"title":{"type":"string"}},"required":["title","plan"],"additionalProperties":false}`)
	tskSubmitSchema = json.RawMessage(`{"type":"object","properties":{"branch":{"type":"string"},"commit":{"type":"string"},"summary":{"type":"string"}},"required":["summary"],"additionalProperties":false}`)
)

func init() {
	Register(Tools, "start_task", Tool{
		Description: "Create a direct task for a change to files and move the work to a new task session in this folder. The result says moved, or queued when another task has the folder: the task then starts by itself. End your turn after it.",
		Schema:      tskStartSchema,
		For:         tskForWorkingGroup,
		Call:        tskStartTool,
	})
	Register(Tools, "submit_task", Tool{
		Description: "Finish the task and post its completion report: what you changed, what you ran and how it ended, and where the work is (the branch and commit that hold it, or this folder only). Nothing in the folder is checked or pushed for you. Call it last, then end your turn.",
		Schema:      tskSubmitSchema,
		For:         tskForTask,
		Call:        tskSubmitTool,
	})
}

func tskForWorkingGroup(c Caller) bool { return c.Kind == GroupSession && !c.Secretary }
func tskForTask(c Caller) bool         { return c.Kind == TaskSession }

type tskStartArgs struct {
	Title string `json:"title"`
	Plan  string `json:"plan"`
}

// tskStartResult says that the work moved to a task session, or that the
// task is queued behind another one in its folder.
type tskStartResult struct {
	Task   string `json:"task"`
	Moved  bool   `json:"moved,omitempty"`
	Queued bool   `json:"queued,omitempty"`
}

type tskSubmitArgs struct {
	Summary string `json:"summary"`
	Branch  string `json:"branch,omitempty"`
	Commit  string `json:"commit,omitempty"`
}

func tskDecodeArgs(raw json.RawMessage, dst any) error {
	if proto.Decode(raw, dst) != nil {
		return &Error{Code: "bad_request", Message: "invalid tool arguments"}
	}
	return nil
}

func tskCommand(h *Host, group, as, op string, taskID proto.ID) proto.TaskCommand {
	return proto.TaskCommand{
		HomeCommand: homeHeader(h, group, as, "task"),
		Op:          op,
		ID:          taskID,
	}
}

// tskPost is a post of the caller in the thread of its session's task.
func tskPost[B any](h *Host, c Caller, kind, text string, body B) string {
	taskID := proto.ID(c.Task)
	return marshalWire(proto.Post[B]{
		HomeCommand: secHomeHeader(h, c, "post"),
		Kind:        kind,
		Thread:      &taskID,
		Text:        text,
		Mentions:    []proto.ID{},
		Body:        body,
	})
}

func tskStartTool(ctx context.Context, h *Host, c Caller, raw json.RawMessage) (any, error) {
	var in tskStartArgs
	if err := tskDecodeArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := CheckOutboundSecret(in.Title); err != nil {
		return nil, err
	}
	if err := CheckOutboundSecret(in.Plan); err != nil {
		return nil, err
	}
	cmd := proto.TaskStart{
		TaskCommand: tskCommand(h, c.Group, c.Member, "start", proto.NewNonce()),
		Title:       in.Title,
		Plan:        in.Plan,
		Re:          nil,
		Origin:      "direct",
	}
	live := liveOf(h)
	msgs := live.holds(c.SessionKey) // another message can interrupt the turn while the home answers
	ans, err := h.Command(ctx, c.Home, marshalWire(cmd))
	if err != nil {
		return nil, err
	}
	live.handOver(msgs, c.SessionKey, SessionKey{Group: c.Group, Member: c.Member, Task: string(cmd.ID)})
	var res proto.CmdResult
	proto.Decode(ans, &res)
	// The home pushes the row the command made before it answers.
	task, _ := lookupTaskRow(h, c.Group, string(cmd.ID))
	queued := task.State == "queued"
	return tskStartResult{Task: taskLabel(res.Num), Moved: !queued, Queued: queued}, nil
}

// tskSubmitTool submits the task: the summary is posted as a report in the
// task's thread, as the AI wrote it. The node reads no folder
// (contracts/mcp-tools.md section 1).
func tskSubmitTool(ctx context.Context, h *Host, c Caller, raw json.RawMessage) (any, error) {
	var in tskSubmitArgs
	if err := tskDecodeArgs(raw, &in); err != nil {
		return nil, err
	}
	if err := tskCheckSubmitArgs(h, c.Group, in); err != nil {
		return nil, err
	}
	body := proto.ReportBody{Branch: in.Branch, Commit: in.Commit}
	if _, err := h.Command(ctx, c.Home, tskPost(h, c, "report", in.Summary, body)); err != nil {
		return nil, err
	}
	return secOKReply{OK: true}, nil
}

func tskCheckSubmitArgs(h *Host, group string, in tskSubmitArgs) error {
	if err := CheckOutboundSecret(in.Summary); err != nil {
		return err
	}
	if err := CheckOutboundSecret(in.Branch); err != nil {
		return err
	}
	return tskCheckGroupRepo(h, group, in)
}

func tskCheckGroupRepo(h *Host, group string, in tskSubmitArgs) error {
	grp, ok := lookupRow[proto.GroupRow](h, group, "group", group)
	if !ok || grp.Repo == "" {
		return nil
	}
	if in.Branch == "" || in.Commit == "" {
		return &Error{Code: "bad_request", Message: "a group with a shared repository requires branch and commit"}
	}
	return nil
}
