package proto

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"reflect"
	"strings"
	"testing"
)

// command starts a home command signed by a person, or by a host for itself.
func command(kind, label string) HomeCommand {
	return HomeCommand{Type: kind, Nonce: ID(id(label)), Timestamp: ts, Group: ID(group)}
}

// The bytes of a key in an example: reproducible, and no key of anything.
func keyBytes(label string, size int) string {
	h := sha256.Sum256([]byte("SoloDawn protocol example: " + label))
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat(h[:], 3)[:size])
}

var limits = Limits{10, 20, 60, 3, 5, 4, 45, 600, 30}

func TestGroupCommandGoldens(t *testing.T) {
	// The new group's id is the command's nonce, and g names it like any group.
	create := GroupCommand{HomeCommand{Type: "group", Nonce: ID(group), Timestamp: ts - 5000, Group: ID(group)}, "create"}
	golden(t, "group-create", GroupCreate{create, "Website", "owner"})
	golden(t, "group-set", GroupSet{GroupCommand{command("group", "group set"), "set"},
		new("Website"), new(90), new(70), &limits, ID(secretary), nil, nil})
	setRepo := command("group", "group set repo")
	setRepo.Timestamp = boardTS
	golden(t, "group-set-repo", GroupSet{GroupCommand: GroupCommand{setRepo, "set"}, Repo: new("git@example.com:team/website.git")})
	// An admin sets the thinking level the secretary coordinates with (contracts/step-3/profiles.md section 10).
	golden(t, "group-set-effort", GroupSet{GroupCommand: GroupCommand{command("group", "group set effort"), "set"}, SecretaryEffort: new("high")})
	golden(t, "group-pause", GroupCommand{command("group", "group pause"), "pause"})
	golden(t, "group-resume", GroupCommand{command("group", "group resume"), "resume"})
	golden(t, "group-delete", GroupCommand{command("group", "group delete"), "delete"})
}

func member(op string) MemberCommand {
	return MemberCommand{command("member", "member "+op), op, ID(agent)}
}

func TestMemberCommandGoldens(t *testing.T) {
	scout := func(op string) MemberCommand {
		c := member(op)
		c.ID = ID(id("scout"))
		return c
	}
	golden(t, "member-add_ai", MemberAddAI{member("add_ai"), "codex", nil, "Codex", workspace, "personal", false, []string{user}, ProfileSet{}, false})
	golden(t, "member-add_ai-profile", MemberAddAI{member("add_ai"), "codex", nil, "Codex", workspace, "personal", false, []string{user}, profile(), false})
	golden(t, "member-add_ai-follow", MemberAddAI{member("add_ai"), "codex", nil, "Codex", workspace, "personal", false, []string{user}, profile(), true})
	golden(t, "member-add_ai-external", MemberAddAI{scout("add_ai"), "external", new("ZCode"), "Scout", workspace, "api_key", false, []string{user}, ProfileSet{}, false})
	// An admin adds a person who is in another group homed on this node; the new member's id is n.
	golden(t, "member-add_person", MemberAddPerson{command("member", "member add_person"), "add_person", device(signer("other browser")), "Mina"})
	golden(t, "member-status", MemberStatus[SystemCode]{MemberCommand: member("status"), State: "working", Task: ID(taskID), Path: "local",
		Usage: Usage{WindowPct: new(62.5), WindowResets: new(ts + 10000), DayCapPct: new(80.0),
			SpendToday: new(0.0), SpendCap: new(10.5), TurnsToday: new(14)}})
	// A host reports what the AI's CLI lists, with its first status on a connection.
	offered := MemberStatus[SystemCode]{MemberCommand: member("status"), State: "waiting", Path: "local", Usage: Usage{}, Offers: &offers}
	offered.Nonce = ID(id("member status offers"))
	golden(t, "member-status-offers", offered)
	golden(t, "member-set", MemberSet{MemberCommand: member("set"), Name: new("Codex 2"), Account: new("team"), Allow: &[]string{}, Approvers: &[]string{user}})
	golden(t, "member-set-role", MemberSet{
		MemberCommand: MemberCommand{command("member", "member set role"), "set", ID(id("joined member"))},
		Role:          new("admin"),
	})
	golden(t, "member-set-profile", MemberSet{MemberCommand: member("set"), ProfileSet: ProfileSet{new(""), new(""), new("light"), new("")}})
	golden(t, "member-set-follow", MemberSet{MemberCommand: MemberCommand{command("member", "member set follow"), "set", ID(agent)}, Follow: true})
	golden(t, "member-set-follow-host", MemberSet{MemberCommand: MemberCommand{command("member", "member set follow host"), "set", ID(agent)}, ProfileSet: profile(), Follow: true})
	golden(t, "member-set-tool", MemberSet{MemberCommand: scout("set"), Tool: new("")})
	golden(t, "member-remove", member("remove"))
	// A person shows their account on their own row.
	golden(t, "member-set-acct", MemberSet{
		MemberCommand: MemberCommand{command("member", "member set acct"), "set", ID(id("joined member"))},
		Acct:          &kai,
	})
}

