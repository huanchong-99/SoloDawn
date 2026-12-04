package store

import (
	"path/filepath"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/proto"
)

// accountStore is the interface of contracts/account.md section 10, which
// internal/rendezvous declares; Accounts implements it.
type accountStore interface {
	SignIn(who proto.AcctIdentity, link string, now int64) (account string, ok bool, err error)
	Account(id string) (account proto.Account, image bool, err error)
	Avatar(id string) (image []byte, mediaType string, err error)
	Find(provider, handle string) (account string, err error)
	OpenSession(hash []byte, account string, expires int64) error
	Session(hash []byte, now int64) (account, device string, err error)
	PinSession(hash []byte, device string) (pinned string, err error)
	CloseSession(hash []byte) error
	CloseSessionsOf(device, account string) error
	Bound(account string) (user string, err error)
	AccountOf(user string) (account string, err error)
	Bind(account, user string, claim proto.Envelope, entries []proto.Envelope, valid []string) error
	Copy(user string) ([]proto.Envelope, error)
	Extend(user string, entries []proto.Envelope, valid []string) error
	Owners(device string) (users []string, err error)
	Seen(device string, now int64) error
	LastSeen(devices []string) (map[string]int64, error)
}

var _ accountStore = (*Accounts)(nil)

func openAccounts(t *testing.T) *Accounts {
	t.Helper()
	a, err := OpenAccounts(":memory:")
	check(t, err)
	t.Cleanup(func() { a.Close() })
	return a
}

func exec(t *testing.T, a *Accounts, query string) {
	t.Helper()
	_, err := a.db.Exec(query)
	check(t, err)
}

func google(subject, handle, name string) proto.AcctIdentity {
	return proto.AcctIdentity{Provider: "google", Subject: subject, Handle: handle, Name: name,
		Avatar: []byte{0x89, 'P', 'N', 'G'}, AvatarType: "image/png"}
}

func github(subject, handle string) proto.AcctIdentity {
	return proto.AcctIdentity{Provider: "github", Subject: subject, Handle: handle, Name: handle}
}

func signIn(t *testing.T, a *Accounts, who proto.AcctIdentity, link string) (string, bool) {
	t.Helper()
	account, ok, err := a.SignIn(who, link, 1000)
	check(t, err)
	return account, ok
}

func TestAccountsSchemaAndReopen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "accounts.db")
	a, err := OpenAccounts(path)
	check(t, err)
	equal(t, scalar[string](t, a.db, "PRAGMA journal_mode"), "wal")
	equal(t, scalar[int](t, a.db, "PRAGMA user_version"), 1)
	equal(t, a.db.Stats().MaxOpenConnections, 1)
	equal(t, scalar[string](t, a.db, `SELECT group_concat(name, ',' ORDER BY name) FROM pragma_table_list
		WHERE name NOT LIKE 'sqlite_%' AND strict = 1`), "account,binding,copy,copy_device,device_seen,identity,session")
	equal(t, scalar[string](t, a.db, `SELECT group_concat(name, ',' ORDER BY name) FROM sqlite_schema
		WHERE type = 'index' AND name NOT LIKE 'sqlite_%'`), "identity_by_account,identity_by_handle")
	id, _ := signIn(t, a, google("g1", "lin@example.com", "Lin"), "")
	check(t, a.Close())
	a, err = OpenAccounts(path)
	check(t, err)
	defer a.Close()
	got, _, err := a.Account(id)
	check(t, err)
	equal(t, got.Name, "Lin")
}

func TestOpenAccountsFails(t *testing.T) {
	_, err := OpenAccounts(filepath.Join(t.TempDir(), "missing", "accounts.db"))
	if err == nil {
		t.Fatal("opened a file in a missing folder")
	}
}

