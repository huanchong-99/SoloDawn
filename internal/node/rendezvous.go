package node

import (
	"embed"
	"errors"
	"io/fs"
	"os"

	"github.com/huanchong-99/SoloDawn/internal/rendezvous"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

// The glob includes the placeholder in builds made before the web build.
//
//go:embed webdist/*
var assets embed.FS

type RendezvousOptions = rendezvous.Options

// Rendezvous runs the standalone signalling, static file and ICE service,
// with accounts when its options turn a sign-in provider on.
func Rendezvous(opts RendezvousOptions) error {
	web, _ := fs.Sub(assets, "webdist") // a valid, constant fs path
	var db accountDB
	defer db.close()
	return opts.Serve(web, db.open)
}

// accountDB is the database of the account service (contracts/account.md
// section 9), which the service opens only when a provider is on, and which
// is closed when the service has ended.
type accountDB struct{ accounts *store.Accounts }

func openPrivate(file string) error {
	f, err := os.OpenFile(file, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return errors.Join(f.Close(), ownerOnly(file))
}

func (d *accountDB) open(file string) (rendezvous.AccountStore, error) {
	if err := openPrivate(file); err != nil {
		return nil, err
	}
	accounts, err := store.OpenAccounts(file)
	if err != nil {
		return nil, err
	}
	d.accounts = accounts
	return accounts, nil
}

func (d *accountDB) close() {
	if d.accounts != nil {
		d.accounts.Close()
	}
}
