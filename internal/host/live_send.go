package host

import (
	"context"
	"encoding/json"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	Register(Attached, "live", attachLive)
	Register(Settled, "live", settleLive)
}

// liveDelay is how long a step waits for others to go with it.
const liveDelay = 500 * time.Millisecond

type liveQueueKey struct{ home, group string }

// A liveQueue holds the steps of one group that its home has not answered:
// steps as they came, and ready, which only the home's sender uses, with their
// documents read.
type liveQueue struct {
	steps   []liveStep
	ready   []proto.LiveStep
	refused bool // the home answered an error: it gets nothing until it attaches again
	docs    map[liveDocKey]*liveDoc
}

// livePart sends the steps of the AIs of this node to the homes of their
// groups (contracts/live.md section 4). They are in memory only.
//
// mu is held across Host.Home, Host.Now and the start of a sender, never
// across a request or the reading of a file.
type livePart struct {
	mu      sync.Mutex
	wg      sync.WaitGroup
	ctx     context.Context // ends when the host settles
	cancel  context.CancelFunc
	given   map[SessionKey]liveGiven
	turns   map[SessionKey][]proto.ID // the turns that run, with the messages their end names
	edits   map[SessionKey]int        // the edits of a turn that worked, and the documents its commands changed
	docs    map[SessionKey]docList    // of the turns of tasks that run: the documents in the folder at the last look
	owed    map[SessionKey][]proto.ID // the messages of turns that did not complete, for the turn that goes on, and those a new task came with
	last    map[aiGroupKey]int64      // the n of each AI's last step
	queues  map[liveQueueKey]*liveQueue
	sending map[string]bool // the homes with a sender
}

func liveOf(h *Host) *livePart {
	lp := Part[livePart](h)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	if lp.ctx == nil {
		lp.ctx, lp.cancel = context.WithCancel(context.Background())
		lp.given, lp.edits = map[SessionKey]liveGiven{}, map[SessionKey]int{}
		lp.turns, lp.owed = map[SessionKey][]proto.ID{}, map[SessionKey][]proto.ID{}
		lp.docs = map[SessionKey]docList{}
		lp.last, lp.queues, lp.sending = map[aiGroupKey]int64{}, map[liveQueueKey]*liveQueue{}, map[string]bool{}
	}
	return lp
}

// attachLive sends what waits for a home that is connected again, and tries
// again the groups it refused.
func attachLive(h *Host, home string) {
	lp := liveOf(h)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	for _, q := range lp.queuesLocked(home) {
		if q.refused {
			q.refused, q.docs = false, map[liveDocKey]*liveDoc{}
		}
	}
	lp.startLocked(h, home)
}

func settleLive(h *Host) {
	lp := liveOf(h)
	lp.mu.Lock()
	lp.cancel()
	lp.mu.Unlock()
	lp.wg.Wait()
}

func (lp *livePart) queueLocked(s Session) *liveQueue {
	key := liveQueueKey{s.Home, s.Group}
	if lp.queues[key] == nil {
		lp.queues[key] = &liveQueue{docs: map[liveDocKey]*liveDoc{}}
	}
	return lp.queues[key]
}

// queuesLocked is the queues of a home, by group.
func (lp *livePart) queuesLocked(home string) map[string]*liveQueue {
	queues := map[string]*liveQueue{}
	for key, q := range lp.queues {
		if key.home == home {
			queues[key.group] = q
		}
	}
	return queues
}

func (lp *livePart) add(h *Host, s Session, steps ...liveStep) {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	lp.addLocked(h, s, steps...)
}

// addLocked queues steps of the AI of a session, in their order.
func (lp *livePart) addLocked(h *Host, s Session, steps ...liveStep) {
	q, ai := lp.queueLocked(s), aiGroupKey{group: s.Group, member: s.Member}
	if q.refused {
		return
	}
	for _, step := range steps {
		step.AI, step.Task = proto.ID(s.Member), proto.ID(s.Task)
		step.N = max(h.Now().UnixMilli(), lp.last[ai]+1)
		lp.last[ai] = step.N
		q.steps = append(q.steps, step)
	}
	lp.startLocked(h, s.Home)
}

