//go:build acceptance

package features

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Secret refusal on submit_task (A5.22).

func m5RegisterReviewSteps(sc *godog.ScenarioContext, w *m5World) {
	sc.Step(`^an active brief task assigned to "Claude"$`, func() error {
		return w.givenOneBriefTask(false)
	})
	sc.Step(`^"Claude" calls submit_task with a summary that holds a test secret$`, w.stepSubmitSecretSummary)
	sc.Step(`^submit_task failed with "secret", the task is still active, and the thread holds no report$`, m5FinalStep(w, w.stepVerifySecretRefused))
}

func m5FailedWith(rec m5ToolRecord, tool, code string) bool {
	return rec.Tool == tool && rec.IsError && strings.HasPrefix(rec.Text, code)
}

func (w *m5World) stepSubmitSecretSummary() error {
	w.writeScriptFile("claude", m5ClaudeScript([]m5ToolCallSpec{
		{Name: "submit_task", Args: map[string]any{"summary": "Done; the key is " + m3SecretToken}, WantErr: true},
	}))
	w.release(w.claudeM)
	return w.waitFor("Claude's submit_task", func() bool { return w.toolCallCount() >= 1 })
}

func (w *m5World) stepVerifySecretRefused() error {
	w.mu.Lock()
	recs := slices.Clone(w.tools)
	w.mu.Unlock()
	if len(recs) != 1 || !m5FailedWith(recs[0], "submit_task", "secret") {
		return fmt.Errorf("tool calls %+v, want one submit_task that failed with secret", recs)
	}
	if t, _ := w.taskByNum(1); fmt.Sprint(t.State, t.Report) != fmt.Sprint("active", "") {
		return fmt.Errorf("task 1 is %s with report %q, want active without one", t.State, t.Report)
	}
	if slices.ContainsFunc(w.browserMessages(), func(m proto.MsgRow) bool { return m.Kind == "report" }) {
		return fmt.Errorf("the group holds a report")
	}
	return nil
}
