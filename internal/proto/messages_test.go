package proto

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var (
	taskID    = id("task")
	agent     = id("agent")
	reviewer  = id("reviewer")
	secretary = id("secretary")
	person    = id("member")
)

type messageExample struct {
	kind, author, text string
	thread, replyTo    *string
	main               bool
	mentions           []string
	signedBody         any   // when the home adds fields to the posted body
	at                 int64 // the row's time, when it is not ts - 500
}

func ids(texts []string) []ID {
	list := []ID{}
	for _, text := range texts {
		list = append(list, ID(text))
	}
	return list
}

// exampleRow is a message row with the post that its author signed, which is
// also the example of a post of that kind.
func exampleRow[B, S any](t *testing.T, m messageExample, body B, state S, seq int64) MessageRow[B, S] {
	t.Helper()
	if m.mentions == nil {
		m.mentions = []string{}
	}
	if m.at == 0 {
		m.at = ts - 500
	}
	r := MessageRow[B, S]{
		RowHeader: RowHeader{"msg", id(m.kind), seq}, Pos: 790, Group: group,
		Thread: m.thread, Main: m.main, By: m.author, Kind: m.kind,
		Timestamp: m.at, Text: m.text, Mentions: m.mentions, Re: m.replyTo, Body: body, State: state,
	}
	if m.author != "system" {
		if m.signedBody == nil {
			m.signedBody = body
		}
		post := wireJSON(t, Post[any]{
			HomeCommand{"post", ID(r.ID), r.Timestamp, ID(group), ID(r.By)},
			r.Kind, (*ID)(r.Thread), r.Main, r.Text, ids(r.Mentions), (*ID)(r.Re), m.signedBody,
		})
		goldenJSON(t, "post-"+m.kind, post)
		r.Env = new(signed(node, string(post)))
	}
	return r
}

// actExample is the act that decides the example card of that kind, signed by the person's browser.
func actExample(t *testing.T, kind, action, arg, text string) Envelope {
	t.Helper()
	return actExampleAt(t, kind, action, arg, text, ts)
}

// actExampleAt is actExample sent at the time at.
func actExampleAt(t *testing.T, kind, action, arg, text string, at int64) Envelope {
	t.Helper()
	nonce := id("act " + kind + " " + action)
	// Preserve the nonce of the original decided-decision vector.
	if action == "choose" {
		nonce = id("act")
	}
	act := Act{HomeCommand{Type: "act", Nonce: ID(nonce), Timestamp: at, Group: ID(group)}, ID(id(kind)), action, arg, text}
	golden(t, "act-"+action, act)
	return signed(browser, string(wireJSON(t, act)))
}

func decisionExample() (messageExample, DecisionBody) {
	return messageExample{kind: "decision", author: agent, thread: &taskID, main: true, text: "Choose a location."},
		DecisionBody{&taskID, "Where should the path appear?", new("Only space for one label."),
			[]DecisionOption{{"A", "Header", "Always visible."}}, new("A"), []string{user}, "", false}
}

func decidedExample(t *testing.T) MessageRow[DecisionBody, DecisionDecidedState] {
	m, body := decisionExample()
	state := DecisionDecidedState{"decided", person, ts, new("A"), new("Header works."), actExample(t, "decision", "choose", "A", "Header works.")}
	return exampleRow(t, m, body, state, 814)
}

func TestDecisionGoldens(t *testing.T) {
	m, body := decisionExample()
	golden(t, "row-msg-decision-pending", exampleRow(t, m, body, StatusOnly{"pending"}, 790))
	golden(t, "row-msg-decision-decided", decidedExample(t))
	// The task it names was done or cancelled while it was pending (contracts/messages.md 3.3).
	golden(t, "row-msg-decision-expired", exampleRow(t, m, body, TimedState{"expired", ts}, 814))
}

