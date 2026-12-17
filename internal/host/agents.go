package host

import (
	"context"
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/huanchong-99/SoloDawn/internal/proto"
	"github.com/huanchong-99/SoloDawn/internal/store"
)

const (
	agtProbeSeconds   = 5
	agtUpsertFoundSQL = `INSERT INTO agent(agent, cli_version, account) VALUES(?, ?, ?)
		ON CONFLICT(agent) DO UPDATE SET cli_version = excluded.cli_version, account = coalesce(excluded.account, account)`
	agtUpdateAccountSQL = `UPDATE agent SET account = ? WHERE agent = ?`
	agtSelectAgentSQL   = `SELECT account, caps FROM agent WHERE agent = ?`
)

func init() {
	Register(Surface, "agent.set", agtSet)
	Register(Surface, "agent.recheck", agtRecheck)
	Register(Listeners, "agents", agtListen)
	Register(Settled, "agents", settleAgents)
}

type agtFound struct {
	agent   string
	version string
	models  []proto.Model
	usable  bool // the probe knows no reason why a turn would be refused
}

// agtPart keeps the 60 s CLI detection cache and sign-in status for one Host.
// Lock order: probeMu -> Store.Write -> mu. Callers holding mu never wait on
// probeMu or Store.Write.
type agtPart struct {
	probeMu   sync.Mutex
	mu        sync.Mutex
	expiresAt time.Time
	found     []agtFound
	// probing is set while the CLIs are probed again on wg after the 60 s.
	probing bool
	settled bool // Settle has begun: nothing more starts on wg
	wg      sync.WaitGroup
	invalid map[string]bool
}

func settleAgents(h *Host) {
	p := Part[agtPart](h)
	p.mu.Lock()
	p.settled = true
	p.mu.Unlock()
	p.wg.Wait()
}

// start runs fn on p.wg unless Settle has begun. Holding p.mu across wg.Go
// keeps Add from racing with Wait in settleAgents.
func (p *agtPart) start(h *Host, name string, fn func()) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.settled {
		return
	}
	h.bg(p.wg.Go, name, fn)
}

func (p *agtPart) setLoginOK(agent string, ok bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	prev := !p.invalid[agent]
	if ok {
		delete(p.invalid, agent)
	} else {
		if p.invalid == nil {
			p.invalid = map[string]bool{}
		}
		p.invalid[agent] = true
	}
	return prev != ok
}

func (p *agtPart) loginOK(agent string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.invalid[agent]
}

func (p *agtPart) cached(now time.Time) ([]agtFound, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !now.Before(p.expiresAt) {
		return nil, false
	}
	return append([]agtFound(nil), p.found...), true
}

// stale returns the last answer once its 60 s have passed, and whether the
// caller is to probe again: one probe at a time.
func (p *agtPart) stale(now time.Time) ([]agtFound, bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.expiresAt.IsZero() || now.Before(p.expiresAt) {
		return nil, false, false
	}
	again := !p.probing
	p.probing = true
	return append([]agtFound(nil), p.found...), again, true
}

// expire ends the 60 s of the last answer.
func (p *agtPart) expire(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.expiresAt = now
}

func (p *agtPart) endReprobe() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.probing = false
}

func (p *agtPart) storeCache(expiresAt time.Time, found []agtFound) []agtFound {
	p.mu.Lock()
	defer p.mu.Unlock()
	prev := p.found
	p.expiresAt = expiresAt
	p.found = append([]agtFound{}, found...)
	return prev
}

// Agents detects the supported AI CLIs on PATH, keeps the answer for 60 s,
// persists found CLIs in the agent table, and returns their host.info entries
// (contracts/drivers.md section 1.4, contracts/datachannel.md section 7).
// Groups is an empty slice for the caller to fill from session and permission
// state. If ctx ends during a probe, Agents returns ctx.Err() bare (not an
// *Error) for the caller to map to a wire code.
func (h *Host) Agents(ctx context.Context, refresh bool) ([]proto.HostAgent, error) {
	found, err := agtDetect(ctx, h, refresh)
	if err != nil {
		return nil, err
	}
	agents, err := agtLoadAgents(h.Store, Part[agtPart](h), found)
	if err != nil {
		return nil, err
	}
	return append(agents, externalHostAgent()), nil
}

