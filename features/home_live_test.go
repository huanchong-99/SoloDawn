//go:build acceptance

package features

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["home_live"] = func(sc *godog.ScenarioContext, _ fixtures) { homeLiveSteps(sc) }
}

// homeLiveWorld is a home whose group is in the store when it starts: two
// people, an AI on the laptop of each, and a correction of Nova by Alex.
type homeLiveWorld struct {
	now   time.Time
	db    *store.Store
	loop  *home.Loop
	group proto.ID
	peers map[string]*homeRunPeer // by the device as a step names it
	page  proto.LiveSteps
}

const homeLiveDevice = `(Alex's browser|Alex's laptop|Kim's browser|Kim's laptop)`

func homeLiveKey(device string) identity.Key { return exampleKey("live " + device) }

// homeLiveID is the id of a member or of the correction.
func homeLiveID(name string) proto.ID { return exampleID("live " + name) }

func homeLiveSteps(sc *godog.ScenarioContext) {
	w := &homeLiveWorld{now: time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC), group: homeLiveID("group")}
	cleanup := afterScenario(sc)
	sc.Step(`^a live home of Alex and Kim, with the AI "Nova" on Kim's laptop and the AI "Rune" on Alex's laptop$`, func() error { return w.open(cleanup) })
	sc.Step(`^`+homeLiveDevice+` watches the live work$`, func(device string) error {
		_, err := w.watch(device)
		return err
	})
	sc.Step(`^`+homeLiveDevice+` puts these steps of "([^"]*)":$`, w.putTable)
	sc.Step(`^`+homeLiveDevice+` puts step (\d+) of "([^"]*)" saying "([^"]*)"$`, func(device string, n int64, ai, words string) error {
		return w.puts(device, proto.LiveStep{N: n, AI: homeLiveID(ai), Kind: "say", Text: words})
	})
	sc.Step(`^`+homeLiveDevice+` puts a step of "([^"]*)" from (\d+) days ago saying "([^"]*)"$`, func(device, ai string, days int, words string) error {
		return w.puts(device, proto.LiveStep{N: w.now.AddDate(0, 0, -days).UnixMilli(), AI: homeLiveID(ai), Kind: "say", Text: words})
	})
	sc.Step(`^`+homeLiveDevice+` is answered that the steps are kept$`, w.kept)
	sc.Step(`^`+homeLiveDevice+` is pushed the live steps "([^"]*)"$`, w.pushed)
	sc.Step(`^`+homeLiveDevice+` is pushed the live steps "([^"]*)" and nothing after it$`, func(device, steps string) error {
		return errors.Join(w.pushed(device, steps), w.quiet(device))
	})
	sc.Step(`^`+homeLiveDevice+` leaves the live home$`, func(device string) { w.loop.Detach(w.peers[device].conn) })
	sc.Step(`^`+homeLiveDevice+` reads (\d+) steps of "([^"]*)" before (\d+)$`, func(device string, limit int, ai string, before int64) error {
		return w.read(device, proto.LiveRead{AI: homeLiveID(ai), Before: before, Limit: limit})
	})
	sc.Step(`^`+homeLiveDevice+` reads the one step (\d+) of "([^"]*)"$`, func(device string, n int64, ai string) error {
		return w.read(device, proto.LiveRead{AI: homeLiveID(ai), N: n, Limit: 1})
	})
	sc.Step(`^the page holds the live steps "([^"]*)" with more (true|false)$`, func(steps, more string) error {
		return homeLiveSame(homeLiveBrief(w.page.Steps)+" "+strconv.FormatBool(w.page.More), steps+" "+more)
	})
	sc.Step(`^the page holds that step with the text "([^"]*)"$`, func(more string) error {
		return homeLiveSame(fmt.Sprintf("%d %s %t", len(w.page.Steps), w.page.Steps[0].More, w.page.Steps[0].Has), "1 "+more+" false")
	})
	sc.Step(`^the live home holds of "([^"]*)" only the words "([^"]*)"$`, w.holds)
	sc.Step(`^the live home holds no step of any AI$`, func() error { return w.stored("SELECT count(*) FROM live", "0") })
	sc.Step(`^a stranger's browser that puts, watches or reads live work is refused with "([^"]*)"$`, w.refused)
	homeLiveWhoSteps(sc, w)
	homeLiveFixSteps(sc, w)
	sc.Step(`^daily retention runs on the live home$`, func() error {
		return w.db.Write(func(tx *store.Tx) error { return home.Retain(tx, w.now.UnixMilli()) })
	})
	sc.Step(`^Alex deletes the group of the live home$`, func() error {
		p := w.peers["Alex's browser"]
		w.loop.Cmd(p.conn, p.request("cmd").ID, homeLiveKey("Alex's browser").Sign(fmt.Sprintf(`{"t":"group","op":"delete","n":%q,"ts":%d,"g":%q}`,
			homeLiveID("delete"), w.now.UnixMilli(), w.group)))
		return p.gets(proto.Success{Re: p.re, OK: true})
	})
}