// secretaryAct is an act of the secretary on the example decision card, signed by its host.
func secretaryAct(t *testing.T, action, arg, text string) Envelope {
	t.Helper()
	act := Act{HomeCommand{"act", ID(id("act decision " + action)), ts, ID(group), ID(secretary)}, ID(id("decision")), action, arg, text}
	golden(t, "act-"+action, act)
	return signed(node, string(wireJSON(t, act)))
}

// A decision of a working AI goes to the secretary first (contracts/messages.md 3.3).
func TestDecisionThroughTheSecretaryGoldens(t *testing.T) {
	m, body := decisionExample()
	body.Options = append(body.Options, DecisionOption{"B", "Only on the indicator", "Quiet; easy to miss."})
	// The post is the example post of a decision: the row alone is new.
	row := func(body DecisionBody, state any, seq int64) json.RawMessage {
		signedBody := body
		signedBody.Opinion, signedBody.Settled = "", false
		post := wireJSON(t, Post[DecisionBody]{
			HomeCommand{"post", ID(id("decision")), ts - 500, ID(group), ID(agent)},
			"decision", (*ID)(&taskID), true, m.text, []ID{}, nil, signedBody,
		})
		return wireJSON(t, MessageRow[DecisionBody, any]{
			RowHeader: RowHeader{"msg", id("decision"), seq}, Pos: 790, Group: group, Thread: &taskID, Main: true,
			By: agent, Kind: "decision", Timestamp: ts - 500, Text: m.text, Mentions: []string{},
			Body: body, State: state, Env: new(signed(node, string(post))),
		})
	}
	goldenJSON(t, "row-msg-decision-asked", row(body, StatusOnly{"asked"}, 790))
	// The secretary gave it to the person with its opinion, which names the option it would
	// take: what the asking AI recommended stays as it was signed.
	referred := body
	referred.Opinion = "The header is already full on a phone. I would take B."
	secretaryAct(t, "refer", "", referred.Opinion)
	goldenJSON(t, "row-msg-decision-opinion", row(referred, StatusOnly{"pending"}, 812))
	// The secretary settled it within its authority: the card is a report.
	settled := body
	settled.Opinion, settled.Settled = "A label is a detail the brief leaves to us; the header is where people look.", true
	state := DecisionDecidedState{Status: "decided", By: secretary, At: ts, Choice: new("A"),
		Act: secretaryAct(t, "settle", "A", settled.Opinion)}
	goldenJSON(t, "row-msg-decision-settled", row(settled, state, 813))
}

// What the home writes on a decision card is left out until it is there, and settled is only ever true.
func TestADecisionBodyHoldsTheSecretarysWordOnlyOnceGiven(t *testing.T) {
	_, body := decisionExample()
	encoded := wireJSON(t, body)
	fields := jsonValue(t, encoded).(map[string]any)
	if _, there := fields["opinion"]; there || fields["settled"] != nil {
		t.Errorf("a decision as it is posted: %s", encoded)
	}
	fields["settled"] = false
	if err := Decode(wireJSON(t, fields), new(DecisionBody)); err != errNotTrue {
		t.Errorf("settled false: %v, want %v", err, errNotTrue)
	}
	fields["settled"], fields["opinion"] = true, "Fits the brief."
	var read DecisionBody
	if err := Decode(wireJSON(t, fields), &read); err != nil || !bool(read.Settled) || read.Opinion != "Fits the brief." {
		t.Errorf("read %+v, %v", read, err)
	}
}

