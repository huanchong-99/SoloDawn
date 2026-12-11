//go:build acceptance

package features

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/home"
	"github.com/huanchong-99/SoloDawn/internal/identity"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// homeReviewWorld is a minimal in-memory home fixture shared by profile and
// external-AI acceptance tests.
type homeReviewWorld struct {
	now      time.Time
	state    *home.State
	msgs     map[string]proto.MsgRow
	receipts map[string]store.Outcome
	members  map[string]string
	hosts    map[string]identity.Key
	ownerKey identity.Key
	taskID   string
	lastRes  home.Result
	seqNonce int
}

func (w *homeReviewWorld) Msg(id string) (proto.MsgRow, bool) {
	m, ok := w.msgs[id]
	return m, ok
}

func (w *homeReviewWorld) Note(string) (proto.NoteRow, bool)         { return proto.NoteRow{}, false }
func (w *homeReviewWorld) TypedNotes(string) []proto.NoteRow         { return nil }
func (w *homeReviewWorld) Thread(*string, int64, int) []proto.MsgRow { return nil }
func (w *homeReviewWorld) Pending() []proto.MsgRow                   { return nil }
func (w *homeReviewWorld) Asked(int64) []proto.MsgRow                { return nil }
func (w *homeReviewWorld) Queued() []store.Item                      { return nil }
func (w *homeReviewWorld) OtherMember(string) bool                   { return false }
func (w *homeReviewWorld) DeviceLog(string) []proto.Envelope         { return nil }

func (w *homeReviewWorld) Receipt(signer, nonce string) (store.Outcome, error) {
	out, ok := w.receipts[signer+" "+nonce]
	if !ok {
		return store.Outcome{}, sql.ErrNoRows
	}
	return out, nil
}

func (w *homeReviewWorld) PutReceipt(signer, nonce string, _ int64, result store.Outcome) error {
	w.receipts[signer+" "+nonce] = result
	return nil
}

func (w *homeReviewWorld) setup() error {
	browser, node, hostA, hostB := exampleKey("rev browser"), exampleKey("rev node"), exampleKey("rev hostA"), exampleKey("rev hostB")
	w.ownerKey = browser
	w.members = map[string]string{
		"owner":     string(exampleID("rev owner")),
		"secretary": string(exampleID("rev secretary")),
		"assignee":  string(exampleID("rev assignee")),
		"peer":      string(exampleID("rev peer")),
	}
	w.hosts = map[string]identity.Key{
		"secretary": hostA,
		"assignee":  hostA,
		"peer":      hostB,
	}
	group := string(exampleID("rev group"))
	w.state = home.NewState(group, node.ID(), browser.ID())
	log, err := homeLog([]identity.Key{browser, node, hostA, hostB})
	if err != nil {
		return err
	}
	w.state.Logs[log.User] = log
	w.state.Group = proto.GroupRow{
		RowHeader: proto.RowHeader{Type: "group", ID: group}, Home: node.ID(),
		Secretary: w.members["secretary"],
		Limits:    proto.Limits{Rounds: 10, Failures: 3},
	}
	owner := w.members["owner"]
	w.state.People[owner] = proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: owner}, Group: group, Kind: "human", User: browser.ID()},
		Role:      "owner",
	}
	for _, role := range []string{"secretary", "assignee", "peer"} {
		mid := w.members[role]
		host := w.hosts[role]
		w.state.AIs[mid] = proto.AIMemberRow{
			MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: mid}, Group: group, Kind: "ai", User: browser.ID(), Name: role},
			Host:      host.ID(), Workspace: "/work/" + role, Secretary: role == "secretary",
		}
	}
	w.taskID = string(exampleID("rev task"))
	w.state.Tasks[w.taskID] = proto.TaskRow{
		RowHeader: proto.RowHeader{Type: "task", ID: w.taskID, Seq: 5},
		Group:     group, Num: 1, Title: "Verify checks",
		Origin: "direct", State: "active",
		Assignee: w.members["assignee"], Depends: []string{},
		Stats: proto.TaskStats{Started: w.now.UnixMilli() - 1000}, Created: w.now.UnixMilli() - 1000,
	}
	w.state.Seq, w.state.Num = 5, 1
	w.msgs = map[string]proto.MsgRow{}
	w.receipts = map[string]store.Outcome{}
	return nil
}

