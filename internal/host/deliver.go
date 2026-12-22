package host

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	Register(Attached, "deliver", attachHome)
	Register(Settled, "deliver", settleDelivery)
	Register(Pushes, "inbox", pushInbox)
	Register(Pushes, "rows", pushRows)
	Register(Pushes, "reset", pushReset)
	Register(Pushes, "groups", pushHomeGroups)
	Register(Listeners, "jump", listenJump)
	Provide(&Deliver, deliverNow)
}

type aiGroupKey struct{ group, member string }

type groupSync struct {
	home          string
	cursor        int64
	live, syncing bool
	refresh       bool
	unlisted      bool // the groups frame that asked for the refresh did not list it
	paused        bool // the group's pause, as its AIs' states were last reported
	token         *byte
	waiters       []chan struct{}
}

type syncJob struct {
	group string
	since int64
	token *byte
}

type homeSync struct {
	ctx    context.Context
	cancel context.CancelFunc
}

type aiInfo struct {
	agent, name string
	secretary   bool
}

type verifiedItem struct {
	home, group string
	raw         json.RawMessage
	wire        proto.InboxItem
	item        proto.Item
}

type routedTarget struct {
	key  SessionKey
	kind Kind
}

// A preemption is a turn that a queue jump interrupted (flows/agent-turn.md
// C), the turn of a group session that a group pause interrupted, or a turn
// that the owner's "all offline" stopped (section E). It is kept in memory
// only; a task that the home still shows as pre-empted is found again by its
// row (adoptPreempted).
type preemption struct {
	session SessionKey // the interrupted session, owed a turn of its own
	turn    TurnKind   // that turn: ContinueTurn after a jump, ResumedTurn after a group pause, OnlineTurn after "all offline"
	msg     proto.ID   // the message whose jump interrupted it
	ended   bool       // its turn ended interrupted; set by listenJump under delivery.mu
	told    bool       // task preempted is sent, or not to be sent
}

// delivery holds per-host sync cursors, held queues and open pre-emptions via Part[delivery](h).
// take serializes drainOpenWaits and takeEligibleBatch (ordered before mu);
// mu guards in-memory state only and is never held across store, session or hold calls (Rows.mu is a leaf lock).
type delivery struct {
	take          sync.Mutex
	mu            sync.Mutex
	wg            sync.WaitGroup
	groups        map[string]*groupSync
	held          map[aiGroupKey][]verifiedItem
	pre           map[aiGroupKey][]*preemption // the interrupted turns of an AI, the latest last
	busy, recheck map[aiGroupKey]bool
	giving        map[aiGroupKey]bool // the AIs whose items or owed turn delivery has read the holds for
	cancels       map[string]*homeSync
}

func deliv(h *Host) *delivery {
	d := Part[delivery](h)
	d.mu.Lock()
	if d.groups == nil {
		d.groups, d.held, d.cancels = map[string]*groupSync{}, map[aiGroupKey][]verifiedItem{}, map[string]*homeSync{}
		d.busy, d.recheck, d.giving = map[aiGroupKey]bool{}, map[aiGroupKey]bool{}, map[aiGroupKey]bool{}
		d.pre = map[aiGroupKey][]*preemption{}
	}
	d.mu.Unlock()
	return d
}

func (d *delivery) groupLocked(group, home string) *groupSync {
	gs := d.groups[group]
	if gs == nil {
		gs = &groupSync{home: home}
		d.groups[group] = gs
	}
	return gs
}

func attachHome(h *Host, device string) {
	conn, ok := h.Home(device)
	if !ok {
		return
	}
	homes, err := joinSavedHomes(h.Store)
	if err != nil {
		log.Printf("host: load homes: %v", err)
		return
	}
	d := deliv(h)
	ctx, jobs := d.beginHomeSync(h, device, conn, homes)
	if len(jobs) == 0 {
		return
	}
	h.bg(d.wg.Go, "home_sync", func() {
		for _, job := range jobs {
			syncOneGroup(ctx, h, d, conn, device, job)
		}
	})
}

func settleDelivery(h *Host) {
	d := deliv(h)
	d.mu.Lock()
	for dev, entry := range d.cancels {
		entry.cancel()
		delete(d.cancels, dev)
	}
	d.mu.Unlock()
	d.wg.Wait()
}