// agtDetect answers from the cache. After its 60 s it still answers with the
// last probe and probes again in the background, so that no host.info waits
// for the CLIs once the node has started (R31).
func agtDetect(ctx context.Context, h *Host, refresh bool) ([]agtFound, error) {
	if !refresh {
		if found, again, ok := Part[agtPart](h).stale(h.Now()); ok {
			if again {
				Part[agtPart](h).start(h, "agents_probe", func() { agtReprobe(ctx, h, found) })
			}
			return found, nil
		}
	}
	return agtProbe(ctx, h, refresh)
}

// agtReprobe probes the CLIs again and pushes host.info when they differ
// from last.
func agtReprobe(ctx context.Context, h *Host, last []agtFound) {
	defer Part[agtPart](h).endReprobe()
	found, err := agtProbe(ctx, h, true)
	if err == nil && !reflect.DeepEqual(found, last) {
		notifyLoginChanged(h)
	}
}

func agtProbe(ctx context.Context, h *Host, refresh bool) ([]agtFound, error) {
	part := Part[agtPart](h)
	found, prev, probed, err := agtProbeLocked(ctx, h, part, refresh)
	if err != nil {
		return nil, err
	}
	if probed {
		pushChangedOffers(h, part, prev, found)
	}
	return found, nil
}

func agtProbeLocked(ctx context.Context, h *Host, part *agtPart, refresh bool) ([]agtFound, []agtFound, bool, error) {
	part.probeMu.Lock()
	defer part.probeMu.Unlock()
	now := h.Now()
	if found, ok := part.cached(now); ok && !refresh {
		return found, nil, false, nil
	}
	found, err := agtProbeAll(ctx)
	if err != nil {
		return nil, nil, false, err
	}
	if err := agtPersistFound(h.Store, found); err != nil {
		return nil, nil, false, err
	}
	return found, part.storeCache(now.Add(time.Minute), found), true, nil
}

func agtProbeAll(ctx context.Context) ([]agtFound, error) {
	var found []agtFound
	for _, agent := range driverNames() {
		version, ok, err := agtProbeOne(ctx, agent)
		if err != nil {
			return nil, err
		}
		if ok {
			models, usable := agtModels(ctx, agent)
			found = append(found, agtFound{agent: agent, version: version, models: models, usable: usable})
		}
	}
	return found, ctx.Err()
}

func driverBinary(agent string) string {
	if d, ok := Drivers[agent].(interface{ Binary() string }); ok {
		return d.Binary()
	}
	return agent
}

func agtProbeOne(ctx context.Context, agent string) (string, bool, error) {
	probeCtx, cancel := context.WithTimeout(ctx, agtProbeSeconds*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, driverBinary(agent), "--version")
	detachTerminal(cmd)
	cmd.WaitDelay = commandWaitDelay
	out, err := cmd.Output()
	if err != nil {
		return "", false, ctx.Err()
	}
	return agtCleanVersion(agent, string(out)), true, nil
}

func agtCleanVersion(agent, raw string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	if len(fields) > 1 && strings.TrimSuffix(fields[0], "-cli") == agent {
		return fields[1]
	}
	return fields[0]
}

func agtPersistFound(db *store.Store, found []agtFound) error {
	if len(found) == 0 {
		return nil
	}
	write := func(tx *store.Tx) error {
		for _, f := range found {
			if _, err := tx.Exec(agtUpsertFoundSQL, f.agent, f.version, onlyAccount(f.agent)); err != nil {
				return err
			}
		}
		return nil
	}
	return db.Write(write)
}

func agtLoadAgents(db *store.Store, part *agtPart, found []agtFound) ([]proto.HostAgent, error) {
	agents := make([]proto.HostAgent, 0, len(found))
	read := func(tx *store.Tx) error {
		defaults, err := readDefaultsTx(tx)
		if err != nil {
			return err
		}
		for _, f := range found {
			item, err := agtReadRow(tx, f, f.usable && part.loginOK(f.agent), defaults)
			if err != nil {
				return err
			}
			agents = append(agents, item)
		}
		return nil
	}
	if err := db.Write(read); err != nil {
		return nil, err
	}
	return agents, nil
}