func TestBriefGoldens(t *testing.T) {
	m := messageExample{kind: "brief", author: secretary}
	body := BriefBody{
		Title: "Show connection paths", Goal: "People can see how a peer is connected.", Criteria: []string{"Show a path change within 1 s."},
		Scope: BriefScope{[]string{"node events", "web indicator"}, []string{"relay service"}},
		Tasks: []BriefTask{
			{Title: "Report path changes", Assignee: agent, Reviewer: reviewer, Foundation: true, Depends: []int{}},
			{Title: "Show the path", Assignee: reviewer, Reviewer: agent, Foundation: false, Depends: []int{0}},
		},
		Pass: 90, Requester: person, Replaces: nil,
	}
	golden(t, "row-msg-brief-pending", exampleRow(t, m, body, StatusOnly{"pending"}, 790))
	confirmed := ActedState{"confirmed", person, ts, actExample(t, "brief", "confirm", "", "")}
	golden(t, "row-msg-brief-confirmed", exampleRow(t, m, body, confirmed, 814))
	note := "Include the relay path."
	revise := BriefReviseState{"revise", person, ts, actExample(t, "brief", "revise", "", note), &note}
	golden(t, "row-msg-brief-revise", exampleRow(t, m, body, revise, 814))
	superseded := CardState{Status: "superseded", By: &revise.By, At: &revise.At, Act: &revise.Act, Note: &note}
	golden(t, "row-msg-brief-superseded", exampleRow(t, m, body, superseded, 815))

	withPreset := body
	withPreset.Preset = "Calm dashboard"
	presetID := id("brief preset")
	presetPost := wireJSON(t, Post[BriefBody]{
		HomeCommand{"post", ID(presetID), ts - 500, ID(group), ID(secretary)},
		"brief", nil, false, "", []ID{}, nil, withPreset,
	})
	golden(t, "row-msg-brief-preset", MessageRow[BriefBody, StatusOnly]{
		RowHeader: RowHeader{"msg", presetID, 903}, Pos: 903, Group: group,
		By: secretary, Kind: "brief", Timestamp: ts - 500, Mentions: []string{},
		Body: withPreset, State: StatusOnly{"pending"}, Env: new(signed(node, string(presetPost))),
	})

	reqBrief := BriefBody{
		Title: "Show the connection path; warn when relayed", Goal: "People can see how a peer is connected.", Criteria: []string{"Indicator follows a path change within 1 s"},
		Scope: BriefScope{[]string{"node events", "web indicator"}, []string{"the relay itself"}},
		Tasks: []BriefTask{
			{Title: "Node: report path changes", Assignee: agent, Reviewer: reviewer, Foundation: false, Depends: []int{}, After: []string{taskID}},
			{Title: "Web: indicator and notice", Assignee: reviewer, Reviewer: agent, Foundation: false, Depends: []int{0}},
			{Title: "Accept: the connection path, whole", Assignee: agent, Reviewer: reviewer, Foundation: false, Depends: []int{}, Accept: true},
		},
		Pass: 90, Requester: person, Replaces: nil, Req: reqID,
		Agreements: []BriefAgreement{
			{Text: "Path events use fields path, rtt_ms, since, limited.", To: &[]string{agent}},
			{Entry: agreementID},
		},
	}
	// The secretary chose a model, a level and a review method for each task, after reading the
	// models' notes online; the person changed one task and confirmed once (contracts/messages.md 2.1).
	choiceBrief := body
	choiceBrief.Tasks = []BriefTask{
		{Title: "Report path changes", Assignee: agent, Reviewer: reviewer, Foundation: true, Depends: []int{},
			Model: "gpt-5.4", Effort: "high", Check: "test", Why: "Protocol work: the strong model, and its tests decide."},
		{Title: "Show the path", Assignee: reviewer, Reviewer: agent, Foundation: false, Depends: []int{0},
			Model: "gpt-5.4-mini", Check: "browser", Why: "A small view; what it looks like is checked in a browser."},
	}
	choiceBrief.Lookup = &BriefLookup{Online: true, At: ts - 86_400_000}
	choiceID := id("brief choice")
	choicePost := wireJSON(t, Post[BriefBody]{
		HomeCommand{"post", ID(choiceID), ts - 500, ID(group), ID(secretary)},
		"brief", nil, false, "", []ID{}, nil, choiceBrief,
	})
	chosen := wireJSON(t, []TaskChoice{{"gpt-5.4", "high", "test"}, {"gpt-5.4", "low", "read"}})
	choiceAct := Act{HomeCommand{Type: "act", Nonce: ID(id("act brief confirm choice")), Timestamp: ts, Group: ID(group)}, ID(choiceID), "confirm", string(chosen), ""}
	golden(t, "act-confirm-choice", choiceAct)
	golden(t, "row-msg-brief-choice", MessageRow[BriefBody, ActedState]{
		RowHeader: RowHeader{"msg", choiceID, 906}, Pos: 904, Group: group,
		By: secretary, Kind: "brief", Timestamp: ts - 500, Mentions: []string{},
		Body: choiceBrief, State: ActedState{"confirmed", person, ts, signed(browser, string(wireJSON(t, choiceAct)))},
		Env: new(signed(node, string(choicePost))),
	})
	// The secretary could not look online: the brief says so, and holds no time.
	if got := string(wireJSON(t, BriefLookup{})); got != `{"online":false}` {
		t.Errorf("a lookup that was not online = %s", got)
	}
	var choices []TaskChoice
	if err := Decode([]byte(choiceAct.Arg), &choices); err != nil || len(choices) != len(choiceBrief.Tasks) || choices[1] != (TaskChoice{"gpt-5.4", "low", "read"}) {
		t.Errorf("the arg of the confirm read as %+v, %v", choices, err)
	}
	// A choice names all three, "" where the task row gets no value.
	if err := Decode([]byte(`[{"model":"","effort":""}]`), &choices); err != errMissing {
		t.Errorf("a choice without check: %v, want %v", err, errMissing)
	}

	reqBriefID := id("brief req")
	reqBriefPost := wireJSON(t, Post[BriefBody]{
		HomeCommand{"post", ID(reqBriefID), boardTS + 40000, ID(group), ID(secretary)},
		"brief", nil, false, "", []ID{}, nil, reqBrief,
	})
	golden(t, "row-msg-brief-req", MessageRow[BriefBody, StatusOnly]{
		RowHeader: RowHeader{"msg", reqBriefID, 907}, Pos: 907, Group: group,
		By: secretary, Kind: "brief", Timestamp: boardTS + 40000, Mentions: []string{},
		Body: reqBrief, State: StatusOnly{"pending"}, Env: new(signed(node, string(reqBriefPost))),
	})
}

