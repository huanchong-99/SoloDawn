package host

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const (
	boardGroupAgreements = "Agreements"
	boardGroupDecisions  = "Decisions"
	boardGroupQuestions  = "Questions"
	boardGroupBlocked    = "Blocked"
	boardGroupClaims     = "Claims"
	boardGroupDone       = "Done"
)

var boardGroupRank = map[string]int{
	boardGroupAgreements: 0,
	boardGroupDecisions:  1,
	boardGroupQuestions:  2,
	boardGroupBlocked:    3,
	boardGroupClaims:     4,
	boardGroupDone:       5,
}

var boardKindGroup = map[string]string{
	"agreement": boardGroupAgreements,
	"decision":  boardGroupDecisions,
	"question":  boardGroupQuestions,
	"blocked":   boardGroupBlocked,
	"claim":     boardGroupClaims,
}

type boardReview struct {
	Score int `json:"score"`
	Pass  int `json:"pass"`
	Round int `json:"round"`
}

// boardEntry represents either a mapped task row (IsTask true) or a written
// board row (IsTask false), per contracts/board.md section 3.1.
//
// Frozen API fields for Unit HC (contracts/drivers.md section 3.1) and
// board_read (contracts/board.md section 8.1):
//   - Identity & kind: ID ("E-<pos>" or "T-<num>"), RawID, IsTask, Pos, Num,
//     Seq, Group, Kind, Status.
//   - Text & display: Title (task title), Text (written text or full §3.1
//     task line), Words (§3.1 right-hand status phrase for tasks), Plain (true
//     when a task fell outside M1-M23 and renders "T-<n> <title> · <state>").
//   - Actors & time: ByID, By, ReviewerID, Reviewer, At.
//   - Entry links & results: Task ("T-<num>"), TaskID, What, Wait ("E-<pos>"),
//     WaitID, WaitHolder, Refs, RefIDs, To, ToIDs, Approved, Why.
//   - Task metadata: Accept, Fixes ("T-<num>"), FixesID, Depends, Review,
//     Branch, Commit.
type boardEntry struct {
	ID         string
	RawID      string
	IsTask     bool
	Pos        int64
	Num        int
	Seq        int64
	Group      string
	Kind       string
	Status     string
	Title      string
	Text       string
	Words      string
	Plain      bool
	ByID       string
	By         string
	ReviewerID string
	Reviewer   string
	At         int64
	Task       string
	TaskID     string
	What       string
	Wait       string
	WaitID     string
	WaitHolder string
	Refs       []string
	RefIDs     []string
	To         []string
	ToIDs      []string
	Approved   string
	Why        string
	Accept     bool
	Fixes      string
	FixesID    string
	Depends    []string
	Review     *boardReview
	Branch     string
	Commit     string
}

type boardMembers struct {
	byID      map[string]string
	humanUser map[string]string
	ai        map[string]proto.AIMemberRow
}

type boardSnapshot struct {
	group       string
	limits      proto.Limits
	members     boardMembers
	reqsByID    map[string]proto.ReqRow
	tasks       []proto.TaskRow
	tasksByID   map[string]proto.TaskRow
	taskLabels  map[string]string
	boards      []proto.BoardRow
	boardsByID  map[string]proto.BoardRow
	boardLabels map[string]string
}

// entryLabel formats a written board entry label ("E-<pos>").
func entryLabel(pos int64) string {
	return "E-" + strconv.FormatInt(pos, 10)
}

// reqLabel formats a requirement section label ("General" for num 0, else "REQ-<num>").
func reqLabel(num int) string {
	if num == 0 {
		return "General"
	}
	return "REQ-" + strconv.Itoa(num)
}

func quoteBoard(s string) string {
	return `"` + oneLine(s) + `"`
}

// boardEntries returns open written entries and active, queued, paused, failed,
// or done tasks of req in group, ordered per contracts/board.md sections 8.1
// and 9.2. General is selected when req is "" or equals group.
func boardEntries(h *Host, group, req string) []boardEntry {
	return boardEntriesWithOptions(h, group, req, nil, false, false)
}

// boardEntriesAll returns all entries of req in group, including closed and
// vetoed written entries as well as cancelled tasks.
func boardEntriesAll(h *Host, group, req string) []boardEntry {
	return boardEntriesWithOptions(h, group, req, nil, false, true)
}