func (w *homeReviewWorld) nextID() proto.ID {
	w.seqNonce++
	return exampleID("rev nonce " + strconv.Itoa(w.seqNonce))
}

func (w *homeReviewWorld) apply(by identity.Key, payload any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	res, err := home.Commands.Apply(w.state, w, w, by.Sign(string(raw)), w.now)
	if err != nil {
		return err
	}
	for _, r := range res.Rows {
		if m, ok := r.Value().(proto.MsgRow); ok {
			w.msgs[m.ID] = m
		}
	}
	w.state.Commit(res)
	w.lastRes = res
	return nil
}

func (w *homeReviewWorld) checkAnswer(code string) error {
	if w.lastRes.Answer.Code != code {
		return fmt.Errorf("home answered error %q (%q), want %q", w.lastRes.Answer.Code, w.lastRes.Msg, code)
	}
	return nil
}

func init() {
	stepSets["home_profile"] = func(sc *godog.ScenarioContext, _ fixtures) {
		w := &homeProfileWorld{homeReviewWorld: homeReviewWorld{now: time.UnixMilli(1763600000000)}}
		sc.Step(`^an AI has joined the profile home without profile fields$`, w.join)
		sc.Step(`^an AI has joined the profile home following defaults "([^"]*)", "([^"]*)", "([^"]*)" and "([^"]*)"$`, w.joinFollowing)
		sc.Step(`^an AI with its own profile "([^"]*)", "([^"]*)", "([^"]*)" and "([^"]*)" at the profile home$`, w.joinOwn)
		sc.Step(`^the AI profile is model "([^"]*)", effort "([^"]*)", tier "([^"]*)" and skills "([^"]*)"$`, w.check)
		sc.Step(`^the AI row (follows the defaults|has its own profile)$`, w.checkFollow)
		sc.Step(`^the profile owner sets model "([^"]*)", effort "([^"]*)", tier "([^"]*)" and skills "([^"]*)"$`, w.edit)
		sc.Step(`^the profile owner sets tier "([^"]*)"$`, w.setTier)
		sc.Step(`^the profile owner sets follow$`, w.ownerFollow)
		sc.Step(`^the AI's host sets follow with "([^"]*)", "([^"]*)", "([^"]*)" and "([^"]*)"$`, w.hostSetFollowOK)
		sc.Step(`^the AI's host setting follow with "([^"]*)", "([^"]*)", "([^"]*)" and "([^"]*)" is refused with "([^"]*)"$`, w.hostSetFollow)
		sc.Step(`^the AI's host setting tier "([^"]*)" without follow is refused with "([^"]*)"$`, w.hostSetTier)
		sc.Step(`^the AI's host setting follow and name "([^"]*)" is refused with "([^"]*)"$`, w.hostSetFollowName)
		sc.Step(`^another person setting follow is refused with "([^"]*)"$`, w.otherPersonFollow)
		sc.Step(`^a member set with follow false is refused with "([^"]*)"$`, w.followFalse)
		sc.Step(`^the AI's host is forbidden to set its tier$`, w.hostEdit)
		sc.Step(`^the profile owner cannot set tier "([^"]*)"$`, w.invalidTier)
	}
}

type homeProfileWorld struct {
	homeReviewWorld
	ai proto.ID
}

func (w *homeProfileWorld) command(op string) proto.MemberCommand {
	return proto.MemberCommand{
		HomeCommand: proto.HomeCommand{Type: "member", Nonce: w.nextID(), Timestamp: w.now.UnixMilli(), Group: proto.ID(w.state.ID)},
		Op:          op,
		ID:          w.ai,
	}
}

func (w *homeProfileWorld) join() error {
	return w.joinProfile(false, proto.ProfileSet{})
}

func (w *homeProfileWorld) joinFollowing(model, effort, tier, skills string) error {
	return w.joinProfile(true, proto.ProfileSet{Model: &model, Effort: &effort, Tier: &tier, Skills: &skills})
}

func (w *homeProfileWorld) joinOwn(model, effort, tier, skills string) error {
	return w.joinProfile(false, proto.ProfileSet{Model: &model, Effort: &effort, Tier: &tier, Skills: &skills})
}