func TestMeetingGoldens(t *testing.T) {
	body := MeetingBody{
		Req: reqMeetingID, Title: "Export as CSV",
		Topic:     "Which columns, which encoding, where the button goes.",
		Attendees: []string{agent, reviewer}, Requester: person,
	}
	m := messageExample{
		kind: "meeting", author: secretary, main: false, mentions: []string{person}, at: boardTS + 250000,
		signedBody: MeetingSigned{
			Title: body.Title, Topic: body.Topic,
			Attendees: []ID{ID(agent), ID(reviewer)}, Requester: ID(person),
		},
	}
	golden(t, "row-msg-meeting-pending", exampleRow(t, m, body, StatusOnly{"pending"}, 960))
	startAct := actExampleAt(t, "meeting", "start", agent+","+reviewer, "", boardTS+300000)
	golden(t, "row-msg-meeting-started", exampleRow(t, m, body, MeetingStartedState{
		Status: "started", By: person, At: boardTS + 300000, Act: startAct, Attendees: []string{agent, reviewer},
	}, 961))
	golden(t, "row-msg-meeting-skipped", exampleRow(t, m, body, ActedState{
		Status: "skipped", By: person, At: boardTS + 300000, Act: actExampleAt(t, "meeting", "skip", "", "", boardTS+300000),
	}, 962))
	golden(t, "row-msg-meeting-ended", exampleRow(t, m, body, MeetingEndedState{
		Status: "ended", By: person, At: boardTS + 300000, Act: startAct, Attendees: []string{agent, reviewer},
		End: "ready", Rounds: 2,
	}, 963))
	actExampleAt(t, "meeting", "stop", "", "", boardTS+800000)

	// The secretary recommends one of the two and says why; the card has no default (contracts/board.md 6.1).
	advised := body
	advised.Recommend, advised.Reason = "skip", "One page and one button: a brief is enough."
	advisedID := id("meeting recommend")
	advisedPost := Post[MeetingSigned]{
		HomeCommand{"post", ID(advisedID), boardTS + 250000, ID(group), ID(secretary)},
		"meeting", nil, false, "", []ID{ID(person)}, nil,
		MeetingSigned{Title: body.Title, Topic: body.Topic, Attendees: []ID{ID(agent), ID(reviewer)}, Requester: ID(person),
			Recommend: advised.Recommend, Reason: advised.Reason},
	}
	golden(t, "post-meeting-recommend", advisedPost)
	golden(t, "row-msg-meeting-recommend", MessageRow[MeetingBody, StatusOnly]{
		RowHeader: RowHeader{"msg", advisedID, 964}, Pos: 964, Group: group,
		By: secretary, Kind: "meeting", Timestamp: boardTS + 250000, Mentions: []string{person},
		Body: advised, State: StatusOnly{"pending"}, Env: new(signed(node, string(wireJSON(t, advisedPost)))),
	})
	// A card from before the recommendation holds neither field.
	if got := jsonValue(t, wireJSON(t, body)).(map[string]any); got["recommend"] != nil || got["reason"] != nil {
		t.Errorf("a meeting without a recommendation: %v", got)
	}
}

