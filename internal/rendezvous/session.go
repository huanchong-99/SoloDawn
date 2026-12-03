package rendezvous

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"time"
)

// A session lasts sessionLife from the sign-in (contracts/account.md section 3).
const sessionLife = 30 * 24 * time.Hour

// The cookies of the service: the session, and the state of a sign-in that
// was started.
const (
	sessionCookie = "solodawn"
	stateCookie   = "solodawn-state"
)

// cookieName is the name of a cookie of the service on a request's
// connection: with the __Host- prefix over TLS. A browser takes a __Host-
// cookie only with Secure and Path=/, and plain HTTP cannot set Secure.
func cookieName(r *http.Request, name string) string {
	if r.TLS != nil {
		return "__Host-" + name
	}
	return name
}

// sessionHash is the stored form of the session a request carries: the
// SHA-256 of its cookie's bytes. A request without such a cookie has none.
func sessionHash(r *http.Request) []byte {
	c, err := r.Cookie(cookieName(r, sessionCookie))
	if err != nil {
		return nil
	}
	secret, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil {
		return nil
	}
	hash := sha256.Sum256(secret)
	return hash[:]
}

// setCookie sets a cookie of the service for maxAge seconds, or with a
// negative maxAge clears it. Secure follows the scheme.
func setCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: cookieName(r, name), Value: value, Path: "/", MaxAge: maxAge, Secure: r.TLS != nil, HttpOnly: true, SameSite: http.SameSiteLaxMode})
}

// session is the live session of a request: its stored hash and its account.
// A request without one is refused.
func (a *accounts) session(r *http.Request) ([]byte, string, error) {
	hash := sessionHash(r)
	account, _, err := a.store.Session(hash, a.now().UnixMilli())
	if err == nil && account == "" {
		err = errUnauthorized
	}
	return hash, account, err
}

// signIn opens a session of an account and sets its cookie: 32 random bytes,
// of which the store gets the SHA-256. A session the request carried is
// deleted.
func (a *accounts) signIn(w http.ResponseWriter, r *http.Request, account string) error {
	if err := a.store.CloseSession(sessionHash(r)); err != nil {
		return err
	}
	secret := make([]byte, 32)
	rand.Read(secret)
	hash := sha256.Sum256(secret)
	if err := a.store.OpenSession(hash[:], account, a.now().Add(sessionLife).UnixMilli()); err != nil {
		return err
	}
	setCookie(w, r, sessionCookie, base64.RawURLEncoding.EncodeToString(secret), int(sessionLife/time.Second))
	return nil
}

// logout deletes the session of the request's cookie and clears the cookie.
func (a *accounts) logout(w http.ResponseWriter, r *http.Request) {
	if err := a.store.CloseSession(sessionHash(r)); err != nil {
		answer(w, nil, err)
		return
	}
	setCookie(w, r, sessionCookie, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

// relays reports whether a connection is given relay credentials
// (contracts/rendezvous.md section 3). Without accounts every connection is.
// With them, one whose WebSocket request carried the cookie of a live
// session, or whose device is valid in the copy of a bound person's log; it
// is judged anew for each frame.
func (a *accounts) relays(session []byte, device string) bool {
	if a == nil {
		return true
	}
	if account, _, err := a.store.Session(session, a.now().UnixMilli()); err == nil && account != "" {
		return true
	}
	owners, err := a.store.Owners(device)
	return err == nil && len(owners) != 0
}
