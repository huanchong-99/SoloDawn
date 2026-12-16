package peer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
	"github.com/pion/ice/v4"
	"github.com/pion/webrtc/v4"
)

// Messages that are not ctl frames of the contract and carry no request id
// are dropped; responses go to their request once via Read; Read ends with its
// context or the connection.
func TestFramingBoundaries(t *testing.T) {
	c := &Connection{ctx: t.Context(), incoming: make(chan json.RawMessage, 4), waiting: make(map[int64]chan json.RawMessage), arrived: make(map[int64]bool)}
	push := func(n int) string { return `{"t":"` + strings.Repeat("a", n-8) + `"}` }
	// A response without a valid result does not reach the request waiting for it.
	id, waiting := c.reserve()
	re := `{"re":` + fmt.Sprint(id)
	for _, msg := range []string{`[]`, `{}`, `{"t":"x"}{}`, `{"T":"push"}`, `{"t":null}`, re + `}`, re + `,"ok":false}`, re + `,"err":{"code":"bad_request"}}`, re + `,"t":"x","err":{"code":"bad_request","msg":"x"}}`, re + `,"ok":false,"err":{"code":"bad_request","msg":"x"}}`, string([]byte{255}), push(61441)} {
		c.deliver([]byte(msg))
		eq(t, len(c.incoming), 0)
		eq(t, len(waiting), 0)
	}
	c.deliver([]byte(re + `,"ok":true}`))
	eq(t, len(waiting), 0)
	c.deliver([]byte(push(61440)))
	eq(t, len(c.incoming), 2)
	got, err := c.Read(t.Context())
	check(t, err)
	eq(t, string(recv(t, waiting)), re+`,"ok":true}`)
	eq(t, string(got), push(61440))
	eq(t, c.Send(json.RawMessage(push(61441))).Error(), "ctl frame exceeds 60 KiB")
	for _, result := range []string{`"ok":true`, `"err":{"code":"bad_request","msg":"invalid"}`} {
		id, ch := c.reserve()
		data := `{"re":` + string(encode(id)) + "," + result + "}"
		c.deliver([]byte(data))
		c.deliver([]byte(data))
		c.deliver([]byte(`{"t":"marker"}`))
		marker, err := c.Read(t.Context())
		check(t, err)
		eq(t, string(marker), `{"t":"marker"}`)
		eq(t, string(recv(t, ch)), data)
		eq(t, len(ch), 0)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = c.Read(canceled)
	eq(t, err, context.Canceled)
	c.ctx = canceled
	_, err = c.Read(t.Context())
	eq(t, err, io.EOF)
}

// On an open connection a message that is not a ctl frame of the contract is
// answered bad_request when it carries a request id and dropped otherwise, a
// binary message is dropped, and the connection stays open
// (contracts/datachannel.md section 2).
func TestRefusedMessagesKeepTheConnection(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	refused := func(id int64) []string {
		big := `{"t":"x","id":` + fmt.Sprint(id) + `,"data":"` + strings.Repeat("a", 61440) + `"}`
		return []string{`{"id":` + fmt.Sprint(id) + `}`, `{"id":` + fmt.Sprint(id) + `,"re":5,"ok":true}`, big}
	}
	stop := readReplies(t.Context(), n.client)
	for i := range 3 {
		id, ch := n.client.reserve()
		check(t, n.client.dc.SendText(refused(id)[i]))
		eq(t, string(recv(t, ch)), fmt.Sprintf(`{"re":%d,"err":{"code":"bad_request","msg":"the message is not a ctl frame of the contract"}}`, id))
	}
	stop()
	for _, msg := range []string{`[]`, `{}`, `{"re":99,"ok":false}`, string([]byte{255})} {
		check(t, n.client.dc.SendText(msg))
	}
	check(t, n.client.dc.Send([]byte(`{"t":"binary"}`)))
	check(t, n.client.Send(proto.RVFrame{Type: "after"}))
	data, err := n.server.Read(t.Context())
	check(t, err)
	eq(t, string(data), `{"t":"after"}`)
	n.info(t)
}
func TestCtlSizeAndReplyRouting(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	payload := map[string]string{"t": "push", "data": ""}
	payload["data"] = strings.Repeat("a", 61440-len(encode(payload)))
	oversize := map[string]string{"t": "push", "data": payload["data"] + "a"}
	check(t, n.client.Send(payload))
	data, err := n.server.Read(t.Context())
	check(t, err)
	eq(t, len(data), 61440)
	eq(t, string(data), string(encode(payload)))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = n.client.Request(ctx, func(id int64) any { return proto.Request{Type: "one", ID: id} })
	eq(t, err, context.Canceled)
	data, err = n.server.Read(t.Context())
	check(t, err)
	eq(t, string(data), `{"t":"one","id":1}`)
	_, err = n.client.Request(t.Context(), func(int64) any { return oversize })
	eq(t, err.Error(), "ctl frame exceeds 60 KiB")
	stop := readReplies(t.Context(), n.client)
	waiting := make(chan error, 1)
	go func() {
		_, err := n.client.Request(t.Context(), func(id int64) any { return proto.Request{Type: "two", ID: id} })
		waiting <- err
	}()
	data, err = n.server.Read(t.Context())
	check(t, err)
	// A binary message on ctl is dropped; the request is still answered.
	check(t, n.server.dc.Send([]byte("binary")))
	var q proto.Request
	check(t, proto.Decode(data, &q))
	check(t, n.server.Send(proto.Success{Re: q.ID, OK: true}))
	check(t, recv(t, waiting))
	stop()
	n.info(t)
	stop = readReplies(t.Context(), n.client)
	defer stop()
	go func() {
		_, err := n.client.Request(t.Context(), func(id int64) any { return proto.Request{Type: "three", ID: id} })
		waiting <- err
	}()
	_, err = n.server.Read(t.Context())
	check(t, err)
	check(t, n.server.Close())
	eq(t, recv(t, waiting), io.EOF)
}

// Pushes sent before a request's answer are returned by Read before Request
// wakes, and Request wakes only once Read is called again after the push.
func TestPushesDeliveredBeforeAnswer(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	reply := make(chan json.RawMessage, 1) // single reader: TestPushesDeliveredBeforeAnswer
	go func() {
		ans, err := n.client.Request(t.Context(), func(id int64) any { return proto.Request{Type: "sync", ID: id} })
		check(t, err)
		reply <- ans
	}()
	reqRaw, err := n.server.Read(t.Context())
	check(t, err)
	var q proto.Request
	check(t, proto.Decode(reqRaw, &q))
	check(t, n.server.Send(proto.RVFrame{Type: "rows"}))
	check(t, n.server.Send(proto.Success{Re: q.ID, OK: true}))
	waitQueued(t, n.client, 2)
	eq(t, len(reply), 0)
	push, err := n.client.Read(t.Context())
	check(t, err)
	eq(t, string(push), `{"t":"rows"}`)
	eq(t, len(reply), 0)
	stop := readReplies(t.Context(), n.client)
	defer stop()
	eq(t, string(recv(t, reply)), fmt.Sprintf(`{"re":%d,"ok":true}`, q.ID))
}

// A response that arrived before the connection ended is returned by its
// Request, also when Read hands it over only after the end, as when a home
// answers hello and closes at once; a request without a response ends with
// io.EOF at the end, before any Read.
func TestAnswerQueuedBeforeTheEnd(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	answered, unanswered := make(chan string, 1), make(chan error, 1) // single reader each: TestAnswerQueuedBeforeTheEnd
	go func() {
		ans, err := n.client.Request(t.Context(), func(id int64) any { return proto.Request{Type: "hello", ID: id} })
		answered <- fmt.Sprint(string(ans), err)
	}()
	q := readRequest(t, n.server)
	go func() {
		_, err := n.client.Request(t.Context(), func(id int64) any { return proto.Request{Type: "other", ID: id} })
		unanswered <- err
	}()
	readRequest(t, n.server)
	check(t, n.server.Send(proto.Success{Re: q.ID, OK: true}))
	waitQueued(t, n.client, 1)
	n.server.Finish()
	recv(t, n.client.Done())
	eq(t, recv(t, unanswered), io.EOF)
	stop := readReplies(t.Context(), n.client)
	defer stop()
	eq(t, recv(t, answered), fmt.Sprintf(`{"re":%d,"ok":true}<nil>`, q.ID))
}

// At the end of a connection a response queued for Read is still due to its
// request; a response that finds the connection ended before it could be
// queued goes to its request at once, and a request or push is dropped.
func TestAnswersAtTheEnd(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c := &Connection{ctx: ctx, incoming: make(chan json.RawMessage, 1), waiting: make(map[int64]chan json.RawMessage), arrived: make(map[int64]bool)}
	queued, queuedCh := c.reserve()
	c.deliver([]byte(fmt.Sprintf(`{"re":%d,"ok":true}`, queued)))
	cancel()
	id, ch := c.reserve()
	other, otherCh := c.reserve()
	c.deliver([]byte(`{"t":"push"}`))
	data := fmt.Sprintf(`{"re":%d,"ok":true}`, id)
	c.deliver([]byte(data))
	eq(t, len(c.incoming), 1)
	eq(t, c.arrived, map[int64]bool{queued: true})
	eq(t, c.replyDue(queued, queuedCh), true)
	eq(t, c.replyDue(id, ch), true)
	eq(t, c.replyDue(other, otherCh), false)
	eq(t, string(recv(t, ch)), data)
}

func readRequest(t *testing.T, c *Connection) proto.Request {
	t.Helper()
	raw, err := c.Read(t.Context())
	check(t, err)
	var q proto.Request
	check(t, proto.Decode(raw, &q))
	return q
}

// Finish lets everything sent arrive before the connection ends on both sides,
// and a late reader still reads it. The burst stays well under what finishes
// within Finish's 900 ms finishMax cap on slow runners (issues/pending/2026-12-16-finish-max-cuts-large-test-burst.md).
func TestFinishEndsAfterWhatWasSent(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	push := map[string]string{"t": "push", "data": strings.Repeat("a", 4_000)}
	for range cap(n.client.incoming) {
		check(t, n.server.Send(push))
	}
	n.server.Finish()
	waitQueued(t, n.client, cap(n.client.incoming))
	recv(t, n.client.Done())
	recv(t, n.server.Done())
	for range cap(n.client.incoming) {
		_, err := n.client.Read(t.Context())
		check(t, err)
	}
	_, err := n.client.Read(t.Context())
	eq(t, err, io.EOF)
}

// Finish ends the connection within A9.4's 1 second also when the peer's
// close never arrives: here the peer's ICE stops without a word, as Q1's
// close never reached P1 in CI run 46086770739. What was sent last is then
// never acknowledged either: the acknowledgement of a lone small frame waits
// 200 ms, and a peer that tears down at once never sends it.
func TestFinishEndsWithoutThePeersClose(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	check(t, n.client.pc.SCTP().Transport().ICETransport().Stop())
	check(t, n.server.Send(proto.RVFrame{Type: "last"}))
	n.server.Finish()
	select {
	case <-n.server.Done():
	case <-time.After(time.Second):
		t.Fatal("the finished connection is still open after 1 second")
	}
}

// A finished connection stays open while the peer acknowledges more of what
// was sent within every finishWait, and ends finishWait after the last
// acknowledgement, but never later than 900 ms (strictly within A9.4's 1 s)
// even if the peer keeps slow-acking.
func TestFinishWaitsWhileThePeerAcknowledges(t *testing.T) {
	// Of 10 bytes sent the peer acknowledges one every 250 ms, acks times.
	const every = 250 * time.Millisecond
	cases := []struct {
		acks int
		want time.Duration
	}{
		{0, finishWait},
		{1, every + finishWait},
		{3, 900 * time.Millisecond},
		{10, 900 * time.Millisecond},
	}
	for _, tc := range cases {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			c := &Connection{ctx: ctx, close: func(string) error { cancel(); return nil }}
			start := time.Now()
			go c.endIdle(func() uint64 { return uint64(10 - min(tc.acks, int(time.Since(start)/every))) })
			recv(t, c.Done())
			eq(t, time.Since(start), tc.want)
		})
	}
}

