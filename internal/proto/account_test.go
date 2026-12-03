package proto

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"testing"
)

// The examples of the account service (contracts/account.md).
var (
	account   = id("account")
	loginID   = id("login request")
	newcomer  = signer("new browser")
	other     = device(signer("other browser"))
	avatarURI = "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="
	// kai is what the person of the other browser shows of their account.
	kai = MemberAcct{"github", "kai-dev", avatarURI}
)

func acctPayload(kind string) AcctPayload {
	return AcctPayload{kind, ID(id(kind)), ts}
}

func TestAccountGoldens(t *testing.T) {
	golden(t, "acct-providers", Providers{[]string{"google", "github"}})
	golden(t, "acct-me", AcctMe{acctPayload("acct.me"), user})
	bind := AcctBind{acctPayload("acct.bind"), ID(account), user, false}
	golden(t, "acct-bind", bind)
	login := AcctLogin{acctPayload("acct.login"), "tablet", "Firefox", "Asia/Bangkok"}
	golden(t, "acct-login", login)
	golden(t, "acct-deny", AcctDeny{acctPayload("acct.deny"), ID(loginID)})

	log := []Envelope{signed(browser, string(wireJSON(t, genesis))), signed(browser, string(wireJSON(t, addNode)))}
	// A device that belongs to nobody signs its login request with its own key.
	golden(t, "acct-request", AcctRequest{Env: signed(newcomer, string(wireJSON(t, login)))})
	golden(t, "acct-request-bind", AcctRequest{signed(browser, string(wireJSON(t, bind))), log})

	mine := Account{ID(account), "Lin Zhou", []AccountLogin{{"google", "linzhou@example.com"}, {"github", "linzhou-dev"}}, "/api/avatar/" + account}
	golden(t, "acct-state", AcctState{"in", mine, user, log, []AcctDevice{{user, true, ts}, {Device: host}}})
	// An account that nobody has bound, signed in to from a browser that belongs to nobody.
	fresh := Account{ID: ID(id("new account")), Name: "Mina", Logins: []AccountLogin{{"google", "mina@example.com"}}}
	golden(t, "acct-state-new", AcctState{Kind: "new", Account: fresh, Entries: []Envelope{}, Devices: []AcctDevice{}})
	golden(t, "acct-login-answer", AcctLoginAnswer{ID(loginID), ts + 600_000})

	golden(t, "acct-lookup", AcctLookup{"github", "kai-dev"})
	golden(t, "acct-person", AcctPerson{other, []string{other}, "Kai", "github", "kai-dev", "/api/avatar/" + id("kai account")})
	golden(t, "acct-error", AcctError{WireError{Code: "conflict", Message: "The account is bound to another person."}})
}

// A signed account request is an ordinary envelope: the same prefix, and the
// bytes of the payload as they were signed.
func TestAccountRequestIsSignedLikeEveryEnvelope(t *testing.T) {
	var request AcctRequest
	if err := Decode(example(t, "acct-request"), &request); err != nil {
		t.Fatal(err)
	}
	key, _ := base64.RawURLEncoding.DecodeString(request.Env.Key)
	signature, _ := base64.RawURLEncoding.DecodeString(request.Env.Signature)
	if request.Env.Key != device(newcomer) || !ed25519.Verify(key, []byte("solodawn/1\n"+request.Env.Payload), signature) {
		t.Fatalf("the request of %s does not verify under the envelope prefix", request.Env.Key)
	}
	var login AcctLogin
	if err := Decode([]byte(request.Env.Payload), &login); err != nil || login.Type != "acct.login" || login.Zone != "Asia/Bangkok" {
		t.Fatalf("payload read as %+v, %v", login, err)
	}
	if request.Entries != nil {
		t.Errorf("a request that is no bind has entries: %v", request.Entries)
	}
}

// What a reader of the account shapes must and need not find.
func TestAccountShapesAreReadStrictly(t *testing.T) {
	for _, tc := range []struct {
		name string
		json string
		into any
		ok   bool
	}{
		{"a request without its envelope", `{"entries":[]}`, new(AcctRequest), false},
		{"a device that belongs to nobody", `{"t":"acct.me","n":"` + id("n") + `","ts":1}`, new(AcctMe), true},
		{"a bind without replace", `{"t":"acct.bind","n":"` + id("n") + `","ts":1,"account":"` + account + `","user":"` + user + `"}`, new(AcctBind), false},
		{"a bind of an account that is no id", `{"t":"acct.bind","n":"` + id("n") + `","ts":1,"account":"me","user":"` + user + `","replace":true}`, new(AcctBind), false},
		{"a deny of a request that is no id", `{"t":"acct.deny","n":"` + id("n") + `","ts":1,"id":"47"}`, new(AcctDeny), false},
		{"a state without entries", `{"kind":"new","account":{"id":"` + account + `","name":"Mina","logins":[]},"devices":[]}`, new(AcctState), false},
		{"a state whose entries are null", `{"kind":"new","account":{"id":"` + account + `","name":"Mina","logins":[]},"entries":null,"devices":[]}`, new(AcctState), false},
		{"a device never seen", `{"dev":"` + host + `","online":false}`, new(AcctDevice), true},
		{"a person of a Google account", `{"user":"` + other + `","devs":[],"name":"Mina","provider":"google"}`, new(AcctPerson), true},
		{"a person without devices listed", `{"user":"` + other + `","name":"Mina","provider":"google"}`, new(AcctPerson), false},
	} {
		if err := Decode([]byte(tc.json), tc.into); (err == nil) != tc.ok {
			t.Errorf("%s: read %v, want ok %v", tc.name, err, tc.ok)
		}
	}
}

// The two digits that the asking device shows and a device of the person
// finds among three (contracts/account.md section 6), for the examples
// rv-login and acct-login-answer: both sides compute them, the service does
// not, and the contract quotes this value.
func TestLoginNumberOfTheExamples(t *testing.T) {
	sum := sha256.Sum256([]byte("solodawn/login/1\n" + loginID + "\n" + device(newcomer)))
	if got := 10 + int(binary.BigEndian.Uint16(sum[:2]))%90; got != loginNumber {
		t.Errorf("the number of the example request is %d, and the contract says %d", got, loginNumber)
	}
}

// loginNumber is the number contracts/account.md section 6 gives for the
// example request.
const loginNumber = 21
