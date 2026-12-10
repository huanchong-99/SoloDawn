//go:build acceptance

package features

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/node/nodetest"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() {
	stepSets["group_delete"] = groupDeleteSteps
}

// groupDeleteWorld is the cast of s2_cast_test.go with the group P deletes:
// P is its owner and its home is P1, Q is a member or an admin, R is in
// another group only, and P-work is the AI of P2 that works in a folder; Q-team is the AI of Q1.
type groupDeleteWorld struct {
	f       fixtures
	cleanup func(func())
	c       *s2Cast
	groups  map[string]proto.ID
	members map[string]proto.ID // Q's member row, by group name
	r       *s2Person
	ai      proto.AIMemberRow
	node    *s2Node   // the computer of the AI: P2, or Q1 for the AI of another person
	owner   *s2Person // the person of that computer
	folder  string
	before  map[string]string
	answer  json.RawMessage
}

func groupDeleteSteps(sc *godog.ScenarioContext, f fixtures) {
	w := &groupDeleteWorld{f: f, cleanup: afterScenario(sc), groups: map[string]proto.ID{}, members: map[string]proto.ID{}}
	sc.Step(`^P has the group "([^"]+)" on P1 with Q as (a member|an admin)$`, w.groupWithQ)
	sc.Step(`^P has the group "([^"]+)" on P1 with Q and R as members$`, w.groupWithQAndR)
	sc.Step(`^P has the group "([^"]+)" on P1$`, w.groupAlone)
	sc.Step(`^(P-work on P2|Q-team on Q1) is in "([^"]+)" with a folder that holds files$`, w.aiWithFolder)
	sc.Step(`^P-work is working on a turn that does not end$`, w.aiWorks)
	sc.Step(`^P-work cannot join "([^"]+)" with that folder: it is refused with "([^"]+)"$`, w.joinRefused)
	sc.Step(`^P-work joins "([^"]+)" with that folder$`, w.joinAccepted)
	sc.Step(`^P deletes the group "([^"]+)"$`, w.ownerDeletes)
	sc.Step(`^Q deletes the group "([^"]+)"$`, w.qDeletes)
	sc.Step(`^the delete is answered "([^"]+)"$`, w.answerIs)
	sc.Step(`^the group "([^"]+)" still answers a sync of P and of Q$`, w.stillAnswers)
	sc.Step(`^the group "([^"]+)" is gone from the lists of P and Q$`, w.goneFromLists)
	sc.Step(`^(P2|Q1) holds no home of "([^"]+)" and has no open AI$`, w.computerClean)
	sc.Step(`^the folder holds exactly the files and times it held before the deletion$`, w.folderUnchanged)
	sc.Step(`^(P2|Q1) is stopped$`, w.computerStops)
	sc.Step(`^(P2|Q1) is started again$`, w.computerStarts)
	sc.Step(`^Q's browser connects to P1 again$`, w.qReconnects)
	sc.Step(`^its welcome lists no group and names "([^"]+)" as deleted$`, w.welcomeNamesDeleted)
	sc.Step(`^Q, who was in "([^"]+)", is answered "([^"]+)" to a sync and a command for it$`, w.qAsks)
	sc.Step(`^R, who never was, is answered "([^"]+)" to a sync for it$`, w.rSyncs)
	sc.Step(`^R, who never was, is answered "([^"]+)" to a command for it$`, w.rCommands)
}

func (w *groupDeleteWorld) header(typ string, gid proto.ID) proto.HomeCommand {
	return proto.HomeCommand{Type: typ, Nonce: w.c.NextID(), Timestamp: time.Now().UnixMilli(), Group: gid}
}

// start makes the cast on the first step of a scenario.
func (w *groupDeleteWorld) start() error {
	if w.c != nil {
		return nil
	}
	c, err := startS2Cast(w.f.t, w.cleanup, w.f, s2CastConfig{Timeout: 4 * time.Minute})
	w.c = c
	return err
}

func (w *groupDeleteWorld) gid(name string) (proto.ID, error) {
	if g, ok := w.groups[name]; ok {
		return g, nil
	}
	return "", fmt.Errorf("no group %q in this scenario", name)
}

func (w *groupDeleteWorld) groupAlone(name string) error {
	if err := w.start(); err != nil {
		return err
	}
	gid, err := w.c.CreateGroup(w.c.P, w.c.P1, name)
	w.groups[name] = gid
	return err
}

