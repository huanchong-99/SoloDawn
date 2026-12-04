// Reusable end-to-end harness for rc.16 account flows:
// - FakeOAuth: local HTTP server implementing authorize, token, userinfo, and PNG avatar for
//   Google and GitHub.
// - startAccountNet: starts the real rendezvous binary with `--accounts <temp db>` and
//   `--oauth <temp json>` (plus optional `--relay-terminal`) and real node processes.
// - UI helpers for signing in, pairing, creating groups, and forcing a TURN relay path.
import { randomBytes } from 'node:crypto';
import { mkdtemp, rm, writeFile } from 'node:fs/promises';
import { createServer, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import type { AddressInfo } from 'node:net';
import { join } from 'node:path';
import type { Page } from 'playwright';
import { expect, inject } from 'vitest';
import {
  createGroup as fillCreateGroup,
  finishOnboarding,
  makeFolder,
  poll,
  readPairingCode,
} from './direct';
import { startNet, withTimeout, type Env, type Net, type Node } from './nodes';
export { startTurnRelay, type TurnRelay } from './turn-relay';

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
  const origin = new URL(baseUrl).origin;
  await Promise.all([
    page.waitForResponse(
      (res) => res.url().startsWith(`${origin}/auth/`) && res.url().includes('/callback'),
      { timeout: 15_000 },
    ),
    button.click(),
  ]);
  await page.waitForURL((u) => u.origin === origin && !u.pathname.startsWith('/auth/'), {
    timeout: 15_000,
  });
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