func (d *delivery) groupsForHomeLocked(homes []proto.Home, device string) []string {
	seen := map[string]bool{}
	for g, gs := range d.groups {
		if gs.home == device {
			seen[g] = true
		}
	}
	for _, entry := range homes {
		if entry.Home == device && d.groups[string(entry.Group)] == nil {
			seen[string(entry.Group)] = true
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

func (d *delivery) setHomeEntryLocked(h *Host, device string, conn Home) *homeSync {
	if prev := d.cancels[device]; prev != nil {
		prev.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	entry := &homeSync{ctx: ctx, cancel: cancel}
	d.cancels[device] = entry
	h.bg(d.wg.Go, "home_watch", func() { watchHomeConn(h, d, device, conn, entry) })
	return entry
}

func watchHomeConn(h *Host, d *delivery, device string, conn Home, entry *homeSync) {
	select {
	case <-conn.Done():
		h.diag.Info("host.detach", "home", diagDevice(device))
		entry.cancel()
		d.mu.Lock()
		if d.cancels[device] == entry {
			delete(d.cancels, device)
		}
		d.mu.Unlock()
	case <-entry.ctx.Done():
	}
}

func (d *delivery) beginHomeSync(h *Host, device string, conn Home, homes []proto.Home) (context.Context, []syncJob) {
	d.mu.Lock()
	defer d.mu.Unlock()
	groups := d.groupsForHomeLocked(homes, device)
	if len(groups) == 0 {
		return nil, nil
	}
	entry := d.setHomeEntryLocked(h, device, conn)
	jobs := make([]syncJob, 0, len(groups))
	for _, g := range groups {
		jobs = append(jobs, d.startGroupJobLocked(g, device))
	}
	return entry.ctx, jobs
}

func (d *delivery) startGroupJobLocked(group, device string) syncJob {
	gs := d.groupLocked(group, device)
	gs.token = new(byte)
	gs.syncing, gs.live = true, false
	return syncJob{group: group, since: gs.cursor, token: gs.token}
}

func (d *delivery) replaceHome(h *Host, group, device string, moved bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.groups[group]
	if !moved && (gs == nil || gs.home == device) {
		return
	}
	h.Rows.Reset(group)
	if gs != nil {
		d.dropLocked(group, gs, gs.home != device)
		*gs = groupSync{home: device}
	}
}

// dropLocked drops what a home sent for a group.
func (d *delivery) dropLocked(group string, gs *groupSync, dropHeld bool) {
	for _, ch := range gs.waiters {
		close(ch)
	}
	if dropHeld {
		maps.DeleteFunc(d.held, func(key aiGroupKey, _ []verifiedItem) bool { return key.group == group })
	}
}

// forget drops a group this node no longer reads.
func (d *delivery) forget(group string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if gs := d.groups[group]; gs != nil {
		d.dropLocked(group, gs, true)
		delete(d.groups, group)
	}
	maps.DeleteFunc(d.pre, func(key aiGroupKey, _ []*preemption) bool { return key.group == group })
}

func ensureGroupSynced(h *Host, d *delivery, device, group string) {
	conn, ok := h.Home(device)
	if !ok {
		return
	}
	if ctx, job, started := d.beginSingleGroupSync(h, device, conn, group); started {
		h.bg(d.wg.Go, "group_sync", func() { syncOneGroup(ctx, h, d, conn, device, job) }, "g", group)
	}
}

func (d *delivery) beginSingleGroupSync(h *Host, device string, conn Home, group string) (context.Context, syncJob, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if gs := d.groups[group]; gs != nil && (gs.home != device || gs.syncing || gs.live) {
		return nil, syncJob{}, false
	}
	entry := d.cancels[device]
	if entry == nil {
		entry = d.setHomeEntryLocked(h, device, conn)
	}
	return entry.ctx, d.startGroupJobLocked(group, device), true
}

// errSyncReplaced is what syncOneGroup returns when a later sync of the group
// took its place: the group's rows are what that sync leaves.
var errSyncReplaced = errors.New("a later sync of the group replaced this one")

// syncGroupState returns once the group's rows are those of a sync that no
// later sync replaced. Rows read while a sync of the group is in flight do not
// count: its reset can still empty them.
func syncGroupState(ctx context.Context, h *Host, conn Home, device, group string) error {
	d := deliv(h)
	for {
		job, waitCh, settled := d.planGroupSync(h, device, group)
		if settled {
			return nil
		}
		if waitCh == nil {
			if err := syncOneGroup(ctx, h, d, conn, device, job); !errors.Is(err, errSyncReplaced) {
				return err
			}
			continue
		}
		if !joinWaitChannel(ctx, waitCh) {
			d.removeGroupWaiter(group, waitCh)
			return errHomeUnreachable
		}
	}
}

func (d *delivery) planGroupSync(h *Host, device, group string) (syncJob, chan struct{}, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.groups[group]
	if gs != nil && gs.syncing {
		// Single reader: the joinWaitChannel call in syncGroupState that created ch.
		ch := make(chan struct{})
		gs.waiters = append(gs.waiters, ch)
		return syncJob{}, ch, false
	}
	if _, ok := joinCachedGroup(h, group); ok || gs != nil && gs.home != device {
		return syncJob{}, nil, true
	}
	gs = d.groupLocked(group, device)
	gs.cursor = 0
	return d.startGroupJobLocked(group, device), nil, false
}

func (d *delivery) removeGroupWaiter(group string, ch chan struct{}) {
	match := func(cur chan struct{}) bool { return cur == ch }
	d.mu.Lock()
	if gs := d.groups[group]; gs != nil {
		gs.waiters = slices.DeleteFunc(gs.waiters, match)
	}
	d.mu.Unlock()
}

func syncOneGroup(ctx context.Context, h *Host, d *delivery, conn Home, device string, job syncJob) error {
	build := func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: job.group, Since: job.since, StateOnly: true}
	}
	h.diag.Info("sync.begin", "g", job.group, "home", diagDevice(device))
	answer, err := conn.Request(ctx, build)
	synced, syncErr := decodeSyncAnswer(answer, err)
	ok := syncErr == nil
	h.diag.Info("sync.end", "g", job.group, "home", diagDevice(device), "seq", synced.Seq, "ok", ok)
	current, refresh, unlisted := d.finishGroupSync(job, device, synced.Seq, ok)
	switch {
	case !current:
		return errSyncReplaced
	case ok && unlisted && ownerLeft(h, job.group):
		leaveGroup(h, d, job.group)
	default:
		settleHomeSync(h, d, device, job.group, answer, ok, refresh)
	}
	return syncErr
}

func decodeSyncAnswer(answer json.RawMessage, err error) (proto.Synced, error) {
	if err != nil {
		return proto.Synced{}, errHomeUnreachable
	}
	var refused proto.ErrorResponse
	if proto.Decode(answer, &refused) == nil {
		return proto.Synced{}, &Error{Code: refused.Err.Code, Message: refused.Err.Message}
	}
	var synced proto.Synced
	if proto.Decode(answer, &synced) != nil {
		return proto.Synced{}, errHomeUnreachable
	}
	return synced, nil
}

func (d *delivery) finishGroupSync(job syncJob, device string, seq int64, ok bool) (current, refresh, unlisted bool) {
	d.mu.Lock()
	gs := d.groupLocked(job.group, device)
	if gs.token != job.token {
		d.mu.Unlock()
		return false, false, false
	}
	gs.syncing = false
	if ok {
		gs.cursor, gs.live = seq, true
	}
	waiters, refresh, unlisted := gs.waiters, gs.refresh, gs.unlisted
	gs.waiters, gs.refresh, gs.unlisted = nil, false, false
	gs.live = gs.live && !refresh
	d.mu.Unlock()
	for _, ch := range waiters {
		close(ch)
	}
	return true, refresh, unlisted
}

// groupHomeMatches reports whether home is the recorded home of group,
// checking in-memory delivery state first (which covers host.join's
// pre-commit sync window) and then the persisted 'homes' setting.
func groupHomeMatches(h *Host, d *delivery, home, group string) bool {
	if home == "" || group == "" {
		return false
	}
	if recorded := d.groupHome(group); recorded != "" {
		return recorded == home
	}
	return savedGroupHomeMatches(h.Store, home, group)
}

func savedGroupHomeMatches(db *store.Store, home, group string) bool {
	homes, err := joinSavedHomes(db)
	if err != nil {
		return false
	}
	for _, entry := range homes {
		if string(entry.Group) == group {
			return entry.Home == home
		}
	}
	return false
}

func pushReset(h *Host, home string, frame json.RawMessage) {
	var rst proto.Reset
	if proto.Decode(frame, &rst) != nil || rst.Group == "" {
		return
	}
	d := deliv(h)
	if !groupHomeMatches(h, d, home, rst.Group) {
		return
	}
	d.resetGroup(h, home, rst.Group)
}

func (d *delivery) resetGroup(h *Host, home, group string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if gs := d.groups[group]; gs != nil && gs.home != home {
		return
	}
	h.Rows.Reset(group)
	gs := d.groupLocked(group, home)
	gs.cursor, gs.live = 0, false
}

func pushRows(h *Host, home string, frame json.RawMessage) {
	var batch proto.Rows
	if proto.Decode(frame, &batch) != nil || batch.Group == "" {
		return
	}
	d := deliv(h)
	if !groupHomeMatches(h, d, home, batch.Group) {
		return
	}
	h.diag.Info("rows.recv", "g", batch.Group, "home", diagDevice(home), "seq", diagSpan(batch.Rows))
	ensureGroupSynced(h, d, home, batch.Group)
	for _, raw := range batch.Rows {
		applyGroupRow(h, d, home, batch.Group, raw)
	}
	reportPause(h, d, home, batch.Group)
	h.bg(d.wg.Go, "group_state", func() { afterGroupState(h, d, batch.Group) }, "g", batch.Group)
}

// reportPause reports the state of every AI this node hosts in a group that
// was paused or resumed (sessions.md section 3). An AI running a turn keeps
// working until that turn ends, and reports the post-turn state then.
func reportPause(h *Host, d *delivery, home, group string) {
	grp, ok := lookupRow[proto.GroupRow](h, group, "group", group)
	if !ok || !d.pauseChanged(home, group, grp.Paused != nil) {
		return
	}
	slots := idleGroupSlots(h, home, group)
	h.bg(d.wg.Go, "member_status", func() {
		for _, slot := range slots {
			reportState(context.Background(), h, slot, nil)
		}
	}, "g", group)
}

func idleGroupSlots(h *Host, home, group string) []memberHomeSlot {
	var slots []memberHomeSlot
	for _, slot := range groupSlots(h, home, group) {
		if !aiHasState(h, aiGroupKey{group: group, member: slot.member}, Working) {
			slots = append(slots, slot)
		}
	}
	return slots
}

func (d *delivery) pauseChanged(home, group string, paused bool) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.groupLocked(group, home)
	changed := gs.paused != paused
	gs.paused = paused
	return changed
}

func applyGroupRow(h *Host, d *delivery, home, group string, raw json.RawMessage) {
	hdr, ok := decodeRowHeader(raw)
	if !ok || !newerRowSeq(h.Rows, group, hdr) {
		return
	}
	h.Rows.Put(group, hdr.Type, hdr.ID, raw)
	d.advanceLiveCursor(group, home, hdr.Seq)
}

func decodeRowHeader(raw json.RawMessage) (proto.RowHeader, bool) {
	var hdr proto.RowHeader
	return hdr, proto.Decode(raw, &hdr) == nil && hdr.Type != "" && hdr.ID != "" && hdr.Seq >= 1
}

func newerRowSeq(rows *Rows, group string, hdr proto.RowHeader) bool {
	prevRaw, ok := rows.Get(group, hdr.Type, hdr.ID)
	if !ok {
		return true
	}
	var prev proto.RowHeader
	return proto.Decode(prevRaw, &prev) != nil || hdr.Seq > prev.Seq
}

func (d *delivery) advanceLiveCursor(group, home string, seq int64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.groupLocked(group, home)
	if gs.live {
		gs.cursor = max(gs.cursor, seq)
	}
}

func afterGroupState(h *Host, d *delivery, group string) {
	interruptPausedTurns(h, d, group)
	cleanupGroupState(h, d, group)
	for _, key := range d.sweepKeys() {
		deliverPair(h, d, key)
	}
	for _, s := range h.Sessions.All() {
		if s.Group == group && taskPreempted(h, s) {
			deliverPair(h, d, aiGroupKey{group: group, member: s.Member})
		}
	}
	if !d.groupSyncActive(group) {
		followDefaults(h, group)
	}
}

func interruptPausedTurns(h *Host, d *delivery, group string) {
	if d.groupSyncActive(group) {
		return
	}
	paused := groupIsPaused(h, group)
	for _, s := range h.Sessions.All() {
		if shouldInterruptPaused(h, group, paused, s) {
			stopPausedTurn(h, d, s)
		}
	}
}

// stopPausedTurn interrupts a turn that a pause stops. The home continues the
// sessions of a task with an item when the pause ends (contracts/task-machine.md
// rows 13 and 24). Nothing of the home continues a group session, so one whose
// turn the pause ends is owed a turn of its own when the group resumes
// (flows/agent-turn.md E).
func stopPausedTurn(h *Host, d *delivery, s Session) {
	if s.Kind != GroupSession {
		interruptSessionTurn(h, s.SessionKey, "stop", "")
		return
	}
	key := aiGroupKey{group: s.Group, member: s.Member}
	p := &preemption{session: s.SessionKey, turn: ResumedTurn, told: true}
	d.openPreemption(key, p)
	if !interruptSessionTurn(h, s.SessionKey, "stop", "") {
		d.closePreemption(key, p)
	}
}

// oweOnlineTurn notes that the owner's "all offline" stopped the turn of a
// session. Nothing of the home continues it, whatever its kind, so it is owed
// a turn of its own when the AIs are back online (flows/agent-turn.md E).
func (d *delivery) oweOnlineTurn(s Session) {
	key := aiGroupKey{group: s.Group, member: s.Member}
	d.openPreemption(key, &preemption{session: s.SessionKey, turn: OnlineTurn, ended: true, told: true})
}

func shouldInterruptPaused(h *Host, group string, groupPaused bool, s Session) bool {
	if s.Group != group || s.State != Working {
		return false
	}
	return groupPaused || sessionTaskPaused(h, group, s.Task)
}

func sessionTaskPaused(h *Host, group, taskID string) bool {
	if taskID == "" {
		return false
	}
	task, ok := lookupTaskRow(h, group, taskID)
	return ok && task.State == "paused"
}

func cleanupGroupState(h *Host, d *delivery, group string) {
	if d.groupSyncActive(group) {
		return
	}
	cleanupGoneMembers(h, group)
	cleanupTaskSessions(h, group)
	handBackSaved(h, group)
}

func cleanupGoneMembers(h *Host, group string) {
	for _, raw := range h.Rows.Of(group, "member") {
		var row proto.GoneRow
		if proto.Decode(raw, &row) == nil && row.Gone {
			watchGone(h, group, row.ID)
			leaveGoneMember(h, group, row.ID)
		}
	}
}

// cleanupTaskSessions ends the task sessions of a group whose task
// is final or has another AI assigned, and waits for their processes to
// exit (flows/agent-turn.md step 17). Nothing is removed from a folder.
func cleanupTaskSessions(h *Host, group string) {
	for _, s := range h.Sessions.All() {
		if s.Group == group && s.Task != "" && sessionTaskObsolete(h, group, s) {
			endLimitOfSubmitter(h, s)
			Runner.Close(h, s.SessionKey)
			h.Sessions.End(s.SessionKey)
			if s.State == Takeover {
				h.ClosePTY(s.Group, s.Member)
			}
		}
	}
}

func sessionTaskObsolete(h *Host, group string, s Session) bool {
	task, ok := lookupTaskRow(h, group, s.Task)
	return ok && (task.State == "done" || task.State == "cancelled" || task.Assignee != s.Member)
}

// taskSubmitted reports whether the home has accepted the task of s from its AI.
func taskSubmitted(h *Host, s Session) bool {
	task, _ := lookupTaskRow(h, s.Group, s.Task)
	return task.State == "done" && task.Assignee == s.Member
}

// endLimitOfSubmitter ends what a failed sign-in left of the AI that submitted
// the task of s: only its assignee's report makes a task done, so its CLI's
// sign-in works, and the session closes before the CLI can say so itself.
func endLimitOfSubmitter(h *Host, s Session) {
	if !taskSubmitted(h, s) {
		return
	}
	stateOf(h).endLoginLimit([]memberHomeSlot{{s.Home, s.Group, s.Member}})
	if Part[agtPart](h).setLoginOK(s.Agent, true) {
		notifyLoginChanged(h)
	}
}

type rawInboxFrame struct {
	Type  string            `json:"t"`
	Group proto.ID          `json:"g"`
	Items []json.RawMessage `json:"items"`
}

func pushInbox(h *Host, home string, frame json.RawMessage) {
	var outer rawInboxFrame
	if proto.Decode(frame, &outer) != nil {
		return
	}
	d := deliv(h)
	group := string(outer.Group)
	if !groupHomeMatches(h, d, home, group) {
		return
	}
	ensureGroupSynced(h, d, home, group)
	for _, rawElem := range outer.Items {
		handleInboxElem(h, d, home, group, rawElem)
	}
}

func handleInboxElem(h *Host, d *delivery, home, group string, rawElem json.RawMessage) {
	var wire proto.InboxItem
	if proto.Decode(rawElem, &wire) != nil {
		return
	}
	it := wire.Item
	seen, err := hasAuditItem(h.Store, home, it.Item)
	if err != nil {
		log.Printf("host: check audit item %d: %v", it.Item, err)
		return
	}
	h.diag.Info("inbox.recv", "g", group, "item", it.Item, "ai", string(it.AI), "kind", it.Why, "seen", seen)
	if seen {
		sendAck(h, home, group, it.Item)
		return
	}
	dispatchArrivedItem(h, d, verifiedItem{home: home, group: group, raw: rawElem, wire: wire, item: it})
}

func dispatchArrivedItem(h *Host, d *delivery, v verifiedItem) {
	if v.item.Why == "watch" {
		watchItem(h, v)
		return
	}
	if ai, local, _ := lookupLocalAI(h, v.group, string(v.item.AI)); local && tryOpenWait(h, v, ai.agent) {
		return
	}
	enqueueVerified(h, d, v)
}

func waitTargetID(v verifiedItem) string {
	if v.item.Why == "decided" {
		return string(v.item.Msg)
	}
	if v.item.Why == "reply" {
		return replyCallID(v)
	}
	return ""
}

func replyCallID(v verifiedItem) string {
	var msg proto.MsgRow
	if proto.Decode(v.wire.Msg, &msg) != nil || msg.ID != string(v.item.Msg) || !answersCall(msg) {
		return ""
	}
	return strVal(msg.Re)
}

// answersCall reports whether a message answers the call it names in re: a
// reply, or the confirm card by which the callee's owner denied it
// (contracts/step-2/confirm.md section 5).
func answersCall(msg proto.MsgRow) bool {
	return msg.Kind == "reply" || msg.Kind == "confirm"
}

func tryOpenWait(h *Host, v verifiedItem, agent string) bool {
	target := waitTargetID(v)
	if target == "" {
		return false
	}
	waited, err := h.Hand(v.home, v.group, target, v.raw)
	if !waited {
		return false
	}
	h.diag.Info("inbox.hand", "g", v.group, "item", v.item.Item, "wait", target)
	if err != nil {
		refuseItem(h, v, agent, err.Error())
		return true
	}
	row := AuditRow{Group: v.group, Agent: agent, What: AuditDelivered, Item: v.item.Item, Home: v.home, Detail: v.item.Why, By: v.home}
	if recordAudit(h, row) == nil {
		sendAck(h, v.home, v.group, v.item.Item)
	}
	return true
}

func enqueueVerified(h *Host, d *delivery, v verifiedItem) {
	key := aiGroupKey{group: v.group, member: string(v.item.AI)}
	d.mu.Lock()
	d.held[key] = enqueueHeld(d.held[key], v)
	d.mu.Unlock()
	h.bg(d.wg.Go, "deliver", func() { deliverNow(h, v.group, string(v.item.AI)) }, "g", v.group)
}

func enqueueHeld(queue []verifiedItem, incoming verifiedItem) []verifiedItem {
	it := incoming.item
	known := func(e verifiedItem) bool { return e.item.Item == it.Item && (bool(e.item.Jump) || !bool(it.Jump)) }
	if slices.ContainsFunc(queue, known) {
		return queue
	}
	if it.Jump {
		queue = slices.DeleteFunc(queue, func(e verifiedItem) bool { return e.item.Item == it.Item })
	}
	return insertHeld(queue, incoming)
}

func insertHeld(queue []verifiedItem, incoming verifiedItem) []verifiedItem {
	if !bool(incoming.item.Jump) {
		return append(queue, incoming)
	}
	nonJump := func(e verifiedItem) bool { return !bool(e.item.Jump) }
	if pos := slices.IndexFunc(queue, nonJump); pos >= 0 {
		return slices.Insert(queue, pos, incoming)
	}
	return append(queue, incoming)
}

func lookupLocalAI(h *Host, group, member string) (ai aiInfo, local, present bool) {
	raw, ok := h.Rows.Get(group, "member", member)
	if !ok {
		return aiInfo{}, false, false
	}
	var m proto.AIMemberRow
	if proto.Decode(raw, &m) == nil && m.Kind == "ai" && m.Host == h.Key.ID() {
		return aiInfo{agent: m.CLI, name: m.Name, secretary: m.Secretary}, true, true
	}
	return aiInfo{}, false, true
}

func lookupRow[T any](h *Host, group, kind, id string) (T, bool) {
	var zero T
	raw, ok := h.Rows.Get(group, kind, id)
	if !ok {
		return zero, false
	}
	var out T
	return out, proto.Decode(raw, &out) == nil
}

func lookupTaskRow(h *Host, group, taskID string) (proto.TaskRow, bool) {
	return lookupRow[proto.TaskRow](h, group, "task", taskID)
}

func deliverNow(h *Host, group, member string) {
	d := deliv(h)
	primary := aiGroupKey{group: group, member: member}
	deliverPair(h, d, primary)
	for _, other := range d.sweepKeys() {
		if other != primary {
			deliverPair(h, d, other)
		}
	}
}

func deliverPair(h *Host, d *delivery, key aiGroupKey) {
	if !d.enterAI(key) {
		return
	}
	for {
		for stepAI(h, d, key) {
		}
		if !d.leaveAI(key) {
			return
		}
	}
}

func (d *delivery) enterAI(key aiGroupKey) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.busy[key] {
		d.recheck[key] = true
		return false
	}
	d.busy[key] = true
	return true
}

