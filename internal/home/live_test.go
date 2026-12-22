package home_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var otherAI = id(12) // on the node, not on the laptop

// liveTables has jump, which writes the rows that rows holds under the name it is given.
func liveTables(rows map[string][]home.Row) home.Tables {
	tables := runTables()
	tables.Commands["jump"] = func(_ *home.State, c home.Command) (home.Result, *home.Refusal) {
		var p struct {
			What string `json:"what"`
		}
		c.Decode(&p)
		return home.Result{Rows: rows[p.What]}, nil
	}
	return tables
}

func (p *runPeer) request(t string) proto.Request {
	p.re++
	return proto.Request{Type: t, ID: p.re}
}

func (p *runPeer) livePut(group string, steps ...proto.LiveStep) {
	p.w.loop.LivePut(p.conn, proto.LivePut{Request: p.request("live.put"), Group: proto.ID(group), Steps: steps})
}

// livePuts puts steps and checks that the next frame is the success.
func (p *runPeer) livePuts(steps ...proto.LiveStep) {
	p.w.t.Helper()
	p.livePut(groupID, steps...)
	p.gets(fmt.Sprintf(`{"re":%d,"ok":true}`, p.re))
}

// liveWatch turns the watch on or off and checks who the answer names.
func (p *runPeer) liveWatch(on bool, who ...string) {
	p.w.t.Helper()
	p.w.loop.LiveWatch(p.conn, proto.LiveWatch{Request: p.request("live.watch"), Group: proto.ID(groupID), On: on})
	p.gets(runFrame(proto.LiveWatching{Success: proto.Success{Re: p.re, OK: true}, Who: append([]string{}, who...)}))
}

func (p *runPeer) liveRead(req proto.LiveRead) string {
	p.w.t.Helper()
	req.Request, req.Group, req.AI = p.request("live.read"), proto.ID(groupID), proto.ID(aiID)
	p.w.loop.LiveRead(p.conn, req)
	return p.next()
}

// liveReads checks the steps that a read returns.
func (p *runPeer) liveReads(req proto.LiveRead, more bool, steps ...proto.LiveStep) {
	p.w.t.Helper()
	equal(p.w.t, p.liveRead(req), runFrame(proto.LiveSteps{Type: "live.steps", Success: proto.Success{Re: p.re, OK: true},
		Steps: append([]proto.LiveStep{}, steps...), More: more}))
}

func liveFrame(steps ...proto.LiveStep) string {
	return runFrame(proto.Live{Type: "live", Group: proto.ID(groupID), Steps: steps})
}

func liveWho(who ...string) string {
	return runFrame(proto.Live{Type: "live", Group: proto.ID(groupID), Steps: []proto.LiveStep{}, Who: who})
}

func liveSay(n int64, text string) proto.LiveStep {
	return proto.LiveStep{N: n, AI: proto.ID(aiID), Kind: "say", Text: text}
}

