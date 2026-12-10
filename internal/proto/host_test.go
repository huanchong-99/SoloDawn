package proto

import (
	"strings"
	"testing"
)

// hostState lists Claude Code, Codex and the external tier.
func hostState() HostState {
	return HostState{
		Device: host, Name: "workstation", OS: "macOS 15.2", Version: "v0.3.1", Open: 2, MaxOpen: 4,
		Exe:   "/usr/local/bin/solodawn",
		Homes: []Home{{ID(group), host, "Website"}},
		Relay: &RelayUse{3250000, 52428800},
		Agents: []HostAgent{
			{"claude", "2.1.311", new("personal"), true, Caps{Day: &Cap{"turns", 200}, Task: &Cap{"usd", 12.5}},
				Driver{[]string{"personal", "team", "api_key"}, "new"},
				[]AgentGroup{{ID(group), ID(agent), workspace, 2, "working", ID(taskID), 1, []string{user}}},
				[]Model{{"opus", "Opus", []string{"low", "medium", "high", "xhigh", "max"}, true, "strong"}, {"haiku", "Haiku", []string{}, false, "light"}}, nil},
			{"codex", "0.164.0", nil, false, Caps{},
				Driver{[]string{"personal", "team", "api_key"}, "resume"},
				[]AgentGroup{}, []Model{}, nil},
			{"external", "", nil, true, Caps{},
				Driver{[]string{"personal", "team", "api_key"}, "none"},
				[]AgentGroup{{ID(group), ID(id("scout")), workspace, 3, "waiting", "", 0, []string{}}},
				[]Model{}, nil},
		},
		Settings: HostSettings{90, 15, 2, false, []string{}},
	}
}

func TestHostSurfaceGoldens(t *testing.T) {
	golden(t, "groups", Groups{Type: "groups", Groups: []GroupSummary{{group, "Website", 812}}})
	golden(t, "groups-deleted", Groups{Type: "groups", Groups: []GroupSummary{}, Deleted: []string{group}})

	golden(t, "host-info-request", HostInfoRequest{Request{"host.info", 9}, true})
	answer := hostState()
	answer.Permissions = &Permissions{LocalNetwork: true, Incoming: true, FullDisk: false}
	answer.Agents[0].Defaults = &Profile{"opus", "high", "strong", "Go backend"}
	golden(t, "host-info-answer", HostInfo{"host.info", Success{9, true}, answer})
	// The owner took all AIs offline after an update was installed, and the
	// rendezvous is not reachable: what the answer showed changes in a push.
	state := hostState()
	state.Open, state.Offline = 0, true
	state.Update = &Update{"v0.3.2", "pending"}
	state.Relay = nil
	state.Agents[0].Groups[0].State, state.Agents[0].Groups[0].Queued = "offline", 3
	state.Agents[2].Groups[0].State = "offline"
	state.Settings.Approvers = []string{user}
	state.Agents[0].Groups[0].Watchers = []string{}
	golden(t, "host-info-push", HostInfoPush{"host.info", state})

	golden(t, "host-workspaces-request", HostWorkspacesRequest{Request{"host.workspaces", 11}, "claude"})
	// Newest use first (contracts/datachannel.md section 7).
	golden(t, "host-workspaces-answer", HostWorkspaces{Success{11, true}, []Workspace{{workspace, ts - 60000}, {"/home/dev/notes", ts - 86400000}}})

	golden(t, "host-permit", HostPermit{Request: Request{"host.permit", 7}})
	golden(t, "host-permit-open", HostPermit{Request: Request{"host.permit", 7}, Open: "full_disk", Lang: "zh-CN"})
	golden(t, "host-permit-path", HostPermit{Request: Request{"host.permit", 7}, Path: "/Users/me/Documents/site"})

	golden(t, "pty-resize", PTYResize{"pty.resize", ID(group), ID(agent), 120, 32})
	golden(t, "beacon", Beacon{"beacon", ID(id("beacon")), ts, 47800})
}

