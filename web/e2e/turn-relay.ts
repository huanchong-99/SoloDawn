// Shared local relay-only Pion TURN v5 server helper for browser e2e tests.
// Builds the Go binary once per e2e run root and starts it in its own process group.
import { access, mkdir, mkdtemp, writeFile } from 'node:fs/promises';
import { join, resolve } from 'node:path';
import { setTimeout as delay } from 'node:timers/promises';
import { inject } from 'vitest';
import { exec, type IceServer } from './direct';
import { leader, stop } from './nodes';

const repoDir = resolve(import.meta.dirname, '..', '..');

const turnRelaySource = `package main

import (
	"fmt"
	"net"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"github.com/pion/turn/v5"
)

type relayPool struct {
	turn.RelayAddressGeneratorStatic
	mu    sync.Mutex
	ports map[int]bool
}

func (g *relayPool) AllocatePacketConn(conf turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	conn, addr, err := g.RelayAddressGeneratorStatic.AllocatePacketConn(conf)
	if err != nil {
		return nil, nil, err
	}
	g.mu.Lock()
	g.ports[addr.(*net.UDPAddr).Port] = true
	g.mu.Unlock()
	return relaySocket{PacketConn: conn, pool: g}, addr, nil
}

func (g *relayPool) hasPort(addr net.Addr) bool {
	udp, ok := addr.(*net.UDPAddr)
	if !ok {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.ports[udp.Port]
}

type relaySocket struct {
	net.PacketConn
	pool *relayPool
}

func (s relaySocket) ReadFrom(b []byte) (int, net.Addr, error) {
	for {
		n, addr, err := s.PacketConn.ReadFrom(b)
		if err != nil || s.pool.hasPort(addr) {
			return n, addr, err
		}
	}
}

func main() {
	host := os.Args[1]
	ip := net.ParseIP(host)
	pc, err := net.ListenPacket("udp4", net.JoinHostPort(host, "0"))
	if err != nil {
		os.Exit(1)
	}
	gen := &relayPool{
		RelayAddressGeneratorStatic: turn.RelayAddressGeneratorStatic{
			RelayAddress: ip,
			Address:      host,
		},
		ports: map[int]bool{},
	}
	srv, err := turn.NewServer(turn.ServerConfig{
		Realm: "solodawn.test",
		AuthHandler: func(r *turn.RequestAttributes) (string, []byte, bool) {
			key := turn.GenerateAuthKey("peer", "solodawn.test", "secret")
			return "peer", key, r.Username == "peer"
		},
		PacketConnConfigs: []turn.PacketConnConfig{{
			PacketConn:            pc,
			RelayAddressGenerator: gen,
		}},
	})
	if err != nil {
		os.Exit(1)
	}
	defer srv.Close()
	fmt.Printf("turn:%s?transport=udp\\n", pc.LocalAddr().String())
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
}
`;

export interface TurnRelay {
  url: string;
  pid: number;
  ice: IceServer;
  stop(): Promise<void>;
}

const builtBins = new Map<string, Promise<string>>();

/** Builds the relay-only TURN binary once per binary path and returns its path. */
export function buildTurnRelayBin(binPath: string, workRoot: string): Promise<string> {
  const existing = builtBins.get(binPath);
  if (existing) return existing;
  const building = (async () => {
    try {
      await access(binPath);
      return binPath;
    } catch {
      const srcDir = await mkdtemp(join(workRoot, 'turn-relay-src-'));
      const goFile = join(srcDir, 'main.go');
      await mkdir(resolve(binPath, '..'), { recursive: true });
      await writeFile(goFile, turnRelaySource, 'utf8');
      await exec('go', ['build', '-o', binPath, goFile], { cwd: repoDir });
      return binPath;
    }
  })();
  builtBins.set(binPath, building);
  return building;
}

/** Starts a local relay-only Pion TURN server in its own process group via `leader` and `stop`. */
export async function startTurnRelay(
  host: string,
  options?: { binPath?: string; dir?: string; pidRecord?: string },
): Promise<TurnRelay> {
  const { root, bin } = inject('e2e');
  const engine = inject('browser');
  const binPath = options?.binPath ?? join(bin, `turn-relay-${engine}`);
  await buildTurnRelayBin(binPath, root);
  const proc = leader(
    'turn-relay',
    [binPath, host],
    {},
    options?.dir ?? root,
    options?.pidRecord ?? join(root, 'pids'),
  );
  let url = '';
  let exited = false;
  void proc.closed.then(() => {
    exited = true;
  });
  for (const end = Date.now() + 15_000; !url; await delay(15)) {
    const match = /^(turn:\S+)\r?$/m.exec(proc.output());
    if (match) url = match[1];
    else if (exited || Date.now() > end) {
      await stop(proc);
      throw new Error(`turn-relay failed to print URL:\n${proc.output()}`);
    }
  }
  return {
    url,
    pid: proc.pid,
    ice: { urls: [url], username: 'peer', credential: 'secret' },
    stop: () => stop(proc),
  };
}
