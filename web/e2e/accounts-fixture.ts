// Reusable end-to-end harness for rc.16 account flows:
// - FakeOAuth: local HTTP server implementing authorize, token, userinfo, and PNG avatar for
//   Google and GitHub.
// - startAccountNet: starts the real rendezvous binary with `--accounts <temp db>` and
//   `--oauth <temp json>` (plus optional `--relay-terminal`) and real node processes.
// - UI helpers for signing in, pairing, creating groups, and forcing a TURN relay path.
import { randomBytes } from 'node:crypto';
import { mkdir, mkdtemp, rm, writeFile } from 'node:fs/promises';
import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import type { AddressInfo } from 'node:net';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import type { Page } from 'playwright';
import { expect, inject } from 'vitest';
import {
  createGroup as fillCreateGroup,
  exec,
  finishOnboarding,
  makeFolder,
  poll,
  readPairingCode,
  type IceServer,
} from './direct';
import { leader, startNet, stop, withTimeout, type Env, type Net, type Node } from './nodes';

/** Valid 1x1 transparent PNG (67 bytes) served by FakeOAuth's avatar endpoint. */
const tinyPng = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64',
);

export interface GoogleProfile {
  sub: string;
  name: string;
  email: string;
  picture?: string;
}

export interface GitHubProfile {
  id: number;
  login: string;
  name: string;
  avatar_url?: string;
}

export type Provider = 'google' | 'github';

interface IssuedGrant {
  provider: Provider;
  google?: GoogleProfile;
  github?: GitHubProfile;
}

function readBody(req: IncomingMessage): Promise<string> {
  return new Promise((resolveBody, rejectBody) => {
    const chunks: Buffer[] = [];
    req.on('data', (chunk: Buffer) => chunks.push(chunk));
    req.on('end', () => resolveBody(Buffer.concat(chunks).toString('utf8')));
    req.on('error', rejectBody);
  });
}

function sendJson(res: ServerResponse, status: number, body: unknown) {
  const payload = JSON.stringify(body);
  res.writeHead(status, {
    'content-type': 'application/json',
    'content-length': Buffer.byteLength(payload),
  });
  res.end(payload);
}

