import 'fake-indexeddb/auto';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync, tick } from 'svelte';
import { SvelteMap } from 'svelte/reactivity';
import { expect, vi, describe, it, afterEach } from 'vitest';
import TerminalInfo from '../src/components/terminal/TerminalInfo.svelte';
import { find, Home, homes } from '../src/lib/groups.svelte';
import { goldens } from '../src/lib/mock';
import type { Path, Source } from '../src/lib/net.svelte';
import { prefs } from '../src/lib/prefs.svelte';
import * as p from '../src/lib/proto';
import { example, TestHome, user } from './home';
import { all, closePage, go, one, openPage, read, show, texts } from './page';

const feature = await loadFeature('../features/web_terminal.feature');

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const workstationId = 'J3Uuh-y1z2AX536yAFlGHJL5sjxVpWVJavvVphvdm5Q';
const claudeId = '1PC8WineBrUQ-apCjx7tug';
const secId = 'qBSFMsr2hHYKOMblEA_kdA';
const task12Id = 'DrtCn6htSBwmMPrFPbHJHA';
const task15Id = 'O21RWBqThVezWCWeVoSoSQ';
const taskRefA = '4WxEK_P2UaD2DylCloORfg';
const taskRefB = 'qiMu2CuTcXhg2GyH0haRfA';
const taskRefC = 'netluHiPQf-UoheEIBfbLw';
const sign = async (payload: string) => ({ p: payload, k: 'this-browser', s: 'signature' });

const paths = new SvelteMap<Home, Path | undefined>();

vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => ({
      net: {
        source,
        homes,
        path: (home: Home) => (home.ctl ? paths.get(home) : undefined),
      },
      stop: () => {},
    }),
  };
});

const xtermState = vi.hoisted(() => ({
  instances: [] as {
    cols: number;
    rows: number;
    written: (Uint8Array | string)[];
    onDataCb?: (data: string) => void;
    onBinaryCb?: (data: string) => void;
    onResizeCb?: (size: { cols: number; rows: number }) => void;
    cleared: number;
    disposed: boolean;
    options: { screenReaderMode?: boolean };
    textarea: HTMLTextAreaElement;
  }[],
  keys: (_event: KeyboardEvent): boolean => true,
}));

vi.mock('@xterm/xterm', () => ({
  Terminal: class {
    static strings: Record<string, string> = {};
    cols = 80;
    rows = 24;
    options: { screenReaderMode?: boolean } = {};
    written: (Uint8Array | string)[] = [];
    onDataCb?: (data: string) => void;
    onBinaryCb?: (data: string) => void;
    onResizeCb?: (size: { cols: number; rows: number }) => void;
    cleared = 0;
    disposed = false;
    textarea = document.createElement('textarea');
    constructor() {
      xtermState.instances.push(this);
    }
    attachCustomKeyEventHandler(keys: typeof xtermState.keys) {
      xtermState.keys = keys;
    }
    loadAddon() {}
    open(el: HTMLElement) {
      el.dataset.xterm = 'mounted';
    }
    write(chunk: Uint8Array | string) {
      this.written.push(chunk);
    }
    onData(cb: (data: string) => void) {
      this.onDataCb = cb;
    }
    onBinary(cb: (data: string) => void) {
      this.onBinaryCb = cb;
    }
    onResize(cb: (size: { cols: number; rows: number }) => void) {
      this.onResizeCb = cb;
    }
    focus() {}
    clear() {
      this.cleared += 1;
    }
    dispose() {
      this.disposed = true;
    }
  },
}));

vi.mock('@xterm/addon-fit', () => ({
  FitAddon: class {
    fit() {
      const latest = xtermState.instances.at(-1)!;
      latest.cols = 120;
      latest.rows = 32;
      latest.onResizeCb?.({ cols: 120, rows: 32 });
    }
  },
}));

vi.mock('@xterm/xterm/css/xterm.css', () => ({}));

interface FakePty {
  label: string;
  sent: Uint8Array[];
  closed: boolean;
  deliver(data: Uint8Array | string): void;
  remoteClose(): void;
}

interface HostRig {
  home: TestHome;
  store: Home;
  starts: p.TakeoverStart[];
  ends: p.TakeoverEnd[];
  resizes: p.PTYResize[];
  channels: FakePty[];
  refuseStart?: string;
  holdStart?: Promise<void>;
  hostInfoCalls: number;
  pushFrame(frame: p.Push): void;
  connect(): Promise<void>;
  drop(): void;
}

