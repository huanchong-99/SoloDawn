package node

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/huanchong-99/SoloDawn/internal/store"
)

func TestRendezvousListenError(t *testing.T) {
	err := Rendezvous(RendezvousOptions{Listen: "bad"})
	if err == nil || err.Error() != "listen tcp: address bad: missing port in address" {
		t.Fatalf("Rendezvous returned %v", err)
	}
}

// A rendezvous whose configuration turns a provider on opens the account
// database, which makes its file, and closes it when the service ends. One
// whose configuration turns none on starts as it did before, and makes none.
func TestRendezvousWithAccounts(t *testing.T) {
	dir := t.TempDir()
	oauth, db := filepath.Join(dir, "oauth.json"), filepath.Join(dir, "accounts.db")
	run := func(content, database string) error {
		t.Helper()
		if err := os.WriteFile(oauth, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return Rendezvous(RendezvousOptions{Listen: "bad", Accounts: database, OAuth: oauth})
	}
	const listen = "listen tcp: address bad: missing port in address"
	if err := run(`{"google":{"client_id":"","client_secret":""},"github":{"client_id":"","client_secret":""}}`, db); err == nil || err.Error() != listen {
		t.Fatalf("with no provider on: %v", err)
	}
	if _, err := os.Stat(db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the database file: %v", err)
	}
	const on = `{"github":{"client_id":"id","client_secret":"secret"}}`
	// A database that does not open stops the service before it listens.
	if err := run(on, filepath.Join(oauth, "accounts.db")); err == nil || err.Error() == listen {
		t.Fatalf("with a database under a file: %v", err)
	}
	bad := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(bad, []byte("not sqlite"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := run(on, bad); err == nil || err.Error() == listen {
		t.Fatalf("with a corrupt database: %v", err)
	}
	if err := run(on, db); err == nil || err.Error() != listen {
		t.Fatalf("with a provider on: %v", err)
	}
	// The file is there and closed: the store opens it again.
	accounts, err := store.OpenAccounts(db)
	if err != nil {
		t.Fatal(err)
	}
	if account, _, err := accounts.Session([]byte("no session"), 0); account != "" || err != nil {
		t.Fatalf("the database: %q, %v", account, err)
	}
	if err := accounts.Close(); err != nil {
		t.Fatal(err)
	}
}