func agtReadRow(tx *store.Tx, f agtFound, loginOK bool, defaults map[string]proto.Profile) (proto.HostAgent, error) {
	var account *string
	var capsJSON string
	if err := tx.QueryRow(agtSelectAgentSQL, f.agent).Scan(&account, &capsJSON); err != nil {
		return proto.HostAgent{}, err
	}
	var caps proto.Caps
	if err := json.Unmarshal([]byte(capsJSON), &caps); err != nil {
		return proto.HostAgent{}, err
	}
	var def *proto.Profile
	if p, ok := defaults[f.agent]; ok {
		def = &p
	}
	return proto.HostAgent{
		Agent:      f.agent,
		CLIVersion: f.version,
		Account:    account,
		LoginOK:    loginOK,
		Caps:       caps,
		Driver:     agtDriverProto(f.agent),
		Groups:     []proto.AgentGroup{},
		Models:     f.models,
		Defaults:   def,
	}, nil
}

func agtDriverProto(agent string) proto.Driver {
	c := DriverCaps[agent]
	return proto.Driver{Accounts: c.Accounts, Takeover: c.Takeover}
}

func agtListen(h *Host, key SessionKey, e Event) {
	s, ok := h.Sessions.Get(key)
	if !ok {
		return
	}
	if loginOK, changed := agtLoginChange(e); changed && Part[agtPart](h).setLoginOK(s.Agent, loginOK) && loginOK {
		notifyLoginChanged(h)
	}
}

func notifyLoginChanged(h *Host) {
	if h.LoginChanged != nil {
		h.LoginChanged()
	}
}

func agtLoginChange(e Event) (loginOK, changed bool) {
	switch e.Kind {
	case LoginInvalid:
		return false, true
	case TurnEnded:
		return true, e.Status != "failed"
	default:
		return false, false
	}
}

func agtSet(_ context.Context, h *Host, _ Owner, by string, data json.RawMessage) (any, error) {
	cmd, err := agtDecodeSet(data)
	if err != nil {
		return nil, err
	}
	if err := agtWriteAccount(h, cmd.Agent, cmd.Account, by); err != nil {
		return nil, err
	}
	if Part[agtPart](h).setLoginOK(cmd.Agent, true) {
		notifyLoginChanged(h)
	}
	return nil, nil
}

// agtRecheck ends what a failed sign-in left of a CLI, for an owner who has
// signed in again (contracts/commands.md section 2): login_ok is true, the
// CLI's AIs are no longer limited by it and are reported, and what waits for
// them is delivered. The start of the next turn is what tries the sign-in, and
// the CLIs are probed again for what the probe alone sees: a key that is there now.
func agtRecheck(ctx context.Context, h *Host, _ Owner, _ string, data json.RawMessage) (any, error) {
	var cmd proto.AgentRecheck
	if err := proto.Decode(data, &cmd); err != nil {
		return nil, &Error{Code: "bad_request", Message: err.Error()}
	}
	if !agtValidAgent(cmd.Agent) {
		return nil, &Error{Code: "bad_request", Message: "unknown agent: " + cmd.Agent}
	}
	Part[agtPart](h).setLoginOK(cmd.Agent, true)
	Part[agtPart](h).expire(h.Now())
	stateOf(h).endLoginLimit(hostedSlots(h, cmd.Agent))
	releaseHeld(ctx, h, cmd.Agent)
	notifyLoginChanged(h)
	return nil, nil
}

func agtDecodeSet(data json.RawMessage) (proto.AgentSet, error) {
	var cmd proto.AgentSet
	if err := proto.Decode(data, &cmd); err != nil {
		return proto.AgentSet{}, &Error{Code: "bad_request", Message: err.Error()}
	}
	if !agtValidAgent(cmd.Agent) {
		return proto.AgentSet{}, &Error{Code: "bad_request", Message: "unknown agent: " + cmd.Agent}
	}
	return cmd, checkDriverAccount(cmd.Agent, cmd.Account)
}

func agtValidAgent(agent string) bool {
	_, ok := DriverCaps[agent]
	return ok
}

func agtUpdateAccount(tx *store.Tx, agent, account string) (bool, error) {
	res, err := tx.Exec(agtUpdateAccountSQL, account, agent)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

func agtWriteAccount(h *Host, agent, account, by string) error {
	write := func(tx *store.Tx) error {
		updated, err := agtUpdateAccount(tx, agent, account)
		if err != nil {
			return err
		}
		if !updated {
			return &Error{Code: "conflict", Message: agent + " is not found on this machine"}
		}
		_, err = h.Audit(tx, AuditRow{
			Agent:  agent,
			What:   AuditSetting,
			Detail: "account " + account,
			By:     by,
		})
		return err
	}
	return h.Store.Write(write)
}