func TestApprovalGoldens(t *testing.T) {
	// The host sets the mentions of an approval to the members who may decide it (contracts/messages.md section 1).
	m := messageExample{kind: "approval", author: agent, thread: &taskID, main: true, mentions: []string{person}}
	// The request was longer than what the card shows (contracts/messages.md 2.3).
	body := ApprovalBody{taskID, agent, "Bash", "pnpm exec playwright install chromium", new(4096), new("Time the path change in a browser."), "command", []string{user}}
	golden(t, "row-msg-approval-pending", exampleRow(t, m, body, StatusOnly{"pending"}, 790))
	for _, a := range []struct{ status, action string }{{"approved", "approve"}, {"denied", "deny"}} {
		state := ActedState{a.status, person, ts, actExample(t, "approval", a.action, "", "")}
		golden(t, "row-msg-approval-"+a.status, exampleRow(t, m, body, state, 814))
	}
	golden(t, "row-msg-approval-expired", exampleRow(t, m, body, TimedState{"expired", ts}, 814))
	// The secretary gave the task to another AI (contracts/messages.md 3.2).
	golden(t, "row-msg-approval-reassigned", exampleRow(t, m, body, ReassignedState{"reassigned", secretary, ts}, 814))
}

func TestCallGoldens(t *testing.T) {
	m := messageExample{kind: "call", author: agent, thread: &taskID, text: "Which event reports a path change?"}
	body := CallBody{reviewer, 1, true}
	golden(t, "row-msg-call-waiting", exampleRow(t, m, body, StatusOnly{"waiting"}, 790))
	golden(t, "row-msg-call-answered", exampleRow(t, m, body, CallAnsweredState{"answered", id("reply"), 500}, 814))
	golden(t, "row-msg-call-denied", exampleRow(t, m, body, TimedState{"denied", ts}, 814))
}