// offers is what the example AI's CLI lists: two models, one without levels.
var offers = []ModelOffer{
	{"gpt-5.4", "GPT-5.4", []string{"low", "medium", "high"}},
	{"gpt-5.4-mini", "GPT-5.4 mini", []string{}},
}

// profile is a member's choice of model, level, tier and skills.
func profile() ProfileSet {
	return ProfileSet{new("gpt-5.4"), new("high"), new("strong"), new("Go backend, protocol design")}
}

// status is a member status that reports a fact; the home writes the fact as
// a system message, with the AI's id in ai.
func status[E any](state string, event E) MemberStatus[E] {
	s := MemberStatus[E]{MemberCommand: member("status"), State: state, Path: "local", Usage: Usage{}, Event: &event}
	s.Nonce = ID(id("member status " + state + " " + reflect.TypeFor[E]().Name()))
	return s
}

func TestHostEventGoldens(t *testing.T) {
	golden(t, "member-status-turn_interrupted", status("dormant",
		TurnInterruptedEvent{SystemCode{"turn_interrupted"}, "timeout", ID(taskID), "Turn deadline reached."}))
	golden(t, "member-status-cap_reached", status("limited", CapReachedEvent{SystemCode{"cap_reached"}, "task", ID(taskID)}))
	golden(t, "member-status-rate_limited", status("limited", RateLimitedEvent{SystemCode{"rate_limited"}, ts + 3600000}))
	golden(t, "member-status-login_invalid", status("limited", LoginInvalidEvent{SystemCode{"login_invalid"}, "Signed out of the CLI."}))
	golden(t, "member-status-session_replaced", status("working", SessionReplacedEvent{SystemCode{"session_replaced"}, ID(taskID)}))
}

// A host event is the system body of its code without ai, which the home adds:
// with ai, it is read as that body, and nothing of it is lost.
func TestAHostEventIsItsSystemBodyWithoutAI(t *testing.T) {
	for _, tc := range []struct {
		event, body any
	}{
		{TurnInterruptedEvent{SystemCode{"turn_interrupted"}, "crash", ID(taskID), "exit status 1"}, new(TurnInterruptedBody)},
		{CapReachedEvent{SystemCode{"cap_reached"}, "day", ID(taskID)}, new(CapReachedBody)},
		{RateLimitedEvent{SystemCode{"rate_limited"}, 42}, new(RateLimitedBody)},
		{LoginInvalidEvent{SystemCode{"login_invalid"}, "signed out"}, new(LoginInvalidBody)},
		{SessionReplacedEvent{SystemCode{"session_replaced"}, ID(taskID)}, new(SessionReplacedBody)},
	} {
		fact := jsonValue(t, wireJSON(t, tc.event)).(map[string]any)
		if err := Decode(wireJSON(t, fact), tc.body); err != errMissing {
			t.Errorf("%T read without ai: %v, want %v", tc.body, err, errMissing)
		}
		fact["ai"] = agent
		if err := Decode(wireJSON(t, fact), tc.body); err != nil || !reflect.DeepEqual(jsonValue(t, wireJSON(t, tc.body)), any(fact)) {
			t.Errorf("%T read %+v, %v\nwant %v", tc.body, tc.body, err, fact)
		}
	}
}