// givingTurn reports whether delivery may have read an AI's holds for a turn
// that has not begun.
func givingTurn(h *Host, key aiGroupKey) bool {
	d := deliv(h)
	d.mu.Lock()
	giving := d.giving[key]
	d.mu.Unlock()
	return giving && !aiHasState(h, key, Working)
}

func (d *delivery) leaveAI(key aiGroupKey) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.recheck[key] {
		delete(d.recheck, key)
		return true
	}
	delete(d.busy, key)
	delete(d.giving, key)
	return false
}

// heldKeys is the AIs that delivery owes something: held items, or the turn
// of its own of a session that a jump, a group pause or "all offline"
// interrupted.
func (d *delivery) heldKeys() []aiGroupKey {
	d.mu.Lock()
	defer d.mu.Unlock()
	return sortedKeys(slices.AppendSeq(slices.Collect(maps.Keys(d.held)), maps.Keys(d.pre)))
}

// sweepKeys is heldKeys and the AIs that delivery is stepping. A batch that
// cannot go is held again after its step, perhaps after the sweep looked; a
// sweep that finds the AI stepping makes that step look again.
func (d *delivery) sweepKeys() []aiGroupKey {
	d.mu.Lock()
	keys := slices.Collect(maps.Keys(d.busy))
	d.mu.Unlock()
	return sortedKeys(append(keys, d.heldKeys()...))
}