// boardEntriesWithBoards renders entries using caller-supplied board rows (such
// as fetched rows for an archived requirement) alongside state rows from h.Rows.
func boardEntriesWithBoards(h *Host, group, req string, boards []proto.BoardRow, includeClosed bool) []boardEntry {
	return boardEntriesWithOptions(h, group, req, boards, true, includeClosed)
}

func boardEntriesWithOptions(h *Host, group, req string, fetchedBoards []proto.BoardRow, hasFetchedBoards, includeClosed bool) []boardEntry {
	snap := loadBoardSnapshot(h, group, fetchedBoards, hasFetchedBoards)
	entries := appendTaskEntries(nil, snap, group, req, includeClosed)
	entries = appendBoardRowEntries(entries, snap, group, req, includeClosed)
	slices.SortFunc(entries, compareBoardEntries)
	return entries
}

func appendTaskEntries(dst []boardEntry, snap boardSnapshot, group, req string, includeClosed bool) []boardEntry {
	for _, task := range snap.tasks {
		if !matchesBoardReq(task.Req, group, req) {
			continue
		}
		entry := mapTaskEntry(snap, task)
		if includeClosed || entry.Status != "closed" {
			dst = append(dst, entry)
		}
	}
	return dst
}

func appendBoardRowEntries(dst []boardEntry, snap boardSnapshot, group, req string, includeClosed bool) []boardEntry {
	for _, row := range snap.boards {
		if !matchesBoardReq(row.Req, group, req) {
			continue
		}
		if includeClosed || isOpenBoardStatus(row.Status) {
			dst = append(dst, mapBoardRow(snap, row))
		}
	}
	return dst
}

func isOpenBoardStatus(status string) bool {
	return status != "closed" && status != "vetoed"
}

func compareBoardEntries(a, b boardEntry) int {
	if r := cmp.Compare(boardGroupRank[a.Group], boardGroupRank[b.Group]); r != 0 {
		return r
	}
	if a.IsTask != b.IsTask {
		if a.IsTask {
			return -1
		}
		return 1
	}
	if a.IsTask {
		return cmp.Compare(a.Num, b.Num)
	}
	return cmp.Compare(a.Pos, b.Pos)
}

func loadBoardSnapshot(h *Host, group string, fetchedBoards []proto.BoardRow, hasFetchedBoards bool) boardSnapshot {
	tasks := liveTasks(h, group)
	tasksByID := make(map[string]proto.TaskRow, len(tasks))
	tLabels := make(map[string]string, len(tasks))
	for _, t := range tasks {
		tasksByID[t.ID] = t
		tLabels[t.ID] = taskLabel(t.Num)
	}
	liveBoards, boardsByID, bLabels := loadLiveBoards(h.Rows, group)
	boards := liveBoards
	if hasFetchedBoards {
		boards = fetchedBoards
		indexBoardRows(fetchedBoards, boardsByID, bLabels)
	}
	_, reqsByID := loadReqRows(h.Rows, group)
	return boardSnapshot{
		group:       group,
		limits:      loadBoardLimits(h.Rows, group),
		members:     loadBoardMembers(h.Rows, group),
		reqsByID:    reqsByID,
		tasks:       tasks,
		tasksByID:   tasksByID,
		taskLabels:  tLabels,
		boards:      boards,
		boardsByID:  boardsByID,
		boardLabels: bLabels,
	}
}

func loadLiveBoards(rows *Rows, group string) ([]proto.BoardRow, map[string]proto.BoardRow, map[string]string) {
	var list []proto.BoardRow
	byID := map[string]proto.BoardRow{}
	labels := map[string]string{}
	for _, raw := range rows.Of(group, "board") {
		var b proto.BoardRow
		if proto.Decode(raw, &b) == nil {
			list = append(list, b)
			byID[b.ID] = b
			labels[b.ID] = entryLabel(b.Pos)
		}
	}
	slices.SortFunc(list, compareBoardPos)
	return list, byID, labels
}

func compareBoardPos(a, b proto.BoardRow) int {
	return cmp.Compare(a.Pos, b.Pos)
}