// Send waits while more than limit bytes are queued on ctl, resumes once the
// buffer drops to limit, and returns io.ErrClosedPipe if the connection ends
// while waiting.
func TestSendWaitsWhenCtlBufferExceedsLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var queued atomic.Uint64
		c := &Connection{ctx: ctx, buffered: queued.Load, limit: 10, low: make(chan struct{}, 1)}

		// At the exact limit waitRoom proceeds without waiting.
		queued.Store(10)
		check(t, c.waitRoom())

		// Over the limit waitRoom blocks until queued falls to limit.
		queued.Store(11)
		done := make(chan error, 1)
		go func() { done <- c.waitRoom() }()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("waitRoom returned early: %v", err)
		default:
		}

		// A low signal while still over the limit is re-checked and keeps waiting.
		c.signalLow()
		synctest.Wait()
		select {
		case err := <-done:
			t.Fatalf("waitRoom returned while still over limit: %v", err)
		default:
		}

		// Dropping to limit and signalling unblocks waitRoom.
		queued.Store(10)
		c.signalLow()
		check(t, <-done)

		// A second signal while one is pending does not block.
		c.signalLow()
		c.signalLow()
		<-c.low

		// Closing the connection while waiting returns io.ErrClosedPipe.
		queued.Store(11)
		go func() { done <- c.waitRoom() }()
		synctest.Wait()
		cancel()
		eq(t, <-done, io.ErrClosedPipe)
	})

	// Through Send on a real connection: returns io.ErrClosedPipe when closed while over limit.
	f := newPair(t)
	n := f.open(t, 0)
	var queued atomic.Uint64
	queued.Store(ctlBufferLimit + 1)
	n.server.buffered = queued.Load
	done := make(chan error, 1)
	go func() { done <- n.server.Send(proto.RVFrame{Type: "push"}) }()
	check(t, n.server.Close())
	eq(t, <-done, io.ErrClosedPipe)
}