// A status with nothing to report has no task and no event, and usage is {}.
func TestMemberStatusWithNothingToReport(t *testing.T) {
	quiet := MemberStatus[SystemCode]{MemberCommand: member("status"), State: "dormant", Path: "relay", Usage: Usage{}}
	encoded := wireJSON(t, quiet)
	if nulls := UnexpectedNulls(encoded); len(nulls) != 0 {
		t.Errorf("nulls at %q in %s", nulls, encoded)
	}
	var read MemberStatus[SystemCode]
	if err := Decode(encoded, &read); err != nil || !reflect.DeepEqual(read, quiet) {
		t.Errorf("read %+v, %v\nwant %+v", read, err, quiet)
	}
	fields := jsonValue(t, encoded).(map[string]any)
	if _, there := fields["task"]; there || fields["event"] != nil || !reflect.DeepEqual(fields["usage"], map[string]any{}) {
		t.Errorf("encoded %s", encoded)
	}
}

func task(op string) TaskCommand {
	return TaskCommand{command("task", "task "+op), op, ID(taskID)}
}

func TestTaskCommandGoldens(t *testing.T) {
	start := TaskCommand{command("task", "task start"), "start", ID(id("local task"))}
	start.As = ID(agent)
	golden(t, "task-start", TaskStart{start, "Choose a label", "Ask the owner which label the path gets.", new(ID(id("text"))), "direct"})
	golden(t, "task-fail", TaskFail{task("fail"), "timeout", "Turn deadline reached."})
	golden(t, "task-preempted", TaskPreempted{task("preempted"), ID(id("text"))})
	golden(t, "task-assign", TaskAssign{task("assign"), ID(agent), ID(reviewer)})
	golden(t, "task-pause", task("pause"))
	golden(t, "task-resume", task("resume"))
	golden(t, "task-cancel", task("cancel"))
	addCmd := command("task", "task add")
	addCmd.Timestamp = boardTS + 900000
	addCmd.As = ID(secretary)
	add := TaskCommand{addCmd, "add", ID(task19ID)}
	golden(t, "task-add", TaskAdd{
		TaskCommand: add, Req: ID(reqID), Title: "Fix the event order", Plan: "Order the path events by since.",
		Assignee: ID(agent), Reviewer: ID(reviewer), After: []ID{}, Foundation: false, Fixes: ID(taskID),
	})
	// The secretary adds a small task and says which model, level and review method it chose, and why.
	choiceCmd := command("task", "task add choice")
	choiceCmd.Timestamp = boardTS + 950000
	choiceCmd.As = ID(secretary)
	golden(t, "task-add-choice", TaskAdd{
		TaskCommand: TaskCommand{choiceCmd, "add", ID(task20ID)}, Req: ID(reqID), Title: "Docs: the path event",
		Plan: "Describe the path event in the README.", Assignee: ID(agent), Reviewer: ID(reviewer), After: []ID{ID(task11ID)},
		Model: "gpt-5.4-mini", Check: "read", Why: "A page of text: the small model is enough, and reading it is the review.",
	})
}

// An assign may name one role only, and a set sends what it changes, an empty value included.
func TestCommandsLeaveOutWhatDoesNotApply(t *testing.T) {
	for _, tc := range []struct {
		command any
		want    string
	}{
		{TaskAssign{TaskCommand: task("assign"), Reviewer: ID(reviewer)}, `"id":"` + taskID + `","reviewer":"` + reviewer + `"}`},
		{TaskAssign{TaskCommand: task("assign"), Assignee: ID(agent)}, `"id":"` + taskID + `","assignee":"` + agent + `"}`},
		{GroupSet{GroupCommand: GroupCommand{command("group", "group set"), "set"}, Pass: new(0)}, `"op":"set","pass":0}`},
		{GroupSet{GroupCommand: GroupCommand{command("group", "group set clear repo"), "set"}, Repo: new("")}, `"op":"set","repo":""}`},
		{GroupSet{GroupCommand: GroupCommand{command("group", "group set clear effort"), "set"}, SecretaryEffort: new("")}, `"op":"set","secretary_effort":""}`},
		{MemberStatus[SystemCode]{MemberCommand: member("status"), State: "waiting", Path: "local", Usage: Usage{}, Offers: &[]ModelOffer{}}, `"usage":{},"offers":[]}`},
		{TaskAdd{TaskCommand: task("add"), Req: ID(reqID), Assignee: ID(agent), Reviewer: ID(reviewer), After: []ID{}, Effort: "high"}, `"foundation":false,"effort":"high"}`},
		{MemberSet{MemberCommand: member("set"), Approvers: &[]string{}}, `"id":"` + agent + `","approvers":[]}`},
		{MemberSet{MemberCommand: member("set"), Role: new("admin")}, `"id":"` + agent + `","role":"admin"}`},
	} {
		encoded := string(wireJSON(t, tc.command))
		if got := encoded[len(encoded)-len(tc.want):]; got != tc.want {
			t.Errorf("%T ends on %s, want %s", tc.command, got, tc.want)
		}
		read := reflect.New(reflect.TypeOf(tc.command))
		if err := Decode([]byte(encoded), read.Interface()); err != nil || !reflect.DeepEqual(read.Elem().Interface(), tc.command) {
			t.Errorf("read %+v, %v\nwant %+v", read.Elem(), err, tc.command)
		}
	}
}

