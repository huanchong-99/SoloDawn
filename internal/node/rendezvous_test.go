package node

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestRendezvousListenError(t *testing.T) {
	err := Rendezvous(RendezvousOptions{Listen: "bad"})
	if err == nil || err.Error() != "listen tcp: address bad: missing port in address" {
		t.Fatalf("Rendezvous returned %v", err)
	}
}

// The store of the account service is not wired in yet: a rendezvous whose
// operator turned a provider on does not start, and makes no database file.
// One whose configuration turns none on starts as it did before.
func TestRendezvousWithAccounts(t *testing.T) {
	dir := t.TempDir()
	oauth, db := filepath.Join(dir, "oauth.json"), filepath.Join(dir, "accounts.db")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(oauth, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"github":{"client_id":"id","client_secret":"secret"}}`)
	err := Rendezvous(RendezvousOptions{Listen: "bad", Accounts: db, OAuth: oauth})
	if err == nil || err.Error() != "--accounts: this version has no account database yet" {
		t.Fatalf("with a provider on: %v", err)
	}
	write(`{"google":{"client_id":"","client_secret":""},"github":{"client_id":"","client_secret":""}}`)
	err = Rendezvous(RendezvousOptions{Listen: "bad", Accounts: db, OAuth: oauth})
	if err == nil || err.Error() != "listen tcp: address bad: missing port in address" {
		t.Fatalf("with no provider on: %v", err)
	}
	if _, err := os.Stat(db); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the database file: %v", err)
	}
}