func TestSignInMakesAndUpdatesAccount(t *testing.T) {
	a := openAccounts(t)
	id, ok := signIn(t, a, google("g1", "lin@example.com", "Lin"), "")
	equal(t, ok, true)
	equal(t, len(id), 22)
	got, image, err := a.Account(id)
	check(t, err)
	equal(t, got, proto.Account{ID: proto.ID(id), Name: "Lin", Logins: []proto.AccountLogin{{Provider: "google", Handle: "lin@example.com"}}})
	equal(t, image, true)
	img, media, err := a.Avatar(id)
	check(t, err)
	equal(t, img, []byte{0x89, 'P', 'N', 'G'})
	equal(t, media, "image/png")

	again := proto.AcctIdentity{Provider: "google", Subject: "g1", Name: "Lin Zhou"}
	same, ok, err := a.SignIn(again, "", 2000)
	check(t, err)
	equal(t, same, id)
	equal(t, ok, true)
	got, image, err = a.Account(id)
	check(t, err)
	equal(t, got, proto.Account{ID: proto.ID(id), Name: "Lin Zhou", Logins: []proto.AccountLogin{{Provider: "google", Handle: ""}}})
	equal(t, image, false)
	img, media, err = a.Avatar(id)
	check(t, err)
	equal(t, img, []byte(nil))
	equal(t, media, "")
	equal(t, scalar[string](t, a.db, "SELECT created || ',' || seen FROM account"), "1000,2000")
	equal(t, scalar[int](t, a.db, "SELECT count(*) FROM account"), 1)
}

func TestAvatarWithoutTypeIsNotStored(t *testing.T) {
	a := openAccounts(t)
	who := google("g1", "", "Lin")
	who.AvatarType = ""
	id, _ := signIn(t, a, who, "")
	_, image, err := a.Account(id)
	check(t, err)
	equal(t, image, false)
	img, media, err := a.Avatar(id)
	check(t, err)
	equal(t, img, []byte(nil))
	equal(t, media, "")
	equal(t, scalar[int](t, a.db, "SELECT count(*) FROM account WHERE avatar IS NULL AND avatar_type IS NULL"), 1)
}

func TestMissingAccountIsZero(t *testing.T) {
	a := openAccounts(t)
	got, image, err := a.Account("none")
	check(t, err)
	equal(t, got, proto.Account{})
	equal(t, image, false)
	img, media, err := a.Avatar("none")
	check(t, err)
	equal(t, img, []byte(nil))
	equal(t, media, "")
}

func TestLinkAddsIdentityAndKeepsNameAndImage(t *testing.T) {
	a := openAccounts(t)
	id, _ := signIn(t, a, google("g1", "lin@example.com", "Lin"), "")
	got, ok, err := a.SignIn(github("7", "linzhou-dev"), id, 3000)
	check(t, err)
	equal(t, got, id)
	equal(t, ok, true)
	account, image, err := a.Account(id)
	check(t, err)
	equal(t, account.Name, "Lin")
	equal(t, image, true)
	equal(t, account.Logins, []proto.AccountLogin{{Provider: "google", Handle: "lin@example.com"}, {Provider: "github", Handle: "linzhou-dev"}})
	equal(t, scalar[int64](t, a.db, "SELECT seen FROM account"), int64(1000))
}

func TestLinkRefusedWritesNothing(t *testing.T) {
	a := openAccounts(t)
	id, _ := signIn(t, a, github("7", "kai-dev"), "")
	other, _ := signIn(t, a, github("8", "lin-dev"), "")
	_, ok := signIn(t, a, github("8", "KAI-DEV"), id)
	equal(t, ok, false)
	_, ok = signIn(t, a, github("9", "kai-dev"), id)
	equal(t, ok, false)
	_, ok = signIn(t, a, github("7", "kai-dev"), id)
	equal(t, ok, false)
	equal(t, scalar[string](t, a.db, "SELECT group_concat(subject || ':' || account || ':' || handle, ',' ORDER BY subject) FROM identity"),
		"7:"+id+":kai-dev,8:"+other+":lin-dev")

	check(t, a.Bind(other, "U", proto.Envelope{}, entries("u"), []string{"u"}))
	fresh, _ := signIn(t, a, google("g1", "", "New"), "")
	_, ok = signIn(t, a, github("8", "lin-dev"), fresh)
	equal(t, ok, false)
	found, err := a.Find("github", "lin-dev")
	check(t, err)
	equal(t, found, other)
}

