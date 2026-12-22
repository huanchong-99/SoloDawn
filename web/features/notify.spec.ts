import 'fake-indexeddb/auto';
import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { SvelteSet } from 'svelte/reactivity';
import { expect, vi } from 'vitest';
// The chat loads this page when it is opened: loaded here, no step waits for it to compile.
import '../src/components/live/Live.svelte';
import { homes } from '../src/lib/groups.svelte';
import type { Net, Source } from '../src/lib/net.svelte';
import { autoDismissMs } from '../src/lib/notify.svelte';
import { prefs } from '../src/lib/prefs.svelte';
import { browser, example, owner, TestHome, user } from './home';
import { all, closePage, go, one, openPage, texts } from './page';

const feature = await loadFeature('../features/web_notify.feature');

// The shell's connection as it is, except that while `held` has "other tab" another tab of this
// browser holds it; "Use here" takes it back.
const held = new SvelteSet<string>();
vi.mock('../src/lib/net.svelte', async (actual) => {
  const real = await actual<typeof import('../src/lib/net.svelte')>();
  return {
    ...real,
    start: (source: Source) => {
      const { net, stop } = real.start(source);
      const shown: Net = Object.create(net, {
        otherTab: { get: () => held.has('other tab') },
        tabPending: { value: false },
        useHere: { value: () => held.clear() },
      });
      return { net: shown, stop };
    },
  };
});

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const docs = 'ZG9jcy1ncm91cC0wMDAwMQ';
const codex = '1PC8WineBrUQ-apCjx7tug';
const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const claude = 'LXCZmuGAXkvO-bSrOkuCfw';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const approvalId = 'netluHiPQf-UoheEIBfbLw';

