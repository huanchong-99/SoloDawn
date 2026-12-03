package node

import (
	"embed"
	"errors"
	"io/fs"

	"github.com/huanchong-99/SoloDawn/internal/rendezvous"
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
	return opts.Serve(web, openAccounts)
}

// openAccounts opens the database of the account service
// (contracts/account.md section 9). The store that implements it is not in
// this version yet, so a service whose operator turned a provider on does not
// start.
func openAccounts(string) (rendezvous.AccountStore, error) {
	return nil, errors.New("--accounts: this version has no account database yet")
}
