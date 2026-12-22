package proto

// LiveStep is one step of an AI's work (contracts/live.md section 2): what it
// said, did, wrote or was given, or how its turn ended. Kind says which, and
// the fields from Text on are there for the kinds that have them. A reader
// skips a step whose Kind it does not know.
type LiveStep struct {
	N    int64  `json:"n"` // the host's clock, raised until no step of the AI has it: the time, the order and, with AI, the key
	AI   ID     `json:"ai"`
	Task ID     `json:"task,omitempty"`
	Kind string `json:"k"`
	Text string `json:"text,omitempty"`
	Act  string `json:"act,omitempty"`
	OK   *bool  `json:"ok,omitempty"`
	Add  *int   `json:"add,omitempty"`
	Del  *int   `json:"del,omitempty"`
	Msg  ID     `json:"msg,omitempty"`
	Msgs []ID   `json:"msgs,omitempty"`
	// Edits counts the edits of the turn that worked and the documents its
	// commands changed, 0 included.
	Edits *int `json:"edits,omitempty"`
	// More is the output, the diff or the document. It travels in live.put
	// and in the answer about one step; everywhere else Has says there is one.
	More string `json:"more,omitempty"`
	Has  True   `json:"has,omitempty"`
}

// LivePut gives the home new steps of AIs that the sender hosts. Its answer
// is a plain success.
type LivePut struct {
	Request
	Group ID         `json:"g"`
	Steps []LiveStep `json:"steps"`
}

// LiveWatch turns the push of a group's steps to this connection on or off.
type LiveWatch struct {
	Request
	Group ID   `json:"g"`
	On    bool `json:"on"`
}

// LiveWatching answers LiveWatch: Who is the people watching the group now,
// by user id, each once.
type LiveWatching struct {
	Success
	Who []string `json:"who"`
}

// Live is pushed to the connections that watch a group: new steps, or, with
// no steps, Who when the people watching have changed.
type Live struct {
	Type  string     `json:"t"`
	Group ID         `json:"g"`
	Steps []LiveStep `json:"steps"`
	Who   []string   `json:"who,omitempty"`
}

// LiveRead asks for a page of the steps of one AI, newest first: of one task
// with Task, of one kind with Kind, and older than Before unless that is 0.
// With N it asks for that one step whole, with Before 0 and Limit 1.
type LiveRead struct {
	Request
	Group  ID     `json:"g"`
	AI     ID     `json:"ai"`
	Task   ID     `json:"task,omitempty"`
	Kind   string `json:"k,omitempty"`
	N      int64  `json:"n,omitempty"`
	Before int64  `json:"before"`
	Limit  int    `json:"limit"`
}

// LiveSteps answers LiveRead. More says that older steps remain.
type LiveSteps struct {
	Type string `json:"t"`
	Success
	Steps []LiveStep `json:"steps"`
	More  bool       `json:"more"`
}

// TextBody is the body of a text message. At is there when the message
// corrects an AI at a place in its work (contracts/messages.md 2.12).
type TextBody struct {
	At *TextAt `json:"at,omitempty"`
}

// TextAt is that place: the step, the document when the step is a version of
// one, and the words that are wrong.
type TextAt struct {
	N     int64  `json:"n"`
	Doc   string `json:"doc,omitempty"`
	Quote string `json:"quote"`
}

// Fix is how far an AI is with a correction, on the row of its message: got,
// done or stopped. N is the step that says so, and Edits the sum of the edits
// of the turns that had the message and have ended. The home writes it from
// the steps of the AI's host (contracts/live.md section 6).
type Fix struct {
	Status string `json:"s"`
	N      int64  `json:"n"`
	Edits  int    `json:"edits,omitempty"`
}
