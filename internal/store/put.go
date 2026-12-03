package store

import (
	"bytes"
	"encoding/json"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

type wireRow interface {
	proto.GroupRow | proto.HumanMemberRow | proto.AIMemberRow | proto.DeviceRow |
		proto.TaskRow | proto.MsgRow | proto.NoteRow | proto.GoneRow |
		proto.ReqRow | proto.BoardRow | proto.RevRow
}

// Put stores a wire row with its assigned seq, encoded as it is. The index
// columns are derived from that JSON. Updates retain the original pos and ts.
// final is 1 for a task that is done or cancelled and for a requirement that
// is archived (planning/contracts/board.md 2.6).
func Put[R wireRow](tx *Tx, group string, modified int64, row R) error {
	data, err := encode(row)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(putRow, group, modified, data); err != nil {
		return err
	}
	return syncKB(tx, group, row)
}

// encode is json.Marshal without HTML escaping. The size of a row is counted
// on its JSON without escapes, so a stored row must not grow by them: < > and &
// would take six bytes each.
func encode(v any) (string, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return "", err
	}
	return string(bytes.TrimSuffix(b.Bytes(), []byte("\n"))), nil
}

const putRow = `
WITH input(d) AS (VALUES (?3))
INSERT INTO row(g,r,id,seq,pos,ts,mt,thread,in_main,pending,final,keep,gone,data)
SELECT ?1, d->>'r', d->>'id', d->>'seq', coalesce(d->>'pos', d->>'seq'),
       coalesce(d->>'ts', d->>'created', ?2), ?2, CASE d->>'r' WHEN 'msg' THEN d->>'thread' END,
       d->>'r'='msg' AND (d->>'thread' IS NULL OR d->>'main'=1) AND d->>'gone' IS NULL,
       coalesce(d->>'$.state.status' IN ('pending','asked'), 0),
       (d->>'r'='task' AND (d->>'state' IS 'done' OR d->>'state' IS 'cancelled'))
         OR (d->>'r'='req' AND d->>'stage' IS 'archived'),
       d->>'gone' IS NULL AND (d->>'r'='note' OR (d->>'r'='msg' AND d->>'kind' IS 'review')),
       coalesce(d->>'gone',0), d
FROM input WHERE true
ON CONFLICT(g,r,id) DO UPDATE SET seq=excluded.seq, mt=excluded.mt,
 thread=excluded.thread, in_main=excluded.in_main, pending=excluded.pending,
 final=excluded.final, keep=excluded.keep, gone=excluded.gone, data=excluded.data`