func sortedKeys(keys []aiGroupKey) []aiGroupKey {
	order := func(a, b aiGroupKey) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.member, b.member))
	}
	slices.SortFunc(keys, order)
	return slices.Compact(keys)
}

func routeSessionItem(h *Host, ai aiInfo, v verifiedItem) routedTarget {
	g, m := v.group, string(v.item.AI)
	if ai.secretary {
		return routedTarget{key: SessionKey{Group: g, Member: m}, kind: GroupSession}
	}
	if isTaskWorkWhy(v.item.Why) {
		return routedTarget{key: SessionKey{Group: g, Member: m, Task: string(v.item.Task)}, kind: TaskSession}
	}
	if v.item.Why == "decided" {
		return routeDecidedItem(h, g, m, string(v.item.Task))
	}
	return routeThreadOrGroup(h, g, m, v)
}

func isTaskWorkWhy(why string) bool {
	return why == "assign" || why == "resume"
}

func routeDecidedItem(h *Host, group, member, task string) routedTarget {
	if s, ok := h.Sessions.Get(SessionKey{Group: group, Member: member, Task: task}); ok && (s.Kind == TaskSession || s.State != Dormant) {
		return routedTarget{key: s.SessionKey, kind: s.Kind}
	}
	return routedTarget{key: SessionKey{Group: group, Member: member}, kind: GroupSession}
}