func indexBoardRows(rows []proto.BoardRow, byID map[string]proto.BoardRow, labels map[string]string) {
	for _, b := range rows {
		byID[b.ID] = b
		labels[b.ID] = entryLabel(b.Pos)
	}
}

func loadReqRows(rows *Rows, group string) ([]proto.ReqRow, map[string]proto.ReqRow) {
	var list []proto.ReqRow
	byID := map[string]proto.ReqRow{}
	for _, raw := range rows.Of(group, "req") {
		var r proto.ReqRow
		if proto.Decode(raw, &r) == nil {
			list = append(list, r)
			byID[r.ID] = r
		}
	}
	slices.SortFunc(list, compareReqNum)
	return list, byID
}

func compareReqNum(a, b proto.ReqRow) int {
	return cmp.Compare(a.Num, b.Num)
}

func loadBoardLimits(rows *Rows, group string) proto.Limits {
	raw, ok := rows.Get(group, "group", group)
	if !ok {
		return proto.Limits{}
	}
	var grp proto.GroupRow
	if proto.Decode(raw, &grp) != nil {
		return proto.Limits{}
	}
	return grp.Limits
}

func loadBoardMembers(rows *Rows, group string) boardMembers {
	bm := boardMembers{
		byID:      map[string]string{},
		humanUser: map[string]string{},
		ai:        map[string]proto.AIMemberRow{},
	}
	for _, raw := range rows.Of(group, "member") {
		recordBoardMember(&bm, raw)
	}
	return bm
}

func recordBoardMember(bm *boardMembers, raw []byte) {
	var m proto.MemberRow
	if proto.Decode(raw, &m) != nil {
		return
	}
	bm.byID[m.ID] = m.Name
	if m.Kind == "human" {
		bm.humanUser[m.User] = m.Name
		return
	}
	var ai proto.AIMemberRow
	if proto.Decode(raw, &ai) == nil {
		bm.ai[m.ID] = ai
	}
}

func matchesBoardReq(rowReq, group, req string) bool {
	if req == "" || req == group {
		return rowReq == "" || rowReq == group
	}
	return rowReq == req
}

func (s boardSnapshot) memberName(id string) string {
	return cmp.Or(s.members.byID[id], id)
}

func (s boardSnapshot) userDisplayName(userID string) string {
	return cmp.Or(s.members.humanUser[userID], userID)
}

func (s boardSnapshot) taskLabelIfSet(id string) string {
	if id == "" {
		return ""
	}
	return cmp.Or(s.taskLabels[id], id)
}

func (s boardSnapshot) resolveRefs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = cmp.Or(s.boardLabels[id], s.taskLabels[id], id)
	}
	return out
}

func (s boardSnapshot) resolveMembers(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = s.memberName(id)
	}
	return out
}

func mapTaskEntry(snap boardSnapshot, task proto.TaskRow) boardEntry {
	group, kind, status, words, plain := classifyTask(snap, task)
	entry := boardEntry{
		ID:         taskLabel(task.Num),
		RawID:      task.ID,
		IsTask:     true,
		Num:        task.Num,
		Seq:        task.Seq,
		Group:      group,
		Kind:       kind,
		Status:     status,
		Title:      task.Title,
		Words:      words,
		Plain:      plain,
		ByID:       task.Assignee,
		By:         snap.memberName(task.Assignee),
		ReviewerID: task.Reviewer,
		Reviewer:   snap.memberName(task.Reviewer),
		Accept:     bool(task.Accept),
		FixesID:    task.Fixes,
		Fixes:      snap.taskLabelIfSet(task.Fixes),
		Depends:    slices.Clone(task.Depends),
		Branch:     task.Branch,
		Commit:     task.Commit,
	}
	if task.Review != nil {
		entry.Review = &boardReview{Score: task.Review.Score, Pass: task.Pass, Round: task.Review.Round}
	}
	if plain {
		entry.Text = fmt.Sprintf("%s %s · %s", entry.ID, oneLine(entry.Title), oneLine(task.State))
	} else {
		entry.Text = boardTaskLine(entry, "")
	}
	return entry
}

