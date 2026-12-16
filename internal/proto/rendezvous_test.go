package proto

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"
)

func rendezvousGoldens(t *testing.T, envelope Envelope, pair Pair) {
	t.Helper()
	nonce := id("challenge")
	sig := ed25519.Sign(browser, []byte("solodawn/rv/2\nrv.example\n"+nonce))
	golden(t, "rv-challenge", Challenge{"challenge", nonce, true})
	golden(t, "rv-auth", Auth{"auth", user, base64.RawURLEncoding.EncodeToString(sig)})
	ice := []ICEServer{
		{URLs: []string{"stun:rv.example:3478"}},
		{[]string{"turn:rv.example:3478?transport=udp", "turns:turn.rv.example:443?transport=tcp"}, "1763603600:" + user, id("credential")},
	}
	golden(t, "rv-ready", ICEConfig{Type: "ready", ICE: ice, TTL: 3600, Hosts: true})
	golden(t, "rv-ice-request", RVFrame{"ice"})
	golden(t, "rv-quota-request", RVFrame{"quota"})
	golden(t, "rv-quota-answer", Quota{"quota", 3250000, 52428800})
	golden(t, "rv-ice-answer", ICEConfig{Type: "ice", ICE: ice, TTL: 3600, Hosts: true})
	env := wireJSON(t, envelope)
	golden(t, "rv-to", Route{"to", host, env})
	golden(t, "rv-from", Route{"from", user, env})
	golden(t, "rv-offline", Offline{"offline", host})
	golden(t, "rv-watch", Watch{"watch", []string{host}})
	golden(t, "rv-presence", Presence{"presence", host, true})
	// The room of the pairing secret shown in envelope.md section 6.
	const room = "23b3731de722f5b7425a41416cf5d30b"
	golden(t, "rv-join", RoomID{"join", room})
	golden(t, "rv-joined", RoomID{"joined", room})
	golden(t, "rv-room", RoomData{RoomID{"room", room}, wireJSON(t, pair)})
	// A home hosts the room of the same secret, as the code's room (people.md 2.6), with its pair message
	// as the room's card (role a, exp the end of the code), and leaves it.
	hostCard := Pair{"pair", host, "node", "workstation", "a", "wCzQ-sDqagt-Eafi91RHzBOweAxtxpkYIs7ZnE1Cl-M", ts + 86_400_000}
	golden(t, "rv-join-host", RoomData{RoomID{"join", room}, wireJSON(t, hostCard)})
	golden(t, "rv-leave", RoomID{"leave", room})
	accountFrames(t, ice[:1])
}

// accountFrames are what a rendezvous with accounts adds (contracts/rendezvous.md 2.4).
func accountFrames(t *testing.T, stun []ICEServer) {
	t.Helper()
	// To a device that has not signed in and is in no bound device log: no relay
	// credentials. This server also lets a terminal pass its relay.
	golden(t, "rv-ready-acct", ICEConfig{"ready", stun, 3600, true, true, true})
	golden(t, "rv-acct", AcctHello{"acct", user})
	golden(t, "rv-login", LoginAsk{"login", ID(loginID), user, device(newcomer), "tablet", "Firefox", "Asia/Bangkok", ts})
	golden(t, "rv-login-done", LoginDone{"login.done", ID(loginID), true})
}