func routeThreadOrGroup(h *Host, group, member string, v verifiedItem) routedTarget {
	if slices.Contains([]string{"mention", "reply", "board"}, v.item.Why) {
		if thread := threadTaskID(v); thread != "" {
			if s, ok := h.Sessions.Get(SessionKey{Group: group, Member: member, Task: thread}); ok {
				return routedTarget{key: s.SessionKey, kind: s.Kind}
			}
		}
	}
	return routedTarget{key: SessionKey{Group: group, Member: member}, kind: GroupSession}
}

func threadTaskID(v verifiedItem) string {
	if v.item.Task != "" {
		return string(v.item.Task)
	}
	var msg proto.MsgRow
	if proto.Decode(v.wire.Msg, &msg) == nil && msg.Thread != nil {
		return *msg.Thread
	}
	return ""
}

func stepAI(h *Host, d *delivery, key aiGroupKey) bool {
	if d.groupSyncActive(key.group) {
		return false
	}
	ai, local, present := lookupLocalAI(h, key.group, key.member)
	if !local {
		if present {
			refuseHeldNotHosted(h, d, key)
		}
		return false
	}
	drainOpenWaits(h, d, key, ai.agent)
	if ai.agent == externalAgent {
		extWake(h, key)
		return false
	}
	return stepSessions(h, d, key, ai)
}

// stepSessions gives the AI its next turn. While it runs one, a jump item
// interrupts that turn and stays held until the turn has ended
// (flows/agent-turn.md C); otherwise, decided items for the running session
// are steered into it when its CLI supports mid-turn input. The holds are read
// after a report that waited for the home.
func stepSessions(h *Host, d *delivery, key aiGroupKey, ai aiInfo) bool {
	if s, busy := findSessionInState(memberSessions(h, key.group, key.member), Working); busy {
		if !jumpRunningTurn(h, d, key, ai, s.SessionKey) {
			steerRunningDecided(h, d, key, ai, s)
		}
		return false
	}
	d.dropUninterrupted(key)
	adoptPreempted(h, d, key)
	reportPreempted(h, d, key, ai)
	target, batch, ok := takeEligibleBatch(h, d, key, ai)
	if !ok {
		return continueInterrupted(h, d, key)
	}
	return deliverTargetBatch(h, d, key, ai, target, batch)
}

// jumpRunningTurn interrupts the turn the AI is running, for the first jump
// item that only this turn holds and whose session can be prepared
// (flows/agent-turn.md step 12). The item stays held and unacknowledged until
// the turn has ended, however it ends. It reports whether it interrupted the
// running turn.
func jumpRunningTurn(h *Host, d *delivery, key aiGroupKey, ai aiInfo, running SessionKey) bool {
	jump, target, ok := firstJump(h, d, key, ai)
	if !ok {
		return false
	}
	p := &preemption{session: running, turn: ContinueTurn, msg: jump.item.Msg, told: target.key == running}
	if !d.openPreemption(key, p) {
		return false
	}
	if !canPrepare(h, ai, target, jump) || !interruptSessionTurn(h, running, "jump", "") {
		d.closePreemption(key, p)
		return false
	}
	return true
}

// steerRunningDecided delivers held decided items targeting the running
// session s directly into its active turn when its CLI supports mid-turn
// input. If steering fails (for example, the turn ended in the meantime), the
// items stay held and unacknowledged for normal delivery after TurnEnded.
func steerRunningDecided(h *Host, d *delivery, key aiGroupKey, ai aiInfo, s Session) {
	if !canSteerSession(h, s.SessionKey) {
		return
	}
	unseen := filterUnseenItems(h, takeRunningDecided(h, d, key, ai, s.SessionKey))
	if len(unseen) == 0 {
		return
	}
	sendSteeredBatch(h, d, key, ai, s, unseen)
}

func sendSteeredBatch(h *Host, d *delivery, key aiGroupKey, ai aiInfo, s Session, unseen []verifiedItem) {
	rawItems, _ := collectRawItems(unseen)
	text, _, err := Compose(h, s, ItemsTurn, rawItems)
	if err != nil {
		log.Printf("host: compose steer %v: %v", s.SessionKey, err)
		d.prependHeld(key, unseen)
		return
	}
	if err := steerSessionTurn(h, s.SessionKey, text); err != nil {
		d.prependHeld(key, unseen)
		return
	}
	if err := commitTurnItems(h, ai.agent, s.SessionKey, unseen); err != nil {
		log.Printf("host: commit steered %v: %v", s.SessionKey, err)
		return
	}
	ackBatch(h, unseen)
}

func takeRunningDecided(h *Host, d *delivery, key aiGroupKey, ai aiInfo, running SessionKey) []verifiedItem {
	d.mu.Lock()
	queue := slices.Clone(d.held[key])
	preempted := len(d.pre[key]) > 0
	d.mu.Unlock()
	if preempted || len(queue) == 0 {
		return nil
	}
	taken, takenIDs := selectRunningDecided(lookAt(h, key), ai, running, queue)
	if len(taken) == 0 {
		return nil
	}
	d.removeHeldItems(key, takenIDs)
	return taken
}

func selectRunningDecided(l look, ai aiInfo, running SessionKey, queue []verifiedItem) ([]verifiedItem, map[int64]bool) {
	var taken []verifiedItem
	takenIDs := map[int64]bool{}
	for _, v := range queue {
		if v.item.Why == "decided" && !l.heldBesidesTurn(v) && routeSessionItem(l.h, ai, v).key == running {
			taken = append(taken, v)
			takenIDs[v.item.Item] = true
		}
	}
	return taken, takenIDs
}

func filterUnseenItems(h *Host, batch []verifiedItem) []verifiedItem {
	var unseen []verifiedItem
	for _, v := range batch {
		if seen, _ := hasAuditItem(h.Store, v.home, v.item.Item); seen {
			sendAck(h, v.home, v.group, v.item.Item)
			continue
		}
		unseen = append(unseen, v)
	}
	return unseen
}

func canPrepare(h *Host, ai aiInfo, target routedTarget, v verifiedItem) bool {
	s, err := prepareTargetSession(h, ai, target, v.home)
	return err == nil && missingFolder(h, s) == ""
}