// invite makes an invitation of the group on P1 and lets who join with it.
func (w *groupDeleteWorld) invite(who *s2Person, name string) (proto.ID, error) {
	c := w.c
	gid, err := w.gid(name)
	if err != nil {
		return "", err
	}
	res, err := c.SendCmd(c.P, c.P.Conns[c.P1.ID()].conn, w.header("invite", gid))
	if err != nil {
		return "", err
	}
	link, err := parseS2JoinLink(res.Link, res.Expires)
	if err != nil {
		return "", err
	}
	_, member, err := c.JoinGroup(who, link, who.Name)
	return member, err
}

func (w *groupDeleteWorld) groupWithQ(name, role string) error {
	if err := w.groupAlone(name); err != nil {
		return err
	}
	member, err := w.invite(w.c.Q, name)
	if err != nil {
		return err
	}
	w.members[name] = member
	if role == "a member" {
		return nil
	}
	admin := "admin"
	_, err = w.c.SendCmd(w.c.P, w.c.P.Conns[w.c.P1.ID()].conn, proto.MemberSet{
		MemberCommand: proto.MemberCommand{HomeCommand: w.header("member", w.groups[name]), Op: "set", ID: member},
		Role:          &admin,
	})
	return err
}

func (w *groupDeleteWorld) groupWithQAndR(name string) error {
	if err := w.groupAlone(name); err != nil {
		return err
	}
	if _, err := w.invite(w.c.Q, name); err != nil {
		return err
	}
	return w.joinR(name)
}

// joinR lets R, a person whose browser has never met P1, join the group.
func (w *groupDeleteWorld) joinR(name string) error {
	c := w.c
	r := newS2Person("R")
	b, err := newPeerBrowser(c.Ctx, c.addUndo, r.Key, c.RVURL, nil)
	if err != nil {
		return err
	}
	r.Browser, r.Browsers = b, []*peerBrowser{b}
	r.Entries = []proto.Envelope{nodetest.SignDeviceAdd(r.Key, r.ID(), 1, "browser", "R-browser-1", r.ID(), time.Now().UnixMilli())}
	w.r = r
	_, err = w.invite(r, name)
	return err
}

func (w *groupDeleteWorld) aiWithFolder(who, name string) error {
	c := w.c
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	cli, ai := s2PWorkCLI, s2PWorkName
	w.node, w.owner = c.P2, c.P
	if who == "Q-team on Q1" {
		cli, ai, w.node, w.owner = s2QTeamCLI, s2QTeamName, c.Q1, c.Q
	}
	if w.ai, err = c.JoinAI(w.owner, w.node, c.P1, gid, cli, ai, false); err != nil {
		return err
	}
	if w.folder, err = c.Workspace(w.node, gid, ai); err != nil {
		return err
	}
	for path, text := range map[string]string{"notes.txt": "keep me\n", "src/design.md": "# design\n"} {
		full := filepath.Join(w.folder, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			return err
		}
	}
	return nil
}

// groupDeleteHoldScript is a Claude session whose first turn starts and never ends.
func groupDeleteHoldScript() string {
	return `{"steps":[` + strings.Join(m5ClaudeTurnStart(0), ",") + `,{"dir":"eof"}]}`
}

func (w *groupDeleteWorld) aiWorks() error {
	c := w.c
	if err := c.WriteScript(c.P2, s2PWorkCLI, groupDeleteHoldScript()); err != nil {
		return err
	}
	gid := w.groups["Delta"]
	if err := postS2Mention(c, c.P, c.P1, gid, w.ai.ID, "start and keep working"); err != nil {
		return err
	}
	sawWorking := false
	err := c.readGroupRowsUntil(c.P.Conns[c.P1.ID()], gid, func(raw json.RawMessage) (bool, error) {
		var ai proto.AIMemberRow
		if proto.Decode(raw, &ai) != nil || ai.ID != w.ai.ID {
			return false, nil
		}
		sawWorking = ai.State == "working"
		return sawWorking, nil
	})
	if err != nil {
		return err
	}
	info, err := requestHostInfo(c.Ctx, c.P.Conns[c.P2.ID()].conn)
	if err != nil {
		return err
	}
	if info.Open < 1 {
		return fmt.Errorf("P2 shows %d open AIs while P-work works", info.Open)
	}
	return nil
}