// startLocked starts the one sender of a home when steps wait for it.
func (lp *livePart) startLocked(h *Host, home string) {
	if lp.ctx.Err() == nil && !lp.sending[home] && lp.waitingLocked(home) {
		lp.sending[home] = true
		h.bg(lp.wg.Go, "live_put", func() { lp.send(h, home) })
	}
}

// waitingLocked is for the home's sender, or while it has none.
func (lp *livePart) waitingLocked(home string) bool {
	for _, q := range lp.queuesLocked(home) {
		if len(q.steps)+len(q.ready) > 0 {
			return true
		}
	}
	return false
}

// send is the sender of a home. It ends when nothing waits or the connection
// has ended; the next step, or attachLive, starts it again.
func (lp *livePart) send(h *Host, home string) {
	for {
		select {
		case <-lp.ctx.Done():
			return
		case <-time.After(liveDelay):
		}
		lp.mu.Lock()
		queues := lp.queuesLocked(home)
		lp.mu.Unlock()
		for group, q := range queues {
			lp.put(h, home, group, q)
		}
		if lp.rested(h, home) {
			return
		}
	}
}

func (lp *livePart) rested(h *Host, home string) bool {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	if _, open := h.Home(home); open && lp.waitingLocked(home) {
		return false
	}
	delete(lp.sending, home)
	return true
}

// put sends what waits in the queue of a group, one request after the other.
// Steps without an answer stay ready and go again, the same.
func (lp *livePart) put(h *Host, home, group string, q *liveQueue) {
	lp.mu.Lock()
	steps := q.steps
	q.steps = nil
	lp.mu.Unlock()
	q.ready = append(q.ready, readSteps(steps)...)
	for len(q.ready) > 0 {
		conn, ok := h.Home(home)
		if !ok {
			return
		}
		frame := livePut(group, q.ready)
		answer, err := conn.Request(lp.ctx, func(id int64) any {
			frame.ID = id
			return frame
		})
		if err != nil {
			return
		}
		lp.answered(q, len(frame.Steps), answer)
	}
}

// answered takes the steps of an answered request out of the queue, and after
// an error every step that waits.
func (lp *livePart) answered(q *liveQueue, sent int, answer json.RawMessage) {
	var refusal proto.ErrorResponse
	refused := proto.Decode(answer, &refusal) == nil
	lp.mu.Lock()
	defer lp.mu.Unlock()
	q.ready = q.ready[sent:]
	if refused {
		q.steps, q.ready, q.refused = nil, nil, true
	}
}

// readSteps gives the documents among steps their text. Of a document that
// comes twice only the last stays, and none whose text the home has.
func readSteps(steps []liveStep) []proto.LiveStep {
	var ready []proto.LiveStep
	for i, step := range steps {
		again := func(later liveStep) bool { return later.doc == step.doc }
		if step.doc != nil && (slices.ContainsFunc(steps[i+1:], again) || !step.doc.read(&step.LiveStep)) {
			continue
		}
		ready = append(ready, step.LiveStep)
	}
	return ready
}

// livePut is the request with the first of steps, as many as a ctl message
// holds. The limits of a step let any one of them fit.
func livePut(group string, steps []proto.LiveStep) proto.LivePut {
	put := proto.LivePut{Request: proto.Request{Type: "live.put", ID: math.MaxInt64}, Group: proto.ID(group), Steps: []proto.LiveStep{}}
	size := frameSize(put)
	for i, step := range steps {
		size += frameSize(step) + 1 // the comma
		if size > ctlLimit {
			put.Steps = steps[:i]
			return put
		}
	}
	put.Steps = steps
	return put
}
