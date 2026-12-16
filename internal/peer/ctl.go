package peer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/pion/webrtc/v4"
)

const (
	ctlLimit       = 61_440  // 60 KiB
	ctlBufferLimit = 1 << 20 // 1 MiB, matching streamLimit
)

type Connection struct {
	Device      string
	pc          *webrtc.PeerConnection
	ctx         context.Context
	close       func(string) error
	diag        linkDiag
	ready       chan struct{}
	opened      time.Time
	pathChanged chan struct{}
	incoming    chan json.RawMessage // single reader: Read
	low         chan struct{}        // signalled when dc.BufferedAmount falls to limit
	buffered    func() uint64
	limit       uint64
	mu          sync.Mutex
	dc          *webrtc.DataChannel
	next        int64
	waiting     map[int64]chan json.RawMessage // each channel's single reader: its Request
	arrived     map[int64]bool                 // responses in incoming, by re: see replyDue
	answer      *proto.Envelope
	pending     map[string]bool // see waitForAnswer
	deadline    *time.Timer
	candidates  *batch
}

func newConnection(pc *webrtc.PeerConnection, diag linkDiag) *Connection {
	ctx, cancel := context.WithCancel(context.Background())
	c := &Connection{
		Device: diag.key.device, pc: pc, ctx: ctx, diag: diag, ready: make(chan struct{}), pathChanged: make(chan struct{}, 1),
		incoming: make(chan json.RawMessage, 16), low: make(chan struct{}, 1), limit: ctlBufferLimit,
		waiting: make(map[int64]chan json.RawMessage), arrived: make(map[int64]bool),
	}
	var once sync.Once
	var err error
	c.close = func(why string) error {
		once.Do(func() {
			c.diagClose(why)
			cancel()
			err = pc.Close()
		})
		return err
	}
	return c
}
func (c *Connection) Ready() <-chan struct{} { return c.ready }
func (c *Connection) Done() <-chan struct{}  { return c.ctx.Done() }
func (c *Connection) Close() error           { return c.close("closed") }

// finishWait is how long a finished connection waits without peer
// acknowledgement progress before closing; finishTick is how often endIdle
// checks. endIdle also caps total time at 900 ms so the 50 ms tick loop
// closes strictly within A9.4's 1 second regardless of acknowledgements.
const (
	finishWait = 500 * time.Millisecond
	finishTick = finishWait / 10
)

// Finish closes ctl after everything sent on it has arrived; the connection
// ends when the peer closes its side, or this side once the peer has
// acknowledged nothing more for finishWait and at most 900 ms after Finish.
// Close drops what is still on its way.
func (c *Connection) Finish() {
	c.dc.Close()
	go c.endIdle(c.dc.BufferedAmount)
}

// endIdle closes the connection once unacked, the bytes sent that the peer
// has not acknowledged, has not fallen for finishWait, or once 900 ms has
// elapsed since Finish: idle resets never extend past 900 ms (A9.4).
func (c *Connection) endIdle(unacked func() uint64) {
	finishMax := 900 * time.Millisecond
	start := time.Now()
	left, idle := unacked(), time.Duration(0)
	for idle < finishWait && time.Since(start) < finishMax {
		time.Sleep(finishTick)
		idle += finishTick
		if now := unacked(); now < left {
			left, idle = now, 0
		}
	}
	c.Close()
}

func (c *Connection) isClosed() bool { return c.ctx.Err() != nil }

// acceptCtl takes the channel labelled ctl; dispatch has checked the label.
func (c *Connection) acceptCtl(dc *webrtc.DataChannel, onOpen func(*Connection)) {
	if !dc.Ordered() || dc.MaxRetransmits() != nil || dc.MaxPacketLifeTime() != nil {
		go c.Close()
		return
	}
	c.bind(dc, onOpen)
}
func (c *Connection) bind(dc *webrtc.DataChannel, onOpen func(*Connection)) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dc != nil {
		dc.Close()
		return
	}
	c.dc = dc
	c.buffered = dc.BufferedAmount
	dc.SetBufferedAmountLowThreshold(c.limit)
	dc.OnBufferedAmountLow(c.signalLow)
	dc.OnClose(func() { go c.close("ctl_closed") })
	dc.OnOpen(func() { c.openCtl(onOpen) })
	dc.OnMessage(func(m webrtc.DataChannelMessage) {
		if m.IsString { // a binary message on ctl is dropped
			c.deliver(m.Data)
		}
	})
}

func (c *Connection) openCtl(onOpen func(*Connection)) {
	c.opened = time.Now()
	c.diag.event(slog.LevelInfo, "ctl.open")
	close(c.ready)
	onOpen(c)
}

type framing struct {
	Type *string `json:"t,omitempty"`
	ID   *int64  `json:"id,omitempty"`
	Re   *int64  `json:"re,omitempty"`
}

// deliver queues a valid request, push or response for Read, and refuses
// anything else while keeping the connection open
// (contracts/datachannel.md section 2).
func (c *Connection) deliver(data []byte) {
	f, ok := validFrame(data)
	if !ok {
		c.refuse(data)
		return
	}
	c.queue(data, f.Re)
}