func waitQueued(t *testing.T, c *Connection, want int) {
	t.Helper()
	poll(t, 4*time.Second, fmt.Sprintf("%d queued frames", want), func() string {
		if n := len(c.incoming); n != want {
			return fmt.Sprintf("%d queued", n)
		}
		return ""
	})
}

func readReplies(ctx context.Context, c *Connection) func() {
	rctx, stop := context.WithCancel(ctx)
	done := make(chan struct{}) // single reader: returned stop function
	go func() {
		defer close(done)
		for {
			if _, err := c.Read(rctx); err != nil {
				return
			}
		}
	}()
	return func() {
		stop()
		<-done
	}
}
func TestBackoffSequenceAndWake(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		delay := time.Second
		for _, seconds := range []int{1, 2, 4, 8, 16, 32, 60, 60} {
			start := time.Now()
			delay = backoff(t.Context(), nil, delay)
			eq(t, time.Since(start), time.Duration(seconds)*time.Second)
		}
		wake := make(chan struct{}, 1)
		wake <- struct{}{}
		start := time.Now()
		eq(t, backoff(t.Context(), wake, delay), time.Second)
		eq(t, time.Since(start), time.Duration(0))
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		eq(t, backoff(ctx, nil, delay), time.Duration(0))
	})
}
func TestNoRouteFailsBeforeOpeningSession(t *testing.T) {
	f := newPair(t)
	f.a.paths = func(string) []Route { return nil }
	eq(t, f.a.attempt(t.Context(), f.b.key.ID(), func(*Connection) { t.Error("called session with no route") }), time.Duration(0))
}

