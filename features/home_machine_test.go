//go:build acceptance

package features

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["home_machine"] = homeMachineSteps
}

// homeMachine is one task row, moved through a scenario by the task machine.
type homeMachine struct {
	task    proto.TaskRow
	pending []home.PendingCard
	fx      home.Effects
	err     error
}

var homeMachineSenders = map[string]home.Sender{
	"host": home.ByHost, "secretary": home.BySecretary, "admin": home.ByAdmin, "person": home.ByPerson,
	"assignee": home.ByAI,
}

// The member an AI's command is signed for.
var homeMachineMembers = map[string]string{"assignee": "ai-assignee"}

func (m *homeMachine) send(sender, kind string, e home.Event) {
	e.Kind, e.By, e.Member = home.EventKind(kind), homeMachineSenders[sender], homeMachineMembers[sender]
	e.Now, e.Pending = 1763600000000, m.pending
	e.Limits = proto.Limits{Rounds: 10, Failures: 3}
	m.task, m.fx, m.err = home.Step(m.task, e)
}

// homeMachineItems writes inbox items as the scenarios do: why, then the AI or the notice code, then the report.
func homeMachineItems(items []home.TaskItem) string {
	if len(items) == 0 {
		return "nothing"
	}
	var out []string
	for _, it := range items {
		words := []string{it.Why, it.AI + it.Code}
		out = append(out, strings.Join(words, " "))
	}
	return strings.Join(out, ", ")
}

func homeMachineSteps(sc *godog.ScenarioContext, _ fixtures) {
	var m homeMachine
	sc.Step(`^a task row that is "([^"]*)"$`, func(state string) {
		m = homeMachine{task: proto.TaskRow{
			Origin: "brief", State: state, Report: "c1", Assignee: "ai-assignee",
		}}
	})
	sc.Step(`^the task row waits for the approval card "([^"]*)"$`, func(card string) {
		m.pending = []home.PendingCard{{Kind: "approval", Msg: card, Who: []string{"owner"}, Since: 1763599999000}}
		m.task.Wait = &proto.TaskWait{Kind: "approval", Msg: card, Who: []string{"owner"}, Since: 1763599999000}
	})
	sc.Step(`^the (host|secretary|admin|person|assignee) sends "([^"]*)" to the task machine$`, func(sender, kind string) {
		m.send(sender, kind, home.Event{Report: "c1"})
	})
	sc.Step(`^the secretary names "([^"]*)" as the task's assignee$`, func(ai string) {
		e := home.Event{Assignee: ai}
		m.send("secretary", "assign", e)
	})
	sc.Step(`^a person decides the approval card "([^"]*)"$`, func(card string) {
		m.send("person", "approve", home.Event{Card: home.PendingCard{Msg: card}, Asker: "ai-assignee"})
		m.pending = slices.DeleteFunc(m.pending, func(c home.PendingCard) bool { return c.Msg == card })
	})
	sc.Step(`^the task machine answers "([^"]*)"$`, func(want string) error {
		got := "ok"
		if m.err != nil {
			got = m.err.Error()
		}
		if got != want {
			return fmt.Errorf("the task machine answered %q, want %q", got, want)
		}
		return nil
	})
	sc.Step(`^the task row is "([^"]*)" and waits for "([^"]*)"$`, func(state, wait string) error {
		kind := "nothing"
		if m.task.Wait != nil {
			kind = m.task.Wait.Kind
		}
		if m.err != nil || m.task.State != state || kind != wait {
			return fmt.Errorf("the task row is %q and waits for %q, the answer was %v", m.task.State, kind, m.err)
		}
		return nil
	})
	sc.Step(`^the task machine queues "([^"]*)"$`, func(want string) error {
		if got := homeMachineItems(m.fx.Items); got != want {
			return fmt.Errorf("the task machine queued %q, want %q", got, want)
		}
		return nil
	})
	sc.Step(`^the task machine writes a "([^"]*)" system message and its pending cards expire$`, func(code string) error {
		if m.fx.System != code || m.fx.Main || m.fx.Cards != "expired" {
			return fmt.Errorf("the task machine writes system %q (main %v) and makes the pending cards %q", m.fx.System, m.fx.Main, m.fx.Cards)
		}
		return nil
	})
}