/** Local fake OAuth provider serving Google and GitHub endpoints plus a tiny PNG avatar. */
export class FakeOAuth {
  readonly #server: Server;
  readonly #codes = new Map<string, IssuedGrant>();
  readonly #tokens = new Map<string, IssuedGrant>();
  #google: GoogleProfile = {
    sub: 'google-user-1',
    name: 'User Alpha',
    email: 'alpha@example.test',
  };
  #github: GitHubProfile = {
    id: 1001,
    login: 'alpha-gh',
    name: 'User Alpha',
  };
  url = '';

  private constructor() {
    this.#server = createServer((req, res) => {
      void this.#handle(req, res);
    });
  }

  static async start(): Promise<FakeOAuth> {
    const fake = new FakeOAuth();
    await withTimeout(
      new Promise<void>((resolveListen, rejectListen) => {
        fake.#server.once('error', rejectListen);
        fake.#server.listen(0, '127.0.0.1', () => resolveListen());
      }),
      5_000,
      () => 'FakeOAuth listen timed out after 5 s',
    );
    const { port } = fake.#server.address() as AddressInfo;
    fake.url = `http://127.0.0.1:${port}`;
    return fake;
  }

  setGoogle(profile: GoogleProfile) {
    this.#google = { ...profile };
  }

  setGitHub(profile: GitHubProfile) {
    this.#github = { ...profile };
  }

  oauthConfig() {
    return {
      google: {
        client_id: 'fake-google-client',
        client_secret: 'fake-google-secret',
        auth_url: `${this.url}/google/auth`,
        token_url: `${this.url}/google/token`,
        user_url: `${this.url}/google/userinfo`,
      },
      github: {
        client_id: 'fake-github-client',
        client_secret: 'fake-github-secret',
        auth_url: `${this.url}/github/auth`,
        token_url: `${this.url}/github/token`,
        user_url: `${this.url}/github/user`,
      },
    };
  }

  async close(): Promise<void> {
    this.#server.closeAllConnections();
    await withTimeout(
      new Promise<void>((done) => this.#server.close(() => done())),
      5_000,
      () => 'FakeOAuth close timed out after 5 s',
    );
  }

  async #handle(req: IncomingMessage, res: ServerResponse) {
    const parsed = new URL(req.url ?? '/', this.url);
    const path = parsed.pathname;

    if (req.method === 'GET' && path.startsWith('/avatar/')) {
      res.writeHead(200, {
        'content-type': 'image/png',
        'content-length': tinyPng.length,
      });
      res.end(tinyPng);
      return;
    }

    if (req.method === 'GET' && (path === '/google/auth' || path === '/github/auth')) {
      const provider: Provider = path.startsWith('/google/') ? 'google' : 'github';
      const redirectUri = parsed.searchParams.get('redirect_uri') ?? '';
      const state = parsed.searchParams.get('state') ?? '';
      const code = randomBytes(12).toString('hex');
      this.#codes.set(
        code,
        provider === 'google'
          ? { provider, google: { ...this.#google } }
          : { provider, github: { ...this.#github } },
      );
      const back = new URL(redirectUri);
      back.searchParams.set('code', code);
      back.searchParams.set('state', state);
      res.writeHead(302, { location: back.toString() });
      res.end();
      return;
    }

    if (req.method === 'POST' && (path === '/google/token' || path === '/github/token')) {
      const params = new URLSearchParams(await readBody(req));
      const code = params.get('code') ?? '';
      const grant = this.#codes.get(code);
      if (!grant) {
        sendJson(res, 400, { error: 'invalid_grant' });
        return;
      }
      this.#codes.delete(code);
      const token = randomBytes(16).toString('hex');
      this.#tokens.set(token, grant);
      sendJson(res, 200, { access_token: token, token_type: 'Bearer' });
      return;
    }

    if (req.method === 'GET' && (path === '/google/userinfo' || path === '/github/user')) {
      const auth = req.headers.authorization ?? '';
      const token = auth.startsWith('Bearer ') ? auth.slice(7) : '';
      const grant = this.#tokens.get(token);
      if (!grant) {
        sendJson(res, 401, { error: 'invalid_token' });
        return;
      }
      if (path === '/google/userinfo' && grant.google) {
        sendJson(res, 200, {
          sub: grant.google.sub,
          name: grant.google.name,
          email: grant.google.email,
          email_verified: true,
          picture: grant.google.picture ?? `${this.url}/avatar/google.png`,
        });
        return;
      }
      if (path === '/github/user' && grant.github) {
        sendJson(res, 200, {
          id: grant.github.id,
          login: grant.github.login,
          name: grant.github.name,
          avatar_url: grant.github.avatar_url ?? `${this.url}/avatar/github.png`,
        });
        return;
      }
      sendJson(res, 400, { error: 'provider_mismatch' });
      return;
    }

    res.writeHead(404);
    res.end();
  }
}

export interface AccountNetOptions {
  nodes: number;
  /** Enable `--accounts` and `--oauth` (default true). Pass false for the accounts-off spec. */
  oauth?: boolean;
  /** Pass `--relay-terminal` to the rendezvous. */
  relayTerminal?: boolean;
  env?: (node: number) => Env;
}

export interface AccountNet {
  net: Net;
  oauth: FakeOAuth | undefined;
  stop(): Promise<void>;
}

/** Starts a real rendezvous (with temp SQLite DB and fake OAuth config) and real nodes. */
export async function startAccountNet(options: AccountNetOptions): Promise<AccountNet> {
  const { root } = inject('e2e');
  const acctDir = await mkdtemp(join(root, 'acct-'));
  const useOAuth = options.oauth !== false;
  let oauth: FakeOAuth | undefined;
  let net: Net | undefined;
  try {
    const rendezvousArgs: string[] = [];
    if (useOAuth) {
      oauth = await FakeOAuth.start();
      const oauthPath = join(acctDir, 'oauth.json');
      const dbPath = join(acctDir, 'accounts.db');
      await writeFile(oauthPath, JSON.stringify(oauth.oauthConfig()), 'utf8');
      rendezvousArgs.push('--accounts', dbPath, '--oauth', oauthPath);
    }
    if (options.relayTerminal) rendezvousArgs.push('--relay-terminal');
    net = await startNet({
      nodes: options.nodes,
      env: options.env,
      rendezvousArgs,
    });
    return {
      net,
      oauth,
      stop: async () => {
        await net?.stop();
        await oauth?.close();
        await rm(acctDir, { recursive: true, force: true });
      },
    };
  } catch (error) {
    await net?.stop().catch(() => {});
    await oauth?.close().catch(() => {});
    await rm(acctDir, { recursive: true, force: true });
    throw error;
  }
}

/** Opens the app URL and clicks the Google or GitHub sign-in button, waiting for OAuth callback. */
export async function signInWith(page: Page, baseUrl: string, provider: Provider) {
  await page.goto(baseUrl);
  const label = provider === 'google' ? 'Log in with Google' : 'Log in with GitHub';
  const button = page.getByRole('button', { name: label });
  await button.waitFor({ state: 'visible', timeout: 15_000 });
  await Promise.all([
    page.waitForURL((u) => u.origin === new URL(baseUrl).origin, { timeout: 15_000 }),
    button.click(),
  ]);
}

/** Completes the first-time pairing on `#/onboarding` with a real node and waits for enrolment. */
export async function pairOnOnboarding(
  page: Page,
  signalUrl: string,
  node: Node,
  label = 'workstation',
) {
  const code = await readPairingCode(page);
  const paired = await node.run(
    'solodawn',
    'pair',
    code,
    '--name',
    label,
    '--rendezvous',
    signalUrl,
  );
  expect(paired.code, paired.stderr).toBe(0);
  await poll(() => page.locator('input[name="acct-claude"][value="personal"]').count()).toBe(1);
  await page.locator('input[name="acct-claude"][value="personal"]').check();
  await poll(() => page.locator('fieldset.acct').first().isDisabled()).toBe(false);
  await page.locator('input[name="acct-codex"][value="api_key"]').check();
}

/** Signs in with a fresh account (`new` -> Welcome -> pair -> `in`) and opens the app. */
export async function firstSignInAndBind(
  page: Page,
  baseUrl: string,
  signalUrl: string,
  node: Node,
  provider: Provider,
  label = 'workstation',
) {
  await signInWith(page, baseUrl, provider);
  await page.locator('.account-welcome').waitFor({ state: 'visible', timeout: 15_000 });
  await page.getByRole('button', { name: 'Next: connect your first computer' }).click();
  await pairOnOnboarding(page, signalUrl, node, label);
  await finishOnboarding(page);
  await page.locator('.account-menu').waitFor({ state: 'visible', timeout: 15_000 });
}

/** Creates a folder on the node and creates a group through the real UI dialog. */
export async function createGroup(page: Page, node: Node, folderName: string, groupName: string) {
  await makeFolder(node.home, folderName);
  const newBtn = page.getByRole('button', { name: 'New group' }).first();
  await newBtn.waitFor({ state: 'visible', timeout: 15_000 });
  await newBtn.click();
  await fillCreateGroup(page, { name: groupName, member: 'Alpha' });
  await poll(() => page.getByText(groupName, { exact: true }).first().isVisible()).toBe(true);
}

const repoRoot = resolve(dirname(fileURLToPath(import.meta.url)), '../..');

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

func (p *relayPool) AllocatePacketConn(conf turn.AllocateListenerConfig) (net.PacketConn, net.Addr, error) {
	conn, addr, err := p.RelayAddressGeneratorStatic.AllocatePacketConn(conf)
	if err != nil {
		return nil, nil, err
	}
	if udp, ok := conn.LocalAddr().(*net.UDPAddr); ok {
		p.mu.Lock()
		p.ports[udp.Port] = true
		p.mu.Unlock()
	}
	return relaySocket{PacketConn: conn, pool: p}, addr, nil
}

func (p *relayPool) hasPort(addr net.Addr) bool {
	udp, ok := addr.(*net.UDPAddr)
	if !ok {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ports[udp.Port]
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
  ice: IceServer;
  stop(): Promise<void>;
}

/** Builds once per e2e run and starts a local relay-only Pion TURN server for relay-path tests. */
export async function startTurnRelay(host: string): Promise<TurnRelay> {
  const { root } = inject('e2e');
  const binPath = join(root, 'turn-relay-acct');
  const srcDir = join(root, 'turn-relay-acct-src');
  await mkdir(srcDir, { recursive: true });
  const srcFile = join(srcDir, 'main.go');
  await writeFile(srcFile, turnRelaySource, 'utf8');
  await exec('go', ['build', '-o', binPath, srcFile], { cwd: repoRoot });

  const proc = leader('turn-relay', [binPath, host], {}, root, join(root, 'pids'));
  let url = '';
  let exited = false;
  void proc.closed.then(() => {
    exited = true;
  });
  await poll(async () => {
    const match = /^(turn:\S+)\r?$/m.exec(proc.output());
    if (match) {
      url = match[1];
      return true;
    }
    if (exited) throw new Error(`turn-relay exited early:\n${proc.output()}`);
    return false;
  }).toBe(true);
  return {
    ice: { urls: [url], username: 'peer', credential: 'secret' },
    stop: () => stop(proc),
  };
}