func TestConfirmGoldens(t *testing.T) {
	confirmID := id("confirm")
	otherUser := device(signer("other browser"))
	otherAI := id("other ai")

	// A watch request is posted by a person (no as); the home adds to.
	watchPost := wireJSON(t, Post[ConfirmSigned]{
		HomeCommand{Type: "post", Nonce: ID(confirmID), Timestamp: ts - 500, Group: ID(group)},
		"confirm", nil, true, "", []ID{}, nil, ConfirmSigned{"watch", ID(otherAI)},
	})
	goldenJSON(t, "post-confirm", watchPost)
	golden(t, "row-msg-confirm-pending", MessageRow[ConfirmBody, StatusOnly]{
		RowHeader: RowHeader{"msg", confirmID, 790}, Pos: 790, Group: group,
		Main: true, By: person, Kind: "confirm", Timestamp: ts - 500, Mentions: []string{},
		Body: ConfirmBody{"watch", otherAI, []string{otherUser}}, State: StatusOnly{"pending"},
		Env: new(signed(browser, string(watchPost))),
	})

	confirmAct := func(action string) Envelope {
		act := Act{HomeCommand{Type: "act", Nonce: ID(id("act confirm " + action)), Timestamp: ts, Group: ID(group)}, ID(confirmID), action, "", ""}
		var decoded Act
		if err := Decode(wireJSON(t, act), &decoded); err != nil || decoded != act {
			t.Fatalf("confirm act %s: %+v, %v", action, decoded, err)
		}
		return signed(browser, string(wireJSON(t, act)))
	}

	// Direct and ask cards are written by the home (by "system", no env).
	golden(t, "row-msg-confirm-confirmed", MessageRow[ConfirmBody, ActedState]{
		RowHeader: RowHeader{"msg", confirmID, 814}, Pos: 790, Group: group,
		Main: true, By: "system", Kind: "confirm", Timestamp: ts - 500, Mentions: []string{},
		Re: new(id("text")), Body: ConfirmBody{"direct", agent, []string{user}},
		State: ActedState{"confirmed", person, ts, confirmAct("confirm")},
	})
	golden(t, "row-msg-confirm-denied", MessageRow[ConfirmBody, ActedState]{
		RowHeader: RowHeader{"msg", confirmID, 814}, Pos: 790, Group: group,
		Thread: &taskID, Main: true, By: "system", Kind: "confirm", Timestamp: ts - 500, Mentions: []string{},
		Re: new(id("call")), Body: ConfirmBody{"ask", agent, []string{user}},
		State: ActedState{"denied", person, ts, confirmAct("deny")},
	})
	golden(t, "row-msg-confirm-expired", MessageRow[ConfirmBody, TimedState]{
		RowHeader: RowHeader{"msg", confirmID, 814}, Pos: 790, Group: group,
		Main: true, By: "system", Kind: "confirm", Timestamp: ts - 500, Mentions: []string{},
		Re: new(id("brief")), Body: ConfirmBody{"direct", agent, []string{user}},
		State: TimedState{"expired", ts},
	})
}

func nonCard[B any](t *testing.T, m messageExample, body B) {
	t.Helper()
	golden(t, "row-msg-"+m.kind, exampleRow[B, NoCard](t, m, body, nil, 790))
}

// CardState reads every state, a superseded brief's included, and keeps what is there.
func TestCardStateRetainsPresentZeroValues(t *testing.T) {
	for _, wire := range []string{
		`{"status":"superseded"}`,
		`{"status":"expired","at":0}`,
		`{"status":"answered","reply":"m","ms":0}`,
		`{"status":"decided","by":"m","at":0,"text":"","act":{"p":"act","k":"key","s":"signature"}}`,
		`{"status":"ended","by":"m","at":0,"act":{"p":"act","k":"key","s":"signature"},"attendees":[],"end":"","rounds":0}`,
	} {
		var state CardState
		if err := Decode([]byte(wire), &state); err != nil {
			t.Fatal(err)
		}
		if got := wireJSON(t, state); !reflect.DeepEqual(jsonValue(t, got), jsonValue(t, []byte(wire))) {
			t.Errorf("state = %s; want %s", got, wire)
		}
	}
}

// reportRow is the submission of the example task: its text is the account the
// assignee gave submit_task, and its body is empty (contracts/messages.md 2.7).
func reportRow(t *testing.T) MessageRow[EmptyBody, NoCard] {
	t.Helper()
	return exampleRow[EmptyBody, NoCard](t, messageExample{kind: "report", author: agent, thread: &taskID,
		text: "Added the path indicator and its test; go test ./... passed. The work is on branch path-indicator at 9f2c1ab, pushed."},
		EmptyBody{}, nil, 790)
}

