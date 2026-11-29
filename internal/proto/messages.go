package proto

import "errors"

// EmptyBody is shared by text, progress, question, reply, handback and a
// report without branch and commit.
type EmptyBody struct{}

type BriefBody struct {
	Title      string           `json:"title"`
	Goal       string           `json:"goal"`
	Criteria   []string         `json:"criteria"`
	Scope      BriefScope       `json:"scope"`
	Tasks      []BriefTask      `json:"tasks"`
	Pass       int              `json:"pass"`
	Requester  string           `json:"requester"`
	Replaces   *string          `json:"replaces"`
	Preset     string           `json:"preset,omitempty"`
	Req        string           `json:"req,omitempty"`
	Agreements []BriefAgreement `json:"agreements,omitempty"`
}

// BriefAgreement is either a new agreement with optional bound AIs or an
// existing board entry to approve on confirmation.
type BriefAgreement struct {
	Text  string    `json:"text,omitempty"`
	To    *[]string `json:"to,omitempty"`
	Entry string    `json:"entry,omitempty"`
}

type BriefScope struct {
	In  []string `json:"in"`
	Out []string `json:"out"`
}

type BriefTask struct {
	Title      string   `json:"title"`
	Assignee   string   `json:"assignee"`
	Reviewer   string   `json:"reviewer"`
	Foundation bool     `json:"foundation"`
	Depends    []int    `json:"depends"`
	After      []string `json:"after,omitempty"`
	Accept     True     `json:"accept,omitempty"`
}

type TaskBody struct {
	Task string `json:"task"`
}

type ApprovalBody struct {
	Task      string   `json:"task"`
	AI        string   `json:"ai"`
	Tool      string   `json:"tool"`
	Command   string   `json:"command"`
	Full      *int     `json:"full,omitempty"` // bytes of the whole request when command holds its beginning
	Why       *string  `json:"why,omitempty"`
	Category  string   `json:"category"`
	Approvers []string `json:"approvers"`
}

type DecisionBody struct {
	Task        *string          `json:"task,omitempty"`
	Question    string           `json:"question"`
	Context     *string          `json:"context,omitempty"`
	Options     []DecisionOption `json:"options"`
	Recommended *string          `json:"recommended,omitempty"`
	To          []string         `json:"to"`
}

type DecisionOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Effect string `json:"effect"`
}

type SummaryBody struct {
	Task    string `json:"task"`
	Score   int    `json:"score"`
	Rounds  int    `json:"rounds"`
	Minutes int    `json:"minutes"`
}

// ReqSummaryBody is the body of a summary message for a whole requirement.
type ReqSummaryBody struct {
	Req     string `json:"req"`
	Num     int    `json:"num"`
	Title   string `json:"title"`
	Tasks   int    `json:"tasks"`
	Wakes   int    `json:"wakes"`
	Minutes int    `json:"minutes"`
}

// MeetingBody is the body of a design-meeting card.
type MeetingBody struct {
	Req       string   `json:"req"`
	Title     string   `json:"title"`
	Topic     string   `json:"topic"`
	Attendees []string `json:"attendees"`
	Requester string   `json:"requester"`
}

// ReportBody carries the optional Git branch and commit of a task submission.
type ReportBody struct {
	Branch string `json:"branch,omitempty"`
	Commit string `json:"commit,omitempty"`
}

type CallBody struct {
	To    string `json:"to"`
	Depth int    `json:"depth"`
	Wait  bool   `json:"wait"`
}

// ConfirmBody is a confirm card asking a person to approve what an AI wants to do
// (step-2/confirm.md).
type ConfirmBody struct {
	What string   `json:"what"`
	AI   string   `json:"ai"`
	To   []string `json:"to"`
}

type ReviewBody struct {
	Task   string       `json:"task"`
	Num    int          `json:"num"`
	Title  string       `json:"title"`
	Report string       `json:"report"`
	Round  int          `json:"round"`
	Score  int          `json:"score"`
	Pass   int          `json:"pass"`
	OK     bool         `json:"ok"`
	Items  []ReviewItem `json:"items"`
}

type ReviewItem struct {
	Text string  `json:"text"`
	Veto bool    `json:"veto"`
	File *string `json:"file,omitempty"`
	Line *int    `json:"line,omitempty"`
	Task string  `json:"task,omitempty"`
}

// SystemCode alone is the no_secretary body. The other system codes carry the fields below.
type SystemCode struct {
	Code string `json:"code"`
}

