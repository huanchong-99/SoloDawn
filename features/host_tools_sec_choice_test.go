//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The steps of the secretary's choices (rc.16): a task's model, effort,
// check and why, the brief's lookup, and answer_decision.
func registerSecChoiceSteps(sc *godog.ScenarioContext, w *secScenarioWorld) {
	sc.Step(`^the secretary tool call fails with '([^']*)'$`, func(want string) error {
		if w.err == nil || w.err.Error() != want {
			return fmt.Errorf("got %v, want %q", w.err, want)
		}
		return nil
	})
	sc.Step(`^the secretary tool call answers '([^']*)'$`, func(want string) error {
		var v any
		if err := json.Unmarshal([]byte(want), &v); err != nil {
			return err
		}
		return w.checkJSON(v)
	})
	sc.Step(`^the home received "task add" with model "([^"]*)", effort "([^"]*)", check "([^"]*)" and why "([^"]*)"$`, func(model, effort, check, why string) error {
		var cmd proto.TaskAdd
		if err := w.onlySigned(&cmd); err != nil {
			return err
		}
		return secChoiceEqual([]string{cmd.Model, cmd.Effort, cmd.Check, cmd.Why}, []string{model, effort, check, why})
	})
	sc.Step(`^the home received a brief whose task has model "([^"]*)", effort "([^"]*)", check "([^"]*)" and why "([^"]*)", looked up online at (\d+)$`, func(model, effort, check, why string, at int64) error {
		var post proto.Post[proto.BriefBody]
		if err := w.onlySigned(&post); err != nil {
			return err
		}
		task := post.Body.Tasks[0]
		return secChoiceEqual([]any{task.Model, task.Effort, task.Check, task.Why, *post.Body.Lookup}, []any{model, effort, check, why, proto.BriefLookup{Online: true, At: at}})
	})
	sc.Step(`^the host holds the asked decision card "([^"]+)" of "([^"]+)" with options A and B$`, func(id, _ string) error {
		raw, err := json.Marshal(proto.MessageRow[proto.DecisionBody, *proto.CardState]{
			RowHeader: proto.RowHeader{Type: "msg", ID: id, Seq: 50}, Pos: 50, Group: w.home.groupID, Main: true, By: w.home.codexMID, Kind: "decision",
			Timestamp: 1_763_600_000_000, Text: "Choose a location.", Mentions: []string{},
			Body: proto.DecisionBody{Question: "Where should the path appear?", Options: []proto.DecisionOption{
				{ID: "A", Label: "Header", Effect: "Always visible."}, {ID: "B", Label: "Only on the indicator", Effect: "Quiet."},
			}, To: []string{w.ownerUID}},
			State: &proto.CardState{Status: "asked"},
		})
		w.h.Rows.Put(w.home.groupID, "msg", id, raw)
		return err
	})
	sc.Step(`^the home received a signed act "([^"]+)" on "([^"]+)" with arg "([^"]*)" and text "([^"]*)"$`, func(action, card, arg, text string) error {
		var act proto.Act
		if err := w.onlySigned(&act); err != nil {
			return err
		}
		return secChoiceEqual([]string{string(act.As), string(act.Msg), act.Action, act.Arg, act.Text}, []string{w.home.secMID, card, action, arg, text})
	})
	sc.Step(`^working AI "([^"]+)" is not listed "([^"]+)"$`, func(_, name string) error {
		if _, listed := host.ToolsFor(w.tskCaller)[name]; listed {
			return fmt.Errorf("a working AI is listed %s", name)
		}
		return nil
	})
}

// onlySigned decodes the one command the home received, after checking that
// the host signed it.
func (w *secScenarioWorld) onlySigned(v any) error {
	if w.err != nil {
		return w.err
	}
	if len(w.home.cmds) != 1 {
		return fmt.Errorf("got %d cmds, want 1", len(w.home.cmds))
	}
	known := func(dev string) bool { return dev == w.h.Key.ID() }
	if _, err := identity.OpenCommand(w.home.cmds[0].Env, "", known, w.h.Now()); err != nil {
		return err
	}
	return proto.Decode([]byte(w.home.cmds[0].Env.Payload), v)
}

func secChoiceEqual(got, want any) error {
	if !reflect.DeepEqual(got, want) {
		return fmt.Errorf("got %#v, want %#v", got, want)
	}
	return nil
}