func homeLiveWhoSteps(sc *godog.ScenarioContext, w *homeLiveWorld) {
	sc.Step(`^`+homeLiveDevice+` starts to watch, the answer names "([^"]*)"$`, func(device, names string) error {
		who, err := w.watch(device)
		return errors.Join(err, homeLiveSame(homeLiveNames(who), names))
	})
	sc.Step(`^`+homeLiveDevice+` is told that "([^"]*)" watch$`, func(device, names string) error {
		frame, err := homeLiveNext[proto.Live](w.peers[device])
		return errors.Join(err, homeLiveSame(fmt.Sprintf("%s, %d steps", homeLiveNames(frame.Who), len(frame.Steps)), names+", 0 steps"))
	})
	sc.Step(`^`+homeLiveDevice+` is told nothing more about who watches$`, w.quiet)
}

func homeLiveFixSteps(sc *godog.ScenarioContext, w *homeLiveWorld) {
	const says = `^` + homeLiveDevice + ` says that `
	fixes := []proto.ID{homeLiveID("correction")}
	sc.Step(`^`+homeLiveDevice+` follows the messages, one of which corrects "Nova" at a place in its work$`, w.follow)
	sc.Step(says+`"([^"]*)" was given the correction, at step (\d+)$`, func(device, ai string, n int64) error {
		return w.puts(device, proto.LiveStep{N: n, AI: homeLiveID(ai), Kind: "msg", Msg: fixes[0]})
	})
	sc.Step(says+`the turn of "([^"]*)" with the correction was interrupted, at step (\d+)$`, func(device, ai string, n int64) error {
		return w.puts(device, proto.LiveStep{N: n, AI: homeLiveID(ai), Kind: "end", Text: "interrupted", Msgs: fixes, Edits: new(int)})
	})
	sc.Step(says+`the turn of "([^"]*)" with the correction was completed after (\d+) edits, at step (\d+)$`, func(device, ai string, edits int, n int64) error {
		return w.puts(device, proto.LiveStep{N: n, AI: homeLiveID(ai), Kind: "end", Text: "completed", Msgs: fixes, Edits: &edits})
	})
	sc.Step(`^the correction's row is pushed with "([^"]*)" at step (\d+)$`, func(status string, n int64) error {
		return w.fixed(proto.Fix{Status: status, N: n})
	})
	sc.Step(`^the correction's row is pushed with "([^"]*)" at step (\d+) and (\d+) edits$`, func(status string, n int64, edits int) error {
		return w.fixed(proto.Fix{Status: status, N: n, Edits: edits})
	})
	sc.Step(`^no AI was woken by the correction's rows$`, func() error { return w.stored("SELECT count(*) FROM inbox", "0") })
}

func (w *homeLiveWorld) open(cleanup func(func())) error {
	db, err := store.Open(":memory:")
	if err != nil {
		return err
	}
	cleanup(func() { db.Close() })
	w.db = db
	if err := db.Write(w.seed); err != nil {
		return err
	}
	alex := []identity.Key{homeLiveKey("Alex's browser"), homeLiveKey("node"), homeLiveKey("Alex's laptop")}
	w.loop, err = home.StartLoop(home.LoopConfig{
		Store: db, Home: alex[1].ID(), Owner: alex[0].ID(),
		Logs: func(user string) *identity.Log {
			log, _ := homeLog(alex)
			if log == nil || log.User != user {
				return nil
			}
			return log
		},
		Tables: home.NodeTables(),
		Now:    func() time.Time { return w.now },
	})
	if err != nil {
		return err
	}
	cleanup(w.loop.Close)
	w.peers = map[string]*homeRunPeer{}
	for _, device := range []string{"Alex's browser", "Alex's laptop", "Kim's browser", "Kim's laptop", "a stranger's browser"} {
		p := &homeRunPeer{frames: make(chan any, 64)}
		p.conn = w.loop.Attach(homeLiveKey(device).ID(), p)
		w.peers[device] = p
	}
	return nil
}