type RoundsLimitBody struct {
	SystemCode
	Task string `json:"task"`
	N    int    `json:"n"`
}

type TurnInterruptedBody struct {
	SystemCode
	AI     string  `json:"ai"`
	Reason string  `json:"reason"`
	Task   *string `json:"task,omitempty"`
	Detail *string `json:"detail,omitempty"`
}

type GroupPauseBody struct {
	SystemCode
	By string `json:"by"`
}

type PreemptedBody struct {
	SystemCode
	Task string `json:"task"`
	By   string `json:"by"`
}

type CapReachedBody struct {
	SystemCode
	AI   string  `json:"ai"`
	Cap  string  `json:"cap"`
	Task *string `json:"task,omitempty"`
}

type RateLimitedBody struct {
	SystemCode
	AI     string `json:"ai"`
	Resets int64  `json:"resets"`
}

type LoginInvalidBody struct {
	SystemCode
	AI     string  `json:"ai"`
	Detail *string `json:"detail,omitempty"`
}

type TaskFailedBody struct {
	SystemCode
	Task   string `json:"task"`
	Reason string `json:"reason"`
}

type TaskDoneBody struct {
	SystemCode
	Task string `json:"task"`
}

type SessionReplacedBody struct {
	SystemCode
	AI   string  `json:"ai"`
	Task *string `json:"task,omitempty"`
}

// MemberJoinedBody is the system row for a member joining a group (step-2/people.md).
type MemberJoinedBody struct {
	SystemCode
	Member string `json:"member"`
	By     string `json:"by"`
}

// MemberRemovedBody is the system row for a member leaving or being removed from a
// group (step-2/people.md).
type MemberRemovedBody struct {
	SystemCode
	User string  `json:"user"`
	Name string  `json:"name"`
	By   *string `json:"by,omitempty"`
}

// ReqOverBody is the system message written when a requirement reaches its
// wake-up reminder cap.
type ReqOverBody struct {
	SystemCode
	Req string `json:"req"`
	N   int    `json:"n"`
	Cap int    `json:"cap"`
}

// NoCard is the state of a message that is not a card: null, and nothing else.
type NoCard = *noCard

type noCard struct{}

var errCard = errors.New("proto: a state on a message that is not a card")

func (*noCard) UnmarshalJSON([]byte) error {
	return errCard
}

// StatusOnly represents pending cards and waiting calls.
type StatusOnly struct {
	Status string `json:"status"`
}

type ActedState struct {
	Status string   `json:"status"`
	By     string   `json:"by"`
	At     int64    `json:"at"`
	Act    Envelope `json:"act"`
}

// BriefReviseState is the one brief state with a note. A superseded brief has no
// type of its own: it keeps the keys of the state it replaced, pending included,
// so it is read as a CardState.
type BriefReviseState struct {
	Status string   `json:"status"`
	By     string   `json:"by"`
	At     int64    `json:"at"`
	Act    Envelope `json:"act"`
	Note   *string  `json:"note,omitempty"`
}

type TimedState struct {
	Status string `json:"status"`
	At     int64  `json:"at"`
}

// ReassignedState ends an approval card whose task was given to another AI:
// By is the member who gave it.
type ReassignedState struct {
	Status string `json:"status"`
	By     string `json:"by"`
	At     int64  `json:"at"`
}

type DecisionDecidedState struct {
	Status string   `json:"status"`
	By     string   `json:"by"`
	At     int64    `json:"at"`
	Choice *string  `json:"choice,omitempty"`
	Text   *string  `json:"text,omitempty"`
	Act    Envelope `json:"act"`
}

type CallAnsweredState struct {
	Status string `json:"status"`
	Reply  string `json:"reply"`
	MS     int64  `json:"ms"`
}

// MeetingStartedState is the state of a running design meeting card.
type MeetingStartedState struct {
	Status    string   `json:"status"`
	By        string   `json:"by"`
	At        int64    `json:"at"`
	Act       Envelope `json:"act"`
	Attendees []string `json:"attendees"`
}

// MeetingEndedState is the state of a finished design meeting card.
type MeetingEndedState struct {
	Status    string   `json:"status"`
	By        string   `json:"by"`
	At        int64    `json:"at"`
	Act       Envelope `json:"act"`
	Attendees []string `json:"attendees"`
	End       string   `json:"end"`
	Rounds    int      `json:"rounds"`
}