// rawOffer negotiates with f.b, signed as f.a, from a pion connection of the
// test that opens a data channel labelled ctl for each init. It returns the
// test's channels and f.b's side of the connection.
func (f *pair) rawOffer(t *testing.T, inits ...*webrtc.DataChannelInit) ([]*webrtc.DataChannel, *Connection) {
	t.Helper()
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(loopbackEngine())).NewPeerConnection(webrtc.Configuration{})
	check(t, err)
	t.Cleanup(func() { pc.Close() })
	var chans []*webrtc.DataChannel
	for _, init := range inits {
		dc, err := pc.CreateDataChannel("ctl", init)
		check(t, err)
		chans = append(chans, dc)
	}
	k := link{f.a.key.ID(), randomID()}
	to := link{f.b.key.ID(), k.conn}
	pc.OnICECandidate(func(i *webrtc.ICECandidate) {
		if i != nil {
			f.b.Receive(t.Context(), Route{}, frame(f.a.sign(proto.ICECandidate{SignalHeader: f.a.header(to, "ice"), Candidate: i.ToJSON().Candidate, MID: *i.ToJSON().SDPMid})))
		}
	})
	offer, err := pc.CreateOffer(nil)
	check(t, err)
	check(t, pc.SetLocalDescription(offer))
	deliver(t, f.b, f.bMail.route(), f.a.sign(proto.Offer{SignalHeader: f.a.header(to, "offer"), SDP: offer.SDP}))
	var a proto.Answer
	check(t, proto.Decode([]byte(recv(t, f.bMail["answer"]).Payload), &a))
	check(t, pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: a.SDP}))
	_, r := hostUDP(t, f.bMail, k.conn)
	check(t, pc.AddICECandidate(webrtc.ICECandidateInit{Candidate: r.Candidate, SDPMid: &r.MID}))
	f.b.mu.Lock()
	defer f.b.mu.Unlock()
	return chans, f.b.live[k]
}