func (w *groupDeleteWorld) joinFolder(name string) (raw json.RawMessage, err error) {
	c := w.c
	gid, err := w.gid(name)
	if err != nil {
		return nil, err
	}
	return sendSignedCmdRaw(c.Ctx, c.P.Conns[c.P2.ID()].conn, c.P.Key, proto.HostJoin{
		HostCommand: proto.HostCommand{Type: "host.join", Nonce: c.NextID(), Timestamp: time.Now().UnixMilli(), To: c.P2.ID()},
		Group:       gid, Home: c.P1.ID(), Agent: s2PWorkCLI, Name: s2PWorkName, Workspace: w.folder,
	})
}

func (w *groupDeleteWorld) joinRefused(name, code string) error {
	raw, err := w.joinFolder(name)
	if err != nil {
		return err
	}
	return checkWireError(raw, code)
}

func (w *groupDeleteWorld) joinAccepted(name string) error {
	raw, err := w.joinFolder(name)
	if err != nil {
		return err
	}
	if err := proto.Decode(raw, new(proto.Success)); err != nil {
		return fmt.Errorf("the join of %q was answered %s: %w", name, raw, err)
	}
	c := w.c
	_, err = c.waitAIMember(c.P.Conns[c.P1.ID()], w.groups[name], c.P2.ID(), s2PWorkCLI, s2PWorkName)
	return err
}

// delete sends group delete as who over its connection to P1.
func (w *groupDeleteWorld) delete(who *s2Person, name string) error {
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	w.answer, err = sendSignedCmdRaw(w.c.Ctx, who.Conns[w.c.P1.ID()].conn, who.Key, proto.GroupCommand{HomeCommand: w.header("group", gid), Op: "delete"})
	return err
}

func (w *groupDeleteWorld) ownerDeletes(name string) error {
	if w.folder != "" && w.before == nil {
		var err error
		if w.before, err = folderSnapshot(w.folder); err != nil {
			return err
		}
	}
	if err := w.delete(w.c.P, name); err != nil {
		return err
	}
	return proto.Decode(w.answer, new(proto.Success))
}

func (w *groupDeleteWorld) qDeletes(name string) error { return w.delete(w.c.Q, name) }

func (w *groupDeleteWorld) answerIs(code string) error { return checkWireError(w.answer, code) }

func (w *groupDeleteWorld) stillAnswers(name string) error {
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	for _, p := range []*s2Person{w.c.P, w.c.Q} {
		if err := syncS2Group(w.c.Ctx, p.Conns[w.c.P1.ID()].conn, gid); err != nil {
			return fmt.Errorf("sync of %s: %w", p.Name, err)
		}
	}
	return nil
}

// goneFromLists reads the groups push to P and to Q: the whole list without the group, and the group named in deleted.
func (w *groupDeleteWorld) goneFromLists(name string) error {
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	for _, p := range []*s2Person{w.c.P, w.c.Q} {
		for {
			raw, err := p.Conns[w.c.P1.ID()].nextPush(w.c.Ctx)
			if err != nil {
				return fmt.Errorf("%s: %w", p.Name, err)
			}
			var g proto.Groups
			if proto.Decode(raw, &g) != nil || g.Type != "groups" || !slices.Contains(g.Deleted, string(gid)) {
				continue
			}
			if slices.ContainsFunc(g.Groups, func(s proto.GroupSummary) bool { return s.Group == string(gid) }) {
				return fmt.Errorf("%s still lists %q: %s", p.Name, name, raw)
			}
			break
		}
	}
	return nil
}

// computerClean waits until the computer of the AI has forgotten the home of the group and stopped
// its AIs. It learns of the deletion by a push or, when it was away, by its next welcome.
func (w *groupDeleteWorld) computerClean(_, name string) error {
	c := w.c
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	return waitUntilCtx(c.Ctx, 100*time.Millisecond, "the computer of the AI to forget the group and stop its AIs", func() error {
		info, err := requestHostInfo(c.Ctx, w.owner.Conns[w.node.ID()].conn)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(info.Homes, func(h proto.Home) bool { return h.Group == gid }) || info.Open != 0 {
			return fmt.Errorf("%s shows homes %+v and %d open AIs", w.node.Name, info.Homes, info.Open)
		}
		return nil
	})
}

func (w *groupDeleteWorld) folderUnchanged() error {
	now, err := folderSnapshot(w.folder)
	if err != nil {
		return err
	}
	if len(w.before) == 0 {
		return errors.New("the folder held no file before the deletion")
	}
	for path, want := range w.before {
		if now[path] != want {
			return fmt.Errorf("%s was %q and is now %q", path, want, now[path])
		}
	}
	for path := range now {
		if _, ok := w.before[path]; !ok {
			return fmt.Errorf("%s was added", path)
		}
	}
	return nil
}