func TestLinkMovesIdentityOutOfUnboundAccount(t *testing.T) {
	a := openAccounts(t)
	id, _ := signIn(t, a, google("g1", "lin@example.com", "Lin"), "")
	loose, _ := signIn(t, a, github("7", "lin-dev"), "")
	check(t, a.OpenSession([]byte("mine"), id, 1<<60))
	check(t, a.OpenSession([]byte("loose"), loose, 1<<60))
	_, ok := signIn(t, a, github("7", "lin-dev"), id)
	equal(t, ok, true)
	account, _, err := a.Account(loose)
	check(t, err)
	equal(t, account, proto.Account{})
	gone, _, err := a.Session([]byte("loose"), 0)
	check(t, err)
	equal(t, gone, "")
	kept, _, err := a.Session([]byte("mine"), 0)
	check(t, err)
	equal(t, kept, id)
	found, err := a.Find("github", "lin-dev")
	check(t, err)
	equal(t, found, id)
}

func TestLinkMoveKeepsAccountWithAnotherIdentity(t *testing.T) {
	a := openAccounts(t)
	id, _ := signIn(t, a, google("g1", "lin@example.com", "Lin"), "")
	both, _ := signIn(t, a, google("g2", "kai@example.com", "Kai"), "")
	_, ok := signIn(t, a, github("7", "kai-dev"), both)
	equal(t, ok, true)
	check(t, a.OpenSession([]byte("both"), both, 1<<60))
	_, ok = signIn(t, a, github("7", "kai-dev"), id)
	equal(t, ok, true)
	account, _, err := a.Account(both)
	check(t, err)
	equal(t, account.Logins, []proto.AccountLogin{{Provider: "google", Handle: "kai@example.com"}})
	kept, _, err := a.Session([]byte("both"), 0)
	check(t, err)
	equal(t, kept, both)
}

func TestHandleIsHeldByOneIdentity(t *testing.T) {
	a := openAccounts(t)
	old, _ := signIn(t, a, github("7", "Kai-Dev"), "")
	found, err := a.Find("github", "kai-dev")
	check(t, err)
	equal(t, found, old)
	renamed, _ := signIn(t, a, github("8", "kai-dev"), "")
	found, err = a.Find("github", "KAI-DEV")
	check(t, err)
	equal(t, found, renamed)
	equal(t, scalar[string](t, a.db, "SELECT handle FROM identity WHERE subject = '7'"), "")
	found, err = a.Find("google", "kai-dev")
	check(t, err)
	equal(t, found, "")
	found, err = a.Find("github", "")
	check(t, err)
	equal(t, found, "")
}