// A ctl channel that the offering side opened unordered or with partial
// reliability ends the connection; a second ctl channel is closed and the
// first goes on.
func TestRejectedCtlChannels(t *testing.T) {
	unordered := false
	limit := uint16(1)
	for _, init := range []*webrtc.DataChannelInit{
		{Ordered: &unordered},
		{MaxRetransmits: &limit},
		{MaxPacketLifeTime: &limit},
	} {
		f := newPair(t)
		_, c := f.rawOffer(t, init)
		recv(t, c.Done())
		select {
		case <-c.Ready():
			t.Fatal("a rejected ctl opened")
		default:
		}
		eq(t, len(f.opened), 0)
	}
	f := newPair(t)
	chans, c := f.rawOffer(t, nil, nil)
	closed := make(chan struct{})
	chans[1].OnClose(func() { close(closed) })
	recv(t, c.Ready())
	recv(t, closed)
	eq(t, chans[0].ReadyState(), webrtc.DataChannelStateOpen)
	eq(t, recv(t, f.opened), c)
}

// connectOnce answers the next offer of a's Connect and returns the
// connection once it is open at both ends.
func (f *pair) connectOnce(t *testing.T, opened chan *Connection) negotiation {
	t.Helper()
	offer := recv(t, f.aMail["offer"])
	o := offerLink(t, f.b.key.ID(), offer)
	deliver(t, f.b, f.bMail.route(), offer)
	answer := recv(t, f.bMail["answer"])
	deliver(t, f.a, f.aMail.route(), answer)
	e, _ := hostUDP(t, f.bMail, o.conn)
	deliver(t, f.a, f.aMail.route(), e)
	e, _ = hostUDP(t, f.aMail, o.conn)
	deliver(t, f.b, f.bMail.route(), e)
	return negotiation{recv(t, opened), recv(t, f.opened), offer, answer}
}
func TestReconnectAfterOpen(t *testing.T) {
	f := newPair(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := make(chan *Connection, 1)
	done := make(chan struct{})
	wake := make(chan struct{}, 1)
	go func() { f.a.Connect(ctx, f.b.key.ID(), wake, func(c *Connection) { opened <- c }); close(done) }()
	for range 2 {
		n := f.connectOnce(t, opened)
		n.info(t)
		check(t, n.server.Close())
		recv(t, n.client.Done())
		wake <- struct{}{}
	}
	cancel()
	recv(t, done)
}

// A connection that closes before it was open for 60 seconds keeps the
// back-off it had: after a failed attempt (1 s, then 2 s) and a short
// connection, the next offer waits 2 seconds, not 1.
func TestBackoffKeptAfterShortConnection(t *testing.T) {
	f := newPair(t)
	var failed atomic.Bool
	mailRoute := f.aMail.route()
	f.a.paths = func(string) []Route {
		return []Route{{Send: func(ctx context.Context, to string, env proto.Envelope) error {
			if strings.Contains(env.Payload, `"t":"offer"`) && !failed.Swap(true) {
				return errors.New("first offer lost")
			}
			return mailRoute.Send(ctx, to, env)
		}}}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	opened := make(chan *Connection, 1)
	done := make(chan struct{})
	go func() { f.a.Connect(ctx, f.b.key.ID(), nil, func(c *Connection) { opened <- c }); close(done) }()
	n := f.connectOnce(t, opened)
	check(t, n.server.Close())
	recv(t, n.client.Done())
	closed := time.Now()
	select {
	case <-f.aMail["offer"]:
		if time.Since(closed) < 1500*time.Millisecond {
			t.Fatalf("offered again after %v", time.Since(closed))
		}
	case <-time.After(5 * time.Second):
		t.Fatal(timedOut(5*time.Second, "a new offer", nil))
	}
	cancel()
	recv(t, done)
}

func TestBackoffAfterAnAttempt(t *testing.T) {
	eq(t, after(8*time.Second, 0), 8*time.Second)
	eq(t, after(8*time.Second, time.Minute-time.Nanosecond), 8*time.Second)
	eq(t, after(8*time.Second, time.Minute), time.Second)
}

func TestPathClassification(t *testing.T) {
	host, prflx, srflx, relay := webrtc.ICECandidateTypeHost, webrtc.ICECandidateTypePrflx, webrtc.ICECandidateTypeSrflx, webrtc.ICECandidateTypeRelay
	for _, tc := range []struct {
		local, remote webrtc.ICECandidateType
		want          string
	}{{relay, host, "relay"}, {host, relay, "relay"}, {relay, relay, "relay"}, {host, prflx, "direct"}, {srflx, host, "direct"}} {
		eq(t, classify(tc.local, tc.remote), tc.want)
	}
	c := &Connection{pathChanged: make(chan struct{}, 1)}
	c.reclassify()
	c.reclassify()
	eq(t, len(c.PathChanged()), 1)
}

// Each remote candidate applied after ctl opened signals PathChanged.
func TestPathChangedOnCandidate(t *testing.T) {
	f := newPair(t)
	n := f.open(t, 0)
	recv(t, n.client.PathChanged())
	k := offerLink(t, f.b.key.ID(), n.offer)
	for {
		env := recv(t, f.bMail["ice"])
		var c proto.ICECandidate
		check(t, proto.Decode([]byte(env.Payload), &c))
		if c.Conn == k.conn && strings.Contains(c.Candidate, " tcp ") {
			deliver(t, f.a, f.aMail.route(), env)
			break
		}
	}
	recv(t, n.client.PathChanged())
	eq(t, n.client.Path(), "direct")
}

func TestListenFailures(t *testing.T) {
	_, err := Listen(-1, 0, "test")
	eq(t, err == nil, false)
	_, err = listen(0, "127.0.0.1:-1", "test", loopbackEngine(), ice.UDPMuxFromPortWithLoopback(), ice.UDPMuxFromPortWithIPFilter(loopback))
	eq(t, err == nil, false)
}

// Production Listen gathers loopback candidates so a browser-like offerer
// whose .local candidates do not resolve can open ctl over 127.0.0.1 when
// LAN traffic is filtered.
func TestListenLoopback(t *testing.T) {
	loSocks := sockets(t)
	prodSocks, err := Listen(0, 0, "test")
	check(t, err)
	t.Cleanup(func() { prodSocks.Close() })
	a, b := testKey(t), testKey(t)
	aMail, bMail := mail(), mail()
	opened := make(chan *Connection, 1)
	dbA, err := store.Open(":memory:")
	check(t, err)
	t.Cleanup(func() { dbA.Close() })
	dbB, err := store.Open(":memory:")
	check(t, err)
	t.Cleanup(func() { dbB.Close() })
	allowAll := func(string) bool { return true }
	pa := New(a, loSocks, dbA, allowAll, func(string) []Route { return []Route{aMail.route()} }, nil, nil)
	pb := New(b, prodSocks, dbB, allowAll, func(string) []Route { return []Route{bMail.route()} }, func(c *Connection) { opened <- c }, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	c, err := pa.Offer(ctx, b.ID())
	check(t, err)
	t.Cleanup(func() { c.Close() })
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case env := <-aMail["offer"]:
				_ = pb.Receive(ctx, bMail.route(), frame(env))
			case <-aMail["ice"]:
				// Omit offerer candidates (like an unresolved browser .local mDNS candidate).
			case env := <-bMail["answer"]:
				_ = pa.Receive(ctx, aMail.route(), frame(env))
			case env := <-bMail["ice"]:
				var cand proto.ICECandidate
				check(t, proto.Decode([]byte(env.Payload), &cand))
				if strings.Contains(cand.Candidate, " 127.0.0.1 ") {
					_ = pa.Receive(ctx, aMail.route(), frame(env))
				}
			}
		}
	}()
	select {
	case <-c.Ready():
	case <-ctx.Done():
		t.Fatal("ctl did not open over loopback")
	}
	s := <-opened
	t.Cleanup(func() { s.Close() })
}

