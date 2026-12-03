package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// OpenSession stores a session and deletes the sessions that have ended.
func (a *Accounts) OpenSession(hash []byte, account string, expires int64) error {
	return transaction(a.db, func(tx *Tx) error {
		return run(tx,
			stmt(`DELETE FROM session WHERE expires <= ?`, time.Now().UnixMilli()),
			stmt(`INSERT INTO session(hash, account, expires) VALUES (?, ?, ?)`, hash, account, expires))
	})
}

// Session is the account of a session that has not ended at now, and the
// device it is pinned to, "" before the first signed request.
func (a *Accounts) Session(hash []byte, now int64) (account, device string, err error) {
	err = a.db.QueryRow(`SELECT account, coalesce(device, '') FROM session WHERE hash = ? AND expires > ?`,
		hash, now).Scan(&account, &device)
	return account, device, none(err)
}

// PinSession pins a session that is pinned to no device, and only such a
// one, in one statement. pinned is the device the session is pinned to
// afterwards.
func (a *Accounts) PinSession(hash []byte, device string) (pinned string, err error) {
	err = a.db.QueryRow(`UPDATE session SET device = coalesce(device, ?) WHERE hash = ? RETURNING device`,
		device, hash).Scan(&pinned)
	return pinned, none(err)
}

func (a *Accounts) CloseSession(hash []byte) error {
	_, err := a.db.Exec(`DELETE FROM session WHERE hash = ?`, hash)
	return err
}

// CloseSessionsOf deletes the sessions of account that are pinned to device,
// and those alone: a session of another account that is pinned to the same
// device stays.
func (a *Accounts) CloseSessionsOf(device, account string) error {
	_, err := a.db.Exec(`DELETE FROM session WHERE device = ? AND account = ?`, device, account)
	return err
}

// Bound is the person an account is bound to.
func (a *Accounts) Bound(account string) (user string, err error) {
	err = a.db.QueryRow(`SELECT user FROM binding WHERE account = ?`, account).Scan(&user)
	return user, none(err)
}

// AccountOf is the account a person is bound to.
func (a *Accounts) AccountOf(user string) (account string, err error) {
	err = a.db.QueryRow(`SELECT account FROM binding WHERE user = ?`, user).Scan(&account)
	return account, none(err)
}

// Bind binds account to user with the signed claim and extends the copy of
// user as Extend does. An account that was bound to another person loses
// that person's copy and devices.
func (a *Accounts) Bind(account, user string, claim proto.Envelope, entries []proto.Envelope, valid []string) error {
	return transaction(a.db, func(tx *Tx) error {
		const other = `(SELECT user FROM binding WHERE account = ?1 AND user <> ?2)`
		err := run(tx,
			stmt(`DELETE FROM copy WHERE user IN `+other, account, user),
			stmt(`DELETE FROM copy_device WHERE user IN `+other, account, user),
			stmt(`INSERT INTO binding(account, user, claim) VALUES (?, ?, ?)
				ON CONFLICT(account) DO UPDATE SET user = excluded.user, claim = excluded.claim`,
				account, user, jsonText(claim)))
		if err != nil {
			return err
		}
		return extend(tx, user, entries, valid)
	})
}

// Copy is the stored copy of the device log of user, from entry 1.
func (a *Accounts) Copy(user string) ([]proto.Envelope, error) {
	rows, err := a.db.Query(`SELECT env->>'p', env->>'k', env->>'s' FROM copy WHERE user = ? ORDER BY ver`, user)
	return collect(rows, err, func(rows *sql.Rows) (e proto.Envelope, err error) {
		err = rows.Scan(&e.Payload, &e.Key, &e.Signature)
		return e, err
	})
}

// Extend appends entries, which are only the new ones, at the versions that
// follow the end of the stored copy of user, and replaces the devices of that
// copy by valid, the complete set of devices valid at its end. Each entry is
// stored at the ver of its payload: one that is held fails on the primary key
// of copy, one that leaves a gap fails too, and either rolls the call back.
// The account service writes one person's copy at a time.
func (a *Accounts) Extend(user string, entries []proto.Envelope, valid []string) error {
	return transaction(a.db, func(tx *Tx) error { return extend(tx, user, entries, valid) })
}

func extend(tx *Tx, user string, entries []proto.Envelope, valid []string) error {
	var end int64
	if err := tx.QueryRow(`SELECT coalesce(max(ver), 0) FROM copy WHERE user = ?`, user).Scan(&end); err != nil {
		return err
	}
	for i, e := range entries {
		var p struct {
			Ver int64 `json:"ver"`
		}
		_ = json.Unmarshal([]byte(e.Payload), &p) // the service judged the entry: its payload is JSON
		if _, err := tx.Exec(`INSERT INTO copy(user, ver, env) VALUES (?, ?, ?)`, user, p.Ver, jsonText(e)); err != nil {
			return err
		}
		if want := end + int64(i) + 1; p.Ver != want {
			return fmt.Errorf("copy of %s: entry at version %d, want %d", user, p.Ver, want)
		}
	}
	return run(tx,
		stmt(`DELETE FROM copy_device WHERE user = ?`, user),
		stmt(`INSERT INTO copy_device(device, user) SELECT value, ? FROM json_each(?)`, user, jsonText(valid)),
		stmt(`DELETE FROM device_seen WHERE device NOT IN (SELECT device FROM copy_device)`))
}

// Owners are the bound people in whose copy device is valid.
func (a *Accounts) Owners(device string) (users []string, err error) {
	rows, err := a.db.Query(`SELECT user FROM copy_device WHERE device = ? ORDER BY user`, device)
	return collect(rows, err, scanOne[string])
}

// Seen stores now as the time device was last connected, when it is a device
// of a copy.
func (a *Accounts) Seen(device string, now int64) error {
	_, err := a.db.Exec(`INSERT INTO device_seen(device, seen)
		SELECT ?1, ?2 WHERE EXISTS (SELECT 1 FROM copy_device WHERE device = ?1)
		ON CONFLICT(device) DO UPDATE SET seen = excluded.seen`, device, now)
	return err
}

// LastSeen is when each of devices was last connected; a device that never
// was is not in the map.
func (a *Accounts) LastSeen(devices []string) (map[string]int64, error) {
	rows, err := a.db.Query(`SELECT device, seen FROM device_seen WHERE device IN (SELECT value FROM json_each(?))`,
		jsonText(devices))
	type seen struct {
		device string
		at     int64
	}
	list, err := collect(rows, err, func(rows *sql.Rows) (s seen, err error) {
		err = rows.Scan(&s.device, &s.at)
		return s, err
	})
	last := make(map[string]int64, len(list))
	for _, s := range list {
		last[s.device] = s.at
	}
	return last, err
}