func TestLiveStepsAreKeptPassedOnAndReadBack(t *testing.T) {
	second := runAI(0)
	second.ID, second.Host = otherAI, node.ID()
	w, p := runFounded(t, liveTables(map[string][]home.Row{
		"another": {home.RowOf(second)},
		"leaves":  {home.RowOf(runGone("member", aiID, 0))},
	}))
	p.does(groupID, "jump", `,"what":"another"`)
	host, idle := w.attach(laptop), w.attach(browser)
	p.liveWatch(true, browser.ID())

	doc := proto.LiveStep{N: 2, AI: proto.ID(aiID), Task: proto.ID(id(21)), Kind: "doc", Text: "docs/a.md", Has: true}
	whole := doc
	whole.More, whole.Has = "# A <b> & c\n", false
	stray := proto.LiveStep{N: 3, AI: proto.ID(otherAI), Kind: "say", Text: "of another host"}
	unknown := proto.LiveStep{N: 4, AI: proto.ID(id(99)), Kind: "say", Text: "of nobody"}
	claims := liveSay(5, "c")
	claims.Has = true // without more there is none
	host.livePuts(liveSay(1, "a"), whole, stray, unknown, claims)
	p.gets(liveFrame(liveSay(1, "a"), doc, liveSay(5, "c")))

	// A step that the home has changes nothing; the others of the put are new.
	host.livePuts(liveSay(1, "again"), liveSay(6, "d"))
	p.gets(liveFrame(liveSay(6, "d")))
	host.livePuts(liveSay(6, "again"))
	other := w.attach(node)
	other.livePuts(liveSay(7, "of a wrong host"))
	p.quiet()
	idle.quiet()

	p.liveReads(proto.LiveRead{Limit: 100}, false, liveSay(6, "d"), liveSay(5, "c"), doc, liveSay(1, "a"))
	p.liveReads(proto.LiveRead{Limit: 1}, true, liveSay(6, "d"))
	p.liveReads(proto.LiveRead{Before: 5, Limit: 1}, true, doc)
	p.liveReads(proto.LiveRead{Before: 2, Limit: 1}, false, liveSay(1, "a"))
	p.liveReads(proto.LiveRead{Task: doc.Task, Limit: 9}, false, doc)
	p.liveReads(proto.LiveRead{Kind: "doc", Limit: 9}, false, doc)
	p.liveReads(proto.LiveRead{N: 2, Limit: 1}, false, whole)
	p.liveReads(proto.LiveRead{N: 7, Limit: 1}, false)
	for _, req := range []proto.LiveRead{{Limit: 0}, {Limit: 101}, {Before: -1, Limit: 1}} {
		got := p.liveRead(req)
		fetError(t, p.re, got, "bad_request")
	}

	// The work of an AI that has left stays; the AI has no host any more.
	p.does(groupID, "jump", `,"what":"leaves"`)
	host.livePuts(liveSay(8, "too late"))
	p.liveReads(proto.LiveRead{Limit: 1}, true, liveSay(6, "d"))
	p.liveWatch(false)
	p.quiet()
}

func TestLiveReadStopsAtTheMessageLimit(t *testing.T) {
	w, p := runFounded(t, runTables())
	host := w.attach(laptop)
	text := strings.Repeat("<", 8000)
	for n := range int64(9) {
		host.livePuts(liveSay(n+1, text))
	}
	got := p.liveRead(proto.LiveRead{Limit: 100})
	var frame proto.LiveSteps
	equal(t, proto.Decode([]byte(got), &frame), nil)
	equal(t, []any{len(frame.Steps), frame.Steps[0].N, frame.More}, []any{7, int64(9), true})
	if len(got) > 61_440 {
		t.Fatalf("an answer of %d bytes", len(got))
	}
}

func TestLiveRequestsAreRefusedAsAFetchIs(t *testing.T) {
	w, _ := runFounded(t, runTables())
	stranger := w.attach(guest)
	for _, c := range []struct{ group, code string }{{groupID, "forbidden"}, {runOther, "not_found"}} {
		g := proto.ID(c.group)
		stranger.livePut(c.group, liveSay(1, "a"))
		fetError(t, stranger.re, stranger.next(), c.code)
		w.loop.LiveWatch(stranger.conn, proto.LiveWatch{Request: stranger.request("live.watch"), Group: g, On: true})
		fetError(t, stranger.re, stranger.next(), c.code)
		w.loop.LiveRead(stranger.conn, proto.LiveRead{Request: stranger.request("live.read"), Group: g, AI: proto.ID(aiID), Limit: 1})
		fetError(t, stranger.re, stranger.next(), c.code)
	}
	w.attach(laptop).livePuts(liveSay(1, "a"))
	stranger.quiet()
}

// The list names each person once. It is sent to the other connections that
// watch when it has changed, for whatever reason, and a connection whose
// person may no longer read the group stops watching.
func TestLiveWhoFollowsThePeopleWatching(t *testing.T) {
	visitor := proto.HumanMemberRow{MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: "visitor"}, Kind: "human", User: guest.ID()}, Role: "member"}
	joins := []home.Row{home.RowOf(visitor), home.RowOf(deviceRow(guest, guest, 1, "add", guest))}
	w, p := runFounded(t, liveTables(map[string][]home.Row{
		"joins": joins, "leaves": {home.RowOf(runGone("member", "visitor", 0))},
	}))
	p.does(groupID, "jump", `,"what":"joins"`)
	host, tab, visit := w.attach(laptop), w.attach(browser), w.attach(guest)
	both := []string{browser.ID(), guest.ID()}
	slices.Sort(both)

	p.liveWatch(true, browser.ID())
	p.liveWatch(true, browser.ID())
	tab.liveWatch(true, browser.ID())
	visit.liveWatch(true, both...)
	p.gets(liveWho(both...))
	tab.gets(liveWho(both...))
	host.livePuts(liveSay(1, "a"))
	for _, peer := range []*runPeer{p, tab, visit} {
		peer.gets(liveFrame(liveSay(1, "a")))
	}

	// The visitor's right ends, then comes back: it has to ask again.
	p.does(groupID, "jump", `,"what":"leaves"`)
	p.gets(liveWho(browser.ID()))
	tab.gets(liveWho(browser.ID()))
	p.does(groupID, "jump", `,"what":"joins"`)
	host.livePuts(liveSay(2, "b"))
	p.gets(liveFrame(liveSay(2, "b")))
	tab.gets(liveFrame(liveSay(2, "b")))
	visit.quiet()

	// One of two connections of a person is not the end of their watching.
	visit.liveWatch(true, both...)
	p.gets(liveWho(both...))
	tab.gets(liveWho(both...))
	tab.liveWatch(false, both...)
	p.quiet()
	w.loop.Detach(visit.conn)
	p.gets(liveWho(browser.ID()))
	p.liveWatch(false)
	tab.quiet()
}

