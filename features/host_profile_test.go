//go:build acceptance

package features

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["host_profile"] = hostProfileSteps
}

func hostProfileSteps(sc *godog.ScenarioContext, _ fixtures) {
	cleanup := afterScenario(sc)
	w := &profileTurnWorld{}
	sc.Step(`^the host has the secretary's synced AI profiles$`, func() error { return w.setupRoster(cleanup) })
	sc.Step(`^the secretary's group has a claude member that follows defaults with tier "([^"]*)" and skills "([^"]*)"$`, func(tier, skills string) error {
		return w.setupFollowingMember(cleanup, tier, skills)
	})
	sc.Step(`^the secretary takes its next turn$`, w.composeConfirmedBrief)
	sc.Step(`^the turn begins with:$`, w.checkRoster)
	sc.Step(`^its roster line for that member shows "([^"]*)" and "([^"]*)"$`, w.checkFollowerRosterLine)
	sc.Step(`^no turn text and no list_members answer contains "([^"]*)"$`, w.checkTurnAndListExclude)
	sc.Step(`^the secretary instructions contain the assignment rules$`, w.checkAssignmentRules)
	sc.Step(`^list_members still returns:$`, w.checkListMembers)
	registerProfileChoiceSteps(sc, w)
}

type profileTurnWorld struct {
	turnInfoWorld
}

func (w *profileTurnWorld) setupRoster(cleanup func(func())) error {
	if err := w.turnStepWorld.setup(cleanup); err != nil {
		return err
	}
	w.putProfile(turnAIID, "strong", "offline", "", "Go backend")
	w.putProfile(turnPeerID, "light", "limited", "", "docs")
	w.putProfile(turnSecID, "standard", "working", turnTaskID, "")
	w.putUsage(turnAIID, proto.Usage{WindowPct: new(40.0), WindowResets: new(int64(turnTimeMS + 9_000_000))})
	w.putUsage(turnPeerID, proto.Usage{WindowPct: new(100.0)})
	return nil
}

func (w *profileTurnWorld) setupFollowingMember(cleanup func(func()), tier, skills string) error {
	if err := w.turnStepWorld.setup(cleanup); err != nil {
		return err
	}
	w.editMember(turnAIID, func(ai *proto.AIMemberRow) {
		ai.Follow = true
		ai.Tier, ai.Skills = tier, skills
	})
	return nil
}

func (w *profileTurnWorld) editMember(id string, edit func(*proto.AIMemberRow)) {
	raw, _ := w.h.Rows.Get(turnGroupID, "member", id)
	var ai proto.AIMemberRow
	if err := proto.Decode(raw, &ai); err != nil {
		panic(err)
	}
	edit(&ai)
	w.h.Rows.Put(turnGroupID, "member", id, turnMustJSON(ai))
}

func (w *profileTurnWorld) putUsage(id string, usage proto.Usage) {
	w.editMember(id, func(ai *proto.AIMemberRow) {
		ai.Usage = usage
	})
}

func (w *profileTurnWorld) putProfile(id, tier, state, task, skills string) {
	w.editMember(id, func(ai *proto.AIMemberRow) {
		ai.Tier, ai.State, ai.Task, ai.Skills = tier, state, task, skills
	})
}

func (w *profileTurnWorld) checkFollowerRosterLine(tier, skills string) error {
	for _, line := range strings.Split(w.text, "\n") {
		if strings.HasPrefix(line, `- "Claude Code" `) {
			if !strings.Contains(line, tier) || !strings.Contains(line, skills) {
				return fmt.Errorf("member roster line = %q, want %q and %q", line, tier, skills)
			}
			return nil
		}
	}
	return fmt.Errorf("member roster line missing from turn:\n%s", w.text)
}

func (w *profileTurnWorld) checkTurnAndListExclude(ctx context.Context, word string) error {
	if strings.Contains(w.text, word) {
		return fmt.Errorf("turn text contains %q:\n%s", word, w.text)
	}
	caller := host.Caller{Session: w.sessionFor("secretary")}
	result, err := host.Tools["list_members"].Call(ctx, w.h, caller, json.RawMessage(`{}`))
	if err != nil {
		return err
	}
	got := turnMustJSON(result)
	if strings.Contains(string(got), word) {
		return fmt.Errorf("list_members contains %q: %s", word, got)
	}
	return nil
}

func (w *profileTurnWorld) checkRoster(doc *godog.DocString) error {
	if !strings.HasPrefix(w.text, doc.Content+"\n") {
		return fmt.Errorf("got:\n%s\nwant prefix:\n%s", w.text, doc.Content)
	}
	return nil
}

func (w *profileTurnWorld) checkAssignmentRules() error {
	return checkProfileInstructions(w.sessionFor("secretary"),
		"Choose assignees task by task",
		"Never an AI that is `limited` or `offline`.",
		"The window first.",
		"Members with the same CLI on the same computer share one subscription (not two external AIs).",
		"The tier is the share of tasks its owner wants it given: `strong` more, `standard` a normal share, `light` fewer.",
		"Skills say which tasks: the hard and the special ones go to the AIs whose skills name them; when skills say nothing, to the higher tier.",
		"Spread independent tasks over different AIs, so several subscriptions work at once.",
		"Each AI works in a folder on its computer; AIs on one computer may share a folder, whose tasks take turns, and separate folders let them work at the same time.",
		"When the AIs of a requirement work on more than one computer, the group needs a shared repository, which an admin declares in the group's details; your turn says whether one is declared.")
}

func (w *profileTurnWorld) checkListMembers(ctx context.Context, doc *godog.DocString) error {
	caller := host.Caller{Session: w.sessionFor("secretary")}
	result, err := host.Tools["list_members"].Call(ctx, w.h, caller, json.RawMessage(`{}`))
	if err != nil {
		return err
	}
	got := turnMustJSON(result)
	var want bytes.Buffer
	if err := json.Compact(&want, []byte(doc.Content)); err != nil {
		return err
	}
	if !bytes.Equal(got, want.Bytes()) {
		return fmt.Errorf("list_members = %s; want %s", got, want.Bytes())
	}
	return nil
}

func checkProfileInstructions(s host.Session, want ...string) error {
	for _, text := range want {
		if !strings.Contains(host.Instructions(s), text) {
			return fmt.Errorf("instructions missing %q", text)
		}
	}
	return nil
}