// boardTaskLine formats the section 3.1 task line for Unit HC, substituting
// "you" for viewerID when non-empty. Entries outside M1-M23 keep their plain
// fallback line without quotes or parties.
func boardTaskLine(e boardEntry, viewerID string) string {
	if e.Plain {
		return e.Text
	}
	head := fmt.Sprintf("%s %s · %s", e.ID, quoteBoard(e.Title), formatBoardParty(e.ByID, e.By, viewerID))
	if e.ReviewerID != "" {
		head += ", review " + formatBoardParty(e.ReviewerID, e.Reviewer, viewerID)
	}
	return head + " · " + e.Words
}

func formatBoardParty(id, name, viewerID string) string {
	if viewerID != "" && id == viewerID {
		return "you"
	}
	return quoteBoard(name)
}

func fallbackTask(group, kind, status, state string) (string, string, string, string, bool) {
	return group, kind, status, state, true
}

func classifyTask(snap boardSnapshot, task proto.TaskRow) (group, kind, status, words string, plain bool) {
	switch task.State {
	case "active":
		return classifyActiveTask(snap, task)
	case "queued":
		return taskQueuedEntry(snap, task)
	case "paused":
		return taskPausedEntry(snap, task)
	case "failed":
		return boardGroupBlocked, "blocked", "open", "stopped; waits for a person", false
	default:
		return classifyFinishedOrUnknownTask(snap, task)
	}
}

func classifyFinishedOrUnknownTask(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	switch task.State {
	case "done":
		return taskDoneEntry(snap, task)
	case "cancelled":
		return boardGroupClaims, "claim", "closed", taskCancelledWords(task), false
	default:
		return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
	}
}

func classifyActiveTask(snap boardSnapshot, task proto.TaskRow) (group, kind, status, words string, plain bool) {
	if task.Wait != nil {
		return taskActiveWaitEntry(snap, task)
	}
	if task.Step == "review" && task.Reviewer != "" {
		return boardGroupClaims, "claim", "open", "submitted · in review by " + quoteBoard(snap.memberName(task.Reviewer)), false
	}
	if task.Step == "work" {
		return boardGroupClaims, "claim", "open", activeWorkWords(snap, task), false
	}
	return fallbackTask(boardGroupClaims, "claim", "open", task.State)
}

func activeWorkWords(snap boardSnapshot, task proto.TaskRow) string {
	if task.Review != nil && !task.Review.OK {
		return fmt.Sprintf("sent back · %d of %d · round %d of %d", task.Review.Score, task.Pass, task.Review.Failed, snap.limits.ReviewRounds)
	}
	return "working"
}

func taskDoneEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	words, ok := taskDoneOutcome(snap, task)
	if !ok {
		return fallbackTask(boardGroupDone, "done", "open", task.State)
	}
	return boardGroupDone, "done", "open", appendDoneDetails(words, task), false
}

func appendDoneDetails(words string, task proto.TaskRow) string {
	var parts []string
	if task.Branch != "" {
		parts = append(parts, "branch "+task.Branch)
	}
	if task.Commit != "" {
		parts = append(parts, "commit "+task.Commit)
	}
	if len(parts) > 0 {
		words += " · " + strings.Join(parts, ", ")
	}
	return words
}

func taskDoneOutcome(snap boardSnapshot, task proto.TaskRow) (string, bool) {
	if bool(task.Accept) {
		r, ok := snap.reqsByID[task.Req]
		if !ok || r.Num == 0 {
			return "", false
		}
		return reqLabel(r.Num) + " accepted", true
	}
	if task.Review == nil {
		return "", false
	}
	return fmt.Sprintf("passed %d of %d", task.Review.Score, task.Pass), true
}

func taskCancelledWords(task proto.TaskRow) string {
	if bool(task.Accept) && task.Review != nil && !task.Review.OK {
		return fmt.Sprintf("not passed, %d of %d", task.Review.Score, task.Pass)
	}
	return "cancelled"
}

func taskWaitKind(task proto.TaskRow) string {
	if task.Wait == nil {
		return ""
	}
	return task.Wait.Kind
}

func taskQueuedEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	switch taskWaitKind(task) {
	case "depends":
		return taskDependsEntry(snap, task)
	case "busy":
		return taskBusyEntry(snap, task)
	default:
		return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
	}
}

func taskDependsEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	if bool(task.Accept) {
		return boardGroupBlocked, "blocked", "open", "waits for the other tasks", false
	}
	nums := unresolvedDepNums(snap, task.Depends)
	if len(nums) == 0 {
		return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
	}
	labels := make([]string, len(nums))
	for i, n := range nums {
		labels[i] = taskLabel(n)
	}
	return boardGroupBlocked, "blocked", "open", "waits for " + strings.Join(labels, ", "), false
}

func unresolvedDepNums(snap boardSnapshot, deps []string) []int {
	var nums []int
	for _, depID := range deps {
		if dep, ok := snap.tasksByID[depID]; ok && dep.State != "done" {
			nums = append(nums, dep.Num)
		}
	}
	slices.Sort(nums)
	return nums
}

func taskBusyEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	for _, other := range snap.tasks {
		if other.ID != task.ID && isStartedTaskState(other.State) && snap.sameTaskFolder(task.Assignee, other.Assignee) {
			words := fmt.Sprintf("waits for the folder: %s (%s)", taskLabel(other.Num), quoteBoard(snap.memberName(other.Assignee)))
			return boardGroupBlocked, "blocked", "open", words, false
		}
	}
	return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
}

func isStartedTaskState(state string) bool {
	return state == "active" || state == "paused" || state == "failed"
}

func (s boardSnapshot) sameTaskFolder(a, b string) bool {
	if a == b {
		return true
	}
	ai1, ok1 := s.members.ai[a]
	ai2, ok2 := s.members.ai[b]
	if !ok1 || !ok2 {
		return false
	}
	return ai1.Host == ai2.Host && ai1.Workspace == ai2.Workspace
}

func taskPausedEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	switch taskWaitKind(task) {
	case "manual":
		if task.Wait.By == "" {
			return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
		}
		return boardGroupBlocked, "blocked", "open", "paused by " + quoteBoard(snap.memberName(task.Wait.By)), false
	case "rounds":
		return boardGroupBlocked, "blocked", "open", fmt.Sprintf("paused after %d rounds", snap.limits.Rounds), false
	case "preempted":
		return boardGroupBlocked, "blocked", "open", "interrupted by its owner", false
	default:
		return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
	}
}

func taskActiveWaitEntry(snap boardSnapshot, task proto.TaskRow) (string, string, string, string, bool) {
	switch task.Wait.Kind {
	case "reviewer":
		return boardGroupBlocked, "blocked", "open", "waits for a reviewer", false
	case "approval", "decision", "confirm":
		if len(task.Wait.Who) == 0 {
			return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
		}
		names := make([]string, len(task.Wait.Who))
		for i, userID := range task.Wait.Who {
			names[i] = quoteBoard(snap.userDisplayName(userID))
		}
		return boardGroupBlocked, "blocked", "open", fmt.Sprintf("waits for %s (%s)", strings.Join(names, ", "), task.Wait.Kind), false
	default:
		return fallbackTask(boardGroupBlocked, "blocked", "open", task.State)
	}
}

func mapBoardRow(snap boardSnapshot, row proto.BoardRow) boardEntry {
	entry := boardEntry{
		ID:     entryLabel(row.Pos),
		RawID:  row.ID,
		Pos:    row.Pos,
		Seq:    row.Seq,
		Group:  boardKindGroup[row.Kind],
		Kind:   row.Kind,
		Status: row.Status,
		Text:   row.Text,
		ByID:   row.By,
		By:     snap.memberName(row.By),
		At:     row.At,
		TaskID: row.Task,
		Task:   snap.taskLabelIfSet(row.Task),
		What:   row.What,
		Refs:   snap.resolveRefs(row.Refs),
		RefIDs: slices.Clone(row.Refs),
		To:     snap.resolveMembers(row.To),
		ToIDs:  slices.Clone(row.To),
		Why:    row.Why,
	}
	applyBoardRowWait(snap, &entry, row.Wait)
	if row.OK != nil {
		entry.Approved = snap.memberName(row.OK.By)
	}
	return entry
}

func applyBoardRowWait(snap boardSnapshot, entry *boardEntry, waitID string) {
	if waitID == "" {
		return
	}
	entry.WaitID = waitID
	entry.Wait = cmp.Or(snap.boardLabels[waitID], waitID)
	if holder, ok := snap.boardsByID[waitID]; ok {
		entry.WaitHolder = snap.memberName(holder.By)
	}
}