func (w *homeProfileWorld) joinProfile(follow proto.True, profile proto.ProfileSet) error {
	if err := w.setup(); err != nil {
		return err
	}
	w.ai = exampleID("profile new AI")
	p := proto.MemberAddAI{
		MemberCommand: w.command("add_ai"), CLI: "claude", Name: "Opus", Workspace: "/work/Opus",
		Account: "personal", Approvers: []string{}, ProfileSet: profile, Follow: follow,
	}
	if err := w.apply(w.hosts["assignee"], p); err != nil {
		return err
	}
	return w.checkAnswer("")
}

func (w *homeProfileWorld) check(model, effort, tier, skills string) error {
	got := w.state.AIs[string(w.ai)].Profile
	want := proto.Profile{Model: model, Effort: effort, Tier: tier, Skills: skills}
	if got != want {
		return fmt.Errorf("profile is %+v, want %+v", got, want)
	}
	return nil
}

func (w *homeProfileWorld) checkFollow(which string) error {
	want := which == "follows the defaults"
	if got := bool(w.state.AIs[string(w.ai)].Follow); got != want {
		return fmt.Errorf("follow is %v, want %v", got, want)
	}
	return nil
}

func (w *homeProfileWorld) set(signer identity.Key, p proto.ProfileSet, code string) error {
	return w.sendSet(signer, proto.MemberSet{MemberCommand: w.command("set"), ProfileSet: p}, code)
}

func (w *homeProfileWorld) sendSet(signer identity.Key, msg proto.MemberSet, code string) error {
	if err := w.apply(signer, msg); err != nil {
		return err
	}
	return w.checkAnswer(code)
}

func (w *homeProfileWorld) edit(model, effort, tier, skills string) error {
	return w.set(w.ownerKey, proto.ProfileSet{Model: &model, Effort: &effort, Tier: &tier, Skills: &skills}, "")
}

func (w *homeProfileWorld) setTier(tier string) error {
	return w.set(w.ownerKey, proto.ProfileSet{Tier: &tier}, "")
}

func (w *homeProfileWorld) ownerFollow() error {
	return w.sendSet(w.ownerKey, proto.MemberSet{MemberCommand: w.command("set"), Follow: true}, "")
}

func (w *homeProfileWorld) hostSetFollowOK(model, effort, tier, skills string) error {
	return w.hostSetFollow(model, effort, tier, skills, "")
}

func (w *homeProfileWorld) hostSetFollow(model, effort, tier, skills, code string) error {
	msg := proto.MemberSet{
		MemberCommand: w.command("set"),
		ProfileSet:    proto.ProfileSet{Model: &model, Effort: &effort, Tier: &tier, Skills: &skills},
		Follow:        true,
	}
	return w.sendSet(w.hosts["assignee"], msg, code)
}

func (w *homeProfileWorld) hostSetTier(tier, code string) error {
	return w.set(w.hosts["assignee"], proto.ProfileSet{Tier: &tier}, code)
}

func (w *homeProfileWorld) hostSetFollowName(name, code string) error {
	return w.sendSet(w.hosts["assignee"], proto.MemberSet{MemberCommand: w.command("set"), Name: &name, Follow: true}, code)
}

func (w *homeProfileWorld) otherPersonFollow(code string) error {
	other := exampleKey("profile other person")
	log, err := homeLog([]identity.Key{other})
	if err != nil {
		return err
	}
	w.state.Logs[other.ID()] = log
	id := string(exampleID("profile other member"))
	w.state.People[id] = proto.HumanMemberRow{
		MemberRow: proto.MemberRow{RowHeader: proto.RowHeader{Type: "member", ID: id}, Group: w.state.ID, Kind: "human", User: other.ID(), Name: "other"},
		Role:      "member",
	}
	return w.sendSet(other, proto.MemberSet{MemberCommand: w.command("set"), Follow: true}, code)
}

func (w *homeProfileWorld) followFalse(code string) error {
	raw := fmt.Sprintf(`{"t":"member","n":%q,"ts":%d,"g":%q,"op":"set","id":%q,"follow":false}`,
		w.nextID(), w.now.UnixMilli(), w.state.ID, w.ai)
	if err := w.apply(w.ownerKey, json.RawMessage(raw)); err != nil {
		return err
	}
	return w.checkAnswer(code)
}

func (w *homeProfileWorld) hostEdit() error {
	return w.set(w.hosts["assignee"], proto.ProfileSet{Tier: new("light")}, "forbidden")
}

func (w *homeProfileWorld) invalidTier(tier string) error {
	return w.set(w.ownerKey, proto.ProfileSet{Tier: &tier}, "bad_request")
}
