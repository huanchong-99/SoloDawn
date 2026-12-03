//go:build acceptance

package features

import (
	"context"
	"fmt"
	"reflect"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

func init() {
	stepSets["store_accounts"] = func(sc *godog.ScenarioContext, _ fixtures) {
		storeAccountSteps(sc)
	}
}

func storeAccountSteps(sc *godog.ScenarioContext) {
	var a *store.Accounts
	var main, loose string
	open := func() error {
		var err error
		a, err = store.OpenAccounts(":memory:")
		return err
	}
	entry := func(ver int, op, dev string) proto.Envelope {
		return proto.Envelope{Payload: fmt.Sprintf(`{"t":"device","user":"d1","ver":%d,"op":%q,"dev":%q}`, ver, op, dev), Key: "d1", Signature: "s"}
	}
	expect := func(what string, got, want any) error {
		if !reflect.DeepEqual(got, want) {
			return fmt.Errorf("%s: got %v, want %v", what, got, want)
		}
		return nil
	}
	sc.Step(`^an account bound to a person whose copied log holds two valid devices that have both connected$`, func() error {
		if err := open(); err != nil {
			return err
		}
		log := []proto.Envelope{entry(1, "add", "d1"), entry(2, "add", "d2")}
		if err := a.Bind("A", "d1", log[0], log, []string{"d1", "d2"}); err != nil {
			return err
		}
		if err := a.Seen("d1", 10); err != nil {
			return err
		}
		return a.Seen("d2", 20)
	})
	sc.Step(`^the copy is extended by a revoke of the second device with only the first still valid$`, func() error {
		return a.Extend("d1", []proto.Envelope{entry(3, "revoke", "d2")}, []string{"d1"})
	})
	sc.Step(`^the copy holds the two adds and then the revoke$`, func() error {
		log, err := a.Copy("d1")
		if err != nil {
			return err
		}
		return expect("copy", log, []proto.Envelope{entry(1, "add", "d1"), entry(2, "add", "d2"), entry(3, "revoke", "d2")})
	})
	sc.Step(`^the first device still names that person and the second names nobody$`, func() error {
		first, err := a.Owners("d1")
		if err != nil {
			return err
		}
		second, err := a.Owners("d2")
		if err != nil {
			return err
		}
		return expect("owners", [][]string{first, second}, [][]string{{"d1"}, {}})
	})
	sc.Step(`^only the first device keeps its last connection time$`, func() error {
		seen, err := a.LastSeen([]string{"d1", "d2"})
		if err != nil {
			return err
		}
		return expect("last seen", seen, map[string]int64{"d1": 10})
	})
	sc.Step(`^an account signed in with Google and another signed in with GitHub only, each with a session$`, func() error {
		if err := open(); err != nil {
			return err
		}
		var err error
		main, _, err = a.SignIn(proto.AcctIdentity{Provider: "google", Subject: "g1", Handle: "lin@example.com", Name: "Lin"}, "", 1)
		if err != nil {
			return err
		}
		loose, _, err = a.SignIn(proto.AcctIdentity{Provider: "github", Subject: "7", Handle: "lin-dev", Name: "lin-dev"}, "", 2)
		if err != nil {
			return err
		}
		if err := a.OpenSession([]byte("main"), main, 1<<60); err != nil {
			return err
		}
		return a.OpenSession([]byte("loose"), loose, 1<<60)
	})
	sc.Step(`^the GitHub sign-in is linked to the Google account$`, func() error {
		_, ok, err := a.SignIn(proto.AcctIdentity{Provider: "github", Subject: "7", Handle: "lin-dev", Name: "lin-dev"}, main, 3)
		if err != nil {
			return err
		}
		return expect("linked", ok, true)
	})
	sc.Step(`^the Google account lists its Google and its GitHub logins in that order$`, func() error {
		account, _, err := a.Account(main)
		if err != nil {
			return err
		}
		return expect("logins", account.Logins, []proto.AccountLogin{{Provider: "google", Handle: "lin@example.com"}, {Provider: "github", Handle: "lin-dev"}})
	})
	sc.Step(`^the GitHub-only account and its session are gone$`, func() error {
		account, _, err := a.Account(loose)
		if err != nil {
			return err
		}
		session, _, err := a.Session([]byte("loose"), 0)
		if err != nil {
			return err
		}
		return expect("loose account and session", []string{string(account.ID), session}, []string{"", ""})
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if a != nil {
			defer func() { a = nil }()
			return ctx, a.Close()
		}
		return ctx, nil
	})
}