// seed writes the rows of the group. Kim's devices are known by their rows,
// as those of a member whose log the node does not hold itself.
func (w *homeLiveWorld) seed(tx *store.Tx) error {
	g := string(w.group)
	header := func(r, id string) proto.RowHeader {
		seq, _ := tx.NextSeq(g)
		return proto.RowHeader{Type: r, ID: id, Seq: seq}
	}
	put := func(name, kind, user string) proto.MemberRow {
		return proto.MemberRow{RowHeader: header("member", string(homeLiveID(name))), Group: g, Kind: kind, User: user, Name: name}
	}
	alex, kim := homeLiveKey("Alex's browser"), homeLiveKey("Kim's browser")
	correction := proto.MsgRow{RowHeader: header("msg", string(homeLiveID("correction"))), Group: g, By: string(homeLiveID("Alex")), Kind: "text",
		Timestamp: w.now.UnixMilli(), Text: "Take the days into account.", Mentions: []string{string(homeLiveID("Nova"))},
		Body: json.RawMessage(`{"at":{"n":1,"quote":"Split the total evenly."}}`)}
	correction.Pos = correction.Seq
	err := errors.Join(
		store.Put(tx, g, 0, proto.GroupRow{RowHeader: header("group", g), Name: "Website", Home: homeLiveKey("node").ID()}),
		store.Put(tx, g, 0, proto.HumanMemberRow{MemberRow: put("Alex", "human", alex.ID()), Role: "owner"}),
		store.Put(tx, g, 0, proto.HumanMemberRow{MemberRow: put("Kim", "human", kim.ID()), Role: "member"}),
		store.Put(tx, g, 0, proto.AIMemberRow{MemberRow: put("Nova", "ai", kim.ID()), Host: homeLiveKey("Kim's laptop").ID()}),
		store.Put(tx, g, 0, proto.AIMemberRow{MemberRow: put("Rune", "ai", alex.ID()), Host: homeLiveKey("Alex's laptop").ID()}),
		store.Put(tx, g, w.now.UnixMilli(), correction),
	)
	for i, device := range []identity.Key{kim, homeLiveKey("Kim's laptop")} {
		env, failed := logEntry(kim, kim, i+1, "add", device)
		row := proto.DeviceRow{RowHeader: header("device", fmt.Sprint(kim.ID(), ":", i+1)), Env: env}
		err = errors.Join(err, failed, json.Unmarshal([]byte(env.Payload), &row.DeviceChange), store.Put(tx, g, 0, row))
	}
	return err
}

func (p *homeRunPeer) request(t string) proto.Request {
	p.re++
	return proto.Request{Type: t, ID: p.re}
}

func (p *homeRunPeer) gets(want any) error {
	raw, err := json.Marshal(want)
	if err != nil {
		return err
	}
	got, err := p.next()
	return errors.Join(err, homeLiveSame(got, string(raw)))
}

// homeLiveNext reads the next frame of a connection, which has to be a T.
func homeLiveNext[T any](p *homeRunPeer) (frame T, err error) {
	got, err := p.next()
	if err != nil {
		return frame, err
	}
	if err := proto.Decode([]byte(got), &frame); err != nil {
		return frame, fmt.Errorf("%s is no %T: %w", got, frame, err)
	}
	return frame, nil
}

func homeLiveSame(got, want string) error {
	if got != want {
		return fmt.Errorf("got %q; want %q", got, want)
	}
	return nil
}