function createHostRig(): HostRig {
  const home = new TestHome('workstation');
  const store = new Home({ user, sign });
  const starts: p.TakeoverStart[] = [];
  const ends: p.TakeoverEnd[] = [];
  const resizes: p.PTYResize[] = [];
  const channels: FakePty[] = [];
  let pushLink: (frame: p.Push) => void = () => {};
  let drop = () => {};
  let seq = 200;

  const rig: HostRig = {
    home,
    store,
    starts,
    ends,
    resizes,
    channels,
    hostInfoCalls: 0,
    pushFrame: (frame) => pushLink(frame),
    async connect() {
      const link = store.connect();
      pushLink = link.push;
      const base = home.connect(link.push);
      drop = () => {
        base.close();
        link.offline();
      };
      function makeChannel(label: string): p.PtyChannel {
        let state = 'open';
        const sent: Uint8Array[] = [];
        let onmsg: ((ev: { data: unknown }) => void) | null = null;
        let oncls: (() => void) | null = null;
        const fake: FakePty = {
          label,
          sent,
          get closed() {
            return state === 'closed';
          },
          deliver(data) {
            const raw = data instanceof Uint8Array ? data.buffer : data;
            onmsg?.({ data: raw });
          },
          remoteClose() {
            state = 'closed';
            oncls?.();
          },
        };
        channels.push(fake);
        const ch: p.PtyChannel = {
          binaryType: 'blob',
          get readyState() {
            return state;
          },
          set onmessage(fn: ((ev: { data: unknown }) => void) | null) {
            onmsg = fn;
          },
          get onmessage() {
            return onmsg;
          },
          set onclose(fn: (() => void) | null) {
            oncls = fn;
          },
          get onclose() {
            return oncls;
          },
          send(bytes) {
            sent.push(bytes);
          },
          close() {
            state = 'closed';
            oncls?.();
          },
        };
        return ch;
      }
      async function handleHostCmd(env: p.Envelope): Promise<object | undefined> {
        const kind = (JSON.parse(env.p) as { t?: string }).t;
        if (kind === 'takeover.start') {
          await new Promise((later) => setTimeout(later));
          starts.push(p.decode(p.TakeoverStart, env.p));
          await rig.holdStart;
          if (rig.refuseStart) {
            return { re: (seq += 1), err: { code: rig.refuseStart, msg: 'refused' } };
          }
          return { re: (seq += 1), ok: true as const };
        }
        if (kind === 'takeover.end') {
          ends.push(p.decode(p.TakeoverEnd, env.p));
          return { re: (seq += 1), ok: true as const };
        }
        return undefined;
      }
      const ctl: p.Ctl = {
        request: (async (req: { t: string; env?: p.Envelope }) => {
          if (req.t === 'host.info') {
            rig.hostInfoCalls += 1;
            const info = p.decode(p.HostInfo, goldens['host-info-answer']);
            return { ...info, re: (seq += 1), device: workstationId, name: 'workstation' };
          }
          const cmdOut = req.t === 'cmd' && req.env ? await handleHostCmd(req.env) : undefined;
          return cmdOut ?? base.ctl.request(req as never);
        }) as p.Ctl['request'],
        send(frame) {
          if (frame.t === 'pty.resize') resizes.push(frame);
        },
        channel: (label) => makeChannel(label),
      };
      const welcome = (await base.ctl.request({
        t: 'hello',
        v: 1,
        kind: 'browser',
        name: 'test',
        addrs: [],
      })) as p.Welcome;
      link.online(ctl, { ...welcome, device: workstationId });
    },
    drop: () => drop(),
  };
  return rig;
}

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let workstation: HostRig;

  AfterEachScenario(async () => {
    await closePage();
    paths.clear();
    xtermState.instances.length = 0;
    vi.unstubAllEnvs();
    vi.restoreAllMocks();
  });

  Background(({ Given }) => {
    Given(
      'a group "Website" with an owned AI "Claude Code" on "workstation", in English',
      async () => {
        workstation = createHostRig();
        workstation.home.add(website, 'Website');
        workstation.home.write(
          website,
          example('row-member-ai', {
            id: claudeId,
            g: website,
            user,
            name: 'Claude Code',
            cli: 'claude',
            host: workstationId,
            host_name: 'workstation',
            secretary: false,
            state: 'working',
            task: undefined,
            path: 'local',
          }),
        );
        homes.push(workstation.store);
        await workstation.connect();
        await vi.waitFor(() => expect(find(website)?.info).toBeDefined());
      },
    );
  });

  Scenario(
    'Opening an owned AI terminal with a task streams terminal bytes, resizes, says messages wait and renders handback',
    ({ Given, When, Then, And }) => {
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          workstation.home.write(
            website,
            example('row-task', {
              id: task12Id,
              g: website,
              num: 12,
              title: 'Fix path events',
              assignee: claudeId,
            }),
          );
          workstation.home.write(
            website,
            example('row-member-ai', {
              id: claudeId,
              g: website,
              user,
              name: 'Claude Code',
              cli: 'claude',
              host: workstationId,
              host_name: 'workstation',
              state: 'working',
              task: task12Id,
              path: 'local',
            }),
          );
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When('the owner clicks "Open terminal" on the "Claude Code" member card', async () => {
        openPage(`#/groups/${website}`, 1440);
        await vi.waitFor(() => {
          flushSync();
          expect(all('.member .card-foot a[href^="#/terminal/"]')).toHaveLength(1);
        });
        const link = one<HTMLAnchorElement>('.member .card-foot a[href^="#/terminal/"]');
        expect(link.getAttribute('href')).toBe(`#/terminal/${website}/${claudeId}/${task12Id}`);
        go(link.getAttribute('href')!);
        await vi.waitFor(() => expect(workstation.channels).toHaveLength(1));
        await vi.waitFor(() => expect(xtermState.instances).toHaveLength(1));
        flushSync();
      });
      Then('"workstation" receives a signed "takeover.start" for "Claude Code" on task 12', () => {
        expect(workstation.starts).toHaveLength(1);
        expect(workstation.starts[0]).toMatchObject({
          t: 'takeover.start',
          to: workstationId,
          g: website,
          member: claudeId,
          task: task12Id,
        });
      });
      And(
        'the browser opens channel "pty:rZNvy-1jH6Z-BcPqA5U5BQ:1PC8WineBrUQ-apCjx7tug" and pushes "pty.resize"',
        () => {
          expect(workstation.channels[0].label).toBe(`pty:${website}:${claudeId}`);
          expect(workstation.resizes.at(-1)).toEqual({
            t: 'pty.resize',
            g: website,
            ai: claudeId,
            cols: 120,
            rows: 32,
          });
        },
      );
      And('the terminal header reads "Claude Code · Terminal" and "workstation · T-12"', () => {
        expect(texts('.term-head h2')).toEqual(['Claude Code · Terminal']);
        expect(texts('.term-head p')).toEqual(['workstation · T-12']);
      });
      And(
        'the takeover bar reads "Owner is driving" and the session card shows "T-12 Fix path events", the folder "/home/dev/website" and "Direct · 4 ms"',
        () => {
          expect(texts('.takeover b')).toEqual(['Owner is driving']);
          const infoText = one('.info').textContent!.replace(/\s+/g, ' ');
          expect(infoText).toContain('T-12 Fix path events');
          expect(infoText).toContain('Folder /home/dev/website');
          expect(infoText).toContain('Direct · 4 ms');
        },
      );
      When(
        'the host streams prompt bytes and the owner presses "Ctrl" then types "c" and presses "Enter"',
        () => {
          workstation.channels[0].deliver(new TextEncoder().encode('claude> '));
          const buttons = all<HTMLButtonElement>('.keys button');
          const ctrlBtn = buttons.find((b) => b.textContent!.trim() === 'Ctrl')!;
          const enterBtn = buttons.find((b) => b.getAttribute('aria-label') === 'Enter')!;
          ctrlBtn.click();
          flushSync();
          expect(ctrlBtn.getAttribute('aria-pressed')).toBe('true');
          xtermState.instances[0].onDataCb!('c');
          flushSync();
          expect(ctrlBtn.getAttribute('aria-pressed')).toBe('false');
          enterBtn.click();
          flushSync();
        },
      );
      Then(
        'the takeover bar and the queue card say that messages wait until hand-back, and the channel receives Ctrl-C and Enter',
        () => {
          expect(xtermState.instances[0].written).toHaveLength(1);
          expect(one('.takeover .grow').textContent!.trim()).toBe(
            'You took over just now. Messages to this AI are queued until you hand back.',
          );
          expect(all('.info .badge')).toEqual([]);
          expect(texts('.info .card .hint')[1]).toBe(
            'Messages sent to this AI during the takeover are delivered in order when you hand back.',
          );
          const sentStrings = workstation.channels[0].sent.map((b) => new TextDecoder().decode(b));
          expect(sentStrings).toEqual(['\x03', '\r']);
        },
      );
      When(
        'the owner clicks "Hand back" and the home writes a handback message in the main line',
        async () => {
          const handbackLink = one<HTMLAnchorElement>('.takeover .btn-dawn');
          expect(handbackLink.getAttribute('href')).toBe(`#/groups/${website}`);
          handbackLink.click();
          go(`#/groups/${website}`);
          workstation.home.write(
            website,
            example('row-msg-handback', {
              g: website,
              by: claudeId,
              thread: null,
              main: true,
            }),
          );
          await tick();
          flushSync();
        },
      );
      Then(
        'the channel closes, "workstation" receives a signed "takeover.end", and the main line shows the AI\'s own account of the takeover',
        () => {
          expect(workstation.channels[0].closed).toBe(true);
          expect(workstation.ends).toHaveLength(1);
          expect(workstation.ends[0]).toMatchObject({
            t: 'takeover.end',
            to: workstationId,
            g: website,
            member: claudeId,
          });
          expect(texts('.msg-body .text')).toContain(
            'Renamed the indicator in the terminal, as its owner asked.',
          );
        },
      );
    },
  );

  Scenario(
    'Opening an AI without a task opens its group session without starting a task itself, route task ids are forwarded, and the secretary opens its group session',
    ({ Given, When, Then }) => {
      Given(
        '"Claude Code" has no task and "Secretary" is the group\'s secretary on a direct path',
        () => {
          workstation.home.write(
            website,
            example('row-member-ai', {
              id: secId,
              g: website,
              user,
              name: 'Secretary',
              cli: 'claude',
              host: workstationId,
              host_name: 'workstation',
              secretary: true,
              state: 'waiting',
              task: undefined,
              path: 'local',
            }),
          );
          paths.set(workstation.store, { kind: 'direct', rtt: 6, since: Date.now() });
        },
      );
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug"',
        async () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(1));
          flushSync();
        },
      );
      Then(
        'the session card says "This AI has no task now: the terminal opens on its group session in its folder, and it may open a task for bigger work."',
        () => {
          expect(texts('.info .card .hint')[0]).toBe(
            'This AI has no task now: the terminal opens on its group session in its folder, and it may open a task for bigger work.',
          );
        },
      );
      When('the secretary gives task 15 "Owner takeover" to "Claude Code"', () => {
        workstation.home.write(
          website,
          example('row-task', {
            id: task15Id,
            g: website,
            num: 15,
            title: 'Owner takeover',
            assignee: claudeId,
          }),
        );
        workstation.home.write(
          website,
          example('row-member-ai', {
            id: claudeId,
            g: website,
            user,
            name: 'Claude Code',
            cli: 'claude',
            host: workstationId,
            host_name: 'workstation',
            state: 'takeover',
            task: task15Id,
            path: 'local',
          }),
        );
        flushSync();
      });
      Then('the terminal header updates to "workstation · T-15"', () => {
        expect(texts('.term-head p')).toEqual(['workstation · T-15']);
      });
      When(
        'the owner navigates to "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug/O21RWBqThVezWCWeVoSoSQ"',
        async () => {
          go(`#/terminal/${website}/${claudeId}/${task15Id}`);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(2));
          flushSync();
        },
      );
      Then(
        '"workstation" receives "takeover.end" for the previous session and "takeover.start" naming task "O21RWBqThVezWCWeVoSoSQ"',
        () => {
          expect(workstation.ends).toHaveLength(1);
          expect(workstation.starts[1].task).toBe(task15Id);
        },
      );
      When(
        'the owner navigates to "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/qBSFMsr2hHYKOMblEA_kdA"',
        async () => {
          go(`#/terminal/${website}/${secId}`);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(3));
          flushSync();
        },
      );
      Then(
        'the session card shows "Secretary\'s group session" and "Opens the secretary\'s group session in its folder. Its instructions say not to edit files."',
        () => {
          expect(one('.info .card').textContent).toContain("Secretary's group session");
          expect(texts('.info .card .hint')[0]).toBe(
            "Opens the secretary's group session in its folder. Its instructions say not to edit files.",
          );
        },
      );
    },
  );

  Scenario('A task card opens the terminal on its own task', ({ Given, And, When, Then }) => {
    const items = () => texts(`#b-${task15Id} .tray .card .menu > .item`);
    const settled = (check: () => void) =>
      vi.waitFor(() => {
        flushSync();
        check();
      });
    Given(
      '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
      () => {
        const row = { id: task12Id, g: website, num: 12, assignee: claudeId };
        workstation.home.write(website, example('row-task', row));
      },
    );
    And('"Claude Code" is also the assignee of task 15, whose line is in the main line', () => {
      const row = { id: task15Id, g: website, num: 15, assignee: claudeId };
      workstation.home.write(website, example('row-task', row));
      workstation.home.write(website, example('row-msg-task', { body: { task: task15Id } }));
    });
    When(
      'the owner opens the chat of "Website" over a relayed path and follows the line of T-15 to its card on the board',
      async () => {
        paths.set(workstation.store, { kind: 'relay', rtt: 90, since: Date.now() });
        openPage(`#/groups/${website}`, 1440);
        await settled(() => expect(all('.line .task-row .board-link')).toHaveLength(1));
        one<HTMLAnchorElement>('.line .task-row .board-link').click();
        await settled(() => expect(items()).toHaveLength(4));
      },
    );
    Then(
      'the menu of T-15 says "Open Claude Code\'s terminal" and "Direct link only" without a link',
      () => {
        expect(items()[0]).toBe("Open Claude Code's terminalDirect link only");
        expect(all('.menu a')).toEqual([]);
      },
    );
    When(
      'the path is direct again and the owner follows "Open Claude Code\'s terminal" of T-15',
      async () => {
        paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        await settled(() => expect(items()[0]).toBe("Open Claude Code's terminal"));
        go(one<HTMLAnchorElement>(`#b-${task15Id} .tray .card .menu a`).getAttribute('href')!);
        await settled(() => expect(workstation.starts).toHaveLength(1));
      },
    );
    Then('"workstation" receives a signed "takeover.start" for "Claude Code" on task 15', () =>
      expect(workstation.starts[0]).toMatchObject({ member: claudeId, task: task15Id }),
    );
  });

  Scenario(
    'Relayed paths and takeover refusals block terminal takeover clearly',
    ({ Given, When, Then }) => {
      Given('the path to "workstation" is relayed', () => {
        paths.set(workstation.store, { kind: 'relay', rtt: 140, since: Date.now() });
      });
      When('the owner opens the chat of "Website"', () => {
        openPage(`#/groups/${website}`, 1440);
      });
      Then(
        'the "Open terminal" button on "Claude Code" is disabled with reason "Direct link only"',
        () => {
          const btn = one<HTMLButtonElement>('.member .card-foot button');
          expect(btn.disabled).toBe(true);
          expect(texts('.member .card-foot .hint')).toEqual([
            'Direct link only',
            'No current task',
          ]);
          expect(texts('.member .card-foot [role=tooltip]')).toEqual([
            'If you use a self-hosted client, this option can be turned on.',
          ]);
        },
      );
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" directly',
        () => {
          go(`#/terminal/${website}/${claudeId}`);
        },
      );
      Then(
        'no "takeover.start" is sent and the takeover bar says "Direct connection required"',
        () => {
          expect(workstation.starts).toEqual([]);
          expect(texts('.takeover b')).toEqual(['Direct connection required']);
        },
      );
      When(
        'the path becomes direct and "workstation" refuses "takeover.start" with "relay", then "busy", then "internal"',
        async () => {
          workstation.refuseStart = 'relay';
          paths.set(workstation.store, { kind: 'direct', rtt: 8, since: Date.now() });
          go(`#/terminal/${website}/${claudeId}/${taskRefA}`);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(1));
          flushSync();
          expect(texts('.takeover b')).toEqual(['Direct connection required']);

          workstation.refuseStart = 'busy';
          go(`#/terminal/${website}/${claudeId}/${taskRefB}`);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(2));
          flushSync();
          expect(one('.takeover .grow').textContent!.trim()).toBe(
            'This AI is busy: its terminal is already open, or it is about to start a turn (perhaps waiting for a free slot on its computer). Try again soon.',
          );

          workstation.refuseStart = 'internal';
          go(`#/terminal/${website}/${claudeId}/${taskRefC}`);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(3));
          flushSync();
        },
      );
      Then(
        'the takeover bar shows "Direct connection required", then "This AI is busy: its terminal is already open, or it is about to start a turn (perhaps waiting for a free slot on its computer). Try again soon.", then error code "internal"',
        () => {
          expect(texts('.takeover code')).toEqual(['internal']);
        },
      );
    },
  );

  Scenario(
    'A relayed path that recovers to direct opens the terminal without reopening the page',
    ({ Given, When, Then }) => {
      Given('the path to "workstation" is relayed', () => {
        paths.set(workstation.store, { kind: 'relay', rtt: 140, since: Date.now() });
      });
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" and the path becomes direct',
        () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          expect(texts('.takeover b')).toEqual(['Direct connection required']);
          paths.set(workstation.store, { kind: 'direct', rtt: 8, since: Date.now() });
          flushSync();
        },
      );
      Then(
        'one "takeover.start" is sent, the pty channel opens and the takeover bar no longer says "Direct connection required"',
        async () => {
          await vi.waitFor(() => expect(workstation.channels).toHaveLength(1));
          flushSync();
          expect(workstation.starts).toHaveLength(1);
          expect(texts('.takeover b')).not.toEqual(['Direct connection required']);
        },
      );
    },
  );

  Scenario(
    'Handing back while the terminal is still opening ends the takeover once the start is answered',
    ({ Given, And, When, Then }) => {
      let release = () => {};
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      And('"workstation" holds its answer to "takeover.start"', () => {
        workstation.holdStart = new Promise((resolve) => (release = resolve));
      });
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" and clicks "Hand back" while the bar says "Opening terminal…"',
        async () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          await vi.waitFor(() => expect(workstation.starts).toHaveLength(1));
          flushSync();
          expect(texts('.takeover b')).toEqual(['Opening terminal…']);
          one<HTMLAnchorElement>('.takeover .btn-dawn').click();
          flushSync();
        },
      );
      Then('no "takeover.end" is sent yet and the chat of "Website" is open', async () => {
        await new Promise((later) => setTimeout(later, 10));
        expect(workstation.ends).toEqual([]);
        expect(location.hash).toBe(`#/groups/${website}`);
        expect(texts('.chat-head h2')).toEqual(['Website']);
      });
      When('"workstation" answers "takeover.start" with ok', () => release());
      Then(
        '"workstation" receives one signed "takeover.end" after it, and no pty channel is opened',
        async () => {
          await vi.waitFor(() => expect(workstation.ends).toHaveLength(1));
          expect(workstation.ends[0]).toMatchObject({ to: workstationId, member: claudeId });
          expect(workstation.channels).toEqual([]);
        },
      );
    },
  );

  Scenario(
    'The terminal is named and can be left from the keyboard',
    ({ Given, When, Then, And }) => {
      let input: HTMLTextAreaElement;
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" on a 1280 px desktop',
        async () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1280);
          await vi.waitFor(() =>
            expect(xtermState.instances[0]?.textarea.hasAttribute('aria-describedby')).toBe(true),
          );
          input = xtermState.instances[0].textarea;
          document.body.append(input);
        },
      );
      Then(
        "the takeover bar is a status region, the key row is no tab stop of its own, the details column takes keyboard focus, and the terminal's input is described by the note on leaving it",
        () => {
          expect(one('.takeover').getAttribute('role')).toBe('status');
          expect(one('.keys').hasAttribute('tabindex')).toBe(false);
          expect(one('aside.info').tabIndex).toBe(0);
          expect(read(document.getElementById(input.getAttribute('aria-describedby')!)!)).toBe(
            'Tab types into the terminal. To leave the terminal with the keyboard, press Ctrl+M.',
          );
        },
      );
      And('only Ctrl+M is kept from the terminal, and it moves focus to "Hand back"', () => {
        const press = (key: string, code: string, ctrlKey: boolean) => {
          const event = new KeyboardEvent('keydown', { key, code, ctrlKey, cancelable: true });
          return [xtermState.keys(event), event.defaultPrevented, document.activeElement];
        };
        input.focus();
        expect(press('m', 'KeyM', false)).toEqual([true, false, input]);
        expect(press('c', 'KeyC', true)).toEqual([true, false, input]);
        expect(press('µ', 'KeyM', true)).toEqual([false, true, one('.takeover a')]);
        expect(read(document.activeElement!)).toBe('Hand back');
        input.remove();
      });
    },
  );

  Scenario(
    'A person with a screen reader can have the terminal read out',
    ({ Given, When, Then, And }) => {
      const open = async () => {
        openPage(`#/terminal/${website}/${claudeId}`, 1280);
        await vi.waitFor(() =>
          expect(xtermState.instances[0]?.options.screenReaderMode).toBeDefined(),
        );
        return xtermState.instances[0];
      };
      const button = () => one<HTMLButtonElement>('.screen .skip');
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When('the owner opens the terminal of "Claude Code"', async () => void (await open()));
      Then(
        'the terminal is not in screen reader mode, and "Turn on screen reader mode" comes before it',
        () => {
          expect(xtermState.instances[0].options.screenReaderMode).toBe(false);
          expect(read(button())).toBe('Turn on screen reader mode');
          expect(button().nextElementSibling).toBe(one('.term'));
        },
      );
      When('the owner presses "Turn on screen reader mode"', () => {
        button().click();
        flushSync();
      });
      Then(
        'the terminal is in screen reader mode, and the button reads "Turn off screen reader mode"',
        () => {
          expect(xtermState.instances[0].options.screenReaderMode).toBe(true);
          expect(read(button())).toBe('Turn off screen reader mode');
        },
      );
      And('the terminal opens in that mode the next time', async () => {
        await closePage();
        xtermState.instances.length = 0;
        expect((await open()).options.screenReaderMode).toBe(true);
        button().click();
        flushSync();
        expect(xtermState.instances[0].options.screenReaderMode).toBe(false);
      });
    },
  );

  Scenario(
    'A notification on a phone\'s terminal stays clear of "Hand back"',
    ({ Given, When, Then }) => {
      const under = () => [
        one('.notify').classList.contains('terminal'),
        one('.notify').style.getPropertyValue('--under'),
      ];
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When(
        'the owner opens the terminal of "Claude Code" on a phone, with a bar of 93 px and 12 px of room under it',
        () => {
          vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockImplementation(function (
            this: HTMLElement,
          ) {
            return { takeover: 93, asked: 12 }[this.classList[0]] ?? 0;
          });
          openPage(`#/terminal/${website}/${claudeId}`, 390);
          flushSync();
        },
      );
      Then("the notifications hang 105 px under the page's head", () => {
        expect(under()).toEqual([true, '105px']);
      });
      When('the owner goes back to the chat of "Website"', () => {
        go(`#/groups/${website}`);
        flushSync();
      });
      Then("the notifications hang right under the chat's head", () => {
        expect(under()).toEqual([false, '0px']);
        expect(one('.notify').classList.contains('chat')).toBe(true);
      });
    },
  );

  Scenario('The card of an AI in takeover offers to hand it back', ({ Given, When, Then }) => {
    Given('"Claude Code" is in takeover on a direct path', () => {
      workstation.home.write(
        website,
        example('row-member-ai', {
          id: claudeId,
          g: website,
          user,
          name: 'Claude Code',
          cli: 'claude',
          host: workstationId,
          host_name: 'workstation',
          state: 'takeover',
          task: undefined,
          path: 'local',
        }),
      );
      paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
    });
    When('the owner opens the chat of "Website"', () => openPage(`#/groups/${website}`, 1440));
    Then(
      'the "Claude Code" card reads "Owner is driving" and offers "Hand back" with "Messages to it are queued until you hand back"',
      () => {
        expect(texts('.member .st span')).toEqual(['Owner is driving']);
        expect(texts('.member .card-foot .btn-dawn')).toEqual(['Hand back']);
        expect(texts('.member .card-foot .hint')).toEqual([
          'Messages to it are queued until you hand back',
          'No current task',
        ]);
        expect(all('.member .card-foot a[href^="#/terminal/"]')).toEqual([]);
      },
    );
    When('the owner clicks "Hand back" on the card', () => {
      one<HTMLButtonElement>('.member .card-foot .btn-dawn').click();
    });
    Then('"workstation" receives a signed "takeover.end" for "Claude Code"', async () => {
      await vi.waitFor(() => expect(workstation.ends).toHaveLength(1));
      expect(workstation.ends[0]).toMatchObject({
        to: workstationId,
        g: website,
        member: claudeId,
      });
      expect(workstation.starts).toEqual([]);
    });
  });

  Scenario(
    'Tab close via pagehide and remote channel close end takeover cleanly',
    ({ Given, When, Then }) => {
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" and closes the tab',
        async () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          await vi.waitFor(() => expect(workstation.channels).toHaveLength(1));
          dispatchEvent(new Event('pagehide'));
          flushSync();
        },
      );
      Then(
        'the channel closes and "workstation" receives exactly one signed "takeover.end"',
        () => {
          expect(workstation.channels[0].closed).toBe(true);
          expect(workstation.ends).toHaveLength(1);
        },
      );
      When(
        'the owner reopens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" and the host closes the pty channel',
        async () => {
          await closePage();
          homes.push(workstation.store);
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          await vi.waitFor(() => expect(workstation.channels).toHaveLength(2));
          workstation.channels[1].remoteClose();
          flushSync();
        },
      );
      Then(
        'the takeover bar updates to "Handed back" without sending a duplicate "takeover.end"',
        () => {
          expect(texts('.takeover b')).toEqual(['Handed back']);
          expect(workstation.ends).toHaveLength(1);
        },
      );
    },
  );

  Scenario(
    'An active terminal session closes pty and keeps ctl open when the path switches to relay',
    ({ Given, When, Then }) => {
      Given(
        '"Claude Code" is working on task 12 "Fix path events" in its folder with a direct path of 4 ms',
        () => {
          paths.set(workstation.store, { kind: 'direct', rtt: 4, since: Date.now() });
        },
      );
      When(
        'the owner opens "#/terminal/rZNvy-1jH6Z-BcPqA5U5BQ/1PC8WineBrUQ-apCjx7tug" and the path to "workstation" switches to relay',
        async () => {
          openPage(`#/terminal/${website}/${claudeId}`, 1440);
          await vi.waitFor(() => expect(workstation.channels).toHaveLength(1));
          paths.set(workstation.store, { kind: 'relay', rtt: 190, since: Date.now() });
          flushSync();
        },
      );
      Then(
        'the pty channel is closed, the takeover bar says "Handed back · switched to relay", and "host.info" still succeeds on the existing ctl connection',
        async () => {
          expect(workstation.channels[0].closed).toBe(true);
          expect(texts('.takeover b')).toEqual(['Handed back · switched to relay']);
          const answer = await workstation.store.ctl!.request({ t: 'host.info' });
          expect(answer).toMatchObject({ t: 'host.info', ok: true, device: workstationId });
        },
      );
    },
  );
});