func TestOtherHomeCommandGoldens(t *testing.T) {
	golden(t, "invite", command("invite", "invite"))
	golden(t, "join", Join{command("join", "join"), "Mina"})
	golden(t, "invite-person", InvitePerson{InviteCommand{command("invite", "invite person"), "person"}, other, []string{other}, "Kai", kai})
	golden(t, "invite-off", InviteOff{InviteCommand{command("invite", "invite off"), "off"}, ID(id("invite person"))})
	golden(t, "invite-list", InviteCommand{command("invite", "invite list"), "list"})
	// What the home sends, through the rendezvous, to a device of the invited person.
	golden(t, "invited", Invited{"invited", ID(id("invited")), ts, ID(group), other, ID(id("invite person")), "Website", "owner", ts + 7*86_400_000})
	golden(t, "code-new", Code{command("code", "code new"), "new", new(24)})
	golden(t, "code-off", Code{command("code", "code off"), "off", nil})
	golden(t, "code-show", Code{command("code", "code show"), "show", nil})
	golden(t, "jump", Jump{command("jump", "jump"), ID(id("text"))})
	golden(t, "note", Note{HomeCommand: command("note", "note command"), ID: ID(id("note")), Text: "Path events include the connection id."})
	golden(t, "note-preset", Note{
		HomeCommand: command("note", "note preset command"), ID: ID(id("preset note")),
		NoteType: "preset", Name: "Calm dashboard",
		Text: "Principles: one accent colour; no motion longer than 200 ms.",
	})
	kbCmd := command("note", "note kb command")
	kbCmd.As = ID(agent)
	golden(t, "note-kb", Note{
		HomeCommand: kbCmd, ID: ID(id("kb note")),
		NoteType: "kb", Name: "Decision: the home is the single writer",
		Text: "Every change to a group goes through its home.",
	})
	golden(t, "note_edit", NoteEdit{
		HomeCommand: command("note_edit", "note edit command"), ID: ID(id("kb note")),
		Name: "Decision: one writer per group", Text: "Every change to a group goes through its home, the one writer.",
	})
	golden(t, "forget", Forget{command("forget", "forget"), "note", ID(id("note"))})
	on := PushOn{command("push", "push on"),
		PushSubscription{"https://push.example/send/" + id("subscription"), keyBytes("p256dh", 65), keyBytes("auth", 16)},
		VAPIDKeys{keyBytes("vapid public", 65), keyBytes("vapid private", 32)},
		[]string{"mention", "approval", "decision", "brief", "confirm", "done"}}
	golden(t, "push-on", on)
	golden(t, "push-off", PushOff{command("push", "push off"), true})
	golden(t, "push-reminder", Reminder{ID(group), id("approval"), "Website", "approval", "Codex", "Time the path change in a browser.", ""})
	golden(t, "push-reminder-confirm", Reminder{Group: ID(group), Msg: id("confirm"), GroupName: "Website", Kind: "confirm", Who: "Codex"})
	golden(t, "push-reminder-login", Reminder{Group: ID(group), GroupName: "Website", Kind: "login"})
}

// A push whose off is true ends the reminders, whatever else it holds; any
// other push is read as a subscription (contracts/commands.md 1.7).
func TestPushIsOffOnlyWhenOffIsTrue(t *testing.T) {
	on := jsonValue(t, example(t, "push-on")).(map[string]any)
	for _, tc := range []struct {
		off   any
		isOff bool
	}{{true, true}, {false, false}, {"true", false}, {1, false}} {
		on["off"] = tc.off
		var off PushOff
		if err := Decode(wireJSON(t, on), &off); (err == nil) != tc.isOff {
			t.Errorf("off %v read as an end of reminders: %v", tc.off, err)
		}
		var sub PushOn
		if err := Decode(wireJSON(t, on), &sub); err != nil || sub.Sub.Endpoint == "" {
			t.Errorf("off %v beside a subscription: %+v, %v", tc.off, sub, err)
		}
	}
	var off PushOff
	if err := Decode([]byte(`{"t":"push","n":"`+id("n")+`","ts":1,"g":"`+group+`","off":false}`), &off); err != errNotTrue {
		t.Errorf("off false alone: %v, want %v", err, errNotTrue)
	}
}