const activeToasts = (sub = '') => all(`.toast:not([inert])${sub ? ` ${sub}` : ''}`);
const toastTexts = (sub: string) => texts(`.toast:not([inert]) ${sub}`);

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let home: TestHome;
  let reader: ReturnType<typeof browser>;
  let scrolled: Element[];

  // A message of a task's thread is reached on the board: the task's entry opens, its card is
  // brought into view, and its thread's summary takes the focus.
  const onTaskCard = () =>
    vi.waitFor(() => {
      flushSync();
      expect(location.hash).toBe(`#/groups/${website}/board`);
      const card = one(`#b-${taskId} .tray section.card`);
      expect(scrolled.at(-1)).toBe(card);
      expect(document.activeElement).toBe(card.querySelector('.thread-fold > summary'));
    });

  AfterEachScenario(async () => {
    vi.useRealTimers();
    await closePage();
    held.clear();
    vi.unstubAllEnvs();
  });

  Background(({ Given }) => {
    Given(
      'the groups "Website" and "Docs" read in a browser of their owner, set to English',
      async () => {
        scrolled = [];
        Element.prototype.scrollTo = function () {
          scrolled.push(this);
        };
        // Off the main line, as on the board, a message is brought into view by itself.
        Element.prototype.scrollIntoView = function () {
          scrolled.push(this);
        };
        home = new TestHome('workstation');
        home.add(website, 'Website');
        home.write(website, example('row-member-ai', { id: codex, name: 'Codex', cli: 'codex' }));
        home.write(
          website,
          example('row-member-ai', { id: claude, name: 'Claude Code', cli: 'claude' }),
        );
        home.write(
          website,
          example('row-member-ai', {
            id: secretary,
            name: 'Secretary',
            cli: 'claude',
            secretary: true,
          }),
        );
        home.write(
          website,
          example('row-member-human', { id: 'mina-w', user: 'mina-u', name: 'Mina' }),
        );
        home.write(website, example('row-task', { id: taskId }));
        home.write(website, example('row-msg-task', { id: taskId, body: { task: taskId } }));
        home.write(website, example('row-msg-approval-pending', { id: 'existing-ap' }));

        home.add(docs, 'Docs');
        home.write(
          docs,
          example('row-member-human', { id: 'mina-d', g: docs, user: 'mina-u', name: 'Mina' }),
        );

        reader = browser(home);
        homes.push(reader.store);
        const target = home.synced + home.groups.size;
        await reader.connect();
        await vi.waitFor(() => expect(home.synced).toBe(target));
        await new Promise((applied) => setTimeout(applied));
      },
    );
  });

  Scenario(
    'Blocking cards appear in dawn on other pages, jump to the card on Open, and clear when resolved',
    ({ Given, Then, When }) => {
      Given('the person opens the client at "#/nodes"', () => openPage('#/nodes'));
      Then(
        'the polite live region of notifications is in the page, empty, for the rows already held',
        () => {
          expect(one('section.notify').getAttribute('aria-live')).toBe('polite');
          expect(all('.toast')).toEqual([]);
        },
      );
      When(
        '"Codex" posts a pending approval in "Website" and a pending approval for "Mina"',
        () => {
          home.write(website, example('row-msg-approval-pending', { id: approvalId, by: codex }));
          home.write(
            website,
            example('row-msg-approval-pending', {
              id: 'ap-mina',
              by: codex,
              body: {
                ...(example('row-msg-approval-pending').body as object),
                approvers: ['mina-u'],
              },
            }),
          );
          flushSync();
        },
      );
      Then(
        'the notification layer shows one warm notification "Approval · Time the path change in a browser." for "Website · Codex"',
        () => {
          expect(one('section.notify').getAttribute('aria-label')).toBe('Notifications');
          expect(toastTexts('b')).toEqual(['Approval · Time the path change in a browser.']);
          expect(toastTexts('p')).toEqual(['Website · Codex']);
          expect(one('.toast:not([inert])').classList.contains('need')).toBe(true);
          expect(one('.toast:not([inert]) a.btn').classList.contains('btn-dawn')).toBe(true);
        },
      );
      When('"Secretary" posts a pending decision and a pending brief in "Website"', () => {
        home.write(website, example('row-msg-decision-pending', { id: 'dc-live', by: secretary }));
        home.write(website, example('row-msg-brief-pending', { id: 'br-live', by: secretary }));
        flushSync();
      });
      Then(
        'the notification layer shows the approval, "Your call · Where should the path appear?" and "Confirm start · Show connection paths"',
        () => {
          expect(toastTexts('b')).toEqual([
            'Approval · Time the path change in a browser.',
            'Your call · Where should the path appear?',
            'Confirm start · Show connection paths',
          ]);
        },
      );
      When('the approval card in "Website" is approved on another device', () => {
        home.write(website, example('row-msg-approval-approved', { id: approvalId, by: codex }));
        flushSync();
      });
      Then('the approval notification disappears, leaving the decision and the brief', () => {
        expect(toastTexts('b')).toEqual([
          'Your call · Where should the path appear?',
          'Confirm start · Show connection paths',
        ]);
      });
      When('the person clicks "Open" on the brief notification', async () => {
        all<HTMLAnchorElement>('.toast:not([inert]) a.btn')[1].click();
        go(location.hash);
        await vi.waitFor(() => expect(texts('.chat-head h2')).toEqual(['Website']));
        flushSync();
      });
      Then(
        'the chat of "Website" opens with focus on the "Confirm & start" button and no notifications remain',
        () => {
          expect(location.hash).toBe(`#/groups/${website}`);
          const briefEl = document.getElementById('m-br-live')!;
          expect(scrolled.at(-1)).toBe(one('.scroller'));
          expect(document.activeElement?.textContent?.trim()).toBe('Confirm & start');
          expect(activeToasts()).toEqual([]);
        },
      );
    },
  );

  Scenario(
    'A blocking card posted while the person is on the board appears there and opens at its card',
    ({ Given, When, Then }) => {
      Given('the person opens the board of "Website"', async () => {
        openPage(`#/groups/${website}/board`);
        await vi.waitFor(() => {
          flushSync();
          expect(all(`#b-${taskId}`)).toHaveLength(1);
        });
      });
      When('"Codex" posts a pending approval for task 12 in "Website"', () => {
        const pending = example('row-msg-approval-pending') as { body: object };
        home.write(
          website,
          example('row-msg-approval-pending', {
            id: 'ap-board',
            by: codex,
            thread: taskId,
            body: { ...pending.body, task: taskId },
          }),
        );
        flushSync();
      });
      Then(
        'the notification layer shows one warm notification "Approval · Time the path change in a browser." for "Website · Codex"',
        () => {
          expect(location.hash).toBe(`#/groups/${website}/board`);
          expect(toastTexts('b')).toEqual(['Approval · Time the path change in a browser.']);
          expect(toastTexts('p')).toEqual(['Website · Codex']);
          expect(one('.toast:not([inert])').classList.contains('need')).toBe(true);
        },
      );
      When('the person clicks "Open" on the approval notification', () => {
        one<HTMLAnchorElement>('.toast:not([inert]) a.btn').click();
        flushSync();
      });
      Then(
        'the board of "Website" shows the approval with focus on its "Approve" button, and no notifications remain',
        async () => {
          await vi.waitFor(() => {
            flushSync();
            expect(location.hash).toBe(`#/groups/${website}/board`);
            const approve = one('#b-ap-board button.btn-dawn');
            expect(approve?.textContent?.trim()).toBe('Approve');
            expect(document.activeElement).toBe(approve);
          });
          expect(scrolled.at(-1)).toBe(one('#b-ap-board'));
          expect(activeToasts()).toEqual([]);
        },
      );
    },
  );

  Scenario(
    "A confirmation the home asks of the AI's owner appears in dawn and opens on its Confirm button",
    ({ Given, When, Then }) => {
      Given('the person opens the client at "#/nodes"', () => openPage('#/nodes'));
      When(
        'the home asks in "Website" whether "Mina" may direct "Codex", and whether she may direct an AI of her own',
        () => {
          const ask = home.say(website, 'mina-w', '@Codex tidy the header');
          const card = (id: string, ai: string, to: string) =>
            home.write(
              website,
              example('row-msg-confirm-pending', {
                id,
                by: 'system',
                re: ask.id,
                body: { what: 'direct', ai, to: [to] },
              }),
            );
          card('cf-mine', codex, user);
          card('cf-mina', claude, 'mina-u');
          flushSync();
        },
      );
      Then(
        'the notification layer shows one warm notification "Confirm · Let Codex act on the request from Mina." for "Website · Codex"',
        () => {
          expect(toastTexts('b')).toEqual(['Confirm · Let Codex act on the request from Mina.']);
          expect(toastTexts('p')).toEqual(['Website · Codex']);
          expect(one('.toast:not([inert])').classList.contains('need')).toBe(true);
          expect(one('.toast:not([inert])').dataset.tone).toBe('dawn');
        },
      );
      When('the person clicks "Open" on the confirmation notification', async () => {
        one<HTMLAnchorElement>('.toast:not([inert]) a.btn').click();
        go(location.hash);
        await vi.waitFor(() => expect(texts('.chat-head h2')).toEqual(['Website']));
        flushSync();
      });
      Then(
        'the chat of "Website" opens with focus on the "Confirm" button of that card',
        async () => {
          const card = document.getElementById('m-cf-mine')!;
          await vi.waitFor(() => expect(scrolled.at(-1)).toBe(one('.scroller')));
          expect(document.activeElement).toBe(card.querySelector('button.btn-dawn'));
          expect(activeToasts()).toEqual([]);
        },
      );
    },
  );

  Scenario(
    'A notice of the home that mentions the reader says in its own words what happened',
    ({ Given, When, Then }) => {
      Given('the person opens the client at "#/settings"', () => openPage('#/settings'));
      When(
        'task 12, which "Codex" does, stops after repeated failures, and the sign-in of "Claude Code" fails',
        () => {
          const notice = (id: string, thread: string | null, body: object) =>
            home.write(website, example('row-msg-system', { id, thread, mentions: [owner], body }));
          notice('stop', taskId, { code: 'task_failed', task: taskId, reason: 'failures' });
          notice('login', null, { code: 'login_invalid', ai: claude });
          flushSync();
        },
      );
      Then(
        'the notification layer shows two red notifications: "Task T-12 stopped after repeated failures." for "Website · Codex" and "Claude Code has no working sign-in or API key." for "Website · Claude Code"',
        () => {
          expect(toastTexts('b')).toEqual([
            'Task T-12 stopped after repeated failures.',
            'Claude Code has no working sign-in or API key.',
          ]);
          expect(toastTexts('p')).toEqual(['Website · Codex', 'Website · Claude Code']);
          expect(activeToasts().map((el) => el.getAttribute('data-tone'))).toEqual([
            'danger',
            'danger',
          ]);
        },
      );
      When('the person clicks "Open" on the stopped task', () => {
        one<HTMLAnchorElement>('.toast:not([inert]) a.btn').click();
        flushSync();
      });
      Then('the board of "Website" opens with focus on task 12\'s card', () => onTaskCard());
    },
  );

  Scenario(
    'Mentions and completed tasks pause under focus or pointer, auto-dismiss after leaving, and yield to blocking cards',
    ({ Given, When, Then }) => {
      Given('the person opens the client at "#/settings"', () => {
        vi.useFakeTimers();
        openPage('#/settings');
      });
      When(
        '"Codex" mentions the owner in "Website" with "Check `path.go` first" and "Secretary" posts a summary for task 12',
        () => {
          home.say(website, codex, 'Check `path.go` first', { mentions: [owner] });
          home.write(website, example('row-msg-summary', { id: 'sum-12', by: secretary }));
          flushSync();
        },
      );
      Then(
        'the notification layer shows two calm notifications: "Mentioned you · Check `path.go` first" and "Task done · T-12 Show connection path"',
        () => {
          expect(toastTexts('b')).toEqual([
            'Mentioned you · Check `path.go` first',
            'Task done · T-12 Show connection path',
          ]);
          expect(all('.toast:not([inert]).need')).toEqual([]);
          expect(activeToasts('a.btn-dawn')).toEqual([]);
          expect(activeToasts().map((el) => el.getAttribute('data-tone'))).toEqual(['sky', 'ok']);
        },
      );
      When('the person clicks "Dismiss notification" on the mention notification', () => {
        all<HTMLButtonElement>('.toast:not([inert]) button.icon-btn')[0].click();
        flushSync();
      });
      Then('only the task-done notification remains', () => {
        expect(toastTexts('b')).toEqual(['Task done · T-12 Show connection path']);
        expect(toastTexts('p')).toEqual(['Website · Secretary']);
      });
      When(
        'keyboard focus lands on "Open" of the task-done notification and 8 seconds pass',
        () => {
          const openLink = one<HTMLAnchorElement>('.toast:not([inert]) a.btn');
          const dismissBtn = one<HTMLButtonElement>('.toast:not([inert]) button.icon-btn');
          openLink.focus();
          dismissBtn.focus();
          openLink.focus();
          vi.advanceTimersByTime(autoDismissMs);
          flushSync();
        },
      );
      Then('the task-done notification stays visible with focus on its "Open" link', () => {
        const openLink = one<HTMLAnchorElement>('.toast:not([inert]) a.btn');
        expect(toastTexts('b')).toEqual(['Task done · T-12 Show connection path']);
        expect(document.activeElement).toBe(openLink);
      });
      When(
        'the pointer enters the task-done notification, focus leaves it, and 8 seconds pass',
        () => {
          const toast = one('.toast:not([inert])');
          toast.dispatchEvent(new PointerEvent('pointerenter'));
          one<HTMLAnchorElement>('.toast:not([inert]) a.btn').blur();
          vi.advanceTimersByTime(autoDismissMs);
          flushSync();
        },
      );
      Then('the task-done notification stays visible', () => {
        expect(toastTexts('b')).toEqual(['Task done · T-12 Show connection path']);
      });
      When('the pointer leaves the task-done notification and 8 seconds pass', () => {
        one('.toast:not([inert])').dispatchEvent(new PointerEvent('pointerleave'));
        vi.advanceTimersByTime(autoDismissMs);
        flushSync();
      });
      Then('no notification is shown and the empty live region stays', () => {
        expect(activeToasts()).toEqual([]);
        expect(one('section.notify').getAttribute('aria-live')).toBe('polite');
      });
      When(
        '"Codex" posts a pending approval in "Website", mentions the owner with "Look here", and "Secretary" posts a pending decision and a pending brief',
        () => {
          home.write(website, example('row-msg-approval-pending', { id: 'ap-cap', by: codex }));
          home.say(website, codex, 'Look here', { mentions: [owner] });
          home.write(website, example('row-msg-decision-pending', { id: 'dc-cap', by: secretary }));
          home.write(website, example('row-msg-brief-pending', { id: 'br-cap', by: secretary }));
          flushSync();
        },
      );
      Then(
        'the mention yields its place so the approval, the decision and the brief stay visible',
        () => {
          expect(toastTexts('b')).toEqual([
            'Approval · Time the path change in a browser.',
            'Your call · Where should the path appear?',
            'Confirm start · Show connection paths',
          ]);
        },
      );
    },
  );

  Scenario(
    'Main-line arrivals in the open chat stay quiet while thread mentions and other groups notify',
    ({ Given, When, Then }) => {
      Given('the person opens the client at "#/groups/rZNvy-1jH6Z-BcPqA5U5BQ"', () =>
        openPage(`#/groups/${website}`),
      );
      When(
        '"Codex" posts a pending approval in "Website" and mentions the owner in the main line of "Website"',
        () => {
          home.write(website, example('row-msg-approval-pending', { id: 'ap-open', by: codex }));
          home.say(website, codex, '@Alex main line ping', { mentions: [owner] });
          flushSync();
        },
      );
      Then('no notification is shown', () => {
        expect(activeToasts()).toEqual([]);
      });
      When(
        '"Codex" mentions the owner inside task 12\'s thread in "Website" and "Mina" mentions the owner in "Docs"',
        () => {
          home.write(
            website,
            example('row-msg-question', {
              id: 'thread-q',
              by: codex,
              thread: taskId,
              main: false,
              text: '@Alex keep fallback?',
              mentions: [owner],
            }),
          );
          const docsOwner = reader.store.groups.find((g) => g.g === docs)!.me!.id;
          home.say(docs, 'mina-d', '@Alex docs are ready', { mentions: [docsOwner] });
          flushSync();
        },
      );
      Then(
        'the notification layer shows the thread mention for "Website · Codex" and the mention for "Docs · Mina"',
        () => {
          expect(toastTexts('b')).toEqual([
            'Mentioned you · @Alex keep fallback?',
            'Mentioned you · @Alex docs are ready',
          ]);
          expect(toastTexts('p')).toEqual(['Website · Codex', 'Docs · Mina']);
        },
      );
      When('the person clicks "Open" on the thread mention notification', () => {
        all<HTMLAnchorElement>('.toast:not([inert]) a.btn')[0].click();
        flushSync();
      });
      Then(
        'the board of "Website" opens with focus on task 12\'s card, and the other notification stays',
        async () => {
          await onTaskCard();
          expect(toastTexts('p')).toEqual(['Docs · Mina']);
        },
      );
    },
  );

  const mentions = (words: string) => {
    home.say(website, codex, words, { mentions: [owner] });
    flushSync();
  };
  const openLive = async (width: number) => {
    openPage(`#/groups/${website}/live`, width);
    await vi.waitFor(() => {
      flushSync();
      expect(all('.live')).toHaveLength(1);
    });
  };
  const inThread = () => {
    const about = { by: codex, thread: taskId, main: false, mentions: [owner] };
    const text = '@Alex keep fallback?';
    home.write(website, example('row-msg-question', { id: 'thread-live', text, ...about }));
    flushSync();
  };

  Scenario(
    'Main-line arrivals stay quiet beside the live work, where the chat of the group is in view',
    ({ Given, When, Then }) => {
      Given(
        'the person opens the live work of "Website" on a screen that has the chat beside it',
        () => openLive(1360),
      );
      When(
        '"Codex" posts a pending approval in "Website" and mentions the owner in the main line of "Website"',
        () => {
          home.write(website, example('row-msg-approval-pending', { id: 'ap-live', by: codex }));
          mentions('@Alex main line ping');
        },
      );
      Then('no notification is shown', () => expect(activeToasts()).toEqual([]));
      When('"Codex" mentions the owner inside task 12\'s thread in "Website"', inThread);
      Then('the notification layer shows the thread mention alone', () =>
        expect(toastTexts('b')).toEqual(['Mentioned you · @Alex keep fallback?']),
      );
    },
  );

  Scenario(
    'On a phone the live work has the chat as a tab, and main-line arrivals notify until it is open',
    ({ Given, When, Then }) => {
      Given('the person opens the live work of "Website" on a phone', () => openLive(390));
      When('"Codex" mentions the owner in the main line of "Website"', () =>
        mentions('@Alex look here'),
      );
      Then('the notification layer shows that mention', () =>
        expect(toastTexts('b')).toEqual(['Mentioned you · @Alex look here']),
      );
      When('the person chooses "Group chat" there', () => {
        one<HTMLInputElement>('.switch input[value=chat]').click();
        flushSync();
      });
      Then('no notification is shown', () => expect(activeToasts()).toEqual([]));
      When('"Codex" mentions the owner in the main line of "Website" again', () =>
        mentions('@Alex and here'),
      );
      Then('still no notification is shown', () => expect(activeToasts()).toEqual([]));
    },
  );

  Scenario(
    'A tab that another tab holds shows no notification until the person uses it here',
    ({ Given, When, Then }) => {
      Given(
        'the client is open at "#/nodes" in a tab while another tab of this browser holds the connection',
        () => {
          held.add('other tab');
          openPage('#/nodes');
        },
      );
      When('"Codex" posts a pending approval in "Website"', () => {
        home.write(website, example('row-msg-approval-pending', { id: 'ap-tab', by: codex }));
        flushSync();
      });
      Then('no notification and no notification layer is drawn, only the other-tab page', () => {
        expect(all('.toast, section.notify')).toEqual([]);
        expect(one('main.tab-page h1').textContent).toBe('SoloDawn is open in another tab.');
      });
      When(
        'the person chooses "Use here" and "Codex" then posts another pending approval in "Website"',
        async () => {
          one<HTMLButtonElement>('.tab-page button').click();
          flushSync();
          home.write(website, example('row-msg-approval-pending', { id: 'ap-here', by: codex }));
          await vi.waitFor(() => {
            flushSync();
            expect(all('.toast')).toHaveLength(1);
          });
        },
      );
      Then('the notification layer shows that approval for "Website · Codex"', () => {
        expect(one('section.notify').getAttribute('aria-live')).toBe('polite');
        expect(texts('.toast b')).toEqual(['Approval · Time the path change in a browser.']);
        expect(texts('.toast p')).toEqual(['Website · Codex']);
      });
    },
  );

  Scenario(
    "The states sheet lists notify at the shell's layer mounting point",
    ({ Given, When, Then }) => {
      Given('a development server', () => {
        vi.stubEnv('MODE', 'development');
      });
      When('the person opens the states sheet', async () => {
        openPage('#/states');
        await vi.waitFor(() => {
          flushSync();
          expect(all('.states')).toHaveLength(1);
        });
      });
      Then(
        'the mounting points show "notify · 10" at "layer" and notifications translate to Chinese',
        () => {
          const dts = texts('.points dt');
          const layerIndex = dts.indexOf('layer');
          expect(all('.points dd')[layerIndex].textContent).toContain('notify · 10');

          home.write(website, example('row-msg-approval-pending', { id: 'ap-zh', by: codex }));
          prefs.lang = 'zh-CN';
          flushSync();
          expect(one('section.notify').getAttribute('aria-label')).toBe('通知');
          expect(texts('.toast b')).toEqual(['审批 · Time the path change in a browser.']);
          expect(texts('.toast a.btn')).toEqual(['查看']);
          expect(one('.toast button.icon-btn').getAttribute('aria-label')).toBe('关闭通知');
        },
      );
    },
  );
});
