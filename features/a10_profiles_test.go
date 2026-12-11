//go:build acceptance

package features

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() { stepSets["a10_profiles"] = a10ProfilesSteps }

type a10ProfileWorld struct {
	homeProfileWorld
	f        fixtures
	cleanup  func(func())
	turn     profileTurnWorld
	commit   int
	assignee string
	models   *a10ModelsWorld
}

func a10ProfilesSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &a10ProfileWorld{f: f, cleanup: afterScenario(sc)}
	w.now = time.UnixMilli(1763600000000)
	sc.Step(`^the profiles cast$`, func() error { return w.cast("M", "cast") })
	sc.Step(`^the profiles cast with (M|S) the assignee of task T$`, func(as string) error { return w.cast(as, "cast") })
	sc.Step(`^the profiles cast with every AI at the default tier and M the assignee of task T$`, func() error { return w.cast("M", "default") })
	sc.Step(`^the profiles cast with C strong, S standard and S the assignee of task T$`, func() error { return w.cast("S", "secretary") })
	sc.Step(`^a fresh profiles task flow with M the assignee of task T$`, func() error { return w.cast("M", "cast") })
	sc.Step(`^a new AI member "([^"]*)" joins$`, w.add)
	sc.Step(`^the member row of "([^"]*)" has tier "([^"]*)" and skills "([^"]*)"$`, w.fields)
	sc.Step(`^the owner sends member set for "([^"]*)" with tier "([^"]*)" and skills "([^"]*)"$`, w.editFields)
	sc.Step(`^member set for "([^"]*)" with tier "([^"]*)" is "([^"]*)" from its host, another person and an admin who is not its owner$`, w.forbidden)
	sc.Step(`^member set for "([^"]*)" is "([^"]*)" with tier "expert", with skills of 201 code points and with skills holding a line break$`, w.invalid)
	sc.Step(`^in the owner's browser the AI member panel of "([^"]*)" shows tier "([^"]*)" and skills "([^"]*)"$`, w.fields)
	sc.Step(`^the owner sets tier "([^"]*)" and skills "([^"]*)" for "([^"]*)" in the browser$`, func(tier, skills, name string) error { return w.editFields(name, tier, skills) })
	sc.Step(`^no other person's browser offers the editor of "([^"]*)"$`, func(name string) error { return w.forbidden(name, "strong", "forbidden") })
	sc.Step(`^L is limited and the host of S is offline$`, w.offlineRoster)
	sc.Step(`^C takes its next turn$`, w.secretaryTurn)
	sc.Step(`^the turn lists every AI member with its folder, tier, state and skills as in section 3 of the profiles contract$`, w.roster)
	sc.Step(`^the turn lists L as "limited" and S as "offline"$`, w.roster)
	sc.Step(`^C's instructions hold the rules of assignment$`, func() error { return w.turn.checkAssignmentRules() })
	sc.Step(`^list_members answers as in step 1, with each AI's folder$`, w.listMembers)
	w.models = a10ModelSteps(sc, f, w.cleanup)
	a10ChoiceSteps(sc, f, w.cleanup)
}

func (w *a10ProfileWorld) cast(assignee, mode string) error {
	if err := w.setup(); err != nil {
		return err
	}
	w.assignee = assignee
	w.commit = 0
	w.state.Group.Limits.AskDepth = 4
	w.members[assignee] = w.members["assignee"]
	other := map[string]string{"M": "S", "S": "M"}[assignee]
	w.members[other], w.members["C"] = w.members["peer"], w.members["secretary"]
	if err := w.add("L"); err != nil {
		return err
	}
	for _, name := range []string{"S", "M", "L", "C"} {
		ai := w.state.AIs[w.members[name]]
		ai.Name, ai.CLI, ai.State, ai.Account, ai.HostName, ai.Workspace = name, "claude", "waiting", "personal", "node", "/work/"+name
		ai.Profile = proto.Profile{Tier: a10CastTier(name, mode)}
		w.state.AIs[ai.ID] = ai
	}
	return nil
}

func a10CastTier(name, mode string) string {
	if mode == "default" {
		return "standard"
	}
	if mode == "secretary" {
		return map[string]string{"S": "standard", "M": "standard", "L": "light", "C": "strong"}[name]
	}
	return map[string]string{"S": "strong", "M": "standard", "L": "light", "C": "standard"}[name]
}

func (w *a10ProfileWorld) add(name string) error {
	w.ai = exampleID("a10 " + name)
	p := proto.MemberAddAI{MemberCommand: w.command("add_ai"), CLI: "claude", Name: name, Workspace: "/work/" + name, Account: "personal", Approvers: []string{}}
	if err := w.apply(w.hosts["assignee"], p); err != nil {
		return err
	}
	w.members[name] = string(w.ai)
	return w.checkAnswer("")
}

func (w *a10ProfileWorld) fields(name, tier, skills string) error {
	ai := w.state.AIs[w.members[name]]
	return hostModelsEqual([]string{ai.Tier, ai.Skills}, []string{tier, skills})
}