func TestNonCardGoldens(t *testing.T) {
	nonCard(t, messageExample{kind: "text", author: agent, text: "The path is direct."}, EmptyBody{})
	nonCard(t, messageExample{kind: "progress", author: agent, thread: &taskID, text: "Added the path indicator."}, EmptyBody{})
	nonCard(t, messageExample{kind: "question", author: agent, text: "Should the path include latency?"}, EmptyBody{})
	nonCard(t, messageExample{kind: "reply", author: reviewer, thread: &taskID, replyTo: new(id("call")), text: "Use the path change event."}, EmptyBody{})
	nonCard(t, messageExample{kind: "task", author: "system"}, TaskBody{taskID})
	nonCard(t, messageExample{kind: "summary", author: secretary, thread: &taskID, main: true, signedBody: EmptyBody{}},
		SummaryBody{taskID, 94, 2, 72})
	golden(t, "row-msg-report", reportRow(t))
	items := []ReviewItem{{Text: "Missing relay path", File: new("path.go"), Line: new(88)}}
	review := ReviewBody{taskID, 12, "Show connection paths", report, 1, 86, 90, false, items}
	nonCard(t, messageExample{kind: "review", author: reviewer, thread: &taskID, signedBody: ReviewSigned{
		ID(review.Task), ID(review.Report), review.Score, review.Items}}, review)
	nonCard(t, messageExample{kind: "handback", author: agent, thread: &taskID, text: "Renamed the indicator in the terminal, as its owner asked."}, EmptyBody{})
	nonCard(t, messageExample{kind: "system", author: "system", thread: &taskID}, TurnInterruptedBody{SystemCode{"turn_interrupted"}, agent, "timeout", &taskID, new("Turn deadline reached.")})

	reqSummaryID := id("summary req")
	reqSummaryPost := wireJSON(t, Post[SummarySigned]{
		HomeCommand{"post", ID(reqSummaryID), boardTS + 1800000, ID(group), ID(secretary)},
		"summary", nil, true, "The connection path is shown and a relayed path warns. Open the site and look at the top bar.", []ID{}, nil, SummarySigned{Req: ID(reqID)},
	})
	goldenJSON(t, "post-summary-req", reqSummaryPost)
	golden(t, "row-msg-summary-req", MessageRow[ReqSummaryBody, NoCard]{
		RowHeader: RowHeader{"msg", reqSummaryID, 912}, Pos: 912, Group: group, Main: true,
		By: secretary, Kind: "summary", Timestamp: boardTS + 1800000,
		Text:     "The connection path is shown and a relayed path warns. Open the site and look at the top bar.",
		Mentions: []string{},
		Body:     ReqSummaryBody{Req: reqID, Num: 3, Title: "Show the connection path; warn when relayed", Tasks: 4, Wakes: 57, Minutes: 212},
		Env:      new(signed(node, string(reqSummaryPost))),
	})
	// The home reports a task the secretary added, in the transaction of its task add (contracts/messages.md 2.5).
	golden(t, "row-msg-summary-added", MessageRow[AddedSummaryBody, NoCard]{
		RowHeader: RowHeader{"msg", id("summary added"), 986}, Pos: 986, Group: group, Main: true,
		By: "system", Kind: "summary", Timestamp: boardTS + 950000, Mentions: []string{},
		Body: AddedSummaryBody{Added: task20ID, Model: "gpt-5.4-mini", Why: "A page of text: the small model is enough, and reading it is the review."},
	})
	// A report always says why, also when the secretary gave no reason.
	if got := string(wireJSON(t, AddedSummaryBody{Added: task20ID})); got != `{"added":"`+task20ID+`","why":""}` {
		t.Errorf("a report without a choice = %s", got)
	}
	golden(t, "row-msg-system-req_over", MessageRow[ReqOverBody, NoCard]{
		RowHeader: RowHeader{"msg", id("system req_over"), 913}, Pos: 913, Group: group,
		By: "system", Kind: "system", Timestamp: boardTS + 1000000, Mentions: []string{person},
		Body: ReqOverBody{SystemCode{"req_over"}, reqID, 200, 200},
	})
	taskRef := ID(taskID)
	golden(t, "post-report-branch", Post[ReportBody]{
		HomeCommand{"post", ID(id("report branch")), boardTS + 580000, ID(group), ID(agent)},
		"report", &taskRef, false, "Path events are sent on every switch. Ran go test ./...: 42 passed.", []ID{}, nil,
		ReportBody{Branch: "t12-path", Commit: "9f2c1ab"},
	})
	task15Ref := ID(task15ID)
	golden(t, "post-review-task", Post[ReviewSigned]{
		HomeCommand{"post", ID(id("review task")), boardTS + 1500000, ID(group), ID(reviewer)},
		"review", &task15Ref, false, "", []ID{}, nil,
		ReviewSigned{
			Task: task15Ref, Report: ID(id("accept report")), Score: 60,
			Items: []ReviewItem{{Text: "No event after switching back to direct", Veto: false, File: new("conn/switch.go"), Line: new(88), Task: taskID}},
		},
	})
}

