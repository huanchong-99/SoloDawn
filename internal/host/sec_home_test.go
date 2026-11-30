package host

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func setSavedHomes(t *testing.T, db *store.Store, homes ...proto.Home) {
	t.Helper()
	err := db.Write(func(tx *store.Tx) error {
		_, err := tx.Exec("INSERT OR REPLACE INTO setting(key, value) VALUES('homes', ?)", marshalWire(homes))
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestGroupHomeMatchesEdgeCases(t *testing.T) {
	r := newDeliverRig(t, false)
	d := deliv(r.h)
	homeA, homeB := r.homeKey.ID(), r.home2Key.ID()
	if groupHomeMatches(r.h, d, "", testGroup1) {
		t.Fatal("empty home matched")
	}
	if groupHomeMatches(r.h, d, homeA, "") {
		t.Fatal("empty group matched")
	}
	if groupHomeMatches(r.h, d, homeA, testGroup1) {
		t.Fatal("unrecorded group matched")
	}
	setSavedHomes(t, r.db, proto.Home{Group: testGroup1, Home: homeA, Name: "A"})
	if !groupHomeMatches(r.h, d, homeA, testGroup1) {
		t.Fatal("saved home did not match")
	}
	if groupHomeMatches(r.h, d, homeB, testGroup1) {
		t.Fatal("foreign home matched saved group")
	}
	if groupHomeMatches(r.h, d, homeA, testGroup2) {
		t.Fatal("unknown group matched when another group was saved")
	}
	d.mu.Lock()
	d.groupLocked(testGroup2, homeB)
	d.mu.Unlock()
	if !groupHomeMatches(r.h, d, homeB, testGroup2) || groupHomeMatches(r.h, d, homeA, testGroup2) {
		t.Fatal("in-memory groupSync home check failed")
	}
	r.setSetting("homes", 123)
	if groupHomeMatches(r.h, d, homeA, testGroup1) {
		t.Fatal("corrupt saved homes matched")
	}
}

func TestForeignHomePushRejected(t *testing.T) {
	r := newDeliverRig(t, false)
	homeB := r.homeKey.ID()
	homeA := r.home2Key.ID()
	foreignConn := newFakeDeliverHome()
	t.Cleanup(foreignConn.closeConn)

	r.setSetting("homes", []proto.Home{
		{Group: testGroup1, Home: homeB, Name: "Group B"},
		{Group: testGroup2, Home: homeA, Name: "Group A"},
	})
	r.putGroup(proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: testGroup1, Seq: 1},
		Name:      "Group B", Home: homeB, Secretary: testSec,
	})
	r.putAIMember(testAI1, "Claude", r.hostKey.ID(), false, 2)
	r.h.Rows.Put(testGroup1, "member", testHuman, json.RawMessage(marshalWire(proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: testHuman, Seq: 3}, Group: testGroup1, Kind: "human", User: "watcher-user", Name: "Watcher"},
		Role:      "member",
	})))
	origNote := json.RawMessage(`{"r":"note","id":"n1","seq":5,"text":"legit"}`)
	r.h.Rows.Put(testGroup1, "note", "n1", origNote)
	r.h.Attach(homeB, r.home)
	r.h.Attach(homeA, foreignConn)
	r.waitGroupLive(testGroup1)
	r.waitGroupLive(testGroup2)

	// 1. Foreign home A pushes rows targeting Group B.
	spoofRows := []json.RawMessage{
		json.RawMessage(`{"r":"note","id":"n1","seq":99,"text":"spoofed"}`),
		json.RawMessage(`{"r":"note","id":"spoof","seq":100,"text":"injected"}`),
	}
	r.h.Push(homeA, json.RawMessage(marshalWire(proto.Rows{Type: "rows", Group: testGroup1, Rows: spoofRows})))
	if got, ok := r.h.Rows.Get(testGroup1, "note", "n1"); !ok || string(got) != string(origNote) {
		t.Errorf("foreign rows overwrote Group B row: ok=%v got=%s", ok, got)
	}
	if got, ok := r.h.Rows.Get(testGroup1, "note", "spoof"); ok {
		t.Errorf("foreign rows injected row into Group B: %s", got)
	}

	// 2. Foreign home A pushes inbox mention targeting Group B.
	msg := r.makeTextMsg(testMsg1, nil, "spoofed mention")
	r.pushItem(r.home2Key, homeA, testGroup1, proto.Item{Item: 701, AI: testAI1, Why: "mention", Msg: testMsg1}, msg)
	r.waitAIUnbusy(testGroup1, testAI1)
	if len(r.runtime.recorded()) != 0 || r.h.QueuedCount(testGroup1, testAI1) != 0 || foreignConn.ackCountFor(701) != 0 {
		t.Errorf("foreign inbox item was accepted: turns=%d queued=%d acks=%d", len(r.runtime.recorded()), r.h.QueuedCount(testGroup1, testAI1), foreignConn.ackCountFor(701))
	}

	// 3. Foreign home A pushes watch item (via inbox and directly via watchItem) targeting Group B.
	key := SessionKey{Group: testGroup1, Member: testAI1}
	if err := r.h.Sessions.Move(key, Dormant, Takeover); err != nil {
		t.Fatal(err)
	}
	watchCard := &proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: testMsg2, Seq: 12},
		Pos:       12, Group: testGroup1, By: testHuman, Kind: "confirm", Timestamp: testStartMS, Mentions: []string{}, Body: json.RawMessage(`{}`),
	}
	r.pushItem(r.home2Key, homeA, testGroup1, proto.Item{Item: 702, AI: testAI1, Why: "watch", Msg: testMsg2}, watchCard)
	if got := r.h.Watchers(testGroup1, testAI1); len(got) != 0 || foreignConn.ackCountFor(702) != 0 {
		t.Errorf("foreign inbox watch item granted watch in Group B: watchers=%v acks=%d", got, foreignConn.ackCountFor(702))
	}
	watchItem(r.h, verifiedItem{
		home:  homeA,
		group: testGroup1,
		item:  proto.Item{Item: 703, AI: testAI1, Why: "watch", Msg: testMsg2},
		wire:  proto.InboxItem{Item: proto.Item{Item: 703, AI: testAI1, Why: "watch", Msg: testMsg2}, Msg: json.RawMessage(marshalWire(watchCard))},
	})
	if got := r.h.Watchers(testGroup1, testAI1); len(got) != 0 || foreignConn.ackCountFor(703) != 0 {
		t.Errorf("direct foreign watchItem granted watch in Group B: watchers=%v acks=%d", got, foreignConn.ackCountFor(703))
	}

	// 4. Foreign home A pushes reset targeting Group B.
	r.h.Push(homeA, json.RawMessage(marshalWire(proto.Reset{Type: "reset", Group: testGroup1})))
	if _, ok := r.h.Rows.Get(testGroup1, "note", "n1"); !ok {
		t.Errorf("foreign reset wiped Group B rows")
	}

	// 5. Push for an unrecorded group is dropped without creating group sync state or rows.
	unrecorded := string(testCanonicalID(98))
	r.h.Push(homeB, json.RawMessage(marshalWire(proto.Rows{
		Type:  "rows",
		Group: unrecorded,
		Rows:  []json.RawMessage{json.RawMessage(`{"r":"note","id":"u1","seq":1}`)},
	})))
	if _, ok := r.h.Rows.Get(unrecorded, "note", "u1"); ok {
		t.Errorf("rows for unrecorded group %s were accepted", unrecorded)
	}
	if got := deliv(r.h).groupHome(unrecorded); got != "" {
		t.Errorf("unrecorded group %s recorded home %q", unrecorded, got)
	}
}