func (w *a10ProfileWorld) editFields(name, tier, skills string) error {
	if w.models.persist != nil {
		return w.models.ownerEdit(tier, skills)
	}
	w.ai = proto.ID(w.members[name])
	return w.set(w.ownerKey, proto.ProfileSet{Tier: &tier, Skills: &skills}, "")
}

func (w *a10ProfileWorld) forbidden(name, tier, code string) error {
	w.ai = proto.ID(w.members[name])
	before := w.state.AIs[string(w.ai)]
	for _, role := range []string{"member", "admin"} {
		key := exampleKey("a10 " + role)
		log, err := homeLog([]identity.Key{key})
		if err != nil {
			return err
		}
		w.state.Logs[log.User] = log
		id := string(exampleID("a10 " + role))
		w.state.People[id] = proto.HumanMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, Group: w.state.ID, Kind: "human", User: key.ID()}, Role: role}
		if err := w.set(key, proto.ProfileSet{Tier: &tier}, code); err != nil {
			return err
		}
	}
	if err := w.set(w.hosts["assignee"], proto.ProfileSet{Tier: &tier}, code); err != nil {
		return err
	}
	return hostModelsEqual(w.state.AIs[string(w.ai)], before)
}

func (w *a10ProfileWorld) invalid(name, code string) error {
	w.ai = proto.ID(w.members[name])
	before := w.state.AIs[string(w.ai)]
	for _, p := range []proto.ProfileSet{{Tier: new("expert")}, {Skills: new(strings.Repeat("x", 201))}, {Skills: new("two\nlines")}} {
		if err := w.set(w.ownerKey, p, code); err != nil {
			return err
		}
	}
	return hostModelsEqual(w.state.AIs[string(w.ai)], before)
}

func (w *a10ProfileWorld) setState(name, state string) {
	ai := w.state.AIs[w.members[name]]
	ai.State = state
	w.state.AIs[ai.ID] = ai
}

func (w *a10ProfileWorld) offlineRoster() { w.setState("L", "limited"); w.setState("S", "offline") }

func (w *a10ProfileWorld) syncTurn() error {
	if w.turn.h == nil {
		if err := w.turn.turnStepWorld.setup(w.cleanup); err != nil {
			return err
		}
	}
	for name, id := range map[string]string{"S": turnAIID, "M": turnPeerID, "L": tiPAIID, "C": turnSecID} {
		ai := w.state.AIs[w.members[name]]
		ai.ID, ai.Group, ai.User, ai.Host = id, turnGroupID, w.turn.ownerID, w.turn.homeKey.ID()
		ai.Allow, ai.Approvers = []string{}, []string{w.turn.ownerID}
		w.turn.h.Rows.Put(turnGroupID, "member", id, turnMustJSON(ai))
	}
	task := w.turn.taskRow()
	task.Assignee = map[string]string{"M": turnPeerID, "S": turnAIID}[w.assignee]
	w.turn.h.Rows.Put(turnGroupID, "task", turnTaskID, turnMustJSON(task))
	return nil
}

func (w *a10ProfileWorld) secretaryTurn() error {
	if err := w.syncTurn(); err != nil {
		return err
	}
	return w.turn.composeConfirmedBrief()
}

func (w *a10ProfileWorld) roster() error {
	want := "[SoloDawn] group \"Website\" · you are \"Secretary\" · secretary session\nAI members (CLI on computer · folder · tier · state · skills):\n- \"C\" · claude on node · /work/C · standard · waiting\n- \"L\" · claude on node · /work/L · light · limited · docs\n- \"M\" · claude on node · /work/M · standard · waiting\n- \"S\" · claude on node · /work/S · strong · offline · Go backend"
	if !strings.HasPrefix(w.turn.text, want+"\n") {
		return fmt.Errorf("turn = %q, want prefix %q", w.turn.text, want)
	}
	return nil
}

func (w *a10ProfileWorld) listMembers(ctx context.Context) error {
	got, err := host.Tools["list_members"].Call(ctx, w.turn.h, host.Caller{Session: w.turn.sessionFor("secretary")}, json.RawMessage(`{}`))
	if err != nil {
		return err
	}
	var result struct {
		Members []map[string]any `json:"members"`
	}
	if err := json.Unmarshal(turnMustJSON(got), &result); err != nil {
		return err
	}
	want := []map[string]any{
		{"name": "C", "kind": "ai", "host": "node", "workspace": "/work/C", "state": "waiting", "account": "personal", "usage": map[string]any{}},
		{"name": "L", "kind": "ai", "host": "node", "workspace": "/work/L", "state": "limited", "account": "personal", "usage": map[string]any{}},
		{"name": "M", "kind": "ai", "host": "node", "workspace": "/work/M", "state": "waiting", "account": "personal", "usage": map[string]any{}},
		{"name": "S", "kind": "ai", "host": "node", "workspace": "/work/S", "state": "offline", "account": "personal", "usage": map[string]any{}},
		{"name": "owner", "kind": "human"},
	}
	return hostModelsEqual(result.Members, want)
}