// liveCorrection is a message that corrects the AI at a place in its work.
func liveCorrection(id string, mentions ...string) proto.MsgRow {
	msg := runMsg(id, 0, "split the total evenly")
	msg.Mentions, msg.Body = mentions, json.RawMessage(`{"at":{"n":1,"quote":"split"}}`)
	return msg
}

func liveTurnEnd(n int64, how string, edits *int, msgs ...proto.ID) proto.LiveStep {
	return proto.LiveStep{N: n, AI: proto.ID(aiID), Kind: "end", Text: how, Msgs: msgs, Edits: edits}
}

func liveGiven(n int64, msg string) proto.LiveStep {
	return proto.LiveStep{N: n, AI: proto.ID(aiID), Kind: "msg", Msg: proto.ID(msg)}
}

func liveFixed(msg proto.MsgRow, pos, seq int64, fix proto.Fix) proto.MsgRow {
	msg.Pos, msg.Seq, msg.Fix = pos, seq, &fix
	return msg
}

func TestLiveFixFollowsTheStepsOfACorrectedAI(t *testing.T) {
	first, last := liveCorrection(id(31), aiID), liveCorrection(id(32), otherAI, aiID)
	plain, elsewhere, question := runMsg(id(33), 0, "no place"), liveCorrection(id(34), otherAI), liveCorrection(id(35), aiID)
	plain.Mentions, question.Kind = []string{aiID}, "question"
	w, p := runFounded(t, liveTables(map[string][]home.Row{
		"messages": {home.RowOf(first), home.RowOf(last), home.RowOf(plain), home.RowOf(elsewhere), home.RowOf(question)},
	}))
	p.does(groupID, "jump", `,"what":"messages"`) // rows 4 to 8
	host := w.attach(laptop)
	p.watch(groupID, false)
	p.liveWatch(true, browser.ID())

	given, fixed := liveGiven, liveFixed
	none, two := 0, 2

	// The steps come before the row.
	host.livePuts(given(11, first.ID))
	p.gets(liveFrame(given(11, first.ID)), runRows(groupID, fixed(first, 4, 9, proto.Fix{Status: "got", N: 11})))
	host.livePuts(liveTurnEnd(12, "interrupted", &two, proto.ID(first.ID)))
	p.next()
	p.gets(runRows(groupID, fixed(first, 4, 10, proto.Fix{Status: "stopped", N: 12, Edits: 2})))
	// A repeated step does not take the row back.
	host.livePuts(given(11, first.ID))
	// Of the steps of one put the last counts.
	host.livePuts(given(13, last.ID), liveTurnEnd(14, "completed", &two, proto.ID(first.ID), proto.ID(last.ID)))
	p.next()
	p.gets(runRows(groupID, fixed(first, 4, 11, proto.Fix{Status: "done", N: 14, Edits: 4}), fixed(last, 5, 12, proto.Fix{Status: "done", N: 14, Edits: 2})))
	host.livePuts(liveTurnEnd(15, "failed", &none, proto.ID(first.ID)))
	p.next()
	p.gets(runRows(groupID, fixed(first, 4, 13, proto.Fix{Status: "stopped", N: 15, Edits: 4})))
	for n, edits := range []*int{&none, nil} {
		at := int64(16 + n)
		host.livePuts(liveTurnEnd(at, "completed", edits, proto.ID(first.ID)))
		p.next()
		p.gets(runRows(groupID, fixed(first, 4, at-2, proto.Fix{Status: "done", N: at, Edits: 4})))
	}

	// No other message and no other step writes anything.
	words := liveSay(20, "a")
	words.Msg, words.Msgs = proto.ID(first.ID), []proto.ID{proto.ID(first.ID)}
	steps := []proto.LiveStep{words, given(21, plain.ID), given(22, elsewhere.ID), given(23, question.ID), given(24, id(99))}
	host.livePuts(steps...)
	p.gets(liveFrame(steps...))
	p.quiet()
	equal(t, runQuery[int](t, w.db, "SELECT count(*) FROM inbox"), 0)
}

