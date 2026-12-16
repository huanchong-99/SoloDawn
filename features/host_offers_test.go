//go:build acceptance

package features

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cucumber/godog"
	"github.com/huanchong-99/SoloDawn/internal/host"
	"github.com/huanchong-99/SoloDawn/internal/proto"
)

const (
	offersGroup  = "rZNvy-1jH6Z-BcPqA5U5BQ"
	offersMember = "1PC8WineBrUQ-apCjx7tug"
)

// offersHome is a home that records the payload of each command it is sent.
type offersHome struct {
	done chan struct{}
	cmds chan string
}

func (o *offersHome) Send(any) error               { return nil }
func (o *offersHome) Path() string                 { return "local" }
func (o *offersHome) PathChanged() <-chan struct{} { return nil }
func (o *offersHome) Done() <-chan struct{}        { return o.done }
func (o *offersHome) Request(_ context.Context, build func(int64) any) (json.RawMessage, error) {
	if cmd, ok := build(1).(proto.Cmd); ok {
		o.cmds <- cmd.Env.Payload
	}
	return json.RawMessage(`{"re":1,"ok":true}`), nil
}

// The offers a host sends with a member status (contracts/commands.md 1.9).
func registerOffersSteps(sc *godog.ScenarioContext, w *hostModelsWorld) {
	var home *offersHome
	sc.Step(`^the scripted claude list has 30 models, the first with an id of 101 characters and the second with 10 levels and a name of 120 characters$`, func() error {
		levels := []string{strings.Repeat("e", 33)}
		for i := 1; i <= 9; i++ {
			levels = append(levels, fmt.Sprintf("l%d", i))
		}
		models := []map[string]any{
			{"value": strings.Repeat("m", 101), "displayName": "Too long"},
			{"value": "long-name", "displayName": strings.Repeat("ñ", 120), "supportsEffort": true, "supportedEffortLevels": levels},
		}
		for i := range 28 {
			models = append(models, map[string]any{"value": fmt.Sprintf("model-%d", i)})
		}
		list, err := json.Marshal(models)
		if err != nil {
			return err
		}
		return w.script("claude", `{"session":"models","steps":[{"dir":"stdin","msg":{"type":"control_request","request_id":"models","request":{"subtype":"initialize"}}},{"dir":"stdout","msg":{"type":"control_response","response":{"subtype":"success","request_id":"models","response":{"models":`+string(list)+`}}}},{"dir":"eof"}]}`)
	})
	sc.Step(`^the model-discovery host has a claude member "([^"]+)"$`, func(name string) error {
		return w.host.Sessions.Create(host.Session{SessionKey: host.SessionKey{Group: offersGroup, Member: offersMember}, Kind: host.GroupSession, Folder: w.dir, Agent: "claude", Home: "home-a", Name: name})
	})
	hello := func() {
		home = &offersHome{done: make(chan struct{}), cmds: make(chan string, 8)}
		w.host.Attach("home-a", home)
	}
	sc.Step(`^the model-discovery host says hello to the member's home$`, hello)
	sc.Step(`^the model-discovery host says hello to the member's home again$`, hello)
	sc.Step(`^the model-discovery host joins claude as "([^"]+)" to a group$`, func(name string) error {
		hello()
		w.host.Rows.Put(offersGroup, "group", offersGroup, json.RawMessage(accJSON(proto.GroupRow{RowHeader: proto.RowHeader{Type: "group", ID: offersGroup}, Name: "Website", Home: "home-a"})))
		for _, cmd := range []struct {
			name    string
			payload any
		}{
			{"agent.set", proto.AgentSet{HostCommand: proto.HostCommand{Type: "agent.set", Nonce: proto.NewNonce(), To: w.host.Key.ID()}, Agent: "claude", Account: "personal"}},
			{"host.join", proto.HostJoin{HostCommand: proto.HostCommand{Type: "host.join", Nonce: proto.NewNonce(), To: w.host.Key.ID()}, Group: offersGroup, Home: "home-a", Agent: "claude", Name: name, Workspace: w.dir}},
		} {
			if _, err := host.Surface[cmd.name](context.Background(), w.host, nil, "owner-browser", json.RawMessage(accJSON(cmd.payload))); err != nil {
				return err
			}
		}
		if added := <-home.cmds; !strings.Contains(added, `"op":"add_ai"`) {
			return fmt.Errorf("the join sent %s first", added)
		}
		return nil
	})
	sc.Step(`^the member status offers 24 models: "long-name" with 8 levels and a name of 100 characters, then "model-0" to "model-22"$`, func() error {
		var payload string
		select {
		case payload = <-home.cmds:
		case <-time.After(10 * time.Second):
			return fmt.Errorf("no member status after the hello")
		}
		var status proto.MemberStatus[any]
		if err := proto.Decode([]byte(payload), &status); err != nil {
			return err
		}
		want := []proto.ModelOffer{{Model: "long-name", Name: strings.Repeat("ñ", 100), Efforts: []string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8"}}}
		for i := range 23 {
			want = append(want, proto.ModelOffer{Model: fmt.Sprintf("model-%d", i), Name: fmt.Sprintf("model-%d", i), Efforts: []string{}})
		}
		if status.Offers == nil {
			return fmt.Errorf("the status has no offers: %s", payload)
		}
		return hostModelsEqual(*status.Offers, want)
	})
}
