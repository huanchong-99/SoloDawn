import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { describe, expect, it, vi } from 'vitest';
import TaskView from '../src/components/task/TaskView.svelte';
import { Group, Home, homes } from '../src/lib/groups.svelte';
import { prefs } from '../src/lib/prefs.svelte';
import type * as p from '../src/lib/proto';
import { route } from '../src/lib/route.svelte';
import { browser, example, TestHome } from './home';
import { all, closePage, one, openPage, show, texts } from './page';

const feature = await loadFeature('../features/web_task.feature');

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const claudeId = 'LXCZmuGAXkvO-bSrOkuCfw';
const codexId = '1PC8WineBrUQ-apCjx7tug';
const task12 = 'DrtCn6htSBwmMPrFPbHJHA';
const task13 = 'R0gyAncJnBJT8iCk5-s78A';
const task14 = '6CnN7e5G1xM63en6iUJ6ew';
const task15 = 'task-15-add-path-badge';

const stepMarks = () =>
  all('.card .steps i')
    .map((el) => el.getAttribute('data-s') ?? '-')
    .join(', ');

const kv = (label: string) => {
  const dt = all('body > section.card .kv dt').find((el) => el.textContent?.trim() === label);
  return dt?.nextElementSibling as HTMLElement | undefined;
};

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let home: TestHome;
  let reader: ReturnType<typeof browser>;
  const group = () => reader.store.groups[0];

  async function read() {
    const answered = home.synced + home.groups.size;
    await reader.connect();
    await vi.waitFor(() => expect(home.synced).toBe(answered));
    await new Promise((applied) => setTimeout(applied));
    flushSync();
  }

  function taskMsg(id: string, task: string) {
    return example('row-msg-task', { id, body: { task } });
  }

  function showTask(id: string) {
    show(TaskView, {
      group: group(),
      get task() {
        return group().task(id)!;
      },
    });
  }

  AfterEachScenario(async () => {
    prefs.lang = 'en';
    vi.unstubAllEnvs();
    await closePage();
  });

  Background(({ Given }) => {
    Given(
      'the chat of the group "Website" open in a browser of its owner, set to English',
      async () => {
        home = new TestHome();
        home.add(website, 'Website');
        home.write(website, example('row-member-ai'));
        home.write(
          website,
          example('row-member-ai', { id: claudeId, name: 'Claude Code', cli: 'claude' }),
        );
        home.write(
          website,
          example('row-member-human', { id: 'mina', name: 'Mina', user: 'mina-user' }),
        );
        reader = browser(home);
        homes.push(reader.store);
        await read();
        openPage(`#/groups/${website}`);
        expect(texts('.chat-head h2')).toEqual(['Website']);
      },
    );
  });

  Scenario(
    'A task message shows a minimal card until its task row arrives, and when it is removed',
    ({ When, Then }) => {
      When(
        'the home writes a task message for "DrtCn6htSBwmMPrFPbHJHA" before the task row arrives',
        () => {
          home.write(website, example('row-msg-task'));
          flushSync();
        },
      );
      Then('the main line shows a minimal task card naming "DrtCn6htSBwmMPrFPbHJHA"', () => {
        expect(texts('.msg.sys .task-row')).toEqual(['DrtCn6htSBwmMPrFPbHJHA']);
        expect(all('.task-row .steps')).toEqual([]);
      });
      When('the home writes the wire example "row-task"', () => {
        home.write(website, example('row-task'));
        flushSync();
      });
      Then('the task card shows "T-12" and "Show connection path"', () => {
        expect(texts('.msg.sys .task-row .mono')).toEqual(['T-12']);
        expect(texts('.msg.sys .task-row .title')).toEqual(['Show connection path']);
      });
      When('the home removes the task row "DrtCn6htSBwmMPrFPbHJHA"', () => {
        home.remove(website, 'task', task12);
        flushSync();
      });
      Then(
        'the main line shows the minimal task card naming "DrtCn6htSBwmMPrFPbHJHA" again',
        () => {
          expect(texts('.msg.sys .task-row')).toEqual(['DrtCn6htSBwmMPrFPbHJHA']);
        },
      );
    },
  );

  Scenario(
    'A task sent back by review shows its three-step bar, folder, review verdict and thread preview',
    ({ When, Then, And }) => {
      When('the home writes the wire examples "row-task" and "row-msg-task"', () => {
        home.write(website, example('row-task'));
        home.write(website, example('row-msg-task'));
        showTask(task12);
      });
      Then(
        'the task card shows "T-12", "Show connection path" and the danger badge "Sent back · round 1"',
        () => {
          expect(texts('.card-head .mono')).toEqual(['T-12']);
          expect(texts('.card-head h3')).toEqual(['Show connection path']);
          const badge = one('.card-head .badge');
          expect(badge.textContent?.trim()).toBe('Sent back · round 1');
          expect(badge.getAttribute('data-tone')).toBe('danger');
          expect(badge.classList.contains('solid')).toBe(false);
        },
      );
      And('the three-step bar marks "done, now, -" and reads "Review · 2 / 3"', () => {
        expect(stepMarks()).toBe('done, now, -');
        expect(texts('.card .steps span')).toEqual(['Review · 2 / 3']);
        expect(one('.card .steps').getAttribute('aria-label')).toBe(
          'Progress: step 2 of 3, Review (Sent back · round 1)',
        );
      });
      And('the metadata shows owner "Codex · workstation" and folder "/home/dev/website"', () => {
        expect(kv('Owner')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('Codex · workstation');
        expect(kv('Folder')?.textContent).toBe('/home/dev/website');
        const dts = one('.card .steps').closest('.card')!.querySelectorAll('.kv dt');
        expect([...dts].map((dt) => dt.textContent)).toEqual(['Owner', 'Folder', 'Review']);
      });
      And('the review line shows "Round 1 · 86, sent back" and "Claude Code · pass 90"', () => {
        expect(kv('Review')?.querySelector('.res')?.getAttribute('data-tone')).toBe('danger');
        expect(kv('Review')?.querySelector('.res')?.textContent?.trim()).toBe(
          'Round 1 · 86, sent back',
        );
        expect(kv('Review')?.querySelector('.muted')?.textContent?.trim()).toBe(
          'Claude Code · pass 90',
        );
      });
      And(
        'the folded thread summary shows "Thread · 7" and "Latest: Codex · Added the path indicator."',
        () => {
          expect(one<HTMLDetailsElement>('.card details.fold').open).toBe(false);
          expect(texts('.card .fold summary b')).toEqual(['Thread · 7']);
          expect(texts('.card .fold summary .grow')).toEqual([
            'Latest: Codex · Added the path indicator.',
          ]);
        },
      );
      When('the reader switches the language to Chinese and expands the thread fold', () => {
        prefs.lang = 'zh-CN';
        one<HTMLElement>('.card .fold summary').click();
        one<HTMLDetailsElement>('.card details.fold').open = true;
        flushSync();
      });
      Then(
        'the task card shows "打回 · 第 1 轮", "评审 · 2 / 3", "第 1 轮 86 分，打回" and an open thread fold',
        () => {
          expect(texts('.card-head .badge')).toEqual(['打回 · 第 1 轮']);
          expect(texts('.card .steps span')).toEqual(['评审 · 2 / 3']);
          expect(kv('评审')?.querySelector('.res')?.textContent?.trim()).toBe(
            '第 1 轮 86 分，打回',
          );
          expect(texts('.card .fold summary b')).toEqual(['话题 · 7 条']);
          expect(one<HTMLDetailsElement>('.card details.fold').open).toBe(true);
        },
      );
    },
  );

  Scenario('A task moves from queued through work and review to done', ({ When, Then }) => {
    const baseTask = (changes: Record<string, unknown> = {}) => {
      const raw = { ...example('row-task'), id: task15, num: 15, title: 'Add path badge' };
      delete (raw as Record<string, unknown>).review;
      delete (raw as Record<string, unknown>).report;
      return {
        ...raw,
        state: 'queued',
        step: 'work',
        wait: { kind: 'depends', since: 1763600000000 },
        depends: [task12],
        thread: { count: 0, rounds: 0 },
        ...changes,
      } as p.Row & Record<string, unknown>;
    };
    const holds = () => texts('.card .hold p');

    When('a queued task "T-15" "Add path badge" waits for T-12', () => {
      home.write(website, example('row-task'));
      home.write(website, baseTask());
      home.write(website, taskMsg('msg-t15', task15));
      showTask(task15);
    });
    Then(
      'the task card shows badge "Queued", steps "-, -, -" with "Queued · 0 / 3", "Waits for T-12 to be done." and "Not started · Claude Code to review · pass 90"',
      () => {
        expect(texts('.card-head .badge')).toEqual(['Queued']);
        expect(stepMarks()).toBe('-, -, -');
        expect(texts('.card .steps span')).toEqual(['Queued · 0 / 3']);
        expect(one('.card .steps').getAttribute('aria-label')).toBe(
          'Progress: 0 of 3 steps, Queued',
        );
        expect(holds()).toEqual(['Waits for T-12 to be done.']);
        expect(kv('Review')?.textContent?.trim()).toBe(
          'Not started · Claude Code to review · pass 90',
        );
      },
    );
    When('the task becomes active at step "work"', () => {
      home.write(website, baseTask({ state: 'active', step: 'work', wait: null }));
      flushSync();
    });
    Then(
      'the task card shows working badge "In progress" and steps "now, -, -" with "Work · 1 / 3"',
      () => {
        const badge = one('.card-head .badge');
        expect(badge.textContent?.trim()).toBe('In progress');
        expect(badge.getAttribute('data-tone')).toBe('sky');
        expect(badge.querySelector('.st')?.getAttribute('data-st')).toBe('working');
        expect(stepMarks()).toBe('now, -, -');
        expect(texts('.card .steps span')).toEqual(['Work · 1 / 3']);
        expect(holds()).toEqual([]);
      },
    );
    When('the assignee submits its report and the task is at step "review"', () => {
      home.write(
        website,
        baseTask({ state: 'active', step: 'review', wait: null, report: 'report-t15' }),
      );
      flushSync();
    });
    Then('the three-step bar marks "done, now, -" with "Review · 2 / 3"', () => {
      expect(stepMarks()).toBe('done, now, -');
      expect(texts('.card .steps span')).toEqual(['Review · 2 / 3']);
    });
    When('the review passes with score 94 in round 2, and the task is done', () => {
      home.write(
        website,
        baseTask({
          state: 'done',
          step: 'review',
          wait: null,
          report: 'report-t15',
          review: {
            round: 2,
            failed: 1,
            score: 94,
            ok: true,
            by: claudeId,
            report: 'report-t15',
            at: 1763600005000,
          },
        }),
      );
      flushSync();
    });
    Then(
      'the task card shows ok badge "Done · 94", steps "done, done, done" with "Done · 3 / 3" and the review line "Round 2 · 94, passed"',
      () => {
        const badge = one('.card-head .badge');
        expect(badge.textContent?.trim()).toBe('Done · 94');
        expect(badge.getAttribute('data-tone')).toBe('ok');
        expect(stepMarks()).toBe('done, done, done');
        expect(texts('.card .steps span')).toEqual(['Done · 3 / 3']);
        expect(kv('Review')?.querySelector('.res')?.getAttribute('data-tone')).toBe('ok');
        expect(kv('Review')?.querySelector('.res')?.textContent?.trim()).toBe(
          'Round 2 · 94, passed',
        );
      },
    );
  });

  Scenario(
    'A task waits for its folder and starts when the folder is free',
    ({ Given, When, Then }) => {
      const card = () =>
        all('.card').find((el) => el.querySelector('.card-head .mono')?.textContent === 'T-15')!;
      const t15 = (changes: Record<string, unknown> = {}) =>
        ({
          ...example('row-task'),
          id: task15,
          num: 15,
          title: 'Write the usage note',
          state: 'queued',
          step: 'work',
          wait: { kind: 'busy', since: 1763600000000 },
          review: undefined,
          report: undefined,
          thread: { count: 0, rounds: 0 },
          ...changes,
        }) as p.Row & Record<string, unknown>;
      Given('Codex works on T-12 in "/home/dev/website"', () => {
        home.write(website, example('row-task', { state: 'active', step: 'work' }));
        flushSync();
        expect(group().member(codexId)).toMatchObject({
          name: 'Codex',
          workspace: '/home/dev/website',
        });
      });
      When(
        'the home writes T-15 for Codex, queued until its folder is free, and a task message for it',
        () => {
          home.write(website, t15());
          home.write(website, taskMsg('msg-t15', task15));
          showTask(task15);
        },
      );
      Then(
        'the card of T-15 shows "Queued", the folder "/home/dev/website" and "Waits for its folder, which T-12 is using."',
        () => {
          expect(card().querySelector('.card-head .badge')?.textContent?.trim()).toBe('Queued');
          expect(card().querySelector('.kv code')?.textContent).toBe('/home/dev/website');
          expect(
            [...card().querySelectorAll('.hold p')].map((el) => el.textContent!.trim()),
          ).toEqual(['Waits for its folder, which T-12 is using.']);
        },
      );
      When('T-12 is done and the home starts T-15', () => {
        home.write(website, example('row-task', { state: 'done', step: 'review' }));
        home.write(website, t15({ state: 'active', wait: null }));
        flushSync();
      });
      Then('the card of T-15 shows "In progress" with "Work · 1 / 3" and no longer waits', () => {
        expect(card().querySelector('.card-head .badge')?.textContent?.trim()).toBe('In progress');
        expect(card().querySelector('.steps span')?.textContent).toBe('Work · 1 / 3');
        expect(card().querySelectorAll('.hold')).toHaveLength(0);
      });
    },
  );

  Scenario(
    "A task held for its AI's owner asks that owner, and shows when the owner has taken over its terminal",
    ({ When, Then }) => {
      const held = example('row-task-confirm') as p.TaskRow & Record<string, unknown>;
      const card = held.wait!.msg!;
      const badge = () => one('body > section.card .card-head .badge');
      const mark = () => all('body > section.card .steps i')[0].getAttribute('data-s');
      When(
        'the home writes "row-task-confirm", its pending confirmation and a task message for it',
        () => {
          home.write(website, held);
          home.write(website, example('row-msg-confirm-pending', { id: card }));
          home.write(website, taskMsg('msg-t15', held.id));
          showTask(held.id);
        },
      );
      Then(
        'the task card shows solid dawn badge "Waiting for your confirmation", step "wait" and a link to the confirmation',
        () => {
          const task = one('body > section.card');
          const pill = task.querySelector<HTMLElement>('.card-head .badge')!;
          expect(pill.textContent?.trim()).toBe('Waiting for your confirmation');
          expect(pill.dataset.tone).toBe('dawn');
          expect(pill.classList.contains('solid')).toBe(true);
          expect(task.querySelector('.steps i')?.getAttribute('data-s')).toBe('wait');
          const link = task.querySelector<HTMLAnchorElement>('.kv a')!;
          expect(link.getAttribute('href')).toBe(`#m-${card}`);
          expect(link.textContent?.trim()).toBe('Waiting for your confirmation');
          home.remove(website, 'msg', card);
          flushSync();
        },
      );
      When('the confirmation waits on "Mina" instead', () => {
        home.write(website, { ...held, wait: { ...held.wait!, who: ['mina-user'] } });
        flushSync();
      });
      Then('the task card shows neutral "Waiting for Mina\'s confirmation" with step "now"', () => {
        expect(badge().textContent?.trim()).toBe("Waiting for Mina's confirmation");
        expect(badge().dataset.tone).toBeUndefined();
        expect(badge().classList.contains('solid')).toBe(false);
        expect(mark()).toBe('now');
      });
      When(
        "the card is confirmed and the assignee's owner takes over its terminal for this task",
        () => {
          home.write(website, { ...held, wait: null });
          home.write(
            website,
            example('row-member-ai', { id: held.assignee, state: 'takeover', task: held.id }),
          );
          flushSync();
        },
      );
      Then(`the task card shows the takeover badge "AI's owner is driving" with step "now"`, () => {
        expect(badge().textContent?.trim()).toBe("AI's owner is driving");
        expect(badge().querySelector<HTMLElement>('.st')?.dataset.st).toBe('takeover');
        expect(badge().dataset.tone).toBeUndefined();
        expect(mark()).toBe('now');
      });
    },
  );

  Scenario(
    'Waiting tasks distinguish waits on the reader from waits on another person or a reviewer',
    ({ When, Then }) => {
      const seen: Array<[string, string | null, boolean, string]> = [];
      let windowClicks = 0;

      When('the home writes "row-task-waiting" and a task message for it', () => {
        home.write(website, example('row-task-waiting'));
        home.write(website, taskMsg('msg-t13', task13));
        showTask(task13);
      });
      Then(
        'the task card shows solid dawn badge "Waiting for your decision", steps "wait, -, -" with "Work · 1 / 3", and a link to "#m-TDRDfXwvOO-iOegSUoyidg"',
        () => {
          const badge = one('.card-head .badge');
          expect(badge.textContent?.trim()).toBe('Waiting for your decision');
          expect(badge.getAttribute('data-tone')).toBe('dawn');
          expect(badge.classList.contains('solid')).toBe(true);
          expect(stepMarks()).toBe('wait, -, -');
          expect(texts('.card .steps span')).toEqual(['Work · 1 / 3']);
          expect(kv('Waiting')?.textContent?.trim()).toBe('Waiting for your decision');
          expect(kv('Waiting')?.querySelector('a')?.getAttribute('href')).toBe(
            '#m-TDRDfXwvOO-iOegSUoyidg',
          );
          expect(kv('Review')?.textContent?.trim()).toBe('Not started · pass 70');
          expect(texts('.card .fold summary .grow')).toEqual(['No messages yet']);
        },
      );
      When(
        'the task instead waits on an approval from the reader, then from "Mina", then from an unknown user',
        () => {
          const viewer = JSON.parse(JSON.stringify(example('row-task-waiting').wait)).who[0];
          for (const who of [[viewer], ['mina-user'], ['stranger']]) {
            home.write(
              website,
              example('row-task-waiting', {
                wait: { kind: 'approval', msg: 'ap-card-1', who, since: 1763600000000 },
              }),
            );
            flushSync();
            const badge = one('body > section.card .card-head .badge');
            seen.push([
              badge.textContent?.trim() ?? '',
              badge.getAttribute('data-tone'),
              badge.classList.contains('solid'),
              all('body > section.card .steps i')[0].getAttribute('data-s') ?? '-',
            ]);
          }
        },
      );
      Then(
        'the task card shows solid dawn "Waiting for your approval" with step "wait", then neutral "Waiting for Mina\'s approval" with step "now", then "Waiting for approval"',
        () => {
          expect(seen).toEqual([
            ['Waiting for your approval', 'dawn', true, 'wait'],
            ["Waiting for Mina's approval", null, false, 'now'],
            ['Waiting for approval', null, false, 'now'],
          ]);
        },
      );
      When(
        'the reader clicks "Waiting for your approval" on the task card for main-line card "ap-card-1"',
        () => {
          const viewer = JSON.parse(JSON.stringify(example('row-task-waiting').wait)).who[0];
          const apBase = example('row-msg-approval-pending') as Extract<
            p.Row,
            { kind: 'approval' }
          >;
          home.write(website, {
            ...apBase,
            id: 'ap-card-1',
            main: true,
            body: { ...apBase.body, task: task13 },
          });
          home.write(
            website,
            example('row-task-waiting', {
              wait: { kind: 'approval', msg: 'ap-card-1', who: [viewer], since: 1763600000000 },
            }),
          );
          flushSync();
          windowClicks = 0;
          const onWindowClick = () => {
            windowClicks += 1;
          };
          window.addEventListener('click', onWindowClick);
          const link = one<HTMLAnchorElement>('body > section.card .kv a[href="#m-ap-card-1"]');
          expect(link.textContent?.trim()).toBe('Waiting for your approval');
          link.click();
          window.removeEventListener('click', onWindowClick);
          flushSync();
        },
      );
      Then(
        'the board opens at the group\'s board address, the thread stays closed, and "ap-card-1" is targeted on the board',
        async () => {
          await vi.waitFor(() => {
            expect(route.page).toBe('board');
            expect(location.hash).toBe(`#/groups/${website}/board`);
            expect(route.params).toEqual({ g: website });
            const cardEl = document.getElementById('b-ap-card-1');
            expect(cardEl).not.toBeNull();
            expect(document.activeElement).toBe(cardEl!.querySelector('button.btn-dawn'));
          });
          expect(one<HTMLDetailsElement>('body > section.card details.fold').open).toBe(false);
          expect(windowClicks).toBe(0);
        },
      );
      When('the task waits for a reviewer', () => {
        home.write(
          website,
          example('row-task-waiting', {
            step: 'review',
            report: 'report-t13',
            wait: { kind: 'reviewer', since: 1763600000000 },
          }),
        );
        flushSync();
      });
      Then('the task card shows "Waiting for a reviewer" at step "review"', () => {
        expect(one('body > section.card .card-head .badge').textContent?.trim()).toBe(
          'Waiting for a reviewer',
        );
        expect(texts('body > section.card .steps span')).toEqual(['Review · 2 / 3']);
      });
    },
  );

  Scenario('Paused, stopped and cancelled tasks show their state', ({ When, Then }) => {
    let crashBadge = '';
    let crashSteps = '';

    When('the home writes "row-task-paused" and a task message for it', () => {
      home.write(website, example('row-task-paused'));
      home.write(website, taskMsg('msg-t14', task14));
      showTask(task14);
    });
    Then(
      'the task card shows paused badge "Paused" and steps "done, -, -" with "Review · 2 / 3"',
      () => {
        const badge = one('.card-head .badge');
        expect(badge.textContent?.trim()).toBe('Paused');
        expect(badge.querySelector('.st')?.getAttribute('data-st')).toBe('paused');
        expect(stepMarks()).toBe('done, -, -');
        expect(texts('.card .steps span')).toEqual(['Review · 2 / 3']);
      },
    );
    When(
      'the task stops in state "failed" after 3 consecutive failures, and then after 6 failed reviews',
      () => {
        home.write(
          website,
          example('row-task-paused', {
            state: 'failed',
            step: 'work',
            wait: null,
            failures: 3,
          }),
        );
        flushSync();
        crashBadge = one('.card-head .badge').textContent?.trim() ?? '';
        crashSteps = stepMarks();

        home.write(
          website,
          example('row-task-paused', {
            state: 'failed',
            step: 'review',
            wait: null,
            failures: 0,
            review: {
              round: 6,
              failed: 6,
              score: 82,
              ok: false,
              by: claudeId,
              report: 'report-t14',
              at: 1763600001000,
            },
          }),
        );
        flushSync();
      },
    );
    Then(
      'the task card shows solid danger badge "Stopped after 3 failures" with step "fail", and then "Stopped after 6 failed reviews"',
      () => {
        expect(crashBadge).toBe('Stopped after 3 failures');
        expect(crashSteps).toBe('fail, -, -');
        const badge = one('.card-head .badge');
        expect(badge.textContent?.trim()).toBe('Stopped after 6 failed reviews');
        expect(badge.getAttribute('data-tone')).toBe('danger');
        expect(badge.classList.contains('solid')).toBe(true);
        expect(stepMarks()).toBe('done, fail, -');
      },
    );
    When('the task becomes "cancelled"', () => {
      home.write(
        website,
        example('row-task-paused', { state: 'cancelled', step: 'review', wait: null }),
      );
      flushSync();
    });
    Then('the task card shows "Cancelled" with no active step marker', () => {
      expect(texts('.card-head .badge')).toEqual(['Cancelled']);
      expect(stepMarks()).toBe('done, -, -');
    });
  });

  Scenario(
    'Pausing the group pauses active task cards while queued tasks stay queued, and system thread previews show their notice text',
    ({ When, Then, And }) => {
      const card = (id: string) =>
        all('.card').find(
          (el) =>
            el.querySelector('.card-head .mono')?.textContent ===
            (id === 'msg-t12' ? 'T-12' : 'T-15'),
        )!;
      const cardMarks = (id: string) =>
        [...card(id).querySelectorAll('.steps i')]
          .map((el) => el.getAttribute('data-s') ?? '-')
          .join(', ');
      const t12 = (changes: Record<string, unknown> = {}) =>
        ({
          ...example('row-task'),
          state: 'active',
          step: 'work',
          wait: null,
          review: undefined,
          report: undefined,
          thread: {
            count: 1,
            rounds: 0,
            last: { by: 'system', kind: 'system', text: '', ts: 1763599999500 },
          },
          ...changes,
        }) as p.Row & Record<string, unknown>;
      const t15 = () =>
        ({
          ...example('row-task'),
          id: task15,
          num: 15,
          title: 'Add path badge',
          state: 'queued',
          step: 'work',
          wait: { kind: 'depends', since: 1763600000000 },
          depends: [task12],
          review: undefined,
          report: undefined,
          thread: { count: 0, rounds: 0 },
        }) as p.Row & Record<string, unknown>;

      When(
        'the home writes an active task "T-12" at step "work" with an unloaded system notice, and a queued task "T-15"',
        () => {
          home.write(website, t12());
          home.write(website, taskMsg('msg-t12', task12));
          home.write(website, t15());
          home.write(website, taskMsg('msg-t15', task15));
          showTask(task12);
          showTask(task15);
        },
      );
      Then('the card of T-12 shows "Latest: System · Notice"', () => {
        expect(card('msg-t12').querySelector('.fold summary .grow')?.textContent?.trim()).toBe(
          'Latest: System · Notice',
        );
      });
      When('the home writes the group as paused and loads the system notice for T-12', () => {
        home.write(
          website,
          example('row-member-human', {
            id: 'multiline-member',
            user: 'multiline-user',
            name: 'Mina\nsecond line',
          }),
        );
        home.write(
          website,
          example('row-msg-system', {
            id: 'sys-t12',
            thread: task12,
            ts: 1763599999500,
            body: { code: 'member_joined', member: codexId, by: 'multiline-member' },
          }),
        );
        home.write(website, example('row-group-paused'));
        flushSync();
      });
      Then(
        'the card of T-12 shows paused badge "Group paused", steps "-, -, -" with "Work · 1 / 3", and preview "Latest: System · Codex joined, invited by Mina"',
        () => {
          const badge = card('msg-t12').querySelector('.card-head .badge')!;
          expect(badge.textContent?.trim()).toBe('Group paused');
          expect(badge.querySelector('.st')?.getAttribute('data-st')).toBe('paused');
          expect(cardMarks('msg-t12')).toBe('-, -, -');
          expect(card('msg-t12').querySelector('.steps span')?.textContent).toBe('Work · 1 / 3');
          expect(card('msg-t12').querySelector('.fold summary .grow')?.textContent?.trim()).toBe(
            'Latest: System · Codex joined, invited by Mina',
          );
        },
      );
      And('the card of T-15 still shows "Queued" and steps "-, -, -"', () => {
        expect(card('msg-t15').querySelector('.card-head .badge')?.textContent?.trim()).toBe(
          'Queued',
        );
        expect(cardMarks('msg-t15')).toBe('-, -, -');
      });
      When('T-12 moves to step "review" while the group is paused', () => {
        home.write(website, t12({ step: 'review', report: 'report-t12' }));
        flushSync();
      });
      Then(
        'the card of T-12 shows paused badge "Group paused" and steps "done, -, -" with "Review · 2 / 3"',
        () => {
          const badge = card('msg-t12').querySelector('.card-head .badge')!;
          expect(badge.textContent?.trim()).toBe('Group paused');
          expect(badge.querySelector('.st')?.getAttribute('data-st')).toBe('paused');
          expect(cardMarks('msg-t12')).toBe('done, -, -');
          expect(card('msg-t12').querySelector('.steps span')?.textContent).toBe('Review · 2 / 3');
        },
      );
      When('the home resumes the group', () => {
        const current = home.groups.get(website)!.rows.get(`group ${website}`)!;
        home.write(website, { ...current, paused: null });
        flushSync();
      });
      Then(
        'the card of T-12 shows working badge "In progress" and steps "done, now, -" with "Review · 2 / 3"',
        () => {
          const badge = card('msg-t12').querySelector('.card-head .badge')!;
          expect(badge.textContent?.trim()).toBe('In progress');
          expect(badge.getAttribute('data-tone')).toBe('sky');
          expect(badge.querySelector('.st')?.getAttribute('data-st')).toBe('working');
          expect(cardMarks('msg-t12')).toBe('done, now, -');
          expect(card('msg-t12').querySelector('.steps span')?.textContent).toBe('Review · 2 / 3');
        },
      );
    },
  );

  Scenario(
    "A turn that failed leaves its task stuck, and the task card, the thread preview and the AI's member card say so",
    ({ When, Then, And }) => {
      const badge = () => one('.card-head .badge');
      const member = () =>
        all('.member').find((card) => card.querySelector('h3')?.textContent?.includes('Claude'))!;
      const claude = (state: string) =>
        example('row-member-ai', { id: claudeId, name: 'Claude Code', cli: 'claude', state });
      // A detail in the shape of the failed turn of 2026-11-29: the answer of a provider, as JSON.
      const detail =
        '{"type":"error","status":400,"error":{"message":"The \'gpt-6-luna\' model is not supported with this account.","code":"model_not_found"}}';

      When(
        'the home writes T-12 in review by "Claude Code", idle after its turn there failed because its account cannot use the model "gpt-6-luna"',
        () => {
          const ts = 1763599999900;
          home.write(
            website,
            example('row-task', {
              thread: { count: 8, rounds: 3, last: { by: 'system', kind: 'system', text: '', ts } },
            }),
          );
          home.write(website, taskMsg('msg-t12', task12));
          home.write(
            website,
            example('row-msg-system', {
              id: 'sys-model',
              ts,
              body: {
                code: 'turn_interrupted',
                ai: claudeId,
                reason: 'crash',
                task: task12,
                detail,
              },
            }),
          );
          home.write(website, claude('waiting'));
          showTask(task12);
        },
      );
      Then('the card of T-12 shows the danger badge "Stuck · Claude Code\'s turn failed"', () => {
        expect(badge().textContent?.trim()).toBe("Stuck · Claude Code's turn failed");
        expect(badge().dataset.tone).toBe('danger');
      });
      And("its thread preview names the model and what to do, without the provider's JSON", () => {
        expect(texts('.card .fold summary .grow')).toEqual([
          'Latest: System · Claude Code cannot use the model gpt-6-luna, so this turn did not run. Choose another model on its member card, then @ it again. · T-12',
        ]);
      });
      And(
        'the member card of "Claude Code" says "Stuck · its turn on T-12 failed" and that nothing tries the turn again',
        () => {
          expect(member().querySelector('p.st')?.textContent?.trim()).toBe(
            'Stuck · its turn on T-12 failed',
          );
          expect(member().querySelector('.note[data-tone="danger"]')?.textContent?.trim()).toBe(
            "Its turn on T-12 failed, and nothing tries it again. Mention it in that task's thread to have it try once more.",
          );
        },
      );
      When('"Claude Code" works again', () => {
        home.write(website, claude('working'));
        flushSync();
      });
      Then(
        'the card of T-12 shows the danger badge "Sent back · round 1" and the member card has no such note',
        () => {
          expect(badge().textContent?.trim()).toBe('Sent back · round 1');
          expect(member().querySelector('.note')).toBeNull();
        },
      );
    },
  );

  Scenario(
    'A task message is one line in the main line and leads to the board (A12.69)',
    ({ Given, When, Then, And }) => {
      const taskRow = (changes: Record<string, unknown>) =>
        ({
          ...example('row-task'),
          id: task12,
          num: 12,
          title: 'Show connection path',
          req: 'req-3',
          assignee: codexId,
          reviewer: claudeId,
          wait: null,
          review: undefined,
          report: undefined,
          branch: undefined,
          commit: undefined,
          ...changes,
        }) as p.Row;

      Given('a group "Website" open in a browser of Alex in English', () => {
        home.write(website, example('row-member-human', { name: 'Alex' }));
        home.write(website, example('row-member-ai', { id: codexId, name: 'Atlas' }));
        home.write(
          website,
          example('row-member-ai', { id: claudeId, name: 'Birch', cli: 'claude' }),
        );
        flushSync();
      });
      When(
        'the home writes T-12 "Show connection path" of REQ-3 at work with "Atlas" on it, with its task message',
        () => {
          home.write(website, example('row-req', { id: 'req-3', num: 3 }));
          home.write(
            website,
            example('row-member-ai', {
              id: codexId,
              name: 'Atlas',
              state: 'working',
              task: task12,
            }),
          );
          home.write(website, taskRow({ state: 'active', step: 'work' }));
          home.write(website, taskMsg('msg-t12', task12));
          flushSync();
        },
      );
      Then(
        'the main line shows one row for the task that reads "T-12", "Show connection path", "Atlas" and "working"',
        () => {
          const row = one('#m-msg-t12 .task-row');
          const read = (selector: string) => row.querySelector(selector)?.textContent?.trim();
          expect(row.querySelector('.st')?.getAttribute('data-st')).toBe('working');
          expect(read('.mono')).toBe('T-12');
          expect(read('.title')).toBe('Show connection path');
          expect(read('.who .name')).toBe('Atlas');
          expect(read('.words')).toBe('working');
          prefs.lang = 'zh-CN';
          flushSync();
          expect(read('.words')).toBe('进行中');
          expect(read('a')).toBe('打开黑板');
          prefs.lang = 'en';
          flushSync();
        },
      );
      And(
        "the row has no menu and no thread, and the task's three steps stand under it as a track",
        () => {
          const row = one('#m-msg-t12 .task-row');
          expect([
            ...row.querySelectorAll('.more, .menu, .steps, .thread, .thread-fold, .card'),
          ]).toEqual([]);
          const track = one('#m-msg-t12 .task-row + .task-steps');
          expect([...track.children].map((step) => step.getAttribute('data-s'))).toEqual([
            'now',
            null,
            null,
          ]);
        },
      );
      And('its link "Open board" has the address "#/groups/<g>/board?task=<T-12>"', () => {
        const link = one<HTMLAnchorElement>('#m-msg-t12 .task-row a');
        expect(link.textContent?.trim()).toBe('Open board');
        expect(link.getAttribute('href')).toBe(
          `#/groups/${website}/board?task=${encodeURIComponent(task12)}`,
        );
      });
      When('the home writes T-12 at review', () => {
        home.write(
          website,
          example('row-member-ai', {
            id: codexId,
            name: 'Atlas',
            state: 'waiting',
            task: undefined,
          }),
        );
        home.write(website, taskRow({ state: 'active', step: 'review' }));
        flushSync();
      });
      Then('the row reads \'submitted · in review by "Birch"\'', () => {
        const row = one('#m-msg-t12 .task-row');
        expect(row.querySelector('.words')?.textContent?.trim()).toBe(
          'submitted · in review by "Birch"',
        );
        prefs.lang = 'zh-CN';
        flushSync();
        expect(row.querySelector('.words')?.textContent?.trim()).toBe('已提交 · Birch 评审中');
        prefs.lang = 'en';
        flushSync();
      });
      When('the home writes T-12 done with score 94 of 90', () => {
        home.write(
          website,
          taskRow({
            state: 'done',
            step: 'done',
            pass: 90,
            review: { round: 2, ok: true, score: 94, summary: 'good' },
          }),
        );
        flushSync();
      });
      Then('the row reads "passed 94 of 90"', () => {
        const row = one('#m-msg-t12 .task-row');
        expect(row.querySelector('.words')?.textContent?.trim()).toBe('passed 94 of 90');
        prefs.lang = 'zh-CN';
        flushSync();
        expect(row.querySelector('.words')?.textContent?.trim()).toBe('通过 94 / 90');
        prefs.lang = 'en';
        flushSync();
      });
      And("a task message whose task row has not arrived reads the task's id alone", () => {
        home.write(website, taskMsg('msg-missing', 'missing-row-id'));
        flushSync();
        expect(one('#m-msg-missing .task-row').textContent?.trim()).toBe('missing-row-id');
      });
    },
  );

  Scenario('The chat has no task strip (A12.70)', ({ Given, When, Then, And }) => {
    Given('a group "Website" open in a browser of Alex in English', () => {
      home.write(website, example('row-member-human', { name: 'Alex' }));
      flushSync();
    });
    When(
      'the home writes T-12 at work, T-15 queued and T-9 done, each with its task message',
      () => {
        home.write(website, {
          ...example('row-task'),
          id: task12,
          num: 12,
          state: 'active',
        } as p.Row);
        home.write(website, {
          ...example('row-task'),
          id: task15,
          num: 15,
          state: 'queued',
        } as p.Row);
        home.write(website, { ...example('row-task'), id: task13, num: 9, state: 'done' } as p.Row);
        home.write(website, taskMsg('msg-t12', task12));
        home.write(website, taskMsg('msg-t15', task15));
        home.write(website, taskMsg('msg-t9', task13));
        flushSync();
      },
    );
    Then('nothing stands between the waiting bar and the main line', () => {
      expect(all('.flight')).toEqual([]);
      expect(all('.chat > .top > :not(.needbar)')).toEqual([]);
    });
    And('the head of the chat offers "Board"', () => {
      const items = all('.chat-head a, .chat-head button').map((el) => el.textContent?.trim());
      expect(items).toContain('Board');
    });
  });

  Scenario(
    'The development states sheet mounts the task card for the wire example',
    ({ Given, When, Then }) => {
      Given('a development server', () => {
        vi.stubEnv('MODE', 'development');
      });
      When('the person opens the client at "#/states"', async () => {
        await closePage();
        openPage('#/states');
        await vi.waitFor(() => {
          flushSync();
          expect(all('.states')).toHaveLength(1);
        });
      });
      Then(
        'the "task" section is marked "Mounted by task" and renders "T-12" "Show connection path" as one row without steps',
        () => {
          const section = one('#states-task').closest('section')!;
          expect(section.querySelector('header .badge')?.textContent?.trim()).toBe(
            'Mounted by task',
          );
          expect(section.querySelector('.task-row .mono')?.textContent).toBe('T-12');
          expect(section.querySelector('.task-row .title')?.textContent).toBe(
            'Show connection path',
          );
          expect(section.querySelectorAll('.steps i')).toHaveLength(0);
        },
      );
    },
  );
});

