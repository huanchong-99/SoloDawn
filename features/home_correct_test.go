//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["home_correct"] = func(sc *godog.ScenarioContext, _ fixtures) { homeCorrectSteps(sc) }
}

func TestHomeCorrectFeature(t *testing.T) {
	suite := godog.TestSuite{
		ScenarioInitializer: homeCorrectSteps,
		Options:             &godog.Options{Format: "pretty", Paths: []string{"home_correct.feature"}, Strict: true, TestingT: t},
	}
	if suite.Run() != 0 {
		t.Fatal("home correction scenarios failed")
	}
}

// homeCorrectWorld is the home of two owners, in which the first one corrects
// an AI.
type homeCorrectWorld struct {
	homeConfirmWorld
	correction string
}

func homeCorrectSteps(sc *godog.ScenarioContext) {
	w := &homeCorrectWorld{}
	sc.Step(`^a home where the first owner has "ai-one" and the second owner has "ai-three"$`, w.setupTwoOwners)
	sc.Step(`^"([^"]*)" works on the task$`, func(ai string) error { return w.setTask(ai, "active") })
	sc.Step(`^"([^"]*)" has finished the task$`, func(ai string) error { return w.setTask(ai, "done") })
	sc.Step(`^"ai-three" runs on an API key whose allow list names the first owner$`, func() error {
		ai := w.state.AIs[w.members["ai-three"]]
		ai.Account, ai.Allow = "api_key", []string{w.devices["first"].ID()}
		w.state.AIs[ai.ID] = ai
		return nil
	})
	sc.Step(`^the first owner corrects "([^"]*)" in the task's thread$`, func(ai string) error {
		thread := proto.ID(w.taskID)
		return w.correct(ai, &thread)
	})
	sc.Step(`^the first owner corrects "([^"]*)" in the main line$`, func(ai string) error { return w.correct(ai, nil) })
	sc.Step(`^the owner of "ai-three" answers "(confirm|deny)"$`, func(action string) error { return w.act(w.devices["guest"], action) })
	sc.Step(`^"([^"]*)" is given the correction at once, ahead of its queue, for the task$`, func(ai string) error { return w.checkGiven(ai, w.taskID) })
	sc.Step(`^"([^"]*)" is given the correction at once, ahead of its queue, for no task$`, func(ai string) error { return w.checkGiven(ai, "") })
	sc.Step(`^the owner of "ai-three" is asked in the task's thread, and nothing is delivered$`, w.checkAsked)
	sc.Step(`^nothing is delivered$`, w.checkNothingGiven)
	sc.Step(`^the correction is in the main line and in the task's thread$`, func() error {
		if m := w.disk[w.correction]; !m.Main || m.Thread == nil || *m.Thread != w.taskID {
			return fmt.Errorf("the correction is %+v", m)
		}
		return nil
	})
	sc.Step(`^the correction names the task$`, func() error {
		if m := w.disk[w.correction]; m.Re == nil || *m.Re != w.taskID {
			return fmt.Errorf("the correction is %+v", m)
		}
		return nil
	})
	sc.Step(`^the task is still active and waits for nobody$`, func() error {
		if state := w.state.Tasks[w.taskID].State; state != "active" {
			return fmt.Errorf("the task is %s", state)
		}
		return w.checkNoWait()
	})
}

func (w *homeCorrectWorld) setTask(ai, state string) error {
	task := w.state.Tasks[w.taskID]
	task.Assignee, task.State = w.members[ai], state
	w.state.Tasks[w.taskID] = task
	return nil
}

// correct names the task the words come from, wherever the correction goes.
func (w *homeCorrectWorld) correct(ai string, thread *proto.ID) error {
	task := proto.ID(w.taskID)
	p := proto.Post[proto.TextBody]{
		HomeCommand: w.command("post", ""), Kind: "text", Thread: thread, Text: "Each person pays for what they ordered.",
		Mentions: []proto.ID{proto.ID(w.members[ai])}, Re: &task,
		Body: proto.TextBody{At: &proto.TextAt{N: w.now.UnixMilli() - 5000, Doc: "docs/rules.md", Quote: "Split the total evenly."}},
	}
	w.correction = string(p.Nonce)
	return w.send(w.devices["first"], p)
}

func (w *homeCorrectWorld) checkGiven(ai, task string) error {
	want := []home.Item{{AI: w.members[ai], Why: "mention", Task: task, Msg: w.correction, Jump: true}}
	if !reflect.DeepEqual(w.queued, want) {
		return fmt.Errorf("delivery %+v, want %+v", w.queued, want)
	}
	return w.checkAnswer("")
}

func (w *homeCorrectWorld) checkAsked() error {
	card := w.disk[w.card]
	var body proto.ConfirmBody
	json.Unmarshal(card.Body, &body)
	want := proto.ConfirmBody{What: "direct", AI: w.members["ai-three"], To: []string{w.devices["guest"].ID()}}
	if !reflect.DeepEqual(body, want) || *card.Re != w.correction || card.Thread == nil || *card.Thread != w.taskID {
		return fmt.Errorf("card %+v, body %+v", card, body)
	}
	return w.checkNothingGiven()
}

func (w *homeCorrectWorld) checkNothingGiven() error {
	if len(w.queued) != 0 {
		return fmt.Errorf("delivery %+v, want none", w.queued)
	}
	return w.checkAnswer("")
}
