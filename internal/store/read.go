package store

import (
	"encoding/json"
	"math"
)

// Snapshot is a read transaction at Seq. Close it when done reading.
type Snapshot struct {
	tx          *Tx
	group       string
	Seq, Purged int64
}

func (s *Store) Snapshot(group string) (*Snapshot, error) {
	v := &Snapshot{group: group}
	err := s.onWriter(func() error {
		tx, err := s.db.Begin()
		if err != nil {
			return err
		}
		v.tx = &Tx{tx}
		// This first read pins the SQLite snapshot, including for a new group.
		err = tx.QueryRow("SELECT coalesce(max(seq),0), coalesce(max(purged),0) FROM grp WHERE g=?", group).Scan(&v.Seq, &v.Purged)
		if err != nil {
			tx.Rollback()
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return v, nil
}

func (v *Snapshot) Close() error { return v.tx.Rollback() }

// StateRows returns the state rows of the group at the snapshot in sequence
// order, without gone markers: the group, member, device, task and req rows,
// and the board rows whose requirement is not archived.
func (v *Snapshot) StateRows() ([]json.RawMessage, error) {
	return v.tx.StateRows(v.group)
}

// Pending returns the cards of the group that are still pending at the
// snapshot, oldest first.
func (v *Snapshot) Pending() ([]json.RawMessage, error) {
	return v.tx.Pending(v.group)
}

// DeltaCount returns how many rows of the group have seq in (after, upTo],
// gone markers included.
func (v *Snapshot) DeltaCount(after, upTo int64) (int, error) {
	var n int
	err := v.tx.QueryRow("SELECT count(*) FROM row WHERE g=? AND seq>? AND seq<=?", v.group, after, upTo).Scan(&n)
	return n, err
}

// AfterSeqUpTo returns (after, upTo] in sequence order, including gone markers.
func (v *Snapshot) AfterSeqUpTo(after, upTo int64) ([]json.RawMessage, error) {
	return v.rows("SELECT data FROM row WHERE g=? AND seq>? AND seq<=? ORDER BY seq", v.group, after, upTo)
}

// StateAfter is AfterSeqUpTo for a reader of the state rows only: those of
// (after, upTo] in sequence order, including their gone markers.
func (v *Snapshot) StateAfter(after, upTo int64) ([]json.RawMessage, error) {
	return v.rows("SELECT data FROM row WHERE g=? AND seq>? AND seq<=? AND "+stateRow+" ORDER BY seq", v.group, after, upTo)
}

// Row returns one live row of the snapshot's group, or sql.ErrNoRows when
// there is none or only its marker.
func (v *Snapshot) Row(r, id string) (json.RawMessage, error) {
	return v.tx.Row(v.group, r, id)
}

// below is the pos bound of a page: rows with a lower pos, or all rows for
// before 0, which asks for the newest page (no pos is 0).
func below(before int64) int64 {
	if before == 0 {
		return math.MaxInt64
	}
	return before
}

// PageThread reads the main line (nil) or a task thread, newest first.
func (v *Snapshot) PageThread(thread *string, before int64, limit int) ([]json.RawMessage, error) {
	const selectMsg = "SELECT data FROM row WHERE g=? AND r='msg' AND pos<? AND "
	const newest = " ORDER BY pos DESC LIMIT ?"
	if thread == nil {
		return v.rows(selectMsg+"in_main=1"+newest, v.group, below(before), limit)
	}
	return v.rows(selectMsg+"thread=?"+newest, v.group, below(before), *thread, limit)
}

// PageKind reads notes ("note", "preset", "kb") or the review ledger ("review"), newest first.
func (v *Snapshot) PageKind(kind string, before int64, limit int) ([]json.RawMessage, error) {
	return v.rows(`SELECT data FROM row WHERE g=?1 AND keep=1
		AND r=CASE ?2 WHEN 'review' THEN 'msg' WHEN 'note' THEN 'note' WHEN 'preset' THEN 'note' WHEN 'kb' THEN 'note' END
		AND (?2='review' OR (?2='note' AND data->>'type' IS NULL) OR data->>'type'=?2)
		AND pos<?3 ORDER BY pos DESC LIMIT ?4`, v.group, kind, below(before), limit)
}

// PageBoard reads the written entries of one requirement of the board,
// archived or not, newest first.
func (v *Snapshot) PageBoard(req string, before int64, limit int) ([]json.RawMessage, error) {
	return v.rows(`SELECT data FROM row WHERE g=? AND r='board' AND data->>'req'=? AND pos<?
		ORDER BY pos DESC LIMIT ?`, v.group, req, below(before), limit)
}

// PageRev reads the stored versions of one entry of the board, newest first.
func (v *Snapshot) PageRev(entry string, before int64, limit int) ([]json.RawMessage, error) {
	return v.rows(`SELECT data FROM row WHERE g=? AND r='rev' AND data->>'entry'=? AND pos<?
		ORDER BY pos DESC LIMIT ?`, v.group, entry, below(before), limit)
}

func (v *Snapshot) rows(query string, args ...any) ([]json.RawMessage, error) {
	rows, err := v.tx.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []json.RawMessage{}
	for rows.Next() {
		var data string
		// A Scan failure surfaces through rows.Err() on the next line, because row is STRICT and the driver reads every column before Next returns true.
		_ = rows.Scan(&data)
		result = append(result, json.RawMessage(data))
	}
	return result, rows.Err()
}