func validFrame(data []byte) (framing, bool) {
	f, err := readFraming(data)
	if err != nil {
		return f, false
	}
	if f.Re != nil {
		return f, f.ID == nil && validResult(f.Type, data) == nil
	}
	return f, f.Type != nil
}

// queue holds a valid ctl frame until Read takes it. A response, re not nil,
// is first marked arrived for its Request (replyDue), and goes to it at once
// when the connection has ended before the frame could be queued.
func (c *Connection) queue(data []byte, re *int64) {
	if re != nil {
		c.mu.Lock()
		c.arrived[*re] = true
		c.mu.Unlock()
	}
	select {
	case c.incoming <- data:
	case <-c.Done():
		if re != nil {
			c.response(*re, data)
		}
	}
}

// refuse answers bad_request to a message that carries a request id and
// drops any other.
func (c *Connection) refuse(data []byte) {
	var r struct {
		ID *int64 `json:"id,omitempty"`
	}
	if proto.Decode(data, &r) == nil && r.ID != nil {
		c.Send(proto.ErrorResponse{Re: *r.ID, Err: proto.WireError{Code: "bad_request", Message: "the message is not a ctl frame of the contract"}})
	}
}
func readFraming(data []byte) (f framing, err error) {
	if len(data) > ctlLimit || !utf8.Valid(data) {
		return f, errors.New("invalid ctl text")
	}
	err = proto.Decode(data, &f)
	return f, err
}

// response hands a queued response to the request waiting for it.
func (c *Connection) response(re int64, data json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.arrived, re)
	if ch := c.waiting[re]; ch != nil {
		delete(c.waiting, re)
		ch <- data
	}
}
func validResult(kind *string, data []byte) error {
	var fields struct {
		Err *proto.WireError `json:"err,omitempty"`
		OK  *bool            `json:"ok,omitempty"`
	}
	if err := proto.Decode(data, &fields); err != nil {
		return err
	}
	if fields.Err != nil {
		return checkErrorResult(fields.OK, kind)
	}
	if fields.OK == nil || !*fields.OK {
		return errors.New("ctl response without a result")
	}
	return nil
}

func checkErrorResult(ok *bool, kind *string) error {
	if ok != nil || kind != nil {
		return errors.New("invalid ctl error response")
	}
	return nil
}

// Read returns the next request or push in channel order, handing any queued
// response to its waiting Request before reading on.
func (c *Connection) Read(ctx context.Context) (json.RawMessage, error) {
	for {
		msg, err := c.dequeue(ctx)
		if err != nil {
			return nil, err
		}
		if re := replyID(msg); re != nil {
			c.response(*re, msg)
			continue
		}
		return msg, nil
	}
}

func (c *Connection) dequeue(ctx context.Context) (json.RawMessage, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.Done():
		return c.queued()
	case msg := <-c.incoming:
		return msg, nil
	}
}

// queued returns what arrived before the connection ended.
func (c *Connection) queued() (json.RawMessage, error) {
	select {
	case msg := <-c.incoming:
		return msg, nil
	default:
		return nil, io.EOF
	}
}

func replyID(msg json.RawMessage) *int64 {
	var f framing
	json.Unmarshal(msg, &f)
	return f.Re
}

// signalLow wakes a Send waiting for buffer room; a signal while one is
// pending adds nothing.
func (c *Connection) signalLow() {
	select {
	case c.low <- struct{}{}:
	default:
	}
}

// waitRoom waits while more than limit bytes are queued on ctl, so a slow
// peer stops Send instead of growing the send buffer without bound.
func (c *Connection) waitRoom() error {
	for c.buffered() > c.limit {
		select {
		case <-c.low:
		case <-c.Done():
			return io.ErrClosedPipe
		}
	}
	return nil
}

// Send writes a response or push after ctl opens.
func (c *Connection) Send(frame any) error {
	data := encode(frame)
	if len(data) > ctlLimit {
		return errors.New("ctl frame exceeds 60 KiB")
	}
	if err := c.waitRoom(); err != nil {
		return err
	}
	return c.dc.SendText(string(data))
}
func (c *Connection) reserve() (int64, chan json.RawMessage) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.next++
	ch := make(chan json.RawMessage, 1)
	c.waiting[c.next] = ch
	return c.next, ch
}

// Request sends the frame build returns for a new request id and returns
// the response, which Read hands over. When the connection ends it still
// returns a response that arrived before the end, once Read has handed it
// over, and io.EOF when none did.
func (c *Connection) Request(ctx context.Context, build func(int64) any) (json.RawMessage, error) {
	id, ch := c.reserve()
	defer func() { c.mu.Lock(); delete(c.waiting, id); c.mu.Unlock() }()
	if err := c.Send(build(id)); err != nil {
		return nil, err
	}
	return c.await(ctx, id, ch)
}

// await waits for the response to id on ch as Request describes.
func (c *Connection) await(ctx context.Context, id int64, ch chan json.RawMessage) (json.RawMessage, error) {
	done := c.Done()
	for {
		select {
		case msg := <-ch:
			return msg, nil
		case <-done:
			if !c.replyDue(id, ch) {
				return nil, io.EOF
			}
			done = nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// replyDue reports whether the response to id has arrived: queued for Read
// to hand over, or handed over to ch already.
func (c *Connection) replyDue(id int64, ch chan json.RawMessage) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.arrived[id] || len(ch) > 0
}