// Ending the caller's context while the offer is being sent ends the attempt.
func TestOfferEndsWithItsContext(t *testing.T) {
	f := newPair(t)
	sending := make(chan struct{}, 1)
	f.a.paths = func(string) []Route {
		return []Route{{Send: func(ctx context.Context, _ string, _ proto.Envelope) error {
			select {
			case sending <- struct{}{}:
			default:
			}
			<-ctx.Done()
			return ctx.Err()
		}}}
	}
	ctx, cancel := context.WithCancel(t.Context())
	go func() { <-sending; cancel() }()
	_, err := f.a.Offer(ctx, f.b.key.ID())
	eq(t, err, context.Canceled)
}

func forwardICE(ctx context.Context, ch <-chan proto.Envelope, dst *Peer, route Route) {
	for {
		select {
		case <-ctx.Done():
			return
		case env := <-ch:
			_ = dst.Receive(ctx, route, frame(env))
		}
	}
}

func openTCPPair(t *testing.T) (*Connection, *Connection) {
	t.Helper()
	f := newPair(t)
	offerEng := loopbackEngine()
	offerEng.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeTCP4})
	f.a.sockets.offer = webrtc.NewAPI(webrtc.WithSettingEngine(offerEng))
	ansEng := loopbackEngine()
	ansEng.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeTCP4})
	ansEng.SetICETCPMux(f.b.sockets.tcp)
	f.b.sockets.answer = webrtc.NewAPI(webrtc.WithSettingEngine(ansEng))
	c, err := f.a.Offer(t.Context(), f.b.key.ID())
	check(t, err)
	t.Cleanup(func() { c.Close() })
	deliver(t, f.b, f.bMail.route(), recv(t, f.aMail["offer"]))
	deliver(t, f.a, f.aMail.route(), recv(t, f.bMail["answer"]))
	go forwardICE(t.Context(), f.aMail["ice"], f.b, f.bMail.route())
	go forwardICE(t.Context(), f.bMail["ice"], f.a, f.aMail.route())
	recv(t, c.Ready())
	s := recv(t, f.opened)
	t.Cleanup(func() { s.Close() })
	return c, s
}

