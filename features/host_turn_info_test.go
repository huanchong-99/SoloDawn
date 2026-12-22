//go:build acceptance

package features

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["host_turn_info"] = hostTurnInfoSteps
}

const (
	tiPMemID      = "aB1cD2eF3gH4iJ5kL6mN7A"
	tiQMemID      = "bC2dE3fG4hI5jK6lM7nO8Q"
	tiQPersonalID = "cD3eF4gH5iJ6kL7mN8oP9g"
	tiQTeamID     = "dE4fG5hI6jK7lM8nO9pQ0w"
	tiPAIID       = "eF5gH6iJ7kL8mN9oP0qR1A"
)

type turnInfoWorld struct {
	turnStepWorld
	pUser string
	qUser string
}

func hostTurnInfoSteps(sc *godog.ScenarioContext, _ fixtures) {
	w := &turnInfoWorld{}
	cleanup := afterScenario(sc)
	sc.Step(`^a two-owner host turn fixture on "(P1|Q1)"$`, func(node string) error { return w.setup(cleanup, node) })
	sc.Step(`^"(P|Q)" mentions "(Q-personal|Q-team)" in the thread of task 12 saying "([^"]+)"$`, w.mentionInThread)
	sc.Step(`^"P" corrects "([^"]+)" of "([^"]+)" at "Q-personal" in the thread of task 12 saying "([^"]+)"$`, func(quote, doc, text string) error {
		return w.writeInThread("P", "Q-personal", text, proto.TextBody{At: &proto.TextAt{N: turnTimeMS, Doc: doc, Quote: quote}})
	})
	sc.Step(`^"P" corrects "([^"]+)" of "([^"]+)" at "Q-personal" once task 12 is done, saying "([^"]+)"$`, w.correctFinished)
	sc.Step(`^"Q" lists "P" on "Q-team" and "P" mentions "Q-team" in the thread of task 12 saying "([^"]+)"$`, w.listAndMentionInThread)
	sc.Step(`^"Q" posts in the thread of task 12 to "Q-personal" saying "([^"]+)"$`, func(text string) error {
		return w.mentionInThread("Q", "Q-personal", text)
	})
	sc.Step(`^"Q-team" posted a decision card to "Q" on task 12 and "(P|Q)" chose option "([^"]+)"(?: as admin)?$`, w.composeTaskDecision)
	sc.Step(`^"Q" confirms a brief posted by "Secretary" while "P" has not listed "Q"$`, func() error {
		return w.composeSecretaryConfirmed("api_key", nil, tiQMemID)
	})
	sc.Step(`^"P" lists "Q" on "(team|api_key)" "Secretary" and "Q" confirms a brief posted by "Secretary"$`, func(account string) error {
		return w.composeSecretaryConfirmed(account, []string{w.qUser}, tiQMemID)
	})
	sc.Step(`^the turninfo item header is:$`, w.checkItemHeader)
	sc.Step(`^the turninfo header and second line are:$`, w.checkFirstItem)
}

func (w *turnInfoWorld) setup(cleanup func(func()), node string) error {
	if err := w.turnStepWorld.setup(cleanup); err != nil {
		return err
	}
	w.pUser, w.qUser = w.ownerID, turnSeedKey(22).ID()
	owner := w.qUser
	if node == "P1" {
		owner = w.pUser
	}
	write := func(tx *store.Tx) error {
		_, err := tx.Exec("UPDATE setting SET value = ? WHERE key = 'owner'", string(turnMustJSON(owner)))
		return err
	}
	if err := w.h.Store.Write(write); err != nil {
		return err
	}
	w.seedGroupAndMembers()
	return nil
}

func (w *turnInfoWorld) seedGroupAndMembers() {
	w.h.Rows.Put(turnGroupID, "group", turnGroupID, turnMustJSON(proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: turnGroupID, Seq: 1},
		Name:      "Website", Home: w.homeKey.ID(),
		Secretary: turnSecID, Created: turnTimeMS,
	}))
	w.putHuman(tiPMemID, w.pUser, "P", "owner")
	w.putHuman(tiQMemID, w.qUser, "Q", "admin")
	w.putAI(tiQPersonalID, w.qUser, "Q-personal", "personal", []string{}, false)
	w.putAI(tiQTeamID, w.qUser, "Q-team", "team", []string{}, false)
	w.putAI(tiPAIID, w.pUser, "P-AI", "team", []string{}, false)
	w.putAI(turnSecID, w.pUser, "Secretary", "team", []string{}, true)
	task := w.taskRow()
	task.Assignee = tiQTeamID
	w.h.Rows.Put(turnGroupID, "task", turnTaskID, turnMustJSON(task))
}