// folderSnapshot names every file and folder below dir with its mode, its time and, for a file, its content.
func folderSnapshot(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		sum := ""
		if info.Mode().IsRegular() {
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			h := sha256.Sum256(raw)
			sum = hex.EncodeToString(h[:])
		}
		out[rel] = fmt.Sprintf("%v %d %s", info.Mode(), info.ModTime().UnixNano(), sum)
		return nil
	})
	return out, err
}

func (w *groupDeleteWorld) computerStops(string) error {
	c := w.c
	w.node.Stop()
	return codeAwaitOffline(c.Ctx, c.RVURL, w.node.ID())
}

func (w *groupDeleteWorld) computerStarts(string) error {
	c := w.c
	if err := c.startNode(w.f.t, w.node); err != nil {
		return err
	}
	if err := w.owner.Browser.waitOnline(c.Ctx, w.node.ID()); err != nil {
		return err
	}
	return c.openOwnerCtl(w.owner, w.owner.Browser, w.node.ID())
}

// qReconnects waits until the home has closed the connection that Q's browser had, as a browser
// does before it connects again, then connects and says hello.
func (w *groupDeleteWorld) qReconnects() error {
	c := w.c
	for old := c.Q.Conns[c.P1.ID()]; ; {
		if _, err := old.nextPush(c.Ctx); err != nil {
			if c.Ctx.Err() != nil {
				return err
			}
			break
		}
	}
	// The home closes the connection right after this welcome, and peer.Connection.Request may then
	// report the end of the connection although the welcome is queued (issues.md, 2026-12-11): the
	// browser connects again, as a node does, and says hello again.
	return waitUntilCtx(c.Ctx, 50*time.Millisecond, "the welcome of P1 to a former member", func() error {
		bc, err := c.Q.Browser.openCtl(c.Ctx, c.addUndo, c.P1.ID())
		if err != nil {
			return err
		}
		welcome, err := requestBrowserHello(c.Ctx, bc.conn)
		if errors.Is(err, io.EOF) {
			return err
		}
		if err != nil {
			return abort(err)
		}
		if w.answer, err = marshalNoEscape(welcome); err != nil {
			return abort(err)
		}
		return nil
	})
}

func (w *groupDeleteWorld) welcomeNamesDeleted(name string) error {
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	var welcome proto.Welcome
	if err := proto.Decode(w.answer, &welcome); err != nil {
		return err
	}
	if len(welcome.Groups) != 0 || !slices.Equal(welcome.Deleted, []string{string(gid)}) {
		return fmt.Errorf("welcome lists %+v and names %v as deleted, want no group and [%s]", welcome.Groups, welcome.Deleted, gid)
	}
	return nil
}

func (w *groupDeleteWorld) sync(who *s2Person, gid proto.ID, code string) error {
	c := w.c
	raw, err := requestWait(c.Ctx, who.Conns[c.P1.ID()].conn, nil, func(id int64) any {
		return proto.Sync{Request: proto.Request{Type: "sync", ID: id}, Group: string(gid), Since: 0}
	})
	if err != nil {
		return err
	}
	if err := checkWireError(raw, code); err != nil {
		return fmt.Errorf("sync of %s: %w", who.Name, err)
	}
	return nil
}

func (w *groupDeleteWorld) command(who *s2Person, gid proto.ID, code string) error {
	c := w.c
	note := proto.Note{HomeCommand: w.header("note", gid), ID: c.NextID(), Text: "anyone there"}
	raw, err := sendSignedCmdRaw(c.Ctx, who.Conns[c.P1.ID()].conn, who.Key, note)
	if err != nil {
		return err
	}
	if err := checkWireError(raw, code); err != nil {
		return fmt.Errorf("note of %s: %w", who.Name, err)
	}
	return nil
}

func (w *groupDeleteWorld) qAsks(name, code string) error {
	gid, err := w.gid(name)
	if err != nil {
		return err
	}
	return errors.Join(w.sync(w.c.Q, gid, code), w.command(w.c.Q, gid, code))
}

func (w *groupDeleteWorld) rSyncs(code string) error { return w.sync(w.r, w.groups["Delta"], code) }

func (w *groupDeleteWorld) rCommands(code string) error {
	return w.command(w.r, w.groups["Delta"], code)
}
