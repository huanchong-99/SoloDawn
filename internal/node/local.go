package node

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"sync"

	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var (
	_ host.Home   = (*LocalLink)(nil)
	_ home.Client = localClient{}
)

// LocalLink connects the host and the home of the same node in memory through
// host.Home and home.Client (planning/architecture.md section 8.3).
//
// Lock order: mu guards next and waiting only; it is never held across calls
// into host or home. Each channel in waiting has a single reader, the Request
// call that registered its id. pushing guards closed and is held while a push
// of the home is handed to the host, by the one goroutine of the loop that
// sends to this link; Close takes it while it holds nothing else.
type LocalLink struct {
	push func(string, json.RawMessage)
	loop *home.Loop
	conn *home.Conn
	home string

	pushing sync.Mutex
	closed  bool

	mu      sync.Mutex
	next    int64
	waiting map[int64]chan json.RawMessage
}

// AttachLocal connects h to loop over a new LocalLink for this node's device,
// registers the link on h, and marks it as the inbox taker on loop.
func AttachLocal(h *host.Host, loop *home.Loop) *LocalLink {
	return AttachLocalAs(h, h.Key.ID(), loop, func(l *LocalLink) host.Home { return l })
}

// AttachLocalAs is AttachLocal for a host.Home that wraps the link or connects
// to another node's home loop: as(l) is registered on h under homeID before
// loop is told to send its inbox, and pushes from loop arrive at h under
// homeID while loop sees h.Key.ID().
func AttachLocalAs(h *host.Host, homeID string, loop *home.Loop, as func(*LocalLink) host.Home) *LocalLink {
	l := &LocalLink{push: h.Push, loop: loop, home: homeID, waiting: make(map[int64]chan json.RawMessage)}
	l.conn = loop.Attach(h.Key.ID(), localClient{l})
	h.Attach(homeID, as(l))
	loop.Inbox(l.conn)
	return l
}

func (l *LocalLink) watchGroups() {
	l.loop.Welcome(l.conn, func(groups []proto.GroupSummary, deleted []string) any {
		return proto.Groups{Type: "groups", Groups: groups, Deleted: deleted}
	})
}

// Path returns "local", the path reported for an in-process home.
func (l *LocalLink) Path() string { return "local" }

// PathChanged returns nil because an in-process link never changes path.
func (l *LocalLink) PathChanged() <-chan struct{} { return nil }

// Done is closed when the link is closed or detached from the home loop.
func (l *LocalLink) Done() <-chan struct{} { return l.conn.Gone() }

// Close detaches the link from the home loop. When it returns, the host gets
// no push from the link any more: Detach does not wait for the frame that the
// loop is handing over on its own goroutine, so Close waits for that push to
// return, and a frame that comes after it is dropped. A caller can therefore
// close the link and then settle the host (host.Settle) while the loop stays
// open.
func (l *LocalLink) Close() error {
	l.loop.Detach(l.conn)
	l.pushing.Lock()
	l.closed = true
	l.pushing.Unlock()
	return nil
}

func (l *LocalLink) isClosed() bool {
	select {
	case <-l.Done():
		return true
	default:
		return false
	}
}

// Send encodes frame as a ctl message and hands it to the local home.
func (l *LocalLink) Send(frame any) error {
	if l.isClosed() {
		return io.EOF
	}
	data, err := encodeCtl(frame)
	if err != nil {
		return err
	}
	l.toHome(data)
	return nil
}