// firstJump returns the first jump item that at most a running turn holds. An
// item with an audit row is a copy of one that was delivered, perhaps as that
// turn.
func firstJump(h *Host, d *delivery, key aiGroupKey, ai aiInfo) (verifiedItem, routedTarget, bool) {
	d.mu.Lock()
	queue := slices.Clone(d.held[key])
	d.mu.Unlock()
	if len(queue) == 0 {
		return verifiedItem{}, routedTarget{}, false
	}
	look := lookAt(h, key)
	diagTake(h, key, "", nil, queue, look.paused)
	for _, v := range itemsToGo(queue, true) {
		target := routeSessionItem(h, ai, v)
		if seen, _ := hasAuditItem(h.Store, v.home, v.item.Item); !seen && !look.heldBesidesTurn(v) {
			return v, target, true
		}
	}
	return verifiedItem{}, routedTarget{}, false
}

// diagTake writes inbox.take: what a look at the AI's queue took and left.
// While the AI runs a turn it takes nothing.
func diagTake(h *Host, key aiGroupKey, task string, took, left []verifiedItem, paused bool) {
	h.diag.Info("inbox.take", "g", key.group, "ai", key.member, "task", task, "took", diagItems(took), "left", diagItems(left), "paused", paused)
}

// openPreemption notes that a jump is about to interrupt a turn. It refuses a
// jump for another session while the AI has an interrupted turn already: that
// jump interrupts nothing and goes when the jump turn has ended. A session
// interrupted again is still owed one turn.
func (d *delivery) openPreemption(key aiGroupKey, p *preemption) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	open := d.pre[key]
	if len(open) > 0 && !p.told {
		return false
	}
	if !slices.ContainsFunc(open, func(o *preemption) bool { return o.session == p.session }) {
		d.pre[key] = append(open, p)
	}
	return true
}

func (d *delivery) closePreemption(key aiGroupKey, p *preemption) {
	d.mu.Lock()
	defer d.mu.Unlock()
	setQueue(d.pre, key, slices.DeleteFunc(d.pre[key], func(o *preemption) bool { return o == p }))
}

// lastPreemption returns the turn interrupted last, or nil.
func (d *delivery) lastPreemption(key aiGroupKey) *preemption {
	d.mu.Lock()
	defer d.mu.Unlock()
	if open := d.pre[key]; len(open) > 0 {
		return open[len(open)-1]
	}
	return nil
}

// listenJump notes that the turn a jump or a group pause interrupted has ended
// interrupted. One that crashes, or ends by itself first, is owed nothing:
// section E of flows/agent-turn.md has its one outcome.
func listenJump(h *Host, key SessionKey, e Event) {
	if e.Kind != TurnEnded || e.Status != "interrupted" {
		return
	}
	d := deliv(h)
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.pre[aiGroupKey{group: key.Group, member: key.Member}] {
		p.ended = true
	}
}

// dropUninterrupted closes a pre-emption whose turn is over without having
// ended interrupted.
func (d *delivery) dropUninterrupted(key aiGroupKey) {
	d.mu.Lock()
	defer d.mu.Unlock()
	setQueue(d.pre, key, slices.DeleteFunc(d.pre[key], func(p *preemption) bool { return !p.ended }))
}

// adoptPreempted opens the pre-emption of a task session whose task the home
// shows as pre-empted when none is known: the host stopped before task
// resume, or the answer to task preempted was lost.
func adoptPreempted(h *Host, d *delivery, key aiGroupKey) {
	for _, s := range memberSessions(h, key.group, key.member) {
		if taskPreempted(h, s) {
			d.openPreemption(key, &preemption{session: s.SessionKey, turn: ContinueTurn, ended: true, told: true})
		}
	}
}

func taskPreempted(h *Host, s Session) bool {
	task, _ := lookupTaskRow(h, s.Group, s.Task)
	return s.Kind == TaskSession && task.Wait != nil && task.Wait.Kind == "preempted"
}

// reportPreempted reports task preempted for an interrupted task session,
// once, when the first jump turn can start (flows/agent-turn.md step 12). A
// refusal, as of a task that is no longer active, is not an error.
func reportPreempted(h *Host, d *delivery, key aiGroupKey, ai aiInfo) {
	p := d.lastPreemption(key)
	if p == nil || p.told {
		return
	}
	if _, _, ok := firstJump(h, d, key, ai); !ok {
		return
	}
	p.told = true
	if s, ok := h.Sessions.Get(p.session); ok && s.Kind == TaskSession {
		cmd := proto.TaskPreempted{TaskCommand: hostTaskCommand(h, key.group, "preempted", s.Task), Msg: p.msg}
		sendHostCommand(context.Background(), h, s.Home, marshalWire(cmd))
	}
}

// continueInterrupted gives the session that a jump, a group pause or "all
// offline" interrupted its turn of its own, once no jump item can go before
// it (flows/agent-turn.md step 14 and section E).
// It waits while that session gets no turn. For a pre-empted task it first
// reports task resume (contracts/task-machine.md row 13b), again when
// delivery next runs if the home could not be reached.
func continueInterrupted(h *Host, d *delivery, key aiGroupKey) bool {
	p := d.lastPreemption(key)
	if p == nil {
		return false
	}
	s, ok := h.Sessions.Get(p.session)
	if !ok {
		d.closePreemption(key, p)
		return true
	}
	if !lookAt(h, key).mayGiveTurn() {
		return false
	}
	if taskPreempted(h, s) {
		return sendHostCommand(context.Background(), h, s.Home, marshalWire(hostTaskCommand(h, s.Group, "resume", s.Task))) == nil
	}
	d.closePreemption(key, p)
	continueTurn(h, s, p.turn)
	return true
}

// continueTurn gives a session the turn of its own, unless its task is
// paused or failed by now: then it gets no turn (contracts/task-machine.md
// section 4).
func continueTurn(h *Host, s Session, kind TurnKind) {
	if taskStopped(h, s.Group, s.Task) {
		return
	}
	text, turn, err := Compose(h, s, kind, nil)
	if err == nil {
		err = Runner.Turn(context.Background(), h, s.SessionKey, text, turn)
	}
	if err != nil {
		log.Printf("host: continue %v: %v", s.SessionKey, err)
	}
}

func refuseHeldNotHosted(h *Host, d *delivery, key aiGroupKey) {
	d.mu.Lock()
	items := d.held[key]
	delete(d.held, key)
	delete(d.pre, key)
	d.mu.Unlock()
	for _, v := range items {
		refuseItem(h, v, "", "not_hosted_here")
	}
}

func drainOpenWaits(h *Host, d *delivery, key aiGroupKey, agent string) {
	d.take.Lock()
	defer d.take.Unlock()
	d.mu.Lock()
	queue := slices.Clone(d.held[key])
	d.mu.Unlock()
	handed := map[int64]bool{}
	for _, v := range queue {
		if tryOpenWait(h, v, agent) {
			handed[v.item.Item] = true
		}
	}
	d.removeHeldItems(key, handed)
}

func (d *delivery) groupSyncActive(group string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	gs := d.groups[group]
	return gs != nil && !gs.live
}

func (d *delivery) removeHeldItems(key aiGroupKey, ids map[int64]bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	drop := func(e verifiedItem) bool { return ids[e.item.Item] }
	setQueue(d.held, key, slices.DeleteFunc(d.held[key], drop))
}