func (w *turnInfoWorld) putHuman(id, user, name, role string) {
	w.h.Rows.Put(turnGroupID, "member", id, turnMustJSON(proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: 2}, Group: turnGroupID, Kind: "human", User: user, Name: name, LastSeen: turnTimeMS},
		Role:      role, Online: true,
	}))
}

func (w *turnInfoWorld) putAI(id, user, name, account string, allow []string, sec bool) {
	w.h.Rows.Put(turnGroupID, "member", id, turnMustJSON(proto.AIMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id, Seq: 3}, Group: turnGroupID, Kind: "ai", User: user, Name: name, LastSeen: turnTimeMS},
		CLI:       "claude", Host: w.homeKey.ID(), HostName: "node", Secretary: sec, Account: account,
		Allow: allow, Approvers: []string{user}, State: "waiting", Path: "direct",
	}))
}

func (w *turnInfoWorld) taskSession(aiID, name string) host.Session {
	s := w.sessionFor("task")
	s.Member, s.Name, s.CLISession = aiID, name, "c1"
	return s
}

func (w *turnInfoWorld) secSession() host.Session {
	s := w.sessionFor("secretary")
	s.CLISession = "c1"
	return s
}

func (w *turnInfoWorld) mentionInThread(who, aiName, text string) error {
	return w.writeInThread(who, aiName, text, proto.TextBody{})
}

func (w *turnInfoWorld) writeInThread(who, aiName, text string, body proto.TextBody) error {
	by := tiPMemID
	if who == "Q" {
		by = tiQMemID
	}
	aiID := tiQPersonalID
	if aiName == "Q-team" {
		aiID = tiQTeamID
	}
	w.changeTask(func(task *proto.TaskRow) { task.Assignee = aiID })
	th := turnTaskID
	return w.give(w.taskSession(aiID, aiName), proto.MessageRow[proto.TextBody, proto.NoCard]{Thread: &th, By: by, Text: text, Body: body})
}

// correctFinished is P's correction of a document of the finished task. It
// goes to the main line, as the AI has no session of that task any more.
func (w *turnInfoWorld) correctFinished(quote, doc, text string) error {
	w.changeTask(func(task *proto.TaskRow) { task.Assignee, task.State = tiQPersonalID, "done" })
	s := w.sessionFor("group")
	s.Member, s.Name, s.CLISession = tiQPersonalID, "Q-personal", "c1"
	re := turnTaskID
	body := proto.TextBody{At: &proto.TextAt{N: turnTimeMS, Doc: doc, Quote: quote}}
	return w.give(s, proto.MessageRow[proto.TextBody, proto.NoCard]{By: tiPMemID, Text: text, Re: &re, Body: body})
}

func (w *turnInfoWorld) changeTask(change func(*proto.TaskRow)) {
	raw, _ := w.h.Rows.Get(turnGroupID, "task", turnTaskID)
	var task proto.TaskRow
	proto.Decode(raw, &task)
	change(&task)
	w.h.Rows.Put(turnGroupID, "task", turnTaskID, turnMustJSON(task))
}

// give composes the turn that gives a session the message.
func (w *turnInfoWorld) give(s host.Session, msg proto.MessageRow[proto.TextBody, proto.NoCard]) (err error) {
	msg.RowHeader = proto.RowHeader{Type: "msg", ID: turnCallID, Seq: 10}
	msg.Pos, msg.Group, msg.Kind, msg.Timestamp, msg.Mentions = 10, turnGroupID, "text", turnTimeMS, []string{s.Member}
	item := proto.Item{Item: 1, AI: proto.ID(s.Member), Why: "mention", Task: proto.ID(s.Task), Msg: proto.ID(turnCallID)}
	raw := turnMustJSON(proto.InboxItem{Item: item, Msg: turnMustJSON(msg)})
	w.text, _, err = host.Compose(w.h, s, host.ItemsTurn, []json.RawMessage{raw})
	return err
}