type dropOnCloseListener struct {
	net.Listener
	arm *atomic.Bool
}

func (l *dropOnCloseListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	dc := &dropOnCloseConn{Conn: conn, arm: l.arm, closed: make(chan struct{})}
	go dc.flushLoop()
	return dc, nil
}

// dropOnCloseConn models an async ICE-TCP writer whose queue is discarded on
// Close before the writer goroutine flushes it.
type dropOnCloseConn struct {
	net.Conn
	arm    *atomic.Bool
	mu     sync.Mutex
	queued [][]byte
	closed chan struct{}
	once   sync.Once
}

func (c *dropOnCloseConn) Write(b []byte) (int, error) {
	if !c.arm.Load() {
		return c.Conn.Write(b)
	}
	cp := append([]byte(nil), b...)
	c.mu.Lock()
	c.queued = append(c.queued, cp)
	c.mu.Unlock()
	return len(b), nil
}

func (c *dropOnCloseConn) flushLoop() {
	tick := time.NewTicker(15 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-c.closed:
			return
		case <-tick.C:
			c.mu.Lock()
			pending := c.queued
			c.queued = nil
			c.mu.Unlock()
			for _, b := range pending {
				if _, err := c.Conn.Write(b); err != nil {
					return
				}
			}
		}
	}
}