func takeEligibleBatch(h *Host, d *delivery, key aiGroupKey, ai aiInfo) (routedTarget, []verifiedItem, bool) {
	d.take.Lock()
	defer d.take.Unlock()
	d.mu.Lock()
	queue := slices.Clone(d.held[key])
	jumpsOnly := len(d.pre[key]) > 0
	d.giving[key] = len(queue) > 0 || jumpsOnly // before the holds are read
	d.mu.Unlock()
	if len(queue) == 0 {
		return routedTarget{}, nil, false
	}
	look := lookAt(h, key)
	target, taken, takenIDs := selectEligibleBatch(look, ai, itemsToGo(queue, jumpsOnly))
	left := slices.DeleteFunc(queue, func(v verifiedItem) bool { return takenIDs[v.item.Item] })
	diagTake(h, key, target.key.Task, taken, left, look.paused)
	if len(taken) == 0 {
		return routedTarget{}, nil, false
	}
	d.removeHeldItems(key, takenIDs)
	return target, taken, true
}

// itemsToGo is the held items that may go now. While a pre-emption is open
// only jump items do: nothing else comes between the interrupted turn of a
// session and its turn of its own.
func itemsToGo(queue []verifiedItem, jumpsOnly bool) []verifiedItem {
	if !jumpsOnly {
		return queue
	}
	var jumps []verifiedItem
	for _, v := range queue {
		if v.item.Jump {
			jumps = append(jumps, v)
		}
	}
	return jumps
}

// selectEligibleBatch picks the items of one turn: the first that may go, and
// those after it that go with it (joinsBatch).
func selectEligibleBatch(l look, ai aiInfo, queue []verifiedItem) (routedTarget, []verifiedItem, map[int64]bool) {
	var target routedTarget
	var taken []verifiedItem
	takenIDs := map[int64]bool{}
	for _, v := range queue {
		cand := routeSessionItem(l.h, ai, v)
		if joinsBatch(taken, v, cand == target) && !l.working && !l.heldBesidesTurn(v) {
			target = cand
			taken = append(taken, v)
			takenIDs[v.item.Item] = true
		}
	}
	return target, taken, takenIDs
}

// joinsBatch reports whether an item goes in the turn of the items taken so
// far: it is for their session and, when they are jump items, is one too. An
// AI may end its turn after a jump item, and what else the turn gave it would
// not come again (flows/agent-turn.md step 6).
func joinsBatch(taken []verifiedItem, v verifiedItem, sameSession bool) bool {
	return len(taken) == 0 || sameSession && v.item.Jump == taken[0].item.Jump
}

func setQueue[K comparable, V any](m map[K][]V, key K, rest []V) {
	if len(rest) == 0 {
		delete(m, key)
		return
	}
	m[key] = rest
}

// prependHeld puts items that delivery took back before what came meanwhile,
// by the rules of enqueueHeld: the home may have sent one of them again, as
// it was or as a jump.
func (d *delivery) prependHeld(key aiGroupKey, items []verifiedItem) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, v := range d.held[key] {
		items = enqueueHeld(items, v)
	}
	setQueue(d.held, key, items)
}

// A look is what holds an AI's items (flows/agent-turn.md step 3) while
// delivery walks them. Each state is read once: one that changes during the
// walk cannot let a newer item go before an older one. A turn the AI is
// running holds every item, a jump item too: jumpRunningTurn interrupts for
// that one.
type look struct {
	h       *Host
	paused  bool
	held    bool // a hold of Holds is on the AI, or it is taken over
	working bool
	stopped map[string]bool // what taskStopped said, by task
}

// lookAt reads the takeover before the running turn, so that a hand-back,
// which goes from the one to the other, is seen as one of them.
func lookAt(h *Host, key aiGroupKey) look {
	l := look{h: h, paused: groupIsPaused(h, key.group), stopped: map[string]bool{}}
	_, hold := h.Held(SessionKey{Group: key.group, Member: key.member})
	l.held = hold || aiHasState(h, key, Takeover)
	l.working = aiHasState(h, key, Working)
	return l
}

func (l look) mayGiveTurn() bool {
	return !l.paused && !l.held && !l.working
}

func (l look) heldBesidesTurn(v verifiedItem) bool {
	return l.paused || l.held || l.taskHolds(v)
}

func (l look) taskHolds(v verifiedItem) bool {
	if v.item.Why == "notice" {
		return false
	}
	task := threadTaskID(v)
	stopped, read := l.stopped[task]
	if !read {
		stopped = taskStopped(l.h, v.group, task)
		l.stopped[task] = stopped
	}
	return stopped
}

// QueuedCount returns how many items are held for an AI in a group: the
// queued count of host.info (contracts/datachannel.md section 7).
func (h *Host) QueuedCount(group, member string) int {
	d := deliv(h)
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.held[aiGroupKey{group: group, member: member}])
}

func groupIsPaused(h *Host, group string) bool {
	grp, ok := lookupRow[proto.GroupRow](h, group, "group", group)
	return ok && grp.Paused != nil
}

// taskStopped reports whether a task is paused or failed: its sessions get
// no turn (contracts/task-machine.md section 4).
func taskStopped(h *Host, group, taskID string) bool {
	task, ok := lookupTaskRow(h, group, taskID)
	return ok && (task.State == "paused" || task.State == "failed")
}

func aiHasState(h *Host, key aiGroupKey, want State) bool {
	for _, s := range h.Sessions.All() {
		if s.Group == key.group && s.Member == key.member && s.State == want {
			return true
		}
	}
	return false
}

func deliverTargetBatch(h *Host, d *delivery, key aiGroupKey, ai aiInfo, target routedTarget, batch []verifiedItem) bool {
	current, consumed := filterStillCurrent(h, d, key, ai.agent, batch)
	if len(current) == 0 {
		return consumed
	}
	session, err := prepareTargetSession(h, ai, target, current[0].home)
	if err != nil {
		d.prependHeld(key, current)
		return false
	}
	return runSessionTurn(h, d, key, ai, session, current)
}

func filterStillCurrent(h *Host, d *delivery, key aiGroupKey, agent string, batch []verifiedItem) ([]verifiedItem, bool) {
	var kept, held []verifiedItem
	for _, v := range batch {
		kept, held = classifyBatchEntry(h, agent, v, kept, held)
	}
	d.prependHeld(key, held)
	return kept, len(held) != len(batch)
}

func classifyBatchEntry(h *Host, agent string, v verifiedItem, kept, held []verifiedItem) ([]verifiedItem, []verifiedItem) {
	if seen, _ := hasAuditItem(h.Store, v.home, v.item.Item); seen {
		sendAck(h, v.home, v.group, v.item.Item)
		return kept, held
	}
	reason, hold := checkStillCurrent(h, v)
	if hold {
		return kept, append(held, v)
	}
	if reason != "" {
		refuseItem(h, v, agent, reason)
		return kept, held
	}
	return append(kept, v), held
}

func checkStillCurrent(h *Host, v verifiedItem) (string, bool) {
	if !isTaskWorkWhy(v.item.Why) {
		return "", false
	}
	task, ok := lookupTaskRow(h, v.group, string(v.item.Task))
	if !ok {
		return "", true
	}
	if !matchesTaskRole(task, v.item) {
		return "stale_task", false
	}
	return "", false
}

