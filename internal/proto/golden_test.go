package proto

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

var update = flag.Bool("update", false, "replace protocol goldens with the typed examples")

func wireJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func jsonValue(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

// golden holds a typed example to the file of that name, and the file to the
// type the file map gives it.
func golden[T any](t *testing.T, name string, want T) {
	t.Helper()
	if shapes[name] != reflect.TypeFor[T]() {
		t.Fatalf("%s is read as %v in the file map, and written here as %v", name, shapes[name], reflect.TypeFor[T]())
	}
	goldenJSON(t, name, wireJSON(t, want))
}

// goldenJSON is golden for an example that was encoded already.
func goldenJSON(t *testing.T, name string, encoded []byte) {
	t.Helper()
	t.Run(name, func(t *testing.T) {
		path := filepath.Join("testdata", name+".json")
		if *update {
			var pretty bytes.Buffer
			if err := json.Indent(&pretty, encoded, "", "  "); err != nil {
				t.Fatal(err)
			}
			pretty.WriteByte('\n')
			if err := os.WriteFile(path, pretty.Bytes(), 0644); err != nil {
				t.Fatal(err)
			}
		}

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// Compare objects, not the order of their keys. Signed payload strings
		// inside an object are still compared byte for byte.
		if !reflect.DeepEqual(jsonValue(t, encoded), jsonValue(t, data)) {
			t.Fatalf("encoded %s\ngolden  %s", encoded, data)
		}

		got := reflect.New(shapes[name])
		if err := json.Unmarshal(data, got.Interface()); err != nil {
			t.Fatal(err)
		}
		// Every example is read by the function that reads the wire: none lacks
		// a field its type says is always there, or holds a null it has no place
		// for. Compared as JSON values, because a row kept as JSON is spaced anew.
		read := reflect.New(shapes[name])
		if err := Decode(data, read.Interface()); err != nil || !reflect.DeepEqual(jsonValue(t, wireJSON(t, read.Interface())), jsonValue(t, encoded)) {
			t.Fatalf("Decode read %+v, %v\nwant        %s", read.Elem(), err, encoded)
		}
		if roundTrip := wireJSON(t, got.Interface()); !reflect.DeepEqual(jsonValue(t, roundTrip), jsonValue(t, encoded)) {
			t.Fatalf("round trip %s\nwant       %s", roundTrip, encoded)
		}
	})
}

const ts int64 = 1763600000000

func id(label string) string {
	h := sha256.Sum256([]byte(label))
	return base64.RawURLEncoding.EncodeToString(h[:16])
}

// Reproducible signers for wire examples, never application keys.
func signer(label string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("SoloDawn protocol example: " + label))
	return ed25519.NewKeyFromSeed(seed[:])
}

func device(key ed25519.PrivateKey) string {
	return base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey))
}

func signed(key ed25519.PrivateKey, p string) Envelope {
	s := ed25519.Sign(key, []byte("solodawn/1\n"+p))
	return Envelope{Payload: p, Key: device(key), Signature: base64.RawURLEncoding.EncodeToString(s)}
}

var (
	browser = signer("browser")
	node    = signer("node")
	user    = device(browser)
	host    = device(node)
	group   = id("group")
	// workspace is the folder of the example AIs on their host.
	workspace = "/home/dev/website"
	genesis   = DeviceEntry{PayloadHeader{Type: "device", Nonce: ID(id("genesis")), Timestamp: ts - 2}, DeviceChange{user, 1, "add", user, "browser", "phone browser"}}
	addNode   = DeviceEntry{PayloadHeader{Type: "device", Nonce: ID(id("add")), Timestamp: ts - 1}, DeviceChange{user, 2, "add", host, "node", "workstation"}}
)

func TestPairingAndSessionGoldens(t *testing.T) {
	signal := func(kind, to string) SignalHeader {
		return SignalHeader{PayloadHeader{Type: kind, Nonce: ID(id(kind)), Timestamp: ts, To: to}, id("connection")}
	}
	const sdp = "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\ns=-\r\nt=0 0\r\na=group:BUNDLE 0\r\n" +
		"m=application 9 UDP/DTLS/SCTP webrtc-datachannel\r\nc=IN IP4 0.0.0.0\r\na=mid:0\r\na=sctp-port:5000\r\n"
	offer := Offer{signal("offer", host), sdp + "a=ice-ufrag:abc1\r\na=ice-pwd:abcdefghijklmnopqrstuv01\r\na=setup:actpass\r\n" +
		"a=fingerprint:sha-256 98:51:B3:F7:F6:25:1B:69:01:7D:93:D6:F4:A9:0B:2E:3E:27:FF:0C:A9:07:14:1C:82:11:A2:79:98:C9:09:CF\r\n", false}
	golden(t, "offer", offer)
	env := signed(browser, string(wireJSON(t, offer)))
	golden(t, "envelope", env)
	golden(t, "answer", Answer{signal("answer", user), sdp + "a=ice-ufrag:abc2\r\na=ice-pwd:abcdefghijklmnopqrstuv02\r\na=setup:active\r\n" +
		"a=fingerprint:sha-256 AB:9F:14:A9:1B:0B:71:6F:BF:BE:34:DA:42:E0:68:EF:14:36:E4:A6:04:0C:15:22:31:E8:0A:E3:89:92:50:2A\r\n"})
	golden(t, "ice", ICECandidate{signal("ice", host), "candidate:1 1 UDP 2130706431 192.0.2.1 47800 typ host", "0"})
	pair := Pair{"pair", user, "browser", "phone browser", "a", "LSa7ZkmFClacGrJ6bsUg1G3yTiycOY3RZf3rskaRwCo", ts + 600_000}
	golden(t, "pair", pair)
	rendezvousGoldens(t, env, pair)

	golden(t, "device-add", addNode)
	golden(t, "device-revoke", DeviceEntry{PayloadHeader{Type: "device", Nonce: ID(id("revoke")), Timestamp: ts + 1}, DeviceChange{User: user, Version: 3, Op: "revoke", Device: host}})
	golden(t, "devlog", Devlog{"devlog", user, []Envelope{
		signed(browser, string(wireJSON(t, genesis))),
		signed(browser, " "+string(wireJSON(t, addNode))),
	}})
	golden(t, "hello", Hello{Request{"hello", 1}, 6, "browser", "phone browser", []string{}})
	// What reaches the node without the rendezvous comes first, then its rendezvous (datachannel.md section 3).
	addrs := []string{"ws://192.0.2.10:47800/rv", "wss://rv.example/rv"}
	groups := []GroupSummary{{group, "Website", 812}}
	golden(t, "welcome", Welcome{Type: "welcome", Success: Success{1, true}, V: 6, Device: host, Name: "workstation", Version: "v0.3.1", Time: ts, Addrs: addrs, Groups: groups, Owner: true})
	// The welcome to a joining peer: no group yet, and the group of its invitation or code.
	golden(t, "welcome-joining", Welcome{Type: "welcome", Success: Success{1, true}, V: 6, Device: host, Name: "workstation", Version: "v0.3.1", Time: ts, Addrs: addrs, Groups: []GroupSummary{}, Owner: false, Join: group})
	// The welcome to a former member of a deleted group: no remaining group, and the deleted group's id.
	golden(t, "welcome-deleted", Welcome{Type: "welcome", Success: Success{1, true}, V: 6, Device: host, Name: "workstation", Version: "v0.3.1", Time: ts, Addrs: addrs, Groups: []GroupSummary{}, Deleted: []string{group}, Owner: false})
}