func checkBoardRoundTrip[T any](t *testing.T, want T) {
	t.Helper()
	var got T
	if err := Decode(wireJSON(t, want), &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%T = %+v, %v, want %+v", want, got, err, want)
	}
}

func TestBoardMessageVariants(t *testing.T) {
	emptyTo := BriefAgreement{Text: "Shared rule", To: &[]string{}}
	if got := string(wireJSON(t, emptyTo)); got != `{"text":"Shared rule","to":[]}` {
		t.Errorf("BriefAgreement empty to = %s", got)
	}
	if got := string(wireJSON(t, SummarySigned{})); got != `{}` {
		t.Errorf("zero SummarySigned = %s", got)
	}
	checkBoardRoundTrip(t, MeetingSigned{Title: "Export", Topic: "Columns", Attendees: []ID{ID(agent)}, Requester: ID(person), Req: ID(reqID)})
	checkBoardRoundTrip(t, TaskAdd{
		TaskCommand: TaskCommand{command("task", "task add accept"), "add", ID(task15ID)},
		Req:         ID(reqID), Title: "Accept", Plan: "Check all", Assignee: ID(agent), Reviewer: ID(reviewer),
		After: []ID{ID(taskID)}, Foundation: false, Accept: true,
	})
	var badSigned MeetingSigned
	if err := Decode([]byte(`{"title":"t","topic":"p","attendees":["`+agent+`"],"requester":"bad"}`), &badSigned); err != errID {
		t.Errorf("bad MeetingSigned requester: %v, want %v", err, errID)
	}
	item := ReviewItem{Text: "Fix", Task: taskID}
	if got := string(wireJSON(t, item)); got != `{"text":"Fix","veto":false,"task":"`+taskID+`"}` {
		t.Errorf("ReviewItem with task = %s", got)
	}
}

// withState is a message example with its state replaced.
func withState(t *testing.T, name string, state any) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(data, &row); err != nil {
		t.Fatal(err)
	}
	row["state"] = state
	return wireJSON(t, row)
}

// A card's state is never null; it is null for every other kind (contracts/rows.md section 5).
func TestOnlyACardHasAState(t *testing.T) {
	var card MessageRow[ApprovalBody, StatusOnly]
	if err := Decode(withState(t, "row-msg-approval-pending", nil), &card); err != errNull {
		t.Errorf("a pending approval without a state: %v, want %v", err, errNull)
	}
	var text MessageRow[EmptyBody, NoCard]
	if err := Decode(withState(t, "row-msg-text", map[string]any{"status": "pending"}), &text); err != errCard {
		t.Errorf("a text message with a state: %v, want %v", err, errCard)
	}
	// Before its kind is known, a message may hold either.
	for name, state := range map[string]any{"row-msg-approval-pending": nil, "row-msg-text": map[string]any{"status": "pending"}} {
		var row MsgRow
		if err := Decode(withState(t, name, state), &row); err != nil || (row.State == nil) != (state == nil) {
			t.Errorf("%s with state %v: %+v, %v", name, state, row.State, err)
		}
	}
}
