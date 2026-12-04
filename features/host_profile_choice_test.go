//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// The turn texts of the secretary's choices (rc.16): the models: line, the
// review method, and the decision_asked notice
// (contracts/step-3/profiles.md section 3).
func registerProfileChoiceSteps(sc *godog.ScenarioContext, w *profileTurnWorld) {
	sc.Step(`^"Codex" lists the models "([^"]+)" with levels "([^"]+)" and "([^"]+)" without levels$`, func(model, levels, bare string) {
		w.editMember(turnPeerID, func(ai *proto.AIMemberRow) {
			ai.Offers = []proto.ModelOffer{{Model: model, Name: model, Efforts: strings.Split(levels, ", ")}, {Model: bare, Name: bare, Efforts: []string{}}}
		})
	})
	sc.Step(`^the secretary's own CLI lists models too$`, func() {
		w.editMember(turnSecID, func(ai *proto.AIMemberRow) {
			ai.Offers = []proto.ModelOffer{{Model: "opus", Name: "Opus", Efforts: []string{"high"}}}
		})
	})
	sc.Step(`^"Codex" reviews task 12 whose check is "([^"]*)"$`, w.composeCheckedReview)
	sc.Step(`^the review turn has after "([^"]+)" the line "([^"]+)"$`, func(before, line string) error {
		if !strings.Contains(w.text, "\n"+before+"\n"+line+"\n") {
			return fmt.Errorf("got:\n%s\nwant %q under %q", w.text, line, before)
		}
		return nil
	})
	sc.Step(`^the review turn names no review method$`, func() error {
		if strings.Contains(w.text, "Review method:") || !strings.Contains(w.text, "\nPass score: 90\nWork: ") {
			return fmt.Errorf("got:\n%s", w.text)
		}
		return nil
	})
	sc.Step(`^the secretary is given the decision_asked notice of the card "Codex" asked on task 12, recommending "([^"]+)"$`, w.composeDecisionAsked)
	sc.Step(`^the turn ends with:$`, func(doc *godog.DocString) error {
		if !strings.HasSuffix(w.text, "\n"+doc.Content) {
			return fmt.Errorf("got:\n%s\nwant suffix:\n%s", w.text, doc.Content)
		}
		return nil
	})
}

func (w *profileTurnWorld) composeCheckedReview(check string) (err error) {
	task := w.taskRow()
	task.Step, task.Report, task.Check = "review", turnReport, check
	w.h.Rows.Put(turnGroupID, "task", turnTaskID, turnMustJSON(task))
	thread := turnTaskID
	report := turnMustJSON(proto.MessageRow[proto.EmptyBody, proto.NoCard]{
		RowHeader: proto.RowHeader{Type: "msg", ID: turnReport, Seq: 15},
		Pos:       15, Group: turnGroupID, Thread: &thread, By: turnAIID, Kind: "report", Timestamp: turnTimeMS,
		Text: "Ran go test ./...: 42 passed.", Mentions: []string{},
	})
	item := proto.Item{Item: 5, AI: proto.ID(turnPeerID), Why: "review", Task: proto.ID(turnTaskID), Msg: proto.ID(turnReport)}
	s := host.Session{
		SessionKey: host.SessionKey{Group: turnGroupID, Member: turnPeerID, Task: turnTaskID},
		Kind:       host.ReviewSession, Home: w.homeKey.ID(), Name: "Codex", Folder: turnFolder,
	}
	w.text, w.turn, err = host.Compose(w.h, s, host.ItemsTurn, []json.RawMessage{turnMustJSON(proto.InboxItem{Item: item, Msg: report})})
	return err
}

func (w *profileTurnWorld) composeDecisionAsked(recommended string) (err error) {
	thread := turnTaskID
	card := turnMustJSON(proto.MessageRow[proto.DecisionBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: turnCallID, Seq: 14},
		Pos:       14, Group: turnGroupID, Thread: &thread, Main: true, By: turnPeerID, Kind: "decision", Timestamp: turnTimeMS, Mentions: []string{},
		Body: proto.DecisionBody{
			Task: &thread, Question: "Where should the path appear?",
			Options:     []proto.DecisionOption{{ID: "A", Label: "Header", Effect: "Always visible."}, {ID: "B", Label: "Only on the indicator", Effect: "Quiet; easy to miss."}},
			Recommended: &recommended, To: []string{w.ownerID},
		},
		State: &proto.CardState{Status: "asked"},
	})
	item := proto.Item{Item: 6, AI: proto.ID(turnSecID), Why: "notice", Task: proto.ID(turnTaskID), Msg: proto.ID(turnCallID), Code: "decision_asked"}
	w.text, w.turn, err = host.Compose(w.h, w.sessionFor("secretary"), host.ItemsTurn, []json.RawMessage{turnMustJSON(proto.InboxItem{Item: item, Msg: card})})
	return err
}
