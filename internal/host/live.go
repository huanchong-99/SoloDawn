package host

import (
	"cmp"
	"crypto/sha256"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

func init() { Register(Listeners, "live", listenLive) }

// The limits of a step (contracts/live.md section 2), in bytes of JSON text.
const (
	liveTextLimit = 1 << 10
	liveSayLimit  = 8 << 10
	liveOutLimit  = 1 << 10 // of a command that worked
	liveFailLimit = 4 << 10 // of one that failed
	liveDiffLimit = 8 << 10
	liveDocLimit  = 40 << 10
)

// A liveStep is a step on its way to the home. A document is read when the
// step is sent: doc is that document, nil for every other step.
type liveStep struct {
	proto.LiveStep
	doc *liveDoc
}

// A liveDoc is a document the home of its queue was told of. sent is the hash
// of the text it was sent last; only the home's sender uses it.
type liveDoc struct {
	name, file string
	sent       [sha256.Size]byte
}

type liveDocKey struct{ member, name string }

// liveGiven is what the items of a session's next turn give the AI: the
// messages of the mentions, and whether the turn begins or goes on with a task.
type liveGiven struct {
	msgs   []proto.ID
	goesOn bool
}

// goingOn is the turns that go on with the turn before them
// (flows/agent-turn.md step 14 and section E).
var goingOn = []TurnKind{ContinueTurn, ResumedTurn, OnlineTurn, ReplacedTurn}

// listenLive turns what an AI says and does, and the ends of its turns, into
// steps (contracts/live.md sections 2 and 4).
func listenLive(h *Host, key SessionKey, e Event) {
	s, ok := h.Sessions.Get(key)
	if !ok {
		return
	}
	switch e.Kind {
	case Said:
		liveOf(h).add(h, s, saySteps(e.Words)...)
	case Did:
		liveOf(h).did(h, s, *e.Action)
	case TurnBegan:
		liveOf(h).began(h, s, h.Sessions.Turn(key))
	case TurnEnded:
		liveOf(h).ended(h, s, e.Status)
	}
}

// give notes what the items of the turn a session is about to get mean for
// its steps. Delivery calls it before it hands the turn to the runtime.
func (lp *livePart) give(key SessionKey, batch []verifiedItem) {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	given := lp.given[key] // of a turn that could not begin
	for _, v := range batch {
		switch v.item.Why {
		case "mention":
			given.msgs = append(given.msgs, v.item.Msg)
		case "assign", "resume":
			given.goesOn = true
		}
	}
	lp.given[key] = given
}

// holds is the messages that the end of the turn a session runs names.
func (lp *livePart) holds(key SessionKey) []proto.ID {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	return slices.Clone(lp.turns[key])
}

// handOver gives messages of the session that started a task to that of the
// task, whose first turn takes over what is owed to it. The turn that held
// them may have been interrupted before the home answered: then they are owed.
func (lp *livePart) handOver(msgs []proto.ID, from, to SessionKey) {
	lp.mu.Lock()
	defer lp.mu.Unlock()
	handed := func(id proto.ID) bool { return slices.Contains(msgs, id) }
	for _, named := range []map[SessionKey][]proto.ID{lp.turns, lp.owed} {
		if ids, ok := named[from]; ok {
			named[from] = slices.DeleteFunc(ids, handed)
		}
	}
	lp.owed[to] = msgs
}

// began opens a turn with the messages it gives the AI. A turn that goes on, or
// that tells again what was lost, takes over the messages of the turns that did
// not complete, and the first turn of a task those that came with it; a jump
// turn leaves them for the turn after it, and any other turn drops them.
func (lp *livePart) began(h *Host, s Session, turn Turn) {
	key := s.SessionKey
	docs := lp.list(s)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	given := lp.given[key]
	delete(lp.given, key)
	msgs := given.msgs
	switch {
	case given.goesOn || turn.Again || slices.Contains(goingOn, turn.Kind):
		msgs = append(lp.owed[key], msgs...)
		delete(lp.owed, key)
	case !turn.Jump:
		delete(lp.owed, key)
	}
	lp.turns[key], lp.edits[key], lp.docs[key] = msgs, 0, docs
	for _, id := range given.msgs {
		lp.addLocked(h, s, liveStep{LiveStep: proto.LiveStep{Kind: "msg", Msg: id}})
	}
}

// ended closes the turn that runs, if one does. It looks at the folder once
// more: a command that was stopped with its turn may not be reported. The turn
// that submitted the task takes over what is owed, also when it is a jump
// turn: no turn comes after it. The task is done here by the time its CLI has
// the answer to the submission, because the home pushes the row first.
func (lp *livePart) ended(h *Host, s Session, status string) {
	key := s.SessionKey
	steps, last := lp.wrote(s, nil), taskSubmitted(h, s)
	lp.mu.Lock()
	defer lp.mu.Unlock()
	msgs, open := lp.turns[key]
	if !open {
		return
	}
	delete(lp.turns, key)
	delete(lp.docs, key)
	switch {
	case status != "completed":
		lp.owed[key] = append(lp.owed[key], msgs...)
	case last:
		msgs = append(lp.owed[key], msgs...)
		delete(lp.owed, key)
	}
	edits := lp.edits[key]
	end := liveStep{LiveStep: proto.LiveStep{Kind: "end", Text: status, Msgs: msgs, Edits: &edits}}
	lp.addLocked(h, s, append(steps, end)...)
}

// exited closes the turn that a CLI was running when it exited without an end
// of its own. The host closes the CLI of a task as soon as the home has
// accepted its submission: that turn has done its work.
func (lp *livePart) exited(h *Host, rt *runtimePart, p *liveProc) {
	rt.mu.Lock()
	stopped := rt.closing[p.key] || p.interruptWhy != ""
	rt.mu.Unlock()
	switch {
	case taskSubmitted(h, p.session):
		lp.ended(h, p.session, "completed")
	case stopped:
		lp.ended(h, p.session, "interrupted")
	default:
		lp.ended(h, p.session, "failed")
	}
}

// did adds the step of an action, and those of the documents it changed.
func (lp *livePart) did(h *Host, s Session, a Action) {
	name, inside := liveFile(s.Folder, a.Path)
	steps := []liveStep{{LiveStep: actStep(a, name)}}
	switch {
	case a.Act == "run":
		steps = lp.wrote(s, steps)
	case a.Act == "edit" && a.OK:
		lp.mu.Lock()
		lp.edits[s.SessionKey]++
		lp.mu.Unlock()
		if inside && documentFile(name) {
			steps = lp.edited(s, name, a.Before, steps)
		}
	}
	lp.add(h, s, steps...)
}

// changed puts the text that a document has now after the steps of its change.
// For the first change of one that was there already, a step with the text
// before goes ahead: without a text when nobody has it.
func (q *liveQueue) changed(s Session, name string, there bool, before string, steps []liveStep) []liveStep {
	key := liveDocKey{s.Member, name}
	doc, known := q.docs[key]
	if !known {
		doc = &liveDoc{name: name, file: filepath.Join(s.Folder, name)}
		q.docs[key] = doc
	}
	after := docStep(doc)
	if known || !there {
		return append(steps, after)
	}
	first := liveStep{LiveStep: after.LiveStep}
	if before != "" {
		first.More = docText(before)
	}
	return append([]liveStep{first}, append(steps, after)...)
}

func docStep(doc *liveDoc) liveStep {
	return liveStep{LiveStep: proto.LiveStep{Kind: "doc", Text: stepText(doc.name)}, doc: doc}
}

// read gives step the text its document has now. It reports false when the
// home has that text already, or the file is gone.
func (d *liveDoc) read(step *proto.LiveStep) bool {
	text, err := os.ReadFile(d.file)
	sum := sha256.Sum256(text)
	if err != nil || sum == d.sent {
		return false
	}
	d.sent = sum
	step.More = docText(string(text))
	return true
}

// docText is the text of a document as a step holds it: "" when it is too
// long to show, and an empty line when it is empty.
func docText(text string) string {
	text = cmp.Or(RedactSecrets(text), "\n")
	if len(marshalWire(text)) > liveDocLimit {
		return ""
	}
	return text
}

func stepText(text string) string {
	short, _ := shortenJSONText(RedactSecrets(text), liveTextLimit)
	return short
}

func saySteps(words string) []liveStep {
	var steps []liveStep
	for rest := RedactSecrets(words); rest != ""; {
		text, _ := shortenJSONText(rest, liveSayLimit)
		steps = append(steps, liveStep{LiveStep: proto.LiveStep{Kind: "say", Text: text}})
		rest = rest[len(text):]
	}
	return steps
}

// actStep is the step of an action on the file with that name, if it has one.
func actStep(a Action, file string) proto.LiveStep {
	step := proto.LiveStep{Kind: "act", Act: a.Act, Text: stepText(cmp.Or(file, a.Name)), OK: &a.OK}
	if a.Act == "run" {
		limit := liveFailLimit
		if a.OK {
			limit = liveOutLimit
		}
		step.More = endOfJSONText(RedactSecrets(a.Out), limit)
	}
	if a.Diff != "" && !secretFile(file) {
		hunks, added, deleted := liveHunks(a.Diff)
		step.Add, step.Del = &added, &deleted
		step.More, _ = shortenJSONText(redactDiff(hunks), liveDiffLimit)
	}
	return step
}

// liveHunks is a driver's diff as a step holds it, with the lines it adds and
// deletes: a new or deleted file gets its hunk header, and the remark that a
// file has no line end is left out.
func liveHunks(diff string) (hunks string, added, deleted int) {
	var out strings.Builder
	count := map[byte]int{}
	for line := range strings.Lines(diff) {
		count[line[0]]++
		if line[0] != '\\' {
			out.WriteString(line)
		}
	}
	hunks, added, deleted = out.String(), count['+'], count['-']
	if count['@'] == 0 {
		hunks = fmt.Sprintf("@@ -%d,%d +%d,%d @@\n", min(deleted, 1), deleted, min(added, 1), added) + hunks
	}
	return hunks, added, deleted
}

func documentFile(name string) bool {
	return strings.HasSuffix(name, ".md") && !secretFile(name)
}

// secretFile reports whether only the name of a file is sent, never its
// change (contracts/local.md section 8).
func secretFile(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(base, ".env") || strings.HasSuffix(base, ".pem") || strings.HasSuffix(base, ".key")
}

// liveFile is how a step names a file: by its path from the AI's folder when
// it is inside. The folder is resolved, and the path a CLI names need not be.
func liveFile(folder, file string) (name string, inside bool) {
	for _, p := range []string{file, resolvedPath(file)} {
		if rel, err := filepath.Rel(folder, p); err == nil && filepath.IsLocal(rel) {
			return filepath.ToSlash(rel), true
		}
	}
	return filepath.ToSlash(file), false
}

// resolvedPath is file with the symbolic links of its folder resolved. A file
// that was deleted has its folder still.
func resolvedPath(file string) string {
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return file
	}
	return filepath.Join(dir, filepath.Base(file))
}
