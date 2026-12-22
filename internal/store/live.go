package store

import (
	"encoding/json"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// liveSchema is migration 5: the steps of the AIs' work
// (planning/contracts/live.md section 5). They are no rows of a group: they
// have no seq, and data holds a step without its more.
const liveSchema = `CREATE TABLE live (
  g TEXT NOT NULL,
  ai TEXT NOT NULL,
  n INTEGER NOT NULL,
  task TEXT,
  k TEXT NOT NULL,
  data TEXT NOT NULL,
  more TEXT,
  PRIMARY KEY (g, ai, n)
) STRICT`

// PutLive keeps a step of a group, as it is passed on, beside its more. It
// reports false for a step that is there already, which it leaves as it is.
func (tx *Tx) PutLive(group string, step proto.LiveStep, more string) (bool, error) {
	data, _ := encode(step) // a step always encodes
	res, err := tx.Exec(`INSERT INTO live VALUES (?,?,?,nullif(?,''),?,?,nullif(?,'')) ON CONFLICT DO NOTHING`,
		group, string(step.AI), step.N, string(step.Task), step.Kind, data, more)
	if err != nil {
		return false, err
	}
	added, err := res.RowsAffected()
	return added == 1, err
}

// PageLive reads the steps of one AI without their more, newest first: those
// of one task and of one kind, or of any when task or kind is "".
func (v *Snapshot) PageLive(ai, task, kind string, before int64, limit int) ([]json.RawMessage, error) {
	return v.rows(`SELECT data FROM live WHERE g=?1 AND ai=?2 AND n<?3 AND (?4='' OR task=?4) AND (?5='' OR k=?5)
		ORDER BY n DESC LIMIT ?6`, v.group, ai, below(before), task, kind, limit)
}

// LiveStep reads one step with its more in the place of has, or nothing when
// the group does not have it.
func (v *Snapshot) LiveStep(ai string, n int64) ([]json.RawMessage, error) {
	return v.rows(`SELECT CASE WHEN more IS NULL THEN data ELSE json_set(json_remove(data,'$.has'),'$.more',more) END
		FROM live WHERE g=? AND ai=? AND n=?`, v.group, ai, n)
}