// A correction is interrupted by others, and the turn that goes on ends without an edit. What was
// changed for it before counts, once, and not what was changed before it came.
func TestLiveFixAddsUpTheEditsOfInterruptedTurns(t *testing.T) {
	task, one, two, three := runMsg(id(31), 0, "the task"), liveCorrection(id(32), aiID), liveCorrection(id(33), aiID), liveCorrection(id(34), aiID)
	task.Mentions = []string{aiID}
	w, p := runFounded(t, liveTables(map[string][]home.Row{
		"messages": {home.RowOf(task), home.RowOf(one), home.RowOf(two), home.RowOf(three)},
	}))
	p.does(groupID, "jump", `,"what":"messages"`) // rows 4 to 7
	host := w.attach(laptop)
	p.watch(groupID, false)
	end := func(n int64, how string, edits int, msgs ...proto.MsgRow) proto.LiveStep {
		var ids []proto.ID
		for _, msg := range msgs {
			ids = append(ids, proto.ID(msg.ID))
		}
		return liveTurnEnd(n, how, &edits, ids...)
	}

	host.livePuts(
		end(11, "interrupted", 3, task),
		liveGiven(12, one.ID), end(13, "interrupted", 1, one),
		liveGiven(14, two.ID), end(15, "completed", 0, two),
	)
	p.gets(runRows(groupID, liveFixed(one, 5, 8, proto.Fix{Status: "stopped", N: 13, Edits: 1}), liveFixed(two, 6, 9, proto.Fix{Status: "done", N: 15})))
	rest := []proto.LiveStep{
		end(16, "interrupted", 0, task, one),
		liveGiven(17, three.ID), end(18, "failed", 2, three),
		end(19, "completed", 1, task, one, three),
	}
	host.livePuts(rest...)
	p.gets(runRows(groupID, liveFixed(one, 5, 10, proto.Fix{Status: "done", N: 19, Edits: 2}), liveFixed(three, 7, 11, proto.Fix{Status: "done", N: 19, Edits: 3})))
	host.livePuts(rest...) // again, as after a break
	p.quiet()
}

// A correction at the limit of a row has no room for its fix. The steps are kept all the same.
func TestLiveStepsOfAMessageWithoutRoomForItsFixAreKept(t *testing.T) {
	msg := liveCorrection(id(31), aiID)
	msg.Text = ""
	msg.Text = strings.Repeat("a", 16<<10-len(runFrame(msg)))
	w, p := runFounded(t, liveTables(map[string][]home.Row{"message": {home.RowOf(msg)}}))
	p.does(groupID, "jump", `,"what":"message"`)
	p.watch(groupID, false)
	step := proto.LiveStep{N: 1, AI: proto.ID(aiID), Kind: "msg", Msg: proto.ID(msg.ID)}
	w.attach(laptop).livePuts(step)
	p.liveReads(proto.LiveRead{Limit: 1}, false, step)
}

func TestLiveFailuresOfTheStoreAreReported(t *testing.T) {
	w, p := runFounded(t, runTables())
	host := w.attach(laptop)
	p.liveWatch(true, browser.ID())
	host.livePuts(liveSay(1, "a"))
	p.next()
	runExec(t, w.db, "UPDATE live SET data='[]'")
	got := p.liveRead(proto.LiveRead{Limit: 1})
	fetError(t, p.re, got, "internal")
	equal(t, strings.HasPrefix(w.reported(), "group "+groupID+", a fetch of "+browser.ID()), true)
	runExec(t, w.db, "DROP TABLE live")
	host.livePut(groupID, liveSay(2, "b"))
	fetError(t, host.re, host.next(), "internal")
	equal(t, strings.HasPrefix(w.reported(), "group "+groupID+", the steps of "+laptop.ID()), true)
	p.quiet()
}
