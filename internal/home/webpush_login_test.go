package home_test

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func wpushLoginRecv(t *testing.T, ch <-chan wpushCaptured) wpushCaptured {
	t.Helper()
	select {
	case c := <-ch:
		return c
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for login push; saw no HTTP push")
		return wpushCaptured{}
	}
}

func TestWebPushLoginReminder(t *testing.T) {
	srv, got := wpushServer(t, nil)
	var mu sync.Mutex
	now := time.UnixMilli(clock)
	clockFn := func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }

	var nextRows []home.Row
	homeDev := device(95)
	owner := wpushBrowserOne.ID()
	guest := wpushGuestDev.ID()
	w := wpushStartWorld(t, runOpen(t), homeDev, func() []home.Row { return nextRows }, func(cfg *home.LoopConfig) {
		cfg.Now = clockFn
	})

	// Home with no group of P sends nothing.
	w.loop.RemindLogin(id(101), owner)
	select {
	case c := <-got:
		t.Fatalf("unexpected push with no groups: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}

	// Create two groups with the higher group id first to prove lowest group id wins.
	hi, lo := groupID, wpushGroupTwo
	if hi < lo {
		hi, lo = lo, hi
	}
	wpushFoundGroup(t, w, hi, "High", 10)
	wpushFoundGroup(t, w, lo, "Low", 20)

	emit := func(grp string, n byte, rows ...home.Row) {
		nextRows = rows
		wpushCmdOK(t, w, wpushHostNode, wpushHostNode.Sign(fmt.Sprintf(`{"t":"emit","n":%q,"ts":%d,"g":%q}`, id(n), clock, grp)))
	}
	guestAdd := fmt.Sprintf(`{"t":"device","user":%q,"ver":1,"op":"add","dev":%q,"kind":"browser","name":"dev"}`, guest, guest)
	emit(lo, 29,
		home.RowOf(proto.DeviceRow{
			RowHeader:    proto.RowHeader{Type: "device", ID: guest + ":1"},
			DeviceChange: proto.DeviceChange{User: guest, Version: 1, Op: "add", Device: guest, Kind: "browser", Name: "dev"},
			Env:          wpushGuestDev.Sign(guestAdd),
		}),
		home.RowOf(proto.HumanMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: wpushGuestMem}, Group: lo, Kind: "human", User: guest, Name: "Guest"},
			Role:      "member",
		}),
	)

	// Subscribe two browsers of the owner (first with empty on-list: login needs no on choice)
	// and one browser of another person (guest).
	kOff := wpushMakeKeys(11, wpushTestURL(srv.URL, "/off"))
	kOn := wpushMakeKeys(12, wpushTestURL(srv.URL, "/on"))
	kGuest := wpushMakeKeys(13, wpushTestURL(srv.URL, "/guest"))
	wpushCmdOK(t, w, wpushBrowserOne, wpushSignOn(wpushBrowserOne, 30, lo, kOff, []string{}))
	wpushCmdOK(t, w, wpushBrowserTwo, wpushSignOn(wpushBrowserTwo, 31, lo, kOn, []string{"mention"}))
	wpushCmdOK(t, w, wpushGuestDev, wpushSignOn(wpushGuestDev, 33, lo, kGuest, []string{"mention"}))

	// Keep second owner browser connected so it gets nothing.
	online := wpushAttachRaw(w, wpushBrowserTwo)
	defer func() { w.loop.Detach(online.conn); <-online.conn.Gone() }()

	// A frame for another user is ignored.
	w.loop.RemindLogin(id(102), guest)
	select {
	case c := <-got:
		t.Fatalf("unexpected push for another user: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}

	// Owner login frame reminds only the offline owner browser, naming the lowest group id.
	reqID := id(103)
	w.loop.RemindLogin(reqID, owner)
	call := wpushLoginRecv(t, got)
	equal(t, call.path, "/off")
	plain := wpushDecrypt(t, kOff, call.wire)
	wantJSON := fmt.Sprintf(`{"g":%q,"msg":"","group":"Low","kind":"login","who":""}`, lo)
	equal(t, string(plain), wantJSON)
	wpushNoSubstrings(t, plain, `"title"`, `"code"`, reqID)

	// A second frame with the same id sends nothing, even just before 10 minutes.
	advance(10*time.Minute - time.Millisecond)
	w.loop.RemindLogin(reqID, owner)
	select {
	case c := <-got:
		t.Fatalf("duplicate login id sent again: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}

	// At 10 minutes the id is forgotten and a new frame sends again.
	advance(time.Millisecond)
	w.loop.RemindLogin(reqID, owner)
	call = wpushLoginRecv(t, got)
	equal(t, call.path, "/off")

	// Revoke the offline browser: it must no longer receive login reminders.
	rev := fmt.Sprintf(`{"t":"device","user":%q,"ver":5,"op":"revoke","dev":%q}`, owner, wpushBrowserOne.ID())
	emit(lo, 34, home.RowOf(proto.DeviceRow{
		RowHeader:    proto.RowHeader{Type: "device", ID: owner + ":5"},
		DeviceChange: proto.DeviceChange{User: owner, Version: 5, Op: "revoke", Device: wpushBrowserOne.ID()},
		Env:          wpushBrowserTwo.Sign(rev),
	}))
	w.loop.RemindLogin(id(104), owner)
	select {
	case c := <-got:
		t.Fatalf("revoked browser received login push: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestWebPushLoginSkipsUnownedAndNonMemberGroups(t *testing.T) {
	srv, got := wpushServer(t, nil)
	homeDev := device(96)
	owner := wpushBrowserOne.ID()
	var mu sync.Mutex
	curOwner := ""
	w := wpushStartWorld(t, runOpen(t), homeDev, nil, func(cfg *home.LoopConfig) {
		cfg.OwnerFn = func() string { mu.Lock(); defer mu.Unlock(); return curOwner }
	})

	// Unowned node ignores even an empty user string.
	w.loop.RemindLogin(id(110), "")

	// Found a group as owner, subscribe offline browser, then change OwnerFn to a non-member.
	mu.Lock()
	curOwner = owner
	mu.Unlock()
	wpushFoundGroup(t, w, groupID, "Website", 40)
	kOff := wpushMakeKeys(14, wpushTestURL(srv.URL, "/nonmember"))
	wpushCmdOK(t, w, wpushBrowserOne, wpushSignOn(wpushBrowserOne, 45, groupID, kOff, []string{"mention"}))
	mu.Lock()
	curOwner = wpushGuestDev.ID()
	nonMember := curOwner
	mu.Unlock()
	w.loop.RemindLogin(id(111), nonMember)

	select {
	case c := <-got:
		t.Fatalf("unexpected push when owner is not a member: %+v", c)
	case <-time.After(50 * time.Millisecond):
	}
}
