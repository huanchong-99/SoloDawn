package proto

// The account service of a rendezvous (contracts/account.md): the bodies of
// its HTTP requests and answers, and the payloads a device signs for it.

// Providers answers GET /auth/providers with the sign-in providers that are
// on: google, github.
type Providers struct {
	Providers []string `json:"providers"`
}

// AcctRequest is the body of a signed request. The payload of Env is one of
// the acct.* types below. Entries is there with acct.bind alone: the whole
// device log of the person the account is bound to.
type AcctRequest struct {
	Env     Envelope   `json:"env"`
	Entries []Envelope `json:"entries,omitempty"`
}

// AcctPayload starts every payload a device signs for the account service. It
// has no g and no to: the service is no device.
type AcctPayload struct {
	Type      string `json:"t"`
	Nonce     ID     `json:"n"`
	Timestamp int64  `json:"ts"`
}

// AcctMe (acct.me) asks where the signing device stands with the account of
// the session. User is the person the device belongs to, left out by a device
// that belongs to nobody.
type AcctMe struct {
	AcctPayload
	User string `json:"user,omitempty"`
}

// AcctBind (acct.bind) binds Account to the person User. Replace is true to
// take the account from another person it is bound to.
type AcctBind struct {
	AcctPayload
	Account ID     `json:"account"`
	User    string `json:"user"`
	Replace bool   `json:"replace"`
}

// AcctLogin (acct.login) asks the devices of the account's person to add the
// signing device. Device, Browser and Zone are what the device says of
// itself: its kind of machine, its browser and its IANA time zone.
type AcctLogin struct {
	AcctPayload
	Device  string `json:"device"`
	Browser string `json:"browser"`
	Zone    string `json:"zone"`
}

// AcctDeny (acct.deny) refuses the login request ID.
type AcctDeny struct {
	AcctPayload
	ID ID `json:"id"`
}

// AccountLogin is one way into an account: the verified e-mail address at
// Google, the login at GitHub.
type AccountLogin struct {
	Provider string `json:"provider"`
	Handle   string `json:"handle"`
}

// Account is an account as its own person reads it. Avatar is the path of its
// stored image on the service, left out when it has none.
type Account struct {
	ID     ID             `json:"id"`
	Name   string         `json:"name"`
	Logins []AccountLogin `json:"logins"`
	Avatar string         `json:"avatar,omitempty"`
}

// AcctDevice is what the service knows of a valid device of a bound person
// beyond its log entries: whether it is connected now, and when it last was,
// left out for a device that never connected.
type AcctDevice struct {
	Device string `json:"dev"`
	Online bool   `json:"online"`
	Seen   int64  `json:"seen,omitempty"`
}

// AcctState answers acct.me and acct.bind. Kind is new, bind, in, conflict or
// pending. User, the person the account is bound to, is left out while it is
// bound to nobody; Entries is the service's copy of that person's device log
// and Devices one entry per valid device of it, both empty without one.
type AcctState struct {
	Kind    string       `json:"kind"`
	Account Account      `json:"account"`
	User    string       `json:"user,omitempty"`
	Entries []Envelope   `json:"entries"`
	Devices []AcctDevice `json:"devices"`
}

// AcctLoginAnswer answers acct.login: the id of the login request and when it
// ends.
type AcctLoginAnswer struct {
	ID       ID    `json:"id"`
	Deadline int64 `json:"deadline"`
}

// AcctLookup is the body of POST /api/lookup: one login, matched exactly.
type AcctLookup = AccountLogin

// AcctPerson answers a lookup: the person an account is bound to. Devs are
// that person's valid browsers, the one seen last first. Handle is left out
// for a Google account, whose address the asker typed. Avatar is a path on
// the service.
type AcctPerson struct {
	User     string   `json:"user"`
	Devs     []string `json:"devs"`
	Name     string   `json:"name"`
	Provider string   `json:"provider"`
	Handle   string   `json:"handle,omitempty"`
	Avatar   string   `json:"avatar,omitempty"`
}

// AcctError is the body of every answer of the service that is an error.
type AcctError struct {
	Err WireError `json:"err"`
}

// AcctIdentity is no wire type: it is what a provider said of the person who
// signed in, as the service hands it to its store (contracts/account.md
// section 10). Handle is the login at GitHub and the verified address at
// Google, empty when Google has not verified it. Avatar is the image itself,
// of the media type AvatarType, or empty.
type AcctIdentity struct {
	Provider   string
	Subject    string
	Handle     string
	Name       string
	Avatar     []byte
	AvatarType string
}
