package proto

import "testing"

// liveSteps is one turn of the example AI in its task: it is given a
// correction, says what it will do, edits a document and another file, runs
// the tests, and ends. The steps are as the host sends them.
func liveSteps() []LiveStep {
	step := func(after int64, kind string, s LiveStep) LiveStep {
		s.N, s.AI, s.Task, s.Kind = ts+after, ID(agent), ID(taskID), kind
		return s
	}
	return []LiveStep{
		step(0, "msg", LiveStep{Msg: ID(id("text at"))}),
		step(900, "say", LiveStep{Text: "Each person pays for what they ordered. I change the rule and the example."}),
		step(2100, "act", LiveStep{Act: "edit", Text: "docs/rules.md", OK: new(true), Add: new(1), Del: new(1),
			More: "@@ -3 +3 @@\n-Split the total evenly.\n+Each person pays for what they ordered.\n"}),
		step(2101, "doc", LiveStep{Text: "docs/rules.md", More: "# Rules\n\nEach person pays for what they ordered.\n"}),
		step(3000, "act", LiveStep{Act: "edit", Text: "web/bill.ts", OK: new(true), Add: new(12), Del: new(0),
			More: "@@ -0,0 +1,12 @@\n+export function split(items: Item[]) {\n"}),
		step(9000, "act", LiveStep{Act: "run", Text: "go test ./...", OK: new(false), More: "FAIL: TestSplit\n"}),
		step(9500, "act", LiveStep{Act: "read", Text: "internal/bill/split.go"}),
		step(12000, "end", LiveStep{Text: "completed", Msgs: []ID{ID(id("text at"))}, Edits: new(2)}),
	}
}

// asLines is what the home passes on of steps: More is left behind, and Has
// says that there is one.
func asLines(steps []LiveStep) []LiveStep {
	for i, s := range steps {
		steps[i].More, steps[i].Has = "", s.More != ""
	}
	return steps
}

func TestLiveGoldens(t *testing.T) {
	steps, lines := liveSteps(), asLines(liveSteps())
	newestFirst := []LiveStep{lines[7], lines[6], lines[5]}
	golden(t, "live-put", LivePut{Request{"live.put", 21}, ID(group), steps})
	golden(t, "live", Live{Type: "live", Group: ID(group), Steps: lines})
	golden(t, "live-who", Live{Type: "live", Group: ID(group), Steps: []LiveStep{}, Who: []string{user, other}})
	golden(t, "live-watch", LiveWatch{Request{"live.watch", 22}, ID(group), true})
	golden(t, "live-watch-answer", LiveWatching{Success{22, true}, []string{user}})
	golden(t, "live-read", LiveRead{Request: Request{"live.read", 23}, Group: ID(group), AI: ID(agent), Before: 0, Limit: 3})
	golden(t, "live-read-docs", LiveRead{Request: Request{"live.read", 24}, Group: ID(group), AI: ID(agent), Task: ID(taskID), Kind: "doc",
		Before: ts + 9000, Limit: 50})
	golden(t, "live-read-step", LiveRead{Request: Request{"live.read", 25}, Group: ID(group), AI: ID(agent), N: ts + 2101, Before: 0, Limit: 1})
	golden(t, "live-steps", LiveSteps{"live.steps", Success{23, true}, newestFirst, true})
	golden(t, "live-steps-one", LiveSteps{"live.steps", Success{25, true}, []LiveStep{steps[3]}, false})
}

// A person corrects the example AI at a place in a document of its task; the
// home has heard from its host that the turn which got the message made two
// edits.
func TestCorrectionGoldens(t *testing.T) {
	post := Post[TextBody]{
		HomeCommand{Type: "post", Nonce: ID(id("text at")), Timestamp: ts - 500, Group: ID(group)},
		"text", (*ID)(&taskID), false, "No: each person pays for what they ordered.", []ID{ID(agent)}, (*ID)(&taskID),
		TextBody{At: &TextAt{N: ts - 60000, Doc: "docs/rules.md", Quote: "Split the total evenly."}},
	}
	golden(t, "post-text-at", post)
	golden(t, "row-msg-text-at", MessageRow[TextBody, NoCard]{
		RowHeader: RowHeader{"msg", id("text at"), 821}, Pos: 818, Group: group, Thread: &taskID, Main: true,
		By: person, Kind: "text", Timestamp: ts - 500, Text: post.Text, Mentions: []string{agent},
		Re: &taskID, Body: post.Body, Env: new(signed(browser, string(wireJSON(t, post)))),
		Fix: &Fix{Status: "done", N: ts + 12000, Edits: 2},
	})
}