func makeApprovalDecidedMsg(group string, cardID proto.ID, status string) *proto.MsgRow {
	return &proto.MsgRow{
		RowHeader: proto.RowHeader{Type: "msg", ID: string(cardID), Seq: 30},
		Pos:       30,
		Group:     group,
		Main:      true,
		By:        testAI1,
		Kind:      "approval",
		Timestamp: testStartMS,
		Mentions:  []string{},
		Body:      json.RawMessage(`{}`),
		State:     &proto.CardState{Status: status},
	}
}

func TestCrossGroupAndCrossHomeDecidedCannotSatisfyApprovalWait(t *testing.T) {
	cases := []struct {
		name          string
		spoofSameHome bool
	}{
		{name: "foreign_home_other_group", spoofSameHome: false},
		{name: "same_home_other_group", spoofSameHome: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newDeliverRig(t, false)
			homeB := r.homeKey.ID()
			spoofHome := r.home2Key.ID()
			spoofKey := r.home2Key
			if tc.spoofSameHome {
				spoofHome = homeB
				spoofKey = r.homeKey
			}
			r.setSetting("homes", []proto.Home{
				{Group: testGroup1, Home: homeB, Name: "Group B"},
				{Group: testGroup2, Home: spoofHome, Name: "Group A"},
			})
			r.putGroup(proto.GroupRow{
				RowHeader: proto.RowHeader{Type: "group", ID: testGroup1, Seq: 1},
				Name:      "Group B", Home: homeB, Secretary: testSec, Limits: proto.Limits{ApprovalWaitS: 5},
			})
			r.putAIMember(testAI1, "Claude", r.hostKey.ID(), false, 2)
			// Group A also hosts testAI1 locally so pushInbox -> lookupLocalAI reaches tryOpenWait.
			aiInGroupA := proto.AIMemberRow{
				MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: testAI1, Seq: 2}, Group: testGroup2, Kind: "ai", User: r.ownerKey.ID(), Name: "Claude"},
				CLI:       "claude", Host: r.hostKey.ID(), HostName: "n", Account: "personal", Allow: []string{}, Approvers: []string{}, State: "dormant", Path: "local",
			}
			r.h.Rows.Put(testGroup2, "member", testAI1, json.RawMessage(marshalWire(aiInGroupA)))
			r.home.onCmd = func(_ context.Context, cmd proto.Cmd) (json.RawMessage, error) {
				var post proto.Post[proto.ApprovalBody]
				if proto.Decode([]byte(cmd.Env.Payload), &post) != nil || post.Kind != "approval" {
					return json.RawMessage(`{"re":1,"ok":true}`), nil
				}
				// Spoofed approval in Group A carrying Group B's cardID.
				spoofItem := proto.Item{Item: 801, AI: testAI1, Why: "decided", Msg: post.Nonce}
				r.pushItem(spoofKey, spoofHome, testGroup2, spoofItem, makeApprovalDecidedMsg(testGroup2, post.Nonce, "approved"))
				// Legitimate denial in Group B from Home B.
				legitItem := proto.Item{Item: 802, AI: testAI1, Why: "decided", Msg: post.Nonce}
				r.pushItem(r.homeKey, homeB, testGroup1, legitItem, makeApprovalDecidedMsg(testGroup1, post.Nonce, "denied"))
				return json.RawMessage(`{"re":1,"ok":true}`), nil
			}
			r.h.Attach(homeB, r.home)
			if !tc.spoofSameHome {
				connA := newFakeDeliverHome()
				t.Cleanup(connA.closeConn)
				r.h.Attach(spoofHome, connA)
			}
			r.waitGroupLive(testGroup1)
			r.waitGroupLive(testGroup2)

			sess, ok := r.h.Sessions.Get(SessionKey{Group: testGroup1, Member: testAI1})
			if !ok {
				t.Fatal("missing group session")
			}
			val, err := Tools["approve"].Call(t.Context(), r.h, Caller{Session: sess, Level: 3}, json.RawMessage(`{"tool_name":"Bash","input":{"command":"echo hi"},"tool_use_id":"u1"}`))
			if err != nil {
				t.Fatalf("approve returned error: %v", err)
			}
			res := val.(ApprovalResult)
			if res.Behavior != "deny" || res.Message != denyOwnerMessage {
				t.Fatalf("spoofed Group A decided satisfied Group B approval wait: got %+v, want deny (%q)", res, denyOwnerMessage)
			}
		})
	}
}
