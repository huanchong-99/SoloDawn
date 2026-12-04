package host

import (
	"cmp"
	"context"
	stdjson "encoding/json"
	"fmt"
	"slices"
	str "strings"
	"time"
	"unicode/utf8"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

var (
	proposeBriefSchema = stdjson.RawMessage(`{"type":"object","properties":{"agreements":{"type":"array","items":{"type":"object","properties":{"entry":{"type":"string"},"text":{"type":"string"},"to":{"type":"array","items":{"type":"string"}}},"additionalProperties":false}},"criteria":{"type":"array","items":{"type":"string"}},"goal":{"type":"string"},"lookup":{"type":"object","properties":{"date":{"type":"string"},"online":{"type":"boolean"}},"required":["online"],"additionalProperties":false},"preset":{"type":"string"},"replaces":{"type":"string"},"req":{"type":"string"},"requester":{"type":"string"},"scope_in":{"type":"array","items":{"type":"string"}},"scope_out":{"type":"array","items":{"type":"string"}},"tasks":{"type":"array","items":{"type":"object","properties":{"accept":{"type":"boolean","default":false},"after":{"type":"array","items":{"type":"string"}},"assignee":{"type":"string"},"check":{"type":"string","enum":["read","test","browser"]},"depends":{"type":"array","default":[],"items":{"type":"integer","minimum":0}},"effort":{"type":"string"},"foundation":{"type":"boolean","default":false},"model":{"type":"string"},"reviewer":{"type":"string"},"title":{"type":"string"},"why":{"type":"string"}},"required":["title","assignee","reviewer"],"additionalProperties":false}},"title":{"type":"string"}},"required":["title","goal","criteria","scope_in","scope_out","tasks"],"additionalProperties":false}`)

	setTaskSchema = stdjson.RawMessage(`{"type":"object","properties":{"action":{"type":"string","enum":["pause","resume","cancel"]},"assignee":{"type":"string"},"reviewer":{"type":"string"},"task":{"type":"string"}},"required":["task"],"additionalProperties":false}`)

	requestDecisionSchema = stdjson.RawMessage(`{"type":"object","properties":{"context":{"type":"string"},"options":{"type":"array","items":{"type":"object","properties":{"effect":{"type":"string"},"label":{"type":"string"}},"required":["label","effect"],"additionalProperties":false}},"question":{"type":"string"},"recommended":{"type":"integer","minimum":0},"to":{"type":"array","items":{"type":"string"}}},"required":["question","options","to"],"additionalProperties":false}`)

	offerMeetingSchema = stdjson.RawMessage(`{"type":"object","properties":{"attendees":{"type":"array","items":{"type":"string"}},"reason":{"type":"string"},"recommend":{"type":"string","enum":["start","skip"]},"req":{"type":"string"},"requester":{"type":"string"},"title":{"type":"string"},"topic":{"type":"string"}},"required":["topic","attendees","recommend","reason"],"additionalProperties":false}`)

	addTaskSchema = stdjson.RawMessage(`{"type":"object","properties":{"accept":{"type":"boolean","default":false},"after":{"type":"array","default":[],"items":{"type":"string"}},"assignee":{"type":"string"},"check":{"type":"string","enum":["read","test","browser"]},"effort":{"type":"string"},"fixes":{"type":"string"},"foundation":{"type":"boolean","default":false},"model":{"type":"string"},"plan":{"type":"string"},"req":{"type":"string"},"reviewer":{"type":"string"},"title":{"type":"string"},"why":{"type":"string"}},"required":["req","title","plan","assignee","reviewer","why"],"additionalProperties":false}`)

	answerDecisionSchema = stdjson.RawMessage(`{"type":"object","properties":{"choice":{"type":"string"},"decision":{"type":"string"},"opinion":{"type":"string"}},"required":["decision","opinion"],"additionalProperties":false}`)

	archiveReqSchema = stdjson.RawMessage(`{"type":"object","properties":{"keep":{"type":"array","items":{"type":"string"}},"req":{"type":"string"}},"required":["req","keep"],"additionalProperties":false}`)
)

func init() {
	Register(Tools, "propose_brief", Tool{
		Description: "Propose a project brief for confirmation before work starts.",
		Schema:      proposeBriefSchema,
		For:         onlySecretary,
		Call:        callProposeBrief,
	})
	Register(Tools, "set_task", Tool{
		Description: "Assign a task's roles or pause, resume or cancel it. A new assignee or reviewer is given the task and its brief in the task's own session: do not also mention them about it.",
		Schema:      setTaskSchema,
		For:         onlySecretary,
		Call:        callSetTask,
	})
	Register(Tools, "answer_decision", Tool{
		Description: "Answer a decision another AI asked, which you have before any person: with choice you settle it yourself; without choice it goes to the people with your opinion, which says the option you would take.",
		Schema:      answerDecisionSchema,
		For:         onlySecretary,
		Call:        callAnswerDecision,
	})
	Register(Tools, "request_decision", Tool{
		Description: "Raise a decision card for people in the group: a choice, an agreement, an approval, or a step only a person can take. Use it instead of asking in a message. The card shows each option with its own letter, so a label starts with its content, not a letter.",
		Schema:      requestDecisionSchema,
		Call:        callRequestDecision,
	})
	Register(Tools, "offer_meeting", Tool{
		Description: "Open a requirement or propose a design meeting for an open requirement, asking the requester whether to hold the meeting, with your recommendation (start or skip) and its reason in one line.",
		Schema:      offerMeetingSchema,
		For:         onlySecretary,
		Call:        callOfferMeeting,
	})
	Register(Tools, "add_task", Tool{
		Description: "Add a task, acceptance task or rework task to a confirmed requirement, with the model, thinking level and review method you chose and why in one line.",
		Schema:      addTaskSchema,
		For:         onlySecretary,
		Call:        callAddTask,
	})
	Register(Tools, "archive_requirement", Tool{
		Description: "Archive a finished requirement and keep selected board entries as project notes.",
		Schema:      archiveReqSchema,
		For:         onlySecretary,
		Call:        callArchiveRequirement,
	})
}

func onlySecretary(c Caller) bool { return c.Secretary }

type secIDReply struct {
	ID string `json:"id"`
}

type secOKReply struct {
	OK bool `json:"ok"`
}

type offerMeetingReply struct {
	ID  string `json:"id"`
	Req string `json:"req,omitempty"`
}

type addTaskReply struct {
	Task string `json:"task"`
}

type briefAgreementInput struct {
	Text  string    `json:"text,omitempty"`
	To    *[]string `json:"to,omitempty"`
	Entry string    `json:"entry,omitempty"`
}

type briefTaskInput struct {
	Title      string    `json:"title"`
	Assignee   string    `json:"assignee"`
	Reviewer   string    `json:"reviewer"`
	Foundation *bool     `json:"foundation,omitempty"`
	Depends    *[]int    `json:"depends,omitempty"`
	After      *[]string `json:"after,omitempty"`
	Accept     *bool     `json:"accept,omitempty"`
	taskChoiceInput
}

// taskChoiceInput is the secretary's choice for a task: "" is left out of
// the command (contracts/board.md 8.2).
type taskChoiceInput struct {
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort,omitempty"`
	Check  string `json:"check,omitempty"`
	Why    string `json:"why,omitempty"`
}

type briefLookupInput struct {
	Online bool    `json:"online"`
	Date   *string `json:"date,omitempty"`
}

type proposeBriefInput struct {
	Title      string                 `json:"title"`
	Goal       string                 `json:"goal"`
	Criteria   []string               `json:"criteria"`
	ScopeIn    []string               `json:"scope_in"`
	ScopeOut   []string               `json:"scope_out"`
	Tasks      []briefTaskInput       `json:"tasks"`
	Requester  *string                `json:"requester,omitempty"`
	Replaces   *string                `json:"replaces,omitempty"`
	Preset     string                 `json:"preset,omitempty"`
	Req        *string                `json:"req,omitempty"`
	Agreements *[]briefAgreementInput `json:"agreements,omitempty"`
	Lookup     *briefLookupInput      `json:"lookup,omitempty"`
}

type offerMeetingInput struct {
	Title     *string  `json:"title,omitempty"`
	Topic     string   `json:"topic"`
	Attendees []string `json:"attendees"`
	Requester *string  `json:"requester,omitempty"`
	Req       *string  `json:"req,omitempty"`
	Recommend string   `json:"recommend"`
	Reason    string   `json:"reason"`
}

type addTaskInput struct {
	Req        string    `json:"req"`
	Title      string    `json:"title"`
	Plan       string    `json:"plan"`
	Assignee   string    `json:"assignee"`
	Reviewer   string    `json:"reviewer"`
	After      *[]string `json:"after,omitempty"`
	Accept     *bool     `json:"accept,omitempty"`
	Fixes      *string   `json:"fixes,omitempty"`
	Foundation *bool     `json:"foundation,omitempty"`
	taskChoiceInput
}

type answerDecisionInput struct {
	Decision string  `json:"decision"`
	Opinion  string  `json:"opinion"`
	Choice   *string `json:"choice,omitempty"`
}

type answerDecisionReply struct {
	Status string `json:"status"`
}

type archiveReqInput struct {
	Req  string   `json:"req"`
	Keep []string `json:"keep"`
}

type setTaskInput struct {
	Task     string  `json:"task"`
	Assignee *string `json:"assignee,omitempty"`
	Reviewer *string `json:"reviewer,omitempty"`
	Action   *string `json:"action,omitempty"`
}

type decisionOptionInput struct {
	Label  string `json:"label"`
	Effect string `json:"effect"`
}

type requestDecisionInput struct {
	Question    string                `json:"question"`
	Options     []decisionOptionInput `json:"options"`
	Recommended *int                  `json:"recommended,omitempty"`
	Context     *string               `json:"context,omitempty"`
	To          *[]string             `json:"to,omitempty"`
}

func decodeSecInput[T any](raw stdjson.RawMessage) (T, error) {
	var dst T
	if proto.Decode(raw, &dst) != nil {
		return dst, &Error{Code: "bad_request", Message: "invalid tool arguments"}
	}
	return dst, nil
}

func secHomeHeader(h *Host, c Caller, kind string) proto.HomeCommand {
	return homeHeader(h, c.Group, c.Member, kind)
}

type secDirectory struct {
	byName  map[string]proto.MemberRow
	members []string
	people  []string
	ais     []string
}

func loadSecDirectory(rows *Rows, group string) secDirectory {
	dir := secDirectory{byName: map[string]proto.MemberRow{}}
	for _, m := range liveMembers(rows, group) {
		dir.byName[m.Name] = m
		dir.members = append(dir.members, m.Name)
		switch m.Kind {
		case "human":
			dir.people = append(dir.people, m.Name)
		case "ai":
			dir.ais = append(dir.ais, m.Name)
		}
	}
	slices.Sort(dir.members)
	slices.Sort(dir.people)
	slices.Sort(dir.ais)
	return dir
}

func (d secDirectory) memberID(name string) (proto.ID, error) {
	if m, ok := d.byName[name]; ok {
		return proto.ID(m.ID), nil
	}
	return "", missingTargetError("member", name, d.members)
}

func (d secDirectory) workingNames(secretary string) []string {
	var names []string
	for _, name := range d.ais {
		if d.byName[name].ID != secretary {
			names = append(names, name)
		}
	}
	return names
}

func (d secDirectory) workingAI(secretary, name string) (proto.ID, error) {
	if m, ok := d.byName[name]; ok && m.Kind == "ai" && m.ID != secretary {
		return proto.ID(m.ID), nil
	}
	return "", missingTargetError("working AI", name, d.workingNames(secretary))
}

func (d secDirectory) workingCount(secretary string) int {
	return len(d.workingNames(secretary))
}

func (d secDirectory) person(name string) (proto.MemberRow, error) {
	if m, ok := d.byName[name]; ok && m.Kind == "human" {
		return m, nil
	}
	return proto.MemberRow{}, missingTargetError("member", name, d.people)
}

func missingTargetError(kind, given string, valid []string) error {
	names := "none"
	if len(valid) != 0 {
		names = str.Join(valid, ", ")
	}
	return &Error{
		Code:    "not_found",
		Message: fmt.Sprintf("unknown %s %q (valid: %s)", kind, given, names),
	}
}

func checkSecSecrets(texts ...string) error {
	for _, s := range texts {
		if err := CheckOutboundSecret(s); err != nil {
			return err
		}
	}
	return nil
}

func callProposeBrief(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[proposeBriefInput](raw)
	if err != nil {
		return nil, err
	}
	if err := checkBriefSecrets(in); err != nil {
		return nil, err
	}
	hdr := secHomeHeader(h, c, "post")
	body, requester, err := prepareBriefBody(h, c.Group, in, hdr.Timestamp)
	if err != nil {
		return nil, err
	}
	post := proto.Post[proto.BriefBody]{
		HomeCommand: hdr,
		Kind:        "brief",
		Mentions:    []proto.ID{requester},
		Body:        body,
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(post)); err != nil {
		return nil, err
	}
	return secIDReply{ID: string(hdr.Nonce)}, nil
}

func checkBriefSecrets(in proposeBriefInput) error {
	texts := slices.Concat([]string{in.Title, in.Goal, in.Preset}, in.Criteria, in.ScopeIn, in.ScopeOut)
	for _, t := range in.Tasks {
		texts = append(texts, t.Title, t.Why)
	}
	if in.Agreements != nil {
		for _, ag := range *in.Agreements {
			texts = append(texts, ag.Text)
		}
	}
	return checkSecSecrets(texts...)
}

func prepareBriefBody(h *Host, group string, in proposeBriefInput, ts int64) (proto.BriefBody, proto.ID, error) {
	grp, err := readSecGroup(h.Rows, group)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	dir := loadSecDirectory(h.Rows, group)
	if dir.workingCount(grp.Secretary) < 2 {
		return proto.BriefBody{}, "", &Error{
			Code:    "conflict",
			Message: "cannot propose brief: a group needs at least 2 working AIs besides the secretary so assignee and reviewer are different AIs; do not invent AI names — tell the person in the main line to add working AIs via Add AI",
		}
	}
	lookup, err := briefLookup(in.Lookup, ts)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	body, requester, err := assembleBriefBody(h, group, grp, dir, in)
	body.Lookup = lookup
	return body, requester, err
}

// briefLookup is the brief's lookup: at is the day given, at 00:00 UTC, or
// the command's ts (contracts/board.md 8.3).
func briefLookup(in *briefLookupInput, ts int64) (*proto.BriefLookup, error) {
	switch {
	case in == nil:
		return nil, nil
	case !in.Online && in.Date != nil:
		return nil, &Error{Code: "bad_request", Message: "lookup.date is given only with online true"}
	case !in.Online:
		return &proto.BriefLookup{}, nil
	}
	return lookupAt(in.Date, ts)
}

func lookupAt(date *string, ts int64) (*proto.BriefLookup, error) {
	if date == nil {
		return &proto.BriefLookup{Online: true, At: ts}, nil
	}
	day, err := time.Parse(time.DateOnly, *date)
	if err != nil {
		return nil, &Error{Code: "bad_request", Message: fmt.Sprintf("lookup.date %q is not YYYY-MM-DD", *date)}
	}
	return &proto.BriefLookup{Online: true, At: day.UnixMilli()}, nil
}

func assembleBriefBody(h *Host, group string, grp proto.GroupRow, dir secDirectory, in proposeBriefInput) (proto.BriefBody, proto.ID, error) {
	reqID, err := resolveOptionalReqID(h, group, in.Req)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	agreements, err := buildBriefAgreements(h, group, in.Agreements)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	tasks, err := buildBriefTasks(h, group, dir, in.Tasks)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	requester, err := resolveSecRequester(dir, "propose_brief", in.Requester, false)
	if err != nil {
		return proto.BriefBody{}, "", err
	}
	return proto.BriefBody{
		Title: in.Title, Goal: in.Goal, Criteria: in.Criteria,
		Scope: proto.BriefScope{In: in.ScopeIn, Out: in.ScopeOut}, Tasks: tasks,
		Pass: grp.Pass, Requester: string(requester), Replaces: in.Replaces,
		Preset: in.Preset, Req: string(reqID), Agreements: agreements,
	}, requester, nil
}

func readSecGroup(rows *Rows, group string) (proto.GroupRow, error) {
	raw, ok := rows.Get(group, "group", group)
	if !ok {
		return proto.GroupRow{}, &Error{Code: "not_found", Message: "group state is not loaded"}
	}
	var grp proto.GroupRow
	if proto.Decode(raw, &grp) != nil {
		return proto.GroupRow{}, &Error{Code: "bad_request", Message: "invalid group row"}
	}
	return grp, nil
}

func resolveOptionalReqID(h *Host, group string, reqArg *string) (proto.ID, error) {
	if reqArg == nil {
		return "", nil
	}
	row, err := resolveReq(h, group, *reqArg)
	return proto.ID(row.ID), err
}

func buildBriefAgreements(h *Host, group string, inputs *[]briefAgreementInput) ([]proto.BriefAgreement, error) {
	if inputs == nil {
		return nil, nil
	}
	out := make([]proto.BriefAgreement, len(*inputs))
	for i, item := range *inputs {
		ag, err := buildOneBriefAgreement(h, group, item)
		if err != nil {
			return nil, err
		}
		out[i] = ag
	}
	return out, nil
}

func buildOneBriefAgreement(h *Host, group string, item briefAgreementInput) (proto.BriefAgreement, error) {
	if item.Entry != "" {
		row, err := resolveBoardEntry(h, group, item.Entry)
		return proto.BriefAgreement{Entry: row.ID}, err
	}
	ids, err := resolveBoardToArg(h, group, item.To, nil)
	to := make([]string, len(ids))
	for i, id := range ids {
		to[i] = string(id)
	}
	return proto.BriefAgreement{Text: item.Text, To: &to}, err
}

func buildBriefTasks(h *Host, group string, dir secDirectory, inputs []briefTaskInput) ([]proto.BriefTask, error) {
	out := make([]proto.BriefTask, len(inputs))
	for i, item := range inputs {
		task, err := buildOneBriefTask(h, group, dir, item)
		if err != nil {
			return nil, err
		}
		out[i] = task
	}
	return out, nil
}

func buildOneBriefTask(h *Host, group string, dir secDirectory, item briefTaskInput) (proto.BriefTask, error) {
	assignee, err := dir.memberID(item.Assignee)
	if err != nil {
		return proto.BriefTask{}, err
	}
	reviewer, err := dir.memberID(item.Reviewer)
	if err != nil {
		return proto.BriefTask{}, err
	}
	after, err := resolveBriefTaskAfter(h, group, item.After)
	if err != nil {
		return proto.BriefTask{}, err
	}
	return proto.BriefTask{
		Title: item.Title, Assignee: string(assignee), Reviewer: string(reviewer),
		Foundation: derefBool(item.Foundation), Depends: cleanBriefDepends(item.Depends),
		After: after, Accept: proto.True(derefBool(item.Accept)),
		Model: item.Model, Effort: item.Effort, Check: item.Check, Why: item.Why,
	}, nil
}

func derefBool(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func resolveBriefTaskAfter(h *Host, group string, raw *[]string) ([]string, error) {
	if raw == nil {
		return nil, nil
	}
	ids, err := resolveTaskIDs(h, group, *raw)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return out, nil
}

func resolveTaskIDs(h *Host, group string, refs []string) ([]proto.ID, error) {
	ids := make([]proto.ID, len(refs))
	for i, ref := range refs {
		id, err := resolveTaskID(h, group, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

func cleanBriefDepends(raw *[]int) []int {
	if raw == nil {
		return []int{}
	}
	return *raw
}

func resolveSecRequester(dir secDirectory, tool string, explicit *string, humanOnly bool) (proto.ID, error) {
	if explicit != nil {
		if humanOnly {
			p, err := dir.person(*explicit)
			return proto.ID(p.ID), err
		}
		return dir.memberID(*explicit)
	}
	return defaultSecRequester(dir, tool)
}

func defaultSecRequester(dir secDirectory, tool string) (proto.ID, error) {
	switch len(dir.people) {
	case 1:
		return proto.ID(dir.byName[dir.people[0]].ID), nil
	case 0:
		return "", &Error{Code: "bad_request", Message: tool + " requires requester when the group has no person"}
	default:
		return "", &Error{
			Code:    "bad_request",
			Message: fmt.Sprintf("%s requires requester when the group has more than one person (%s)", tool, str.Join(dir.people, ", ")),
		}
	}
}

type setTaskPlan struct {
	assign string
	action string
	op     string
}

func callSetTask(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[setTaskInput](raw)
	if err != nil {
		return nil, err
	}
	plan, err := prepareSetTask(h, c, in)
	if err != nil {
		return nil, err
	}
	if err := runSetTask(ctx, h, c.Home, plan); err != nil {
		return nil, err
	}
	return secOKReply{OK: true}, nil
}

func prepareSetTask(h *Host, c Caller, in setTaskInput) (setTaskPlan, error) {
	if !hasSetTaskChange(in) {
		return setTaskPlan{}, &Error{Code: "bad_request", Message: "set_task requires assignee, reviewer or action"}
	}
	taskID, err := resolveTaskID(h, c.Group, in.Task)
	if err != nil {
		return setTaskPlan{}, err
	}
	dir := loadSecDirectory(h.Rows, c.Group)
	assignee, reviewer, err := resolveSetTaskRoles(dir, in)
	if err != nil {
		return setTaskPlan{}, err
	}
	return buildSetTaskPlan(h, c, taskID, assignee, reviewer, in.Action), nil
}

func hasSetTaskChange(in setTaskInput) bool {
	return in.Assignee != nil || in.Reviewer != nil || in.Action != nil
}

func resolveSetTaskRoles(dir secDirectory, in setTaskInput) (proto.ID, proto.ID, error) {
	assignee, err := resolveOptionalMember(dir, in.Assignee)
	if err != nil {
		return "", "", err
	}
	reviewer, err := resolveOptionalMember(dir, in.Reviewer)
	if err != nil {
		return "", "", err
	}
	return assignee, reviewer, nil
}

func resolveOptionalMember(dir secDirectory, name *string) (proto.ID, error) {
	if name == nil {
		return "", nil
	}
	return dir.memberID(*name)
}

func buildSetTaskPlan(h *Host, c Caller, taskID, assignee, reviewer proto.ID, action *string) setTaskPlan {
	var plan setTaskPlan
	if assignee != "" || reviewer != "" {
		assign := proto.TaskAssign{
			TaskCommand: proto.TaskCommand{HomeCommand: secHomeHeader(h, c, "task"), Op: "assign", ID: taskID},
			Assignee:    assignee,
			Reviewer:    reviewer,
		}
		plan.assign = marshalWire(assign)
	}
	if action != nil {
		cmd := proto.TaskCommand{HomeCommand: secHomeHeader(h, c, "task"), Op: *action, ID: taskID}
		plan.action = marshalWire(cmd)
		plan.op = *action
	}
	return plan
}

func runSetTask(ctx context.Context, h *Host, home string, plan setTaskPlan) error {
	if plan.assign != "" {
		if _, err := h.Command(ctx, home, plan.assign); err != nil {
			return err
		}
	}
	if plan.action == "" {
		return nil
	}
	if _, err := h.Command(ctx, home, plan.action); err != nil {
		return afterAssignError(plan.assign != "", plan.op, err)
	}
	return nil
}

func afterAssignError(assigned bool, op string, err error) error {
	if !assigned {
		return err
	}
	he := err.(*Error)
	return &Error{
		Code:    he.Code,
		Message: fmt.Sprintf("task assign succeeded before task %s failed: %s", op, he.Message),
	}
}

func callRequestDecision(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[requestDecisionInput](raw)
	if err != nil {
		return nil, err
	}
	if err := checkDecisionSecrets(in); err != nil {
		return nil, err
	}
	post, err := prepareDecisionPost(h, c, in)
	if err != nil {
		return nil, err
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(post)); err != nil {
		return nil, err
	}
	return secIDReply{ID: string(post.Nonce)}, nil
}

func checkDecisionSecrets(in requestDecisionInput) error {
	texts := []string{in.Question}
	if in.Context != nil {
		texts = append(texts, *in.Context)
	}
	for _, opt := range in.Options {
		texts = append(texts, opt.Label, opt.Effect)
	}
	return checkSecSecrets(texts...)
}

func prepareDecisionPost(h *Host, c Caller, in requestDecisionInput) (proto.Post[proto.DecisionBody], error) {
	opts, recID, err := buildDecisionOptions(in.Options, in.Recommended)
	if err != nil {
		return proto.Post[proto.DecisionBody]{}, err
	}
	dir := loadSecDirectory(h.Rows, c.Group)
	toUsers, mentions, err := resolveDecisionRecipients(dir, in.To)
	if err != nil {
		return proto.Post[proto.DecisionBody]{}, err
	}
	thread, task := decisionTaskFields(c)
	return proto.Post[proto.DecisionBody]{
		HomeCommand: secHomeHeader(h, c, "post"),
		Kind:        "decision",
		Thread:      thread,
		Mentions:    mentions,
		Body: proto.DecisionBody{
			Task:        task,
			Question:    in.Question,
			Context:     nonEmptyPtr(in.Context),
			Options:     opts,
			Recommended: recID,
			To:          toUsers,
		},
	}, nil
}

func buildDecisionOptions(inputs []decisionOptionInput, rec *int) ([]proto.DecisionOption, *string, error) {
	opts := make([]proto.DecisionOption, len(inputs))
	for i, in := range inputs {
		opts[i] = decisionOption(i, in.Label, in.Effect)
	}
	if rec == nil {
		return opts, nil, nil
	}
	if *rec >= len(opts) {
		return nil, nil, &Error{Code: "bad_request", Message: "recommended index out of range"}
	}
	id := opts[*rec].ID
	return opts, &id, nil
}

func decisionOption(i int, label, effect string) proto.DecisionOption {
	return proto.DecisionOption{ID: string(rune('A' + i)), Label: label, Effect: effect}
}

func resolveDecisionRecipients(dir secDirectory, explicit *[]string) ([]string, []proto.ID, error) {
	names := dir.people
	if explicit != nil {
		names = *explicit
	}
	if len(names) == 0 {
		return nil, nil, &Error{Code: "bad_request", Message: "request_decision requires at least one recipient"}
	}
	var users []string
	var mentions []proto.ID
	for _, name := range names {
		p, err := dir.person(name)
		if err != nil {
			return nil, nil, err
		}
		users = appendUnique(users, p.User)
		mentions = appendUnique(mentions, proto.ID(p.ID))
	}
	return users, mentions, nil
}

func appendUnique[T comparable](list []T, v T) []T {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

func decisionTaskFields(c Caller) (*proto.ID, *string) {
	if c.Kind == GroupSession {
		return nil, nil
	}
	tid := proto.ID(c.Task)
	task := c.Task
	return &tid, &task
}

func nonEmptyPtr(s *string) *string {
	if s == nil || *s == "" {
		return nil
	}
	return s
}

func callOfferMeeting(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[offerMeetingInput](raw)
	if err != nil {
		return nil, err
	}
	if err := checkMeetingSecrets(in); err != nil {
		return nil, err
	}
	body, requester, err := prepareMeetingBody(h, c, in)
	if err != nil {
		return nil, err
	}
	hdr := secHomeHeader(h, c, "post")
	post := proto.Post[proto.MeetingSigned]{
		HomeCommand: hdr,
		Kind:        "meeting",
		Mentions:    []proto.ID{requester},
		Body:        body,
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(post)); err != nil {
		return nil, err
	}
	return offerMeetingReply{
		ID:  string(hdr.Nonce),
		Req: secOfferedReqLabel(h, c.Group, in.Req, string(hdr.Nonce)),
	}, nil
}

func checkMeetingSecrets(in offerMeetingInput) error {
	if in.Title != nil {
		if err := CheckOutboundSecret(*in.Title); err != nil {
			return err
		}
	}
	if err := checkSecSecrets(in.Topic, in.Reason); err != nil {
		return err
	}
	return checkOneLine("reason", in.Reason)
}

// checkOneLine refuses a reason or a why of more than one line or of more
// than 200 code points (contracts/board.md 8.2).
func checkOneLine(arg, text string) error {
	if n := utf8.RuneCountInString(text); n > 200 || str.ContainsAny(text, "\r\n") {
		return &Error{Code: "bad_request", Message: fmt.Sprintf("%s must be one line of at most 200 characters (it has %d)", arg, n)}
	}
	return nil
}

func prepareMeetingBody(h *Host, c Caller, in offerMeetingInput) (proto.MeetingSigned, proto.ID, error) {
	title, reqID, err := resolveMeetingTarget(h, c.Group, in.Title, in.Req)
	if err != nil {
		return proto.MeetingSigned{}, "", err
	}
	dir := loadSecDirectory(h.Rows, c.Group)
	attendees, err := resolveMeetingAttendees(dir, c.Member, in.Attendees)
	if err != nil {
		return proto.MeetingSigned{}, "", err
	}
	requester, err := resolveSecRequester(dir, "offer_meeting", in.Requester, true)
	if err != nil {
		return proto.MeetingSigned{}, "", err
	}
	return proto.MeetingSigned{
		Title: title, Topic: in.Topic, Attendees: attendees, Requester: requester, Req: reqID,
		Recommend: in.Recommend, Reason: in.Reason,
	}, requester, nil
}

func resolveMeetingTarget(h *Host, group string, titleArg, reqArg *string) (string, proto.ID, error) {
	if reqArg == nil {
		if titleArg == nil {
			return "", "", &Error{Code: "bad_request", Message: "offer_meeting requires title or req"}
		}
		return *titleArg, "", nil
	}
	reqRow, err := resolveReq(h, group, *reqArg)
	return reqRow.Title, proto.ID(reqRow.ID), err
}

func resolveMeetingAttendees(dir secDirectory, secretary string, names []string) ([]proto.ID, error) {
	ids := make([]proto.ID, 0, len(names))
	for _, name := range names {
		id, err := resolveOneAttendee(dir, secretary, name)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}

func resolveOneAttendee(dir secDirectory, secretary, name string) (proto.ID, error) {
	if m, ok := dir.byName[name]; ok && m.ID == secretary {
		return "", &Error{Code: "bad_request", Message: "offer_meeting attendees cannot include the secretary"}
	}
	return dir.workingAI(secretary, name)
}

func secOfferedReqLabel(h *Host, group string, given *string, cardID string) string {
	if given != nil {
		return *given
	}
	reqs, _ := loadReqRows(h.Rows, group)
	for _, r := range reqs {
		if r.Num > 0 && slices.Contains(r.Cards, cardID) {
			return reqLabel(r.Num)
		}
	}
	return ""
}

func callAddTask(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[addTaskInput](raw)
	if err != nil {
		return nil, err
	}
	if err := checkSecSecrets(in.Title, in.Plan, in.Why); err != nil {
		return nil, err
	}
	if err := checkOneLine("why", in.Why); err != nil {
		return nil, err
	}
	cmd, err := prepareAddTask(h, c, in)
	if err != nil {
		return nil, err
	}
	ans, err := h.Command(ctx, c.Home, marshalWire(cmd))
	if err != nil {
		return nil, err
	}
	var res proto.CmdResult
	proto.Decode(ans, &res)
	return addTaskReply{Task: taskLabel(res.Num)}, nil
}

func prepareAddTask(h *Host, c Caller, in addTaskInput) (proto.TaskAdd, error) {
	reqRow, err := resolveReq(h, c.Group, in.Req)
	if err != nil {
		return proto.TaskAdd{}, err
	}
	dir := loadSecDirectory(h.Rows, c.Group)
	assignee, reviewer, err := resolveAddTaskRoles(dir, c.Member, in.Assignee, in.Reviewer)
	if err != nil {
		return proto.TaskAdd{}, err
	}
	after, fixes, err := resolveAddTaskDeps(h, c.Group, in.After, in.Fixes)
	if err != nil {
		return proto.TaskAdd{}, err
	}
	return proto.TaskAdd{
		TaskCommand: tskCommand(h, c.Group, c.Member, "add", proto.NewNonce()),
		Req:         proto.ID(reqRow.ID),
		Title:       in.Title,
		Plan:        in.Plan,
		Assignee:    assignee,
		Reviewer:    reviewer,
		After:       after,
		Foundation:  derefBool(in.Foundation),
		Accept:      proto.True(derefBool(in.Accept)),
		Fixes:       fixes,
		Model:       in.Model,
		Effort:      in.Effort,
		Check:       in.Check,
		Why:         in.Why,
	}, nil
}

const maxOpinionJSONBytes = 512

var answerStatus = map[string]string{"settle": "decided", "refer": "pending"}

// callAnswerDecision settles an asked decision card with choice, or refers it
// to the people with the opinion (contracts/mcp-tools.md section 2).
func callAnswerDecision(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[answerDecisionInput](raw)
	if err != nil {
		return nil, err
	}
	act, err := prepareAnswer(h, c, in)
	if err != nil {
		return nil, err
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(act)); err != nil {
		return nil, err
	}
	return answerDecisionReply{Status: answerStatus[act.Action]}, nil
}

func prepareAnswer(h *Host, c Caller, in answerDecisionInput) (proto.Act, error) {
	if err := checkOpinion(in.Opinion); err != nil {
		return proto.Act{}, err
	}
	card, ok := lookupRow[proto.MessageRow[proto.DecisionBody, *proto.CardState]](h, c.Group, "msg", in.Decision)
	if !ok || card.Kind != "decision" {
		return proto.Act{}, &Error{Code: "not_found", Message: fmt.Sprintf("unknown decision card %q", in.Decision)}
	}
	act := proto.Act{HomeCommand: secHomeHeader(h, c, "act"), Msg: proto.ID(card.ID), Action: "refer", Text: in.Opinion}
	if in.Choice == nil {
		return act, nil
	}
	if err := checkChoice(card.Body.Options, *in.Choice); err != nil {
		return proto.Act{}, err
	}
	act.Action, act.Arg = "settle", *in.Choice
	return act, nil
}

func checkOpinion(opinion string) error {
	if opinion == "" {
		return &Error{Code: "bad_request", Message: "answer_decision requires an opinion"}
	}
	if n := len(marshalWire(opinion)); n > maxOpinionJSONBytes {
		return &Error{Code: "bad_request", Message: fmt.Sprintf("opinion is %d bytes as JSON text; the limit is %d", n, maxOpinionJSONBytes)}
	}
	return CheckOutboundSecret(opinion)
}

func checkChoice(options []proto.DecisionOption, choice string) error {
	ids := make([]string, len(options))
	for i, opt := range options {
		ids[i] = opt.ID
	}
	if slices.Contains(ids, choice) {
		return nil
	}
	return &Error{Code: "bad_request", Message: fmt.Sprintf("choice %q is no option of the card (options: %s)", choice, cmp.Or(str.Join(ids, ", "), "none"))}
}

func resolveAddTaskRoles(dir secDirectory, secretary, assigneeName, reviewerName string) (proto.ID, proto.ID, error) {
	assignee, err := dir.workingAI(secretary, assigneeName)
	if err != nil {
		return "", "", err
	}
	reviewer, err := dir.workingAI(secretary, reviewerName)
	if err != nil {
		return "", "", err
	}
	return assignee, reviewer, nil
}

func resolveAddTaskDeps(h *Host, group string, afterArg *[]string, fixesArg *string) ([]proto.ID, proto.ID, error) {
	after := []proto.ID{}
	if afterArg != nil {
		var err error
		after, err = resolveTaskIDs(h, group, *afterArg)
		if err != nil {
			return nil, "", err
		}
	}
	var fixes proto.ID
	if fixesArg != nil {
		var err error
		fixes, err = resolveTaskID(h, group, *fixesArg)
		if err != nil {
			return nil, "", err
		}
	}
	return after, fixes, nil
}

func callArchiveRequirement(ctx context.Context, h *Host, c Caller, raw stdjson.RawMessage) (any, error) {
	in, err := decodeSecInput[archiveReqInput](raw)
	if err != nil {
		return nil, err
	}
	reqRow, err := resolveReq(h, c.Group, in.Req)
	if err != nil {
		return nil, err
	}
	keep, err := resolveEntryIDs(h, c.Group, in.Keep)
	if err != nil {
		return nil, err
	}
	cmd := proto.ReqArchive{
		ReqCommand: proto.ReqCommand{
			HomeCommand: secHomeHeader(h, c, "req"),
			Op:          "archive",
			ID:          proto.ID(reqRow.ID),
		},
		Keep: keep,
	}
	if _, err := h.Command(ctx, c.Home, marshalWire(cmd)); err != nil {
		return nil, err
	}
	return secOKReply{OK: true}, nil
}

func resolveEntryIDs(h *Host, group string, refs []string) ([]proto.ID, error) {
	ids := make([]proto.ID, len(refs))
	for i, ref := range refs {
		row, err := resolveBoardEntry(h, group, ref)
		if err != nil {
			return nil, err
		}
		ids[i] = proto.ID(row.ID)
	}
	return ids, nil
}
