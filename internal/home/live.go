package home

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// Live work (planning/contracts/live.md): the steps the host of an AI sends
// are kept, passed on to the connections that watch the group and read back a
// page at a time, and what they say of a person's correction is written on
// the row of its message. All of it runs on the goroutine of the group, and
// who may ask is who may fetch (fetAdmit). LivePut, LiveWatch and LiveRead
// wait for the group, as Fetch does.

// LivePut keeps the steps of req that belong to AIs hosted by the device of c.
func (l *Loop) LivePut(c *Conn, req proto.LivePut) {
	l.askHome(c, req.ID, string(req.Group), func(g *runGroup) {
		if g.fetAdmit(c, req.ID) {
			g.livePut(c, req)
		}
	})
}

// LiveWatch turns the push of the group's steps to c on or off.
func (l *Loop) LiveWatch(c *Conn, req proto.LiveWatch) {
	l.askHome(c, req.ID, string(req.Group), func(g *runGroup) {
		if g.fetAdmit(c, req.ID) {
			g.seats[c].live = req.On
			c.send(proto.LiveWatching{Success: proto.Success{Re: req.ID, OK: true}, Who: g.liveTell(c)})
		}
	})
}

// LiveRead answers with a page of the steps of one AI, or with one step.
func (l *Loop) LiveRead(c *Conn, req proto.LiveRead) {
	l.askHome(c, req.ID, string(req.Group), func(g *runGroup) {
		if !fetPageOK(Fetch{FetchPage: proto.FetchPage{Before: req.Before, Limit: req.Limit}}) {
			c.send(runErr(req.ID, "bad_request", "live.read has a limit of 1 to 100 and a before of at least 0"))
			return
		}
		g.fetRun(c, req.ID, func(snap *store.Snapshot) (any, error) { return livePage(req, snap) })
	})
}

// livePut keeps the steps and the rows that follow from them in one
// transaction, then pushes them, then answers. A row that would outgrow its
// limit is refused by Seal and stays as it was; the steps are kept.
func (g *runGroup) livePut(c *Conn, req proto.LivePut) {
	var kept []proto.LiveStep
	now := g.loop.cfg.Now()
	res, err := g.transact(now, func(d Disk, tx *store.Tx) (res Result, err error) {
		kept, err = g.liveKeep(tx, c.device, req.Steps)
		return g.state.Seal(Result{Rows: liveFixes(d, kept)}), err
	})
	if err != nil {
		g.loop.cfg.Report(fmt.Errorf("group %s, the steps of %s: %w", g.state.ID, c.device, err))
		c.send(runErr(req.ID, "internal", "the home could not keep the steps; the cause is in its log"))
		return
	}
	if len(kept) > 0 {
		g.livePush(nil, proto.Live{Type: "live", Group: req.Group, Steps: kept})
	}
	g.settle(res, now, func() { c.send(proto.Success{Re: req.ID, OK: true}) })
}

// liveKeep stores the steps of the AIs that host runs and returns those the
// home did not have, as they are passed on: with has in the place of more.
func (g *runGroup) liveKeep(tx *store.Tx, host string, steps []proto.LiveStep) ([]proto.LiveStep, error) {
	var kept []proto.LiveStep
	for _, step := range steps {
		if g.state.AIs[string(step.AI)].Host != host {
			continue
		}
		more := step.More
		step.More, step.Has = "", more != ""
		added, err := tx.PutLive(g.state.ID, step, more)
		if err != nil {
			return nil, err
		}
		if added {
			kept = append(kept, step)
		}
	}
	return kept, nil
}

// livePush sends a frame to every connection that watches the group but one.
func (g *runGroup) livePush(but *Conn, frame proto.Live) {
	for c, seat := range g.seats {
		if seat.live && c != but {
			c.send(frame)
		}
	}
}

// liveTell returns the people who watch the group now, each once. A
// connection that the group no longer serves stops watching. When the list
// has changed, the connections that watch are sent it, except asker, who gets
// it as an answer.
func (g *runGroup) liveTell(asker *Conn) []string {
	people := map[string]bool{}
	for c, seat := range g.seats {
		seat.live = seat.live && g.state.Serves(c.device)
		if seat.live {
			people[g.state.user(c.device)] = true
		}
	}
	who := slices.AppendSeq([]string{}, maps.Keys(people))
	slices.Sort(who)
	if !slices.Equal(who, g.who) {
		g.who = who
		g.livePush(asker, proto.Live{Type: "live", Group: proto.ID(g.state.ID), Steps: []proto.LiveStep{}, Who: who})
	}
	return who
}

// liveFixes returns the corrections that the steps say something about, each
// as the last of them leaves it (planning/contracts/live.md section 6). A step
// goes on from the one before it, which may be among steps too.
func liveFixes(d Disk, steps []proto.LiveStep) []Row {
	fixed := map[string]proto.MsgRow{}
	for _, step := range steps {
		for _, id := range liveNames(step) {
			msg, again := fixed[string(id)]
			if !again {
				msg, _ = d.Msg(string(id))
			}
			if liveCorrects(msg, string(step.AI)) {
				msg.Fix = liveFix(step, msg.Fix)
				fixed[msg.ID] = msg
			}
		}
	}
	var rows []Row
	for _, id := range slices.Sorted(maps.Keys(fixed)) {
		rows = append(rows, RowOf(fixed[id]))
	}
	return rows
}

// liveNames returns the messages that the AI got with a step or was done with.
func liveNames(step proto.LiveStep) []proto.ID {
	switch step.Kind {
	case "msg":
		return []proto.ID{step.Msg}
	case "end":
		return step.Msgs
	}
	return nil
}

// liveCorrects reports whether a message corrects that AI at a place in its work.
func liveCorrects(msg proto.MsgRow, ai string) bool {
	var body proto.TextBody
	return msg.Kind == "text" && json.Unmarshal(msg.Body, &body) == nil && body.At != nil && slices.Contains(msg.Mentions, ai)
}

// liveFix is what a step makes of the fix that a correction had. The edits of
// every turn that had the message add up: a turn that was interrupted, or that
// failed, may have made the change, and the turn that goes on ends without one.
func liveFix(step proto.LiveStep, before *proto.Fix) *proto.Fix {
	fix := &proto.Fix{Status: "stopped", N: step.N}
	switch {
	case step.Kind == "msg":
		fix.Status = "got"
	case step.Text == "completed":
		fix.Status = "done"
	}
	if before != nil {
		fix.Edits = before.Edits
	}
	if step.Edits != nil {
		fix.Edits += *step.Edits
	}
	return fix
}

func livePage(req proto.LiveRead, snap *store.Snapshot) (proto.LiveSteps, error) {
	rows, err := liveRows(req, snap)
	answer := proto.LiveSteps{Type: "live.steps", Success: proto.Success{Re: req.ID, OK: true}, Steps: []proto.LiveStep{}, More: true}
	page := fetCut(answer, rows, req.Limit)
	for _, raw := range page {
		var step proto.LiveStep
		err = errors.Join(err, json.Unmarshal(raw, &step))
		answer.Steps = append(answer.Steps, step)
	}
	answer.More = len(page) < len(rows)
	return answer, err
}

func liveRows(req proto.LiveRead, snap *store.Snapshot) ([]json.RawMessage, error) {
	if req.N != 0 {
		return snap.LiveStep(string(req.AI), req.N)
	}
	return snap.PageLive(string(req.AI), string(req.Task), req.Kind, req.Before, req.Limit+1)
}