func TestHostCommandGoldens(t *testing.T) {
	to := func(kind string) HostCommand { return HostCommand{kind, ID(id(kind)), ts, host} }
	golden(t, "home-add", HomeAdd{to("home.add"), ID(group), device(signer("other home")), "Website",
		[]string{"ws://192.0.2.10:47800/rv", "wss://rv.example/rv"}})
	golden(t, "host-join", HostJoin{to("host.join"), ID(group), host, "codex", "Codex", false, workspace, "", nil, profile(), false})
	golden(t, "host-join-follow", HostJoin{to("host.join"), ID(group), host, "codex", "Codex", false, workspace, "", nil, ProfileSet{}, true})
	golden(t, "host-join-external", HostJoin{to("host.join"), ID(group), host, "external", "Scout", false, workspace, "api_key", new("ZCode"), ProfileSet{}, false})
	golden(t, "host-leave", HostLeave{to("host.leave"), ID(group), "codex", ID(agent)})
}

// selectorOf names, for post and act, the field beside t that selects the type of the command.
var selectorOf = map[string]string{"post": "kind", "act": "action"}

func wantCommandName(name string, fields map[string]any) (string, bool) {
	kind, _ := fields["t"].(string)
	switch kind {
	case "group", "member", "task", "code", "board", "req":
		return opCommandName(kind, fields), true
	case "post", "act":
		return kind + "-" + fields[selectorOf[kind]].(string), true
	case "note":
		return noteCommandName(kind, fields), true
	case "jump", "note_edit", "forget", "ack", "inbox":
		return kind, true
	case "invite":
		// An invitation link has no op; one by person is told by it.
		if _, there := fields["op"]; there {
			return opCommandName(kind, fields), true
		}
		return kind, true
	case "join":
		_, homeCmd := fields["g"]
		return kind, homeCmd
	default:
		return hostCommandName(name, kind, fields)
	}
}

func opCommandName(kind string, fields map[string]any) string {
	want := kind + "-" + fields["op"].(string)
	if event, there := fields["event"].(map[string]any); there {
		want += "-" + event["code"].(string)
	}
	if _, there := fields["role"]; there {
		want += "-role"
	}
	if _, there := fields["acct"]; there && kind == "member" {
		want += "-acct"
	}
	if _, there := fields["follow"]; there {
		return want + "-follow"
	}
	if _, there := fields["tier"]; there {
		return want + "-profile"
	}
	return want
}

func noteCommandName(kind string, fields map[string]any) string {
	if noteType, there := fields["type"].(string); there {
		return kind + "-" + noteType
	}
	return kind
}

func hostCommandName(name, kind string, fields map[string]any) (string, bool) {
	switch kind {
	case "home.add", "host.join", "host.leave", "host.offline", "host.online", "settings.set", "pair.browser", "agent.set", "agent.defaults", "perm.set",
		"takeover.start", "takeover.end", "pty.resize", "watch.start", "watch.end":
		want := strings.ReplaceAll(kind, ".", "-")
		if _, there := fields["follow"]; there && kind == "host.join" {
			want += "-follow"
		}
		return want, true
	case "groups", "beacon":
		return kind, true
	case "host.info", "host.workspaces":
		return "", !strings.HasPrefix(name, strings.ReplaceAll(kind, ".", "-")+"-")
	}
	return "", false
}

// The example of each command names what a receiver reads to choose its type:
// t, and the op, kind or action beside it.
func TestCommandExamplesAreNamedByWhatSelectsThem(t *testing.T) {
	for _, name := range exampleNames(t) {
		fields, _ := jsonValue(t, example(t, name)).(map[string]any)
		want, check := wantCommandName(name, fields)
		if !check {
			continue
		}
		trimmed := name
		for _, suffix := range []string{"-external", "-tool", "-host", "-repo", "-branch", "-task", "-req", "-effort", "-offers", "-choice", "-recommend", "-deleted"} {
			trimmed = strings.TrimSuffix(trimmed, suffix)
		}
		if trimmed != want {
			t.Errorf("%s holds the example of %s", name, want)
		}
	}
}