// Request assigns a request id, sends the frame build returns, and waits for
// the matching response, link closure or ctx cancellation. A response that
// arrived before the closure is returned, not io.EOF.
func (l *LocalLink) Request(ctx context.Context, build func(id int64) any) (json.RawMessage, error) {
	id, reply := l.openWait()
	defer l.dropWait(id)
	if err := l.Send(build(id)); err != nil {
		return nil, err
	}
	select {
	case answer := <-reply:
		return answer, nil
	case <-l.Done():
		return arrived(reply)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// arrived returns the response already in reply, and io.EOF when there is none.
func arrived(reply chan json.RawMessage) (json.RawMessage, error) {
	select {
	case answer := <-reply:
		return answer, nil
	default:
		return nil, io.EOF
	}
}

func (l *LocalLink) openWait() (int64, chan json.RawMessage) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.next++
	reply := make(chan json.RawMessage, 1) // single reader: the Request call owning l.next
	l.waiting[l.next] = reply
	return l.next, reply
}

func (l *LocalLink) dropWait(id int64) {
	l.mu.Lock()
	delete(l.waiting, id)
	l.mu.Unlock()
}

func decodeCmd(data []byte) (proto.Cmd, bool) {
	var cmd proto.Cmd
	return cmd, proto.Decode(data, &cmd) == nil && cmd.Type == "cmd"
}

func decodeSync(data []byte) (proto.Sync, bool) {
	var req proto.Sync
	return req, proto.Decode(data, &req) == nil && req.Type == "sync"
}

func decodeFetch(data []byte) (home.Fetch, bool) {
	var th proto.FetchThread
	if proto.Decode(data, &th) == nil {
		return home.Fetch{FetchPage: th.FetchPage, Thread: th.Thread}, th.Type == "fetch"
	}
	var req home.Fetch
	return req, proto.Decode(data, &req) == nil && req.Type == "fetch"
}

func decodeLivePut(data []byte) (proto.LivePut, bool) {
	var req proto.LivePut
	return req, proto.Decode(data, &req) == nil && req.Type == "live.put"
}

func decodeAck(data []byte) (proto.Ack, bool) {
	var ack proto.Ack
	return ack, proto.Decode(data, &ack) == nil && ack.Type == "ack"
}

func (l *LocalLink) toHome(data []byte) {
	if l.dispatchHomeReq(data) {
		return
	}
	var req struct {
		ID *int64 `json:"id,omitempty"`
	}
	if proto.Decode(data, &req) == nil && req.ID != nil {
		l.badRequest(*req.ID)
		return
	}
	if ack, ok := decodeAck(data); ok {
		l.loop.Ack(l.conn, ack)
	}
}

func (l *LocalLink) dispatchHomeReq(data []byte) bool {
	if cmd, ok := decodeCmd(data); ok {
		l.loop.Cmd(l.conn, cmd.ID, cmd.Env)
		return true
	}
	if req, ok := decodeSync(data); ok {
		l.loop.Sync(l.conn, req)
		return true
	}
	if req, ok := decodeFetch(data); ok {
		l.loop.Fetch(l.conn, req)
		return true
	}
	if req, ok := decodeLivePut(data); ok {
		l.loop.LivePut(l.conn, req)
		return true
	}
	return false
}

func (l *LocalLink) badRequest(re int64) {
	resp := proto.ErrorResponse{Re: re, Err: proto.WireError{Code: "bad_request", Message: "the message is not a supported home request"}}
	data, _ := encodeCtl(resp)
	l.deliver(re, data)
}

type localClient struct{ link *LocalLink }

func (c localClient) Done() <-chan struct{} { return nil }

func (c localClient) Send(frame any) error {
	data, err := encodeCtl(frame)
	if err != nil {
		return err
	}
	c.link.fromHome(data)
	return nil
}

func (l *LocalLink) fromHome(data []byte) {
	var hdr struct {
		Re *int64 `json:"re,omitempty"`
	}
	if proto.Decode(data, &hdr) != nil {
		return
	}
	if hdr.Re != nil {
		l.deliver(*hdr.Re, data)
		return
	}
	l.pushing.Lock()
	defer l.pushing.Unlock()
	if !l.closed {
		l.push(l.home, data)
	}
}

func (l *LocalLink) deliver(re int64, data json.RawMessage) {
	l.mu.Lock()
	reply := l.waiting[re]
	delete(l.waiting, re)
	l.mu.Unlock()
	if reply != nil {
		reply <- data
	}
}

func encodeCtl(frame any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	err := enc.Encode(frame)
	return bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), err
}