func (c *dropOnCloseConn) Close() error {
	c.once.Do(func() {
		c.mu.Lock()
		c.queued = nil
		c.mu.Unlock()
		close(c.closed)
	})
	return c.Conn.Close()
}

// Finish ends the peer's connection over ICE-TCP even when the underlying
// async writer discards queued teardown frames on Close: Finish sends an
// acknowledged ctl stream reset while the TCP socket is still open, whereas
// Close drops queued SCTP ABORT and DTLS close_notify before they flush.
func TestFinishEndsPeerWhenCloseDropsQueuedWrites(t *testing.T) {
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	var arm atomic.Bool
	tcpListen = func(network, at string) (net.Listener, error) {
		ln, err := saved(network, at)
		if err != nil {
			return nil, err
		}
		return &dropOnCloseListener{Listener: ln, arm: &arm}, nil
	}
	c, s := openTCPPair(t)
	check(t, s.Send(proto.RVFrame{Type: "ping"}))
	_, err := c.Read(t.Context())
	check(t, err)
	arm.Store(true)
	s.Finish()
	select {
	case <-c.Done():
	case <-time.After(500 * time.Millisecond):
		t.Fatal("peer connection stayed open 500 ms after Finish when Close drops queued writes")
	}
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("local connection stayed open 1 s after Finish when Close drops queued writes")
	}
}

type stallingListener struct {
	net.Listener
	stall   *atomic.Bool
	unblock chan struct{}
}

func (l *stallingListener) Accept() (net.Conn, error) {
	conn, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &stallingConn{Conn: conn, stall: l.stall, unblock: l.unblock, closed: make(chan struct{})}, nil
}

type stallingConn struct {
	net.Conn
	stall   *atomic.Bool
	unblock chan struct{}
	closed  chan struct{}
	once    sync.Once
}

func (c *stallingConn) Write(b []byte) (int, error) {
	if c.stall.Load() {
		select {
		case <-c.closed:
			return 0, net.ErrClosed
		case <-c.unblock:
		}
	}
	return c.Conn.Write(b)
}

func (c *stallingConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

// Finish returns without blocking and closes the connection within the bound
// when the peer stops reading and the underlying TCP socket stalls writes.
func TestFinishReturnsWhenPeerStopsReading(t *testing.T) {
	saved := tcpListen
	t.Cleanup(func() { tcpListen = saved })
	var stall atomic.Bool
	unblock := make(chan struct{})
	t.Cleanup(func() { close(unblock) })
	tcpListen = func(network, at string) (net.Listener, error) {
		ln, err := saved(network, at)
		if err != nil {
			return nil, err
		}
		return &stallingListener{Listener: ln, stall: &stall, unblock: unblock}, nil
	}
	_, s := openTCPPair(t)
	stall.Store(true)
	_ = s.Send(proto.RVFrame{Type: "pending"})
	returned := make(chan struct{})
	go func() {
		s.Finish()
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(time.Second):
		t.Fatal("Finish blocked when the peer stopped reading")
	}
	select {
	case <-s.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("finished connection stayed open 2 s after the peer stopped reading")
	}
}
