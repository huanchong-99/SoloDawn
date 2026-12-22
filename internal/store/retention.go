package store

import (
	"database/sql"
	"time"
)

// Retain expires old data and advances each group's purge mark in the
// same transaction that removes its gone markers. Of the board
// (planning/contracts/board.md 2.6) it keeps every row of a requirement that
// is not archived and the messages in its cards; the entries and versions of
// an archived requirement leave once it has been archived for days, its own
// row once no task names it, and the closed entries of General, with their
// versions, days after their last change.
func (tx *Tx) Retain(now time.Time, days int) error {
	cut := now.AddDate(0, 0, -days)
	_, err := tx.Exec(`
UPDATE grp SET purged=max(purged, (SELECT coalesce(max(seq),0) FROM row
  WHERE row.g=grp.g AND gone=1 AND mt<:cut));
DELETE FROM row WHERE gone=1 AND mt<:cut;
DELETE FROM row WHERE r='msg' AND gone=0 AND keep=0 AND pending=0 AND ts<:cut
  AND NOT EXISTS (SELECT 1 FROM row AS t WHERE t.g=row.g AND t.r='task' AND t.final=0
    AND (row.id=t.id OR row.id=t.data->>'brief'
      OR (row.data->>'kind'='confirm' AND row.data->>'$.body.what'='direct'
        AND (row.data->>'re'=t.id OR row.data->>'re'=t.data->>'brief'))))
  AND NOT EXISTS (SELECT 1 FROM row AS q, json_each(q.data,'$.cards') AS c
    WHERE q.g=row.g AND q.r='req' AND q.final=0 AND c.value=row.id);
DELETE FROM row WHERE r='task' AND final=1 AND mt<:cut
  AND NOT EXISTS (SELECT 1 FROM row AS t, json_each(t.data,'$.depends') AS d
    WHERE t.g=row.g AND t.r='task' AND t.final=0 AND d.value=row.id);
DELETE FROM row WHERE r IN ('board','rev') AND EXISTS (SELECT 1 FROM row AS q
  WHERE q.g=row.g AND q.r='req' AND q.final=1 AND q.id=row.data->>'req' AND q.data->>'archived'<:cut);
DELETE FROM row WHERE r='req' AND final=1 AND data->>'archived'<:cut
  AND NOT EXISTS (SELECT 1 FROM row AS t WHERE t.g=row.g AND t.r='task' AND t.data->>'req'=row.id);
DELETE FROM row WHERE r='rev' AND EXISTS (SELECT 1 FROM row AS b
  WHERE b.g=row.g AND b.r='board' AND b.id=row.data->>'entry' AND b.data->>'req'=b.g
    AND b.data->>'status'='closed' AND b.mt<:cut);
DELETE FROM row WHERE r='board' AND data->>'req'=g AND data->>'status'='closed' AND mt<:cut;
DELETE FROM inbox WHERE created<:cut;
DELETE FROM live WHERE n<:cut;
DELETE FROM audit WHERE ts<:cut;
DELETE FROM usage WHERE day<:day;
DELETE FROM peer WHERE ok_at<:cut;
DELETE FROM processed_offer WHERE expires_ms<:now;
DELETE FROM receipt WHERE ts<:receiptCut;`,
		sql.Named("cut", cut.UnixMilli()), sql.Named("day", cut.Format(time.DateOnly)),
		sql.Named("now", now.UnixMilli()),
		sql.Named("receiptCut", now.Add(-24*time.Hour).UnixMilli()))
	return err
}