func TestSessions(t *testing.T) {
	a := openAccounts(t)
	exec(t, a, "INSERT INTO session(hash, account, expires) VALUES (x'01', 'A', 1)")
	check(t, a.OpenSession([]byte("s"), "A", 5000))
	equal(t, scalar[int](t, a.db, "SELECT count(*) FROM session WHERE hash = x'01'"), 0)
	account, device, err := a.Session([]byte("s"), 4999)
	check(t, err)
	equal(t, account+"|"+device, "A|")
	account, device, err = a.Session([]byte("s"), 5000)
	check(t, err)
	equal(t, account+"|"+device, "|")

	pinned, err := a.PinSession([]byte("s"), "d1")
	check(t, err)
	equal(t, pinned, "d1")
	pinned, err = a.PinSession([]byte("s"), "d2")
	check(t, err)
	equal(t, pinned, "d1")
	_, device, err = a.Session([]byte("s"), 0)
	check(t, err)
	equal(t, device, "d1")
	pinned, err = a.PinSession([]byte("none"), "d2")
	check(t, err)
	equal(t, pinned, "")

	// Sessions pinned to one device in two accounts, and one pinned to
	// nobody: only those of the account that is named are deleted.
	for hash, account := range map[string]string{"t": "A", "u": "B", "v": "A"} {
		check(t, a.OpenSession([]byte(hash), account, 1<<60))
	}
	for _, hash := range []string{"t", "u"} {
		_, err = a.PinSession([]byte(hash), "d1")
		check(t, err)
	}
	hashes := func() string {
		return scalar[string](t, a.db, "SELECT coalesce(group_concat(CAST(hash AS TEXT), ''), '') FROM (SELECT hash FROM session ORDER BY hash)")
	}
	equal(t, hashes(), "tuv")
	for _, other := range [][2]string{{"d2", "A"}, {"d1", "C"}, {"", "A"}, {"d1", ""}} {
		check(t, a.CloseSessionsOf(other[0], other[1]))
		equal(t, hashes(), "tuv")
	}
	check(t, a.CloseSessionsOf("d1", "A"))
	equal(t, hashes(), "uv")
	account, device, err = a.Session([]byte("u"), 0)
	check(t, err)
	equal(t, account+"|"+device, "B|d1")
	check(t, a.CloseSessionsOf("d1", "B"))
	equal(t, hashes(), "v")
	check(t, a.CloseSession([]byte("v")))
	equal(t, scalar[int](t, a.db, "SELECT count(*) FROM session"), 0)
}

func entries(keys ...string) []proto.Envelope {
	list := make([]proto.Envelope, len(keys))
	for i, k := range keys {
		list[i] = proto.Envelope{Payload: `{"t":"device","ver":` + string(rune('1'+i)) + `,"name":"<&>"}`, Key: k, Signature: "s" + k}
	}
	return list
}

func copyOf(t *testing.T, a *Accounts, user string) []proto.Envelope {
	t.Helper()
	list, err := a.Copy(user)
	check(t, err)
	return list
}

func owners(t *testing.T, a *Accounts, device string) []string {
	t.Helper()
	users, err := a.Owners(device)
	check(t, err)
	return users
}

func TestBindAndExtend(t *testing.T) {
	a := openAccounts(t)
	equal(t, copyOf(t, a, "U"), []proto.Envelope{})
	claim := proto.Envelope{Payload: `{"t":"acct.bind"}`, Key: "d1", Signature: "c"}
	log := entries("d1", "d1", "d2")
	check(t, a.Bind("A", "U", claim, log[:2], []string{"d1", "d2"}))
	user, err := a.Bound("A")
	check(t, err)
	equal(t, user, "U")
	account, err := a.AccountOf("U")
	check(t, err)
	equal(t, account, "A")
	equal(t, scalar[string](t, a.db, "SELECT claim FROM binding"), `{"p":"{\"t\":\"acct.bind\"}","k":"d1","s":"c"}`)
	equal(t, copyOf(t, a, "U"), log[:2])
	equal(t, owners(t, a, "d2"), []string{"U"})

	check(t, a.Seen("d1", 10))
	check(t, a.Seen("d2", 20))
	check(t, a.Extend("U", log[2:], []string{"d2"}))
	equal(t, copyOf(t, a, "U"), log)
	equal(t, scalar[string](t, a.db, "SELECT group_concat(ver, ',' ORDER BY ver) FROM copy"), "1,2,3")
	equal(t, owners(t, a, "d1"), []string{})
	equal(t, owners(t, a, "d2"), []string{"U"})
	seen, err := a.LastSeen([]string{"d1", "d2"})
	check(t, err)
	equal(t, seen, map[string]int64{"d2": 20})

	again := proto.Envelope{Payload: `{"t":"acct.bind","n":"2"}`, Key: "d2", Signature: "c2"}
	check(t, a.Bind("A", "U", again, nil, []string{"d2", "d3"}))
	equal(t, copyOf(t, a, "U"), log)
	equal(t, owners(t, a, "d3"), []string{"U"})
	equal(t, scalar[string](t, a.db, "SELECT claim FROM binding"), jsonText(again))
}