describe('TaskView role badges', () => {
  it('renders role badges with .role-badge without altering .card-head .badge', async () => {
    prefs.lang = 'en';
    const owner = example('row-member-human') as p.HumanMemberRow;
    const home = new Home({ user: owner.user, sign: () => new Promise(() => {}) });
    const grp = new Group(home, owner.g);
    const parentTask = example('row-task', { id: 't-parent', num: 12 }) as p.TaskRow;
    const acceptTask = example('row-task', {
      id: 't-acc',
      num: 13,
      accept: true,
      origin: 'added',
    }) as p.TaskRow;
    const reworkTask = example('row-task', {
      id: 't-fix',
      num: 14,
      fixes: 't-parent',
      origin: 'added',
    }) as p.TaskRow;
    const addedTask = example('row-task', {
      id: 't-add',
      num: 15,
      origin: 'added',
    }) as p.TaskRow;
    grp.apply([
      example('row-group'),
      owner,
      example('row-member-ai'),
      parentTask,
      acceptTask,
      reworkTask,
      addedTask,
    ]);

    show(TaskView, { group: grp, task: acceptTask });
    show(TaskView, { group: grp, task: reworkTask });
    show(TaskView, { group: grp, task: addedTask });

    const cards = all('.card');
    expect(cards).toHaveLength(3);
    expect(cards.map((c) => c.querySelectorAll('.card-head .badge').length)).toEqual([1, 1, 1]);
    expect(texts('.card-head .role-badge')).toEqual([
      'Acceptance',
      'Rework of T-12',
      'Added by the secretary',
    ]);
    await closePage();
  });
});

