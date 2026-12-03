package store

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

//go:embed accounts.sql
var accountSchema string

var accountMigrations = []string{accountSchema}

// Accounts is the database of the account service of a rendezvous
// (contracts/account.md sections 9 and 10), a file of its own: no node opens
// it as its store. A thing that is not there is the zero value, never an
// error.
type Accounts struct{ db *sql.DB }

// OpenAccounts opens the account database at path, creating it when it is
// missing.
func OpenAccounts(path string) (*Accounts, error) {
	db, _ := sql.Open("sqlite", path) // fails only for an unregistered driver
	// Every method is one statement or one transaction on this connection,
	// so writers queue here instead of failing on SQLite's lock.
	db.SetMaxOpenConns(1)
	if err := initialize(db, accountMigrations); err != nil {
		db.Close()
		return nil, err
	}
	return &Accounts{db: db}, nil
}

func (a *Accounts) Close() error { return a.db.Close() }

// SignIn records what a provider said of a person (section 3, steps 4 and
// 5). With link "" it returns the account of the identity, making one when it
// has none, and sets that account's name and image. With link, an account
// id, it puts the identity in that account and leaves name and image alone;
// an account the move leaves without an identity is deleted with its
// sessions. ok is false, and nothing is written, when link is set and that
// account has another identity of the provider, or the identity is in an
// account that is bound to a person. A handle that another identity of the
// provider held becomes empty there.
func (a *Accounts) SignIn(who proto.AcctIdentity, link string, now int64) (account string, ok bool, err error) {
	err = transaction(a.db, func(tx *Tx) error {
		// held is the account of the identity, "" for none; bound whether it
		// is bound to a person; taken whether link has an identity of the
		// provider.
		var held string
		var bound, taken bool
		err := tx.QueryRow(`SELECT coalesce(i.account, ''), b.account IS NOT NULL,
			EXISTS (SELECT 1 FROM identity WHERE account = ?3 AND provider = ?1)
			FROM (SELECT 1) LEFT JOIN identity i ON i.provider = ?1 AND i.subject = ?2
			LEFT JOIN binding b ON b.account = i.account`,
			who.Provider, who.Subject, link).Scan(&held, &bound, &taken)
		if err != nil {
			return err
		}
		if link == "" {
			account, ok = held, true
			return signInOwn(tx, &account, who, now)
		}
		account, ok = link, !bound && !taken
		if !ok {
			return nil
		}
		return putIdentity(tx, link, held, who)
	})
	return account, ok, err
}

func signInOwn(tx *Tx, account *string, who proto.AcctIdentity, now int64) error {
	if *account == "" {
		*account = string(proto.NewNonce())
	}
	_, err := tx.Exec(`INSERT INTO account(id, name, avatar, avatar_type, created, seen)
		VALUES (?1, ?2, iif(?4 = '', NULL, ?3), nullif(?4, ''), ?5, ?5) ON CONFLICT(id) DO UPDATE SET name = excluded.name,
		avatar = excluded.avatar, avatar_type = excluded.avatar_type, seen = excluded.seen`,
		*account, who.Name, who.Avatar, who.AvatarType, now)
	if err != nil {
		return err
	}
	return putIdentity(tx, *account, *account, who)
}

// putIdentity puts the identity in account with its handle, which no other
// identity of the provider keeps, and deletes the account held, where it
// was, when that is left without an identity.
func putIdentity(tx *Tx, account, held string, who proto.AcctIdentity) error {
	return run(tx,
		stmt(`UPDATE identity SET handle = '' WHERE provider = ? AND handle = ? AND subject <> ?`,
			who.Provider, who.Handle, who.Subject),
		stmt(`INSERT INTO identity(provider, subject, account, handle) VALUES (?, ?, ?, ?)
			ON CONFLICT(provider, subject) DO UPDATE SET account = excluded.account, handle = excluded.handle`,
			who.Provider, who.Subject, account, who.Handle),
		stmt(`DELETE FROM session WHERE account = ?1 AND NOT EXISTS (SELECT 1 FROM identity WHERE account = ?1)`, held),
		stmt(`DELETE FROM account WHERE id = ?1 AND NOT EXISTS (SELECT 1 FROM identity WHERE account = ?1)`, held))
}

// Account is the account without Avatar, its logins Google first; image says
// whether one is stored.
func (a *Accounts) Account(id string) (account proto.Account, image bool, err error) {
	err = a.db.QueryRow(`SELECT name, avatar IS NOT NULL FROM account WHERE id = ?`, id).Scan(&account.Name, &image)
	if err != nil {
		return proto.Account{}, false, none(err)
	}
	account.ID = proto.ID(id)
	rows, err := a.db.Query(`SELECT provider, handle FROM identity WHERE account = ? ORDER BY provider DESC`, id)
	account.Logins, err = collect(rows, err, func(rows *sql.Rows) (l proto.AccountLogin, err error) {
		err = rows.Scan(&l.Provider, &l.Handle)
		return l, err
	})
	return account, image, err
}

func (a *Accounts) Avatar(id string) (image []byte, mediaType string, err error) {
	err = a.db.QueryRow(`SELECT avatar, avatar_type FROM account WHERE id = ? AND avatar IS NOT NULL`, id).
		Scan(&image, &mediaType)
	return image, mediaType, none(err)
}

// Find is the account whose identity at provider has this handle, compared
// without case; no identity has the empty handle.
func (a *Accounts) Find(provider, handle string) (account string, err error) {
	err = a.db.QueryRow(`SELECT account FROM identity WHERE provider = ? AND handle = ? AND handle <> ''`,
		provider, handle).Scan(&account)
	return account, none(err)
}

// none turns "no row" into no error: what is not there is the zero value.
func none(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	return err
}

type statement struct {
	query string
	args  []any
}

func stmt(query string, args ...any) statement { return statement{query, args} }

// run executes the statements in order and stops at the first error.
func run(tx *Tx, list ...statement) error {
	for _, s := range list {
		if _, err := tx.Exec(s.query, s.args...); err != nil {
			return err
		}
	}
	return nil
}

// jsonText is the JSON of an envelope or a list of device ids, which always
// encode.
func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