func (w *turnInfoWorld) listAndMentionInThread(text string) error {
	w.putAI(tiQTeamID, w.qUser, "Q-team", "team", []string{w.pUser}, false)
	return w.mentionInThread("P", "Q-team", text)
}

func (w *turnInfoWorld) composeTaskDecision(actor, choice string) (err error) {
	by := tiPMemID
	if actor == "Q" {
		by = tiQMemID
	}
	th := turnTaskID
	raw := w.decisionInbox(tiQTeamID, &th, []string{w.qUser}, by, choice)
	w.text, _, err = host.Compose(w.h, w.taskSession(tiQTeamID, "Q-team"), host.ItemsTurn, []json.RawMessage{raw})
	return err
}

func (w *turnInfoWorld) decisionInbox(aiID string, thread *string, to []string, by, choice string) json.RawMessage {
	var taskID proto.ID
	if thread != nil {
		taskID = proto.ID(*thread)
	}
	card := turnMustJSON(proto.MessageRow[proto.DecisionBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: turnCallID, Seq: 14},
		Pos:       14, Group: turnGroupID, Thread: thread, Main: true, By: aiID, Kind: "decision", Timestamp: turnTimeMS, Mentions: []string{},
		Body:  proto.DecisionBody{Task: thread, Question: "Where should the notice go?", Options: []proto.DecisionOption{{ID: "A", Label: "Top bar", Effect: "Visible"}}, To: to},
		State: &proto.CardState{Status: "decided", By: &by, Choice: &choice},
	})
	return turnMustJSON(proto.InboxItem{Item: proto.Item{Item: 4, AI: proto.ID(aiID), Why: "decided", Task: taskID, Msg: proto.ID(turnCallID)}, Msg: card})
}

func (w *turnInfoWorld) composeSecretaryConfirmed(account string, allow []string, confirmer string) (err error) {
	if allow == nil {
		allow = []string{}
	}
	w.putAI(turnSecID, w.pUser, "Secretary", account, allow, true)
	body := proto.BriefBody{
		Title: "Connection path", Goal: "Show path.", Criteria: []string{"1 s"},
		Scope:     proto.BriefScope{In: []string{"node"}, Out: []string{}},
		Tasks:     []proto.BriefTask{{Title: "Node", Assignee: tiQTeamID, Depends: []int{}}},
		Requester: tiPMemID,
	}
	msg := turnMustJSON(proto.MessageRow[proto.BriefBody, *proto.CardState]{
		RowHeader: proto.RowHeader{Type: "msg", ID: turnBriefID, Seq: 15},
		Pos:       15, Group: turnGroupID, Main: true, By: turnSecID, Kind: "brief", Timestamp: turnTimeMS, Mentions: []string{},
		Body: body, State: &proto.CardState{Status: "confirmed", By: &confirmer},
	})
	raw := turnMustJSON(proto.InboxItem{Item: proto.Item{Item: 5, AI: proto.ID(turnSecID), Why: "confirmed", Msg: proto.ID(turnBriefID)}, Msg: msg})
	w.text, _, err = host.Compose(w.h, w.secSession(), host.ItemsTurn, []json.RawMessage{raw})
	return err
}

func (w *turnInfoWorld) checkFirstItem(doc *godog.DocString) error {
	for i, line := range strings.Split(w.text, "\n") {
		if strings.HasPrefix(line, "== 1 of ") {
			return w.checkLines(doc, i, 2)
		}
	}
	return fmt.Errorf("first item missing from:\n%s", w.text)
}

func (w *turnInfoWorld) checkLines(doc *godog.DocString, start, count int) error {
	lines := strings.Split(w.text, "\n")
	if len(lines) < start+count || strings.Join(lines[start:start+count], "\n") != doc.Content {
		return fmt.Errorf("got:\n%s\nwant:\n%s", w.text, doc.Content)
	}
	return nil
}