func TestBindReplacesAnotherPerson(t *testing.T) {
	a := openAccounts(t)
	check(t, a.Bind("A", "U", proto.Envelope{}, entries("u1"), []string{"u1"}))
	check(t, a.Bind("B", "W", proto.Envelope{}, entries("w1"), []string{"w1", "x"}))
	check(t, a.Bind("C", "X", proto.Envelope{}, entries("x"), []string{"x"}))
	check(t, a.Seen("u1", 5))
	check(t, a.Seen("x", 6))
	check(t, a.Bind("A", "V", proto.Envelope{Key: "v1"}, entries("v1"), []string{"v1"}))
	user, err := a.Bound("A")
	check(t, err)
	equal(t, user, "V")
	account, err := a.AccountOf("U")
	check(t, err)
	equal(t, account, "")
	equal(t, copyOf(t, a, "U"), []proto.Envelope{})
	equal(t, copyOf(t, a, "V"), entries("v1"))
	equal(t, owners(t, a, "u1"), []string{})
	equal(t, owners(t, a, "x"), []string{"W", "X"})
	seen, err := a.LastSeen([]string{"u1", "x", "never"})
	check(t, err)
	equal(t, seen, map[string]int64{"x": 6})
}

func TestExtendRefusesHeldAndSkippedVersions(t *testing.T) {
	a := openAccounts(t)
	log := entries("d1", "d1", "d1")
	check(t, a.Bind("A", "U", proto.Envelope{}, log[:1], []string{"d1"}))
	unchanged := func() {
		t.Helper()
		equal(t, copyOf(t, a, "U"), log[:1])
		equal(t, owners(t, a, "d1"), []string{"U"})
		equal(t, owners(t, a, "d2"), []string{})
	}
	held := proto.Envelope{Payload: `{"t":"device","ver":1}`, Key: "d1", Signature: "other"}
	err := a.Extend("U", []proto.Envelope{log[1], held}, []string{"d2"})
	equal(t, err.Error(), "constraint failed: UNIQUE constraint failed: copy.user, copy.ver (1555)")
	unchanged()
	err = a.Extend("U", log[2:], []string{"d2"})
	equal(t, err.Error(), "copy of U: entry at version 3, want 2")
	unchanged()
	err = a.Bind("A", "U", proto.Envelope{}, log[2:], []string{"d2"})
	equal(t, err.Error(), "copy of U: entry at version 3, want 2")
	unchanged()
}

func TestSeenUpdates(t *testing.T) {
	a := openAccounts(t)
	check(t, a.Bind("A", "U", proto.Envelope{}, entries("d1"), []string{"d1"}))
	check(t, a.Seen("d1", 10))
	check(t, a.Seen("d1", 30))
	check(t, a.Seen("stranger", 40))
	seen, err := a.LastSeen([]string{"d1", "stranger"})
	check(t, err)
	equal(t, seen, map[string]int64{"d1": 30})
	equal(t, scalar[int](t, a.db, "SELECT count(*) FROM device_seen"), 1)
	seen, err = a.LastSeen(nil)
	check(t, err)
	equal(t, seen, map[string]int64{})
}