describe('TaskView wait words (M7-M13)', () => {
  it('shows translated section 3.1 wait words for M7, M8, M9, M11, M12, and M13', async () => {
    prefs.lang = 'en';
    const owner = example('row-member-human', { name: 'Alex' }) as p.HumanMemberRow;
    const home = new Home({ user: owner.user, sign: () => new Promise(() => {}) });
    const grp = new Group(home, owner.g);
    const holder = example('row-task', {
      id: 't-hold',
      num: 12,
      state: 'active',
      step: 'work',
      wait: null,
    }) as p.TaskRow;
    const seedTask = {
      ...example('row-task'),
      id: 't-test',
      num: 20,
      review: undefined,
      report: undefined,
    } as p.TaskRow;
    grp.apply([example('row-group'), owner, example('row-member-ai'), holder, seedTask]);
    show(TaskView, {
      group: grp,
      get task() {
        return grp.task('t-test')!;
      },
    });

    let seq = seedTask.seq;
    const waitText = (changes: Partial<p.TaskRow>) => {
      seq += 1;
      grp.apply([{ ...seedTask, seq, ...changes }]);
      flushSync();
      const read = () => {
        const dt = all('.card .kv dt').find(
          (el) => el.textContent?.trim() === (prefs.lang === 'zh-CN' ? '在等' : 'Waiting'),
        );
        return dt?.nextElementSibling?.textContent?.trim();
      };
      const en = read();
      prefs.lang = 'zh-CN';
      flushSync();
      const zh = read();
      prefs.lang = 'en';
      flushSync();
      return [en, zh] as const;
    };

    expect(
      waitText({ state: 'queued', depends: ['t-hold'], wait: { kind: 'depends', since: 1 } }),
    ).toEqual(['waits for T-12', '等 T-12']);
    expect(
      waitText({
        state: 'queued',
        accept: true,
        depends: ['t-hold'],
        wait: { kind: 'depends', since: 1 },
      }),
    ).toEqual(['waits for the other tasks', '等其他任务完成']);
    expect(waitText({ state: 'queued', wait: { kind: 'busy', since: 1 } })).toEqual([
      'waits for the folder: T-12 ("Codex")',
      '等文件夹：T-12 · Codex',
    ]);
    expect(waitText({ state: 'paused', wait: { kind: 'manual', by: owner.id, since: 1 } })).toEqual(
      ['paused by "Alex"', 'Alex 暂停了'],
    );
    expect(waitText({ state: 'paused', wait: { kind: 'rounds', since: 1 } })).toEqual([
      'paused after 10 rounds',
      '满 10 轮后暂停',
    ]);
    expect(waitText({ state: 'paused', wait: { kind: 'preempted', since: 1 } })).toEqual([
      'interrupted by its owner',
      '被主人打断',
    ]);

    await closePage();
  });
});