// homeLiveBrief names steps by n and kind, with a + for one that has more.
func homeLiveBrief(steps []proto.LiveStep) string {
	var names []string
	for _, s := range steps {
		name := fmt.Sprint(s.N, " ", s.Kind)
		if s.Has && s.More == "" {
			name += "+"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

// homeLiveNames names people by their user ids, Alex first.
func homeLiveNames(who []string) string {
	var names []string
	for _, name := range []string{"Alex", "Kim"} {
		for _, user := range who {
			if user == homeLiveKey(name+"'s browser").ID() {
				names = append(names, name)
			}
		}
	}
	return strings.Join(names, ", ") + strings.Repeat("?", len(who)-len(names))
}

func (w *homeLiveWorld) put(device string, steps ...proto.LiveStep) {
	p := w.peers[device]
	w.loop.LivePut(p.conn, proto.LivePut{Request: p.request("live.put"), Group: w.group, Steps: steps})
}

func (w *homeLiveWorld) kept(device string) error {
	return w.peers[device].gets(proto.Success{Re: w.peers[device].re, OK: true})
}

func (w *homeLiveWorld) puts(device string, step proto.LiveStep) error {
	w.put(device, step)
	return w.kept(device)
}

func (w *homeLiveWorld) putTable(device, ai string, table *godog.Table) error {
	var steps []proto.LiveStep
	for _, row := range table.Rows[1:] {
		n, err := strconv.ParseInt(row.Cells[0].Value, 10, 64)
		if err != nil {
			return err
		}
		steps = append(steps, proto.LiveStep{N: n, AI: homeLiveID(ai), Kind: row.Cells[1].Value, Text: row.Cells[2].Value, More: row.Cells[3].Value})
	}
	w.put(device, steps...)
	return nil
}

func (w *homeLiveWorld) watch(device string) ([]string, error) {
	p := w.peers[device]
	w.loop.LiveWatch(p.conn, proto.LiveWatch{Request: p.request("live.watch"), Group: w.group, On: true})
	answer, err := homeLiveNext[proto.LiveWatching](p)
	return answer.Who, errors.Join(err, homeLiveSame(fmt.Sprint(answer.Re, answer.OK), fmt.Sprint(p.re, true)))
}

func (w *homeLiveWorld) pushed(device, steps string) error {
	frame, err := homeLiveNext[proto.Live](w.peers[device])
	return errors.Join(err, homeLiveSame(frame.Type+" "+homeLiveBrief(frame.Steps), "live "+steps))
}

func (w *homeLiveWorld) read(device string, req proto.LiveRead) (err error) {
	p := w.peers[device]
	req.Request, req.Group = p.request("live.read"), w.group
	w.loop.LiveRead(p.conn, req)
	w.page, err = homeLiveNext[proto.LiveSteps](p)
	return errors.Join(err, homeLiveSame(fmt.Sprint(w.page.Type, w.page.Re, w.page.OK), fmt.Sprint("live.steps", p.re, true)))
}

// quiet checks that a connection was sent nothing: the answer to a request
// that it sends now is its next frame.
func (w *homeLiveWorld) quiet(device string) error {
	return w.read(device, proto.LiveRead{AI: homeLiveID("Rune"), Limit: 1})
}

func (w *homeLiveWorld) holds(ai, words string) error {
	if err := w.read("Kim's browser", proto.LiveRead{AI: homeLiveID(ai), Limit: 100}); err != nil {
		return err
	}
	var held []string
	for _, step := range w.page.Steps {
		held = append(held, step.Text)
	}
	return homeLiveSame(strings.Join(held, ", "), words)
}

func (w *homeLiveWorld) stored(query, want string) error {
	var got string
	err := w.db.Write(func(tx *store.Tx) error { return tx.QueryRow(query).Scan(&got) })
	return errors.Join(err, homeLiveSame(got, want))
}

func (w *homeLiveWorld) refused(code string) error {
	p := w.peers["a stranger's browser"]
	w.put("a stranger's browser", proto.LiveStep{N: 9, AI: homeLiveID("Nova"), Kind: "say", Text: "a stranger's words"})
	w.loop.LiveWatch(p.conn, proto.LiveWatch{Request: p.request("live.watch"), Group: w.group, On: true})
	w.loop.LiveRead(p.conn, proto.LiveRead{Request: p.request("live.read"), Group: w.group, AI: homeLiveID("Nova"), Limit: 1})
	for re := p.re - 2; re <= p.re; re++ {
		answer, err := homeLiveNext[proto.ErrorResponse](p)
		if err := errors.Join(err, homeLiveSame(fmt.Sprint(answer.Re, " ", answer.Err.Code), fmt.Sprint(re, " ", code))); err != nil {
			return err
		}
	}
	return nil
}

// follow syncs the messages of the group to a connection, which is pushed
// every changed row from then on.
func (w *homeLiveWorld) follow(device string) error {
	p := w.peers[device]
	w.loop.Sync(p.conn, proto.Sync{Request: p.request("sync"), Group: string(w.group)})
	for {
		got, err := p.next()
		if err != nil || strings.HasPrefix(got, `{"t":"synced"`) {
			return err
		}
	}
}

func (w *homeLiveWorld) fixed(want proto.Fix) error {
	frame, err := homeLiveNext[proto.Rows](w.peers["Alex's browser"])
	if err != nil {
		return err
	}
	var row proto.MsgRow
	if err := json.Unmarshal(frame.Rows[0], &row); err != nil {
		return err
	}
	if len(frame.Rows) != 1 || row.ID != string(homeLiveID("correction")) || row.Fix == nil || *row.Fix != want {
		return fmt.Errorf("got %s; want the correction with %+v", frame.Rows, want)
	}
	return nil
}
