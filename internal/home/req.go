package home

import (
	"crypto/sha256"
	"encoding/base64"
	"strconv"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Requirements, the sections of the group board (planning/contracts/board.md
// sections 2.2, 5.4, 7.4 and 10): the rows a requirement begins with, which
// section a task belongs to, and what the commands that give work judge by a
// requirement. req_stage.go keeps the stage. The commands that change a
// requirement are in the files of their units; they build on what is here.

// The stages of a requirement. General is always open.
// Throwaway Go-only CI tier probe.
const (
	reqOffered   = "offered"
	reqMeeting   = "meeting"
	reqPlanning  = "planning"
	reqWorking   = "working"
	reqReady     = "ready"
	reqAccepting = "accepting"
	reqAccepted  = "accepted"
	reqArchived  = "archived"
	reqOpen      = "open"
)

const (
	reqGeneralTitle = "General"
	// reqCap is the number of wake-ups at which the requester of a new
	// requirement is reminded.
	reqCap = 200
)

// reqNew returns the two rows that create a requirement: its row, at stage
// offered and with the next number of the group, and the group row with that
// number as reqs. The id follows from the nonce of the command, so that a
// function without randomness makes it. card is the meeting card that
// creates the requirement, the first of its cards.
func reqNew(s *State, c Command, title, requester, card string) (proto.ReqRow, proto.GroupRow) {
	group := s.Group
	group.Reqs++
	return proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: reqID(c.Nonce)}, Group: s.ID, Num: group.Reqs, Title: title,
		Stage: reqOffered, Requester: requester, Cards: []string{card}, Cost: []proto.ReqCost{}, Cap: reqCap, Created: c.Now,
	}, group
}

// reqID is a random id, the first 16 bytes of a SHA-256.
func reqID(nonce proto.ID) string {
	h := sha256.Sum256([]byte("SoloDawn req " + string(nonce)))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// reqGeneral returns the row of General, the standing section whose id is
// the group's. The home writes it with the first written entry that needs
// it: when s.Reqs holds none under s.ID.
func reqGeneral(s *State, now int64) proto.ReqRow {
	return proto.ReqRow{
		RowHeader: proto.RowHeader{Type: "req", ID: s.ID}, Group: s.ID, Title: reqGeneralTitle,
		Stage: reqOpen, Cards: []string{}, Cost: []proto.ReqCost{}, Created: now,
	}
}

// reqOf is the id of the section a task belongs to: its requirement, or
// General for a task without one.
func reqOf(task proto.TaskRow) string {
	if task.Req != "" {
		return task.Req
	}
	return task.Group
}

// reqLabel names a requirement as people and AIs read it: REQ-3.
func reqLabel(req proto.ReqRow) string { return "REQ-" + strconv.Itoa(req.Num) }

// reqPut puts a requirement row into a result: in place of the row the
// result already has of that requirement, else after its rows.
func reqPut(res *Result, req proto.ReqRow) {
	for i, row := range res.Rows {
		if held, ok := row.Value().(proto.ReqRow); ok && held.ID == req.ID {
			res.Rows[i] = RowOf(req)
			return
		}
	}
	res.Rows = append(res.Rows, RowOf(req))
}

// reqNotice makes a notice for the secretary of it, which holds what the
// case names: code and req, and entry, task and msg where the case has them
// (planning/contracts/board.md 4.3). A group without a secretary gets none.
func (s *State) reqNotice(it Item) []Item {
	if s.Group.Secretary == "" {
		return nil
	}
	it.AI, it.Why = s.Group.Secretary, itemNotice
	return []Item{it}
}

// takesPart reports whether an AI takes part in a requirement
// (planning/contracts/board.md 5.4): it is the secretary, or it takes part
// in a task of that requirement that is not final. req is the group's id for
// General, whose tasks are those without a requirement. It judges the tasks
// of s: stateAfter gives them as a result leaves them.
func (s *State) takesPart(d Disk, req, ai string) bool {
	if ai == s.Group.Secretary {
		return true
	}
	for _, task := range s.Tasks {
		if reqOf(task) == req && !cftFinal(task.State) && cfmInTask(d, task, ai) {
			return true
		}
	}
	return false
}

// acceptBlocked reports whether an acceptance task has to wait
// (planning/contracts/board.md 7.4): another task of its requirement is
// neither done nor cancelled. It stores no depends, so this is its Blocked
// in rows 1 and 2b of the task machine and when a queued task is judged.
func acceptBlocked(tasks map[string]proto.TaskRow, task proto.TaskRow) bool {
	for _, other := range tasks {
		if other.ID != task.ID && other.Req == task.Req && !cftFinal(other.State) {
			return true
		}
	}
	return false
}

// repoOK is the check of the shared repository where work is given
// (planning/contracts/board.md section 10): nil, or the refusal of a command
// that would put the work of a requirement on more than one computer in a
// group that has no repo. tasks are the group's as the command leaves the
// ones that exist; ais are the assignees and reviewers of the tasks it adds.
// A task without a requirement (req "") is not checked.
func (s *State) repoOK(tasks map[string]proto.TaskRow, req string, ais ...string) *Refusal {
	if req == "" || s.Group.Repo != "" {
		return nil
	}
	hosts := map[string]bool{}
	for _, ai := range append(reqWorkers(tasks, req), ais...) {
		if member, ok := s.AIs[ai]; ok {
			hosts[member.Host] = true
		}
	}
	if len(hosts) > 1 {
		return &Refusal{"conflict", "this requirement would work on more than one computer and the group has no shared repository: an admin sets it in the group's details"}
	}
	return nil
}

// reqWorkers lists the assignees and reviewers of the tasks of a requirement
// that are not final; a task without a reviewer adds "".
func reqWorkers(tasks map[string]proto.TaskRow, req string) []string {
	var ais []string
	for _, task := range tasks {
		if task.Req == req && !cftFinal(task.State) {
			ais = append(ais, task.Assignee, task.Reviewer)
		}
	}
	return ais
}