func TestHostSettingsAndTakeoverGoldens(t *testing.T) {
	to := func(kind string) HostCommand { return HostCommand{kind, ID(id(kind)), ts, host} }
	golden(t, "settings-set", SettingsSet{to("settings.set"), new(30), new(20), new(3), new(2), new(false), &[]string{user},
		&AgentCaps{Claude: &Caps{&Cap{"turns", 200}, &Cap{"turns", 60}}, Codex: &Caps{}}})
	golden(t, "agent-set", AgentSet{to("agent.set"), "codex", "personal"})
	golden(t, "agent-recheck", AgentRecheck{to("agent.recheck"), "claude"})
	golden(t, "agent-defaults", AgentDefaults{to("agent.defaults"), "claude", Profile{"opus", "high", "strong", "Go backend, protocol design"}})
	golden(t, "perm-set", PermSet{to("perm.set"), "claude", ID(group), 3})
	golden(t, "pair-browser", to("pair.browser"))
	golden(t, "watch-start", WatchStart{Request{"watch.start", 7}, ID(group), ID(agent)})
	golden(t, "watch-end", WatchEnd{to("watch.end"), ID(group), ID(agent), user})
	golden(t, "host-offline", to("host.offline"))
	golden(t, "host-online", to("host.online"))
	golden(t, "takeover-start", TakeoverStart{Takeover{to("takeover.start"), ID(group), ID(agent)}, ID(taskID)})
	golden(t, "takeover-end", Takeover{to("takeover.end"), ID(group), ID(agent)})
}

// A set that sends a setting as 0, false or an empty list changes it to that;
// one that leaves a setting out keeps it.
func TestSettingsSetTellsAZeroFromNothing(t *testing.T) {
	header := `"t":"settings.set","n":"` + id("n") + `","ts":1,"to":"` + host + `"`
	var zero, none SettingsSet
	if err := Decode([]byte(`{`+header+`,"retention_days":0,"all_level3":false,"approvers":[],"caps":{"codex":{}}}`), &zero); err != nil {
		t.Fatal(err)
	}
	if *zero.RetentionDays != 0 || *zero.AllLevel3 || len(*zero.Approvers) != 0 || zero.Caps.Claude != nil || *zero.Caps.Codex != (Caps{}) {
		t.Errorf("zero values read as %+v", zero)
	}
	if err := Decode([]byte(`{`+header+`}`), &none); err != nil || none != (SettingsSet{HostCommand: none.HostCommand}) {
		t.Errorf("nothing changed read as %+v, %v", none, err)
	}
	for _, bad := range []string{`"max_open":null`, `"caps":{"claude":null}`, `"caps":{"claude":{"day":null}}`, `"caps":{"codex":{"day":{"unit":"turns"}}}`} {
		if err := Decode([]byte(`{`+header+`,`+bad+`}`), new(SettingsSet)); err == nil {
			t.Errorf("%s is read", bad)
		}
	}
	// An agent whose name holds an upper-case letter is another name, ignored.
	var other SettingsSet
	if err := Decode([]byte(`{`+header+`,"caps":{"Claude":{"day":null}}}`), &other); err != nil || other.Caps.Claude != nil {
		t.Errorf("an upper-case agent read as %+v, %v", other.Caps, err)
	}
}

// An agent that is not declared yet has the account null, and a node that has
// no quota answer the relay null; anything else there is a value.
func TestHostInfoNullsAreTheContractsNulls(t *testing.T) {
	for name, allowed := range map[string][]string{
		"host-info-answer": {"/agents/1/account", "/agents/2/account", "/update"},
		"host-info-push":   {"/agents/1/account", "/agents/2/account", "/relay"},
	} {
		if nulls := UnexpectedNulls(example(t, name), allowed...); len(nulls) != 0 {
			t.Errorf("%s has null at %q", name, nulls)
		}
		if nulls := UnexpectedNulls(example(t, name)); len(nulls) != len(allowed) {
			t.Errorf("%s has the nulls %q, want %q", name, nulls, allowed)
		}
	}
}

// What the host surface answers is told from what it pushes by re: the answer
// to host.info has it, the push does not.
func TestHostInfoAnswerAndPushDiffer(t *testing.T) {
	if err := Decode(example(t, "host-info-push"), new(HostInfo)); err != errMissing {
		t.Errorf("a push read as an answer: %v, want %v", err, errMissing)
	}
	answer := string(example(t, "host-info-answer"))
	if !strings.Contains(answer, `"re": 9`) || strings.Contains(string(example(t, "host-info-push")), `"re"`) {
		t.Errorf("the answer has no re, or the push has one")
	}
}