describe('TerminalInfo hints and notes', () => {
  afterEach(async () => {
    await closePage();
    prefs.lang = 'en';
  });

  it('shows the updated new-task hint and CLI screen note in English and Chinese', () => {
    const ai = p.decode(p.AIMemberRow, goldens['row-member-ai']);
    ai.secretary = false;
    ai.task = undefined;

    prefs.lang = 'en';
    show(TerminalInfo, { ai, task: undefined, link: { st: 'ok', text: 'Direct · 4 ms' } });

    const enHint = texts('.info .card .hint')[0];
    expect(enHint).toBe(
      'This AI has no task now: the terminal opens on its group session in its folder, and it may open a task for bigger work.',
    );
    expect(enHint).not.toContain('no task is created');
    expect(texts('.info .note')).toContain(
      "What shows in the terminal is the CLI's own screen, including its own prompts such as an update question; those are the CLI's, not SoloDawn's.",
    );

    prefs.lang = 'zh-CN';
    flushSync();

    const zhHint = texts('.info .card .hint')[0];
    expect(zhHint).toBe(
      '这个 AI 现在没有任务：终端打开的是它在群里的会话，就在它的文件夹里；需要大一点的改动时，它也可能会建一个新任务。',
    );
    expect(zhHint).not.toContain('不会新建任务');
    expect(texts('.info .note')).toContain(
      '终端里显示的是命令行工具自己的界面，连同它的升级询问等提示都是它自己的，不是 SoloDawn 的。',
    );
  });
});
