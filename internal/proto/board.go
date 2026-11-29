package proto

// Group board wire types: rows (req, board, rev) and home commands (board,
// req) (contracts/board.md sections 2.2 to 2.4 and 4.1).

// ReqRow is one requirement section of a group's board.
type ReqRow struct {
	RowHeader
	Pos       int64       `json:"pos"`
	Group     string      `json:"g"`
	Num       int         `json:"num"`
	Title     string      `json:"title"`
	Stage     string      `json:"stage"`
	Requester string      `json:"requester"`
	Cards     []string    `json:"cards"`
	Meeting   *ReqMeeting `json:"meeting"`
	Cost      []ReqCost   `json:"cost"`
	Cap       int         `json:"cap"`
	Over      bool        `json:"over"`
	Created   int64       `json:"created"`
	Archived  *int64      `json:"archived"`
}

// ReqMeeting is the running design-meeting state held on a requirement row.
type ReqMeeting struct {
	Card      string   `json:"card"`
	Attendees []string `json:"attendees"`
	Round     int      `json:"round"`
	At        string   `json:"at"`
	Ready     []string `json:"ready"`
	Since     int64    `json:"since"`
}

// ReqCost counts the meet and work wake-ups queued for one AI in a requirement.
type ReqCost struct {
	AI   string `json:"ai"`
	Meet int    `json:"meet"`
	Work int    `json:"work"`
}

// BoardRow is the current state of one written entry on a group's board.
type BoardRow struct {
	RowHeader
	Pos       int64          `json:"pos"`
	Group     string         `json:"g"`
	Req       string         `json:"req"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Rev       int            `json:"rev"`
	Text      string         `json:"text"`
	By        string         `json:"by"`
	Timestamp int64          `json:"ts"`
	Ed        string         `json:"ed"`
	At        int64          `json:"at"`
	Refs      []string       `json:"refs"`
	To        []string       `json:"to"`
	OK        *BoardApproval `json:"ok"`
	Task      string         `json:"task,omitempty"`
	What      string         `json:"what,omitempty"`
	Wait      string         `json:"wait,omitempty"`
	Veto      *BoardVetoInfo `json:"veto,omitempty"`
	Why       string         `json:"why,omitempty"`
}

// BoardApproval records who approved an agreement or decision and when; Card is
// set when a decided decision card carried the approval.
type BoardApproval struct {
	By   string `json:"by"`
	At   int64  `json:"at"`
	Card string `json:"card,omitempty"`
}

// BoardVetoInfo records who vetoed a board entry, when, and an optional reason.
type BoardVetoInfo struct {
	By   string `json:"by"`
	At   int64  `json:"at"`
	Text string `json:"text,omitempty"`
}

// RevRow is one immutable stored version of a board entry; its ID is "<entry>:<n>".
type RevRow struct {
	RowHeader
	Pos       int64          `json:"pos"`
	Group     string         `json:"g"`
	Entry     string         `json:"entry"`
	Req       string         `json:"req"`
	N         int            `json:"n"`
	Kind      string         `json:"kind"`
	Status    string         `json:"status"`
	Text      string         `json:"text"`
	By        string         `json:"by"`
	Timestamp int64          `json:"ts"`
	Refs      []string       `json:"refs"`
	To        []string       `json:"to"`
	OK        *BoardApproval `json:"ok"`
	What      string         `json:"what,omitempty"`
	Wait      string         `json:"wait,omitempty"`
	Veto      *BoardVetoInfo `json:"veto,omitempty"`
	Why       string         `json:"why,omitempty"`
}

// BoardCommand names the entry a board command acts on; alone it is ok.
type BoardCommand struct {
	HomeCommand
	Op string `json:"op"`
	ID ID     `json:"id"`
}

// BoardPut creates a board entry or writes a new version of it. To is the
// AIs the entry names: on the wire it is named, since a payload's to is its
// receiving device (contracts/envelope.md section 3); the entry's row keeps it
// as to.
type BoardPut struct {
	BoardCommand
	Req    ID     `json:"req"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Status string `json:"status"`
	Refs   []ID   `json:"refs"`
	To     []ID   `json:"named"`
	Task   ID     `json:"task,omitempty"`
	What   string `json:"what,omitempty"`
	Card   ID     `json:"card,omitempty"`
}

// BoardVeto vetoes a board entry, with an optional reason.
type BoardVeto struct {
	BoardCommand
	Text string `json:"text,omitempty"`
}

// ReqCommand names the requirement a req command acts on.
type ReqCommand struct {
	HomeCommand
	Op string `json:"op"`
	ID ID     `json:"id"`
}

// ReqSet updates a requirement's title, wake-up reminder cap, or both.
type ReqSet struct {
	ReqCommand
	Title *string `json:"title,omitempty"`
	Cap   *int    `json:"cap,omitempty"`
}

// ReqArchive archives a requirement and writes the kept entries as context notes.
type ReqArchive struct {
	ReqCommand
	Keep []ID `json:"keep"`
}

// ReqPass ends the current speaker's turn in a running design meeting.
type ReqPass struct {
	ReqCommand
	Ready bool `json:"ready"`
}
