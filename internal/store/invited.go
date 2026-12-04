package store

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// Invited is an open invitation by person of a group, an entry of the setting
// invited (planning/contracts/storage.md section 2): its id, the person and
// the devices it names, what the home shows of that person, the member id of
// the admin who made it and when it ends, in Unix milliseconds
// (planning/contracts/step-2/people.md 2.7).
type Invited struct {
	ID      string           `json:"id"`
	User    string           `json:"user"`
	Devs    []string         `json:"devs"`
	Name    string           `json:"name"`
	Acct    proto.MemberAcct `json:"acct"`
	By      string           `json:"by"`
	Expires int64            `json:"expires"`
}

// Invited returns the open invitations by person by group id, each group's
// oldest first. An entry whose expires is not after now has ended and counts
// as none.
func (tx *Tx) Invited(now int64) (map[string][]Invited, error) {
	var raw string
	err := tx.QueryRow("SELECT coalesce((SELECT value FROM setting WHERE key='invited'),'{}')").Scan(&raw)
	open := map[string][]Invited{}
	err = errors.Join(err, json.Unmarshal([]byte(raw), &open))
	return openInvited(open, now), err
}

// SetInvited stores the open invitations by person of a group, oldest first,
// and deletes every entry that has ended by now.
func (tx *Tx) SetInvited(group string, list []Invited, now int64) error {
	open, err := tx.Invited(now)
	open[group] = list
	value, _ := json.Marshal(openInvited(open, now))
	_, putErr := tx.Exec("INSERT OR REPLACE INTO setting(key, value) VALUES('invited', ?)", string(value))
	return errors.Join(err, putErr)
}

// EndInvited ends the open invitations by person of user to a group: the
// person became a member, by whatever path, or was removed
// (planning/contracts/step-2/people.md 2.7).
func (tx *Tx) EndInvited(group, user string, now int64) error {
	open, err := tx.Invited(now)
	left := slices.DeleteFunc(open[group], func(i Invited) bool { return i.User == user })
	return errors.Join(err, tx.SetInvited(group, left, now))
}

func openInvited(open map[string][]Invited, now int64) map[string][]Invited {
	for group, list := range open {
		open[group] = slices.DeleteFunc(list, func(i Invited) bool { return i.Expires <= now })
	}
	maps.DeleteFunc(open, func(_ string, list []Invited) bool { return len(list) == 0 })
	return open
}