func matchesTaskRole(task proto.TaskRow, it proto.Item) bool {
	return task.State == "active" && task.Assignee == string(it.AI)
}

// prepareTargetSession returns the session a batch is for, as the rows say its
// AI is, and records one that does not exist yet.
func prepareTargetSession(h *Host, ai aiInfo, target routedTarget, home string) (Session, error) {
	s, exists, err := followMember(h, ai, target.key)
	if err == nil && !exists {
		s, err = createSession(h, ai, target, home)
	}
	return s, err
}

// followMember returns a session as the rows say its AI is: its name, and
// whether it is the secretary (contracts/step-2/authority.md section 4). A
// CLI's instructions and tools are fixed when it starts, so another role
// starts a new CLI session. A turn that runs, and a takeover, keep theirs.
func followMember(h *Host, ai aiInfo, key SessionKey) (Session, bool, error) {
	s, ok := h.Sessions.Get(key)
	if !ok || active(s.State) || s.Name == ai.name && s.Secretary == ai.secretary {
		return s, ok, nil
	}
	setName := func(r *Session) { r.Name = ai.name }
	if s.Secretary != ai.secretary {
		Runner.Close(h, key)
		setName = func(r *Session) { r.Name, r.Secretary, r.CLISession = ai.name, ai.secretary, "" }
	}
	err := h.Sessions.Update(key, setName)
	s, ok = h.Sessions.Get(key)
	return s, ok, err
}

// createSession records a new session of an AI. Its folder is the member's
// workspace, copied from the row of the AI's group session, which host.join
// wrote. Before a task session is recorded, the group's obsolete task sessions
// are closed: the first turn of a task never runs beside the last turn of an
// earlier one in the same folder (flows/agent-turn.md step 4).
func createSession(h *Host, ai aiInfo, target routedTarget, home string) (Session, error) {
	joined, ok := h.Sessions.Get(SessionKey{Group: target.key.Group, Member: target.key.Member})
	if !ok {
		return Session{}, &Error{"not_found", "the AI has no group session on this node"}
	}
	if target.kind == TaskSession {
		cleanupTaskSessions(h, target.key.Group)
	}
	s := Session{SessionKey: target.key, Kind: target.kind, Folder: joined.Folder, Agent: ai.agent, Home: home, Name: ai.name, Secretary: ai.secretary}
	if err := h.Sessions.Create(s); err != nil {
		log.Printf("host: create session %v: %v", target.key, err)
		return Session{}, err
	}
	Part[boardSeenPart](h).forget(target.key)
	s, _ = h.Sessions.Get(target.key)
	return s, nil
}

func sendHostCommand(ctx context.Context, h *Host, home, payload string) error {
	cmdCtx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	_, err := h.Command(cmdCtx, home, payload)
	if err != nil {
		log.Printf("host: command to %s: %v", home, err)
	}
	return err
}

func runSessionTurn(h *Host, d *delivery, key aiGroupKey, ai aiInfo, session Session, batch []verifiedItem) bool {
	rawItems, jumping := collectRawItems(batch)
	text, turn, err := Compose(h, session, ItemsTurn, rawItems)
	if err != nil {
		log.Printf("host: compose %v: %v", session.SessionKey, err)
		d.prependHeld(key, batch)
		return false
	}
	if jumping {
		turn.Jump = true
	}
	turn.Coordinate = coordinationTurn(rawItems)
	if err := commitTurnItems(h, ai.agent, session.SessionKey, batch); err != nil {
		log.Printf("host: commit delivered %v: %v", session.SessionKey, err)
		d.prependHeld(key, batch)
		return false
	}
	ackBatch(h, batch)
	liveOf(h).give(session.SessionKey, batch)
	if err := Runner.Turn(context.Background(), h, session.SessionKey, text, turn); err != nil {
		log.Printf("host: turn %v: %v", session.SessionKey, err)
	}
	return true
}

func collectRawItems(batch []verifiedItem) ([]json.RawMessage, bool) {
	raw := make([]json.RawMessage, len(batch))
	jumping := false
	for i, v := range batch {
		raw[i] = v.raw
		jumping = jumping || bool(v.item.Jump)
	}
	return raw, jumping
}

// commitTurnItems records the items of a session's turn as delivered.
// Then what the turn showed of the board counts as seen (contracts/board.md
// 9.1).
func commitTurnItems(h *Host, agent string, key SessionKey, batch []verifiedItem) error {
	write := func(tx *Tx) error {
		for _, v := range batch {
			row := AuditRow{Group: v.group, Agent: agent, What: AuditDelivered, Item: v.item.Item, Home: v.home, Detail: v.item.Why, By: v.home}
			if _, err := h.Audit(tx.Tx, row); err != nil {
				return err
			}
		}
		return nil
	}
	err := h.Sessions.Write(write)
	if err == nil {
		Part[boardSeenPart](h).promote(key)
	}
	return err
}

func ackBatch(h *Host, batch []verifiedItem) {
	for _, v := range batch {
		sendAck(h, v.home, v.group, v.item.Item)
	}
}

func sendAck(h *Host, home, group string, item int64) {
	if conn, ok := h.Home(home); ok {
		h.diag.Info("ack.send", "g", group, "home", diagDevice(home), "item", item)
		conn.Send(proto.Ack{Type: "ack", Group: proto.ID(group), Item: item})
	}
}

func hasAuditItem(db *store.Store, home string, item int64) (bool, error) {
	var exists bool
	read := func(tx *store.Tx) error {
		return tx.QueryRow("SELECT EXISTS(SELECT 1 FROM audit WHERE home = ? AND item = ?)", home, item).Scan(&exists)
	}
	err := db.Write(read)
	return exists, err
}

func recordAudit(h *Host, row AuditRow) error {
	write := func(tx *store.Tx) error {
		_, err := h.Audit(tx, row)
		return err
	}
	err := h.Store.Write(write)
	if err != nil {
		log.Printf("host: write audit %s: %v", row.What, err)
	}
	return err
}

func refuseItem(h *Host, v verifiedItem, agent, detail string) {
	row := AuditRow{Group: v.group, Agent: agent, What: AuditRefused, Item: v.item.Item, Home: v.home, Detail: detail, By: v.home}
	if recordAudit(h, row) == nil {
		sendAck(h, v.home, v.group, v.item.Item)
	}
}

// homes returns the home of each group this node reads the state of.
func (d *delivery) homes() map[string]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	homes := make(map[string]string, len(d.groups))
	for group, gs := range d.groups {
		homes[group] = gs.home
	}
	return homes
}

func (d *delivery) groupHome(group string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	if gs := d.groups[group]; gs != nil {
		return gs.home
	}
	return ""
}

func localGroupAIs(h *Host, group string) []string {
	var ais []string
	for _, raw := range h.Rows.Of(group, "member") {
		var m proto.AIMemberRow
		proto.Decode(raw, &m)
		if m.Host == h.Key.ID() {
			ais = append(ais, m.ID)
		}
	}
	return ais
}

func hostTaskCommand(h *Host, group, op, taskID string) proto.TaskCommand {
	return tskCommand(h, group, "", op, proto.ID(taskID))
}