func TestAccountsFailingStatements(t *testing.T) {
	refuse := func(t *testing.T, a *Accounts, table string) {
		exec(t, a, "CREATE TRIGGER refuse_"+table+" BEFORE INSERT ON "+table+" BEGIN SELECT RAISE(ABORT, 'refused'); END")
	}
	want := "constraint failed: refused (1811)"
	t.Run("account", func(t *testing.T) {
		a := openAccounts(t)
		refuse(t, a, "account")
		_, _, err := a.SignIn(google("g1", "", "Lin"), "", 1)
		equal(t, err.Error(), want)
	})
	t.Run("identity", func(t *testing.T) {
		a := openAccounts(t)
		id, _ := signIn(t, a, google("g1", "", "Lin"), "")
		refuse(t, a, "identity")
		_, _, err := a.SignIn(google("g2", "", "Kai"), "", 1)
		equal(t, err.Error(), want)
		_, _, err = a.SignIn(github("7", "lin-dev"), id, 1)
		equal(t, err.Error(), want)
		equal(t, scalar[int](t, a.db, "SELECT count(*) FROM account"), 1)
	})
	t.Run("logins", func(t *testing.T) {
		a := openAccounts(t)
		id, _ := signIn(t, a, google("g1", "", "Lin"), "")
		exec(t, a, "DROP TABLE identity")
		_, _, err := a.Account(id)
		equal(t, err.Error(), "SQL logic error: no such table: identity (1)")
	})
	t.Run("binding read", func(t *testing.T) {
		a := openAccounts(t)
		exec(t, a, "DROP TABLE binding")
		_, _, err := a.SignIn(google("g1", "", "Lin"), "", 1)
		equal(t, err.Error(), "SQL logic error: no such table: binding (1)")
	})
	t.Run("session", func(t *testing.T) {
		a := openAccounts(t)
		refuse(t, a, "session")
		equal(t, a.OpenSession([]byte("s"), "A", 1).Error(), want)
	})
	t.Run("binding", func(t *testing.T) {
		a := openAccounts(t)
		refuse(t, a, "binding")
		equal(t, a.Bind("A", "U", proto.Envelope{}, nil, nil).Error(), want)
	})
	t.Run("copy", func(t *testing.T) {
		a := openAccounts(t)
		refuse(t, a, "copy")
		equal(t, a.Bind("A", "U", proto.Envelope{}, entries("d1"), []string{"d1"}).Error(), want)
		equal(t, scalar[int](t, a.db, "SELECT count(*) FROM binding"), 0)
		exec(t, a, "DROP TABLE copy")
		equal(t, a.Extend("U", nil, nil).Error(), "SQL logic error: no such table: copy (1)")
	})
}

func TestClosedAccounts(t *testing.T) {
	a, err := OpenAccounts(":memory:")
	check(t, err)
	check(t, a.Close())
	want := "sql: database is closed"
	errs := []error{}
	add := func(err error) { errs = append(errs, err) }
	_, _, err = a.SignIn(google("g1", "", "Lin"), "", 1)
	add(err)
	_, _, err = a.Account("A")
	add(err)
	_, _, err = a.Avatar("A")
	add(err)
	_, err = a.Find("github", "kai-dev")
	add(err)
	add(a.OpenSession([]byte("s"), "A", 1))
	_, _, err = a.Session([]byte("s"), 0)
	add(err)
	_, err = a.PinSession([]byte("s"), "d1")
	add(err)
	add(a.CloseSession([]byte("s")))
	add(a.CloseSessionsOf("d1", "A"))
	_, err = a.Bound("A")
	add(err)
	_, err = a.AccountOf("U")
	add(err)
	add(a.Bind("A", "U", proto.Envelope{}, nil, nil))
	_, err = a.Copy("U")
	add(err)
	add(a.Extend("U", nil, nil))
	_, err = a.Owners("d1")
	add(err)
	add(a.Seen("d1", 1))
	_, err = a.LastSeen([]string{"d1"})
	add(err)
	for i, err := range errs {
		if err == nil || err.Error() != want {
			t.Fatalf("call %d: got %v, want %q", i, err, want)
		}
	}
}
