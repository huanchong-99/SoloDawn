import { describeFeature, loadFeature } from '@amiceli/vitest-cucumber';
import { flushSync } from 'svelte';
import { expect, vi } from 'vitest';
import { homes } from '../src/lib/groups.svelte';
import * as p from '../src/lib/proto';
import { ActHome, browser, example, TestHome, user } from './home';
import { all, closePage, fill, go, one, openPage, read, texts } from './page';

const feature = await loadFeature('../features/web_cards.feature');

const website = 'rZNvy-1jH6Z-BcPqA5U5BQ';
const secretary = 'qBSFMsr2hHYKOMblEA_kdA';
const codex = '1PC8WineBrUQ-apCjx7tug';
const claude = 'LXCZmuGAXkvO-bSrOkuCfw';
const taskId = 'DrtCn6htSBwmMPrFPbHJHA';
const req3Id = 'w_e99TfEZyQ5LEQo5H4EwQ';
const atlasId = codex;
const birchId = claude;
const cedarId = 'ceDar111111111111111AA';
const meetingCardId = 'D9kkNiEX0DZi8OhuWAqwHA';
const bobMemberId = 'bob-member-id';
const bobUserId = 'bob-user-id';

describeFeature(feature, ({ Background, Scenario, AfterEachScenario }) => {
  let home: ActHome;
  let reader: ReturnType<typeof browser>;

  const acts = () =>
    home.asked
      .filter((req) => req.t === 'cmd')
      .map((req) => JSON.parse((req.env as p.Envelope).p) as Record<string, unknown>)
      .filter((payload) => payload.t === 'act');

  const settled = async (count: number) => {
    await vi.waitFor(() => expect(acts()).toHaveLength(count));
    await new Promise((applied) => setTimeout(applied, 5));
    flushSync();
  };

  const minaJoins = () => {
    home.write(
      website,
      example('row-member-human', {
        id: 'mina-member-id',
        user: 'mina-user-id',
        name: 'Mina',
        role: 'member',
      }),
    );
  };

  const buttonNamed = (root: ParentNode, label: string) =>
    [...root.querySelectorAll<HTMLButtonElement>('button')].find((b) =>
      b.textContent!.replace(/\s+/g, ' ').trim().includes(label),
    )!;

  AfterEachScenario(closePage);

  Background(({ Given }) => {
    Given(
      'the chat of "Website" open with its secretary, working AIs and task "T-12"',
      async () => {
        home = new ActHome();
        home.add(website, 'Website');
        home.write(
          website,
          example('row-member-ai', {
            id: secretary,
            name: 'Secretary',
            cli: 'claude',
            secretary: true,
          }),
        );
        home.write(website, example('row-member-ai', { id: codex, name: 'Codex', cli: 'codex' }));
        home.write(
          website,
          example('row-member-ai', { id: claude, name: 'Claude Code', cli: 'claude' }),
        );
        home.write(website, example('row-task'));
        reader = browser(home);
        homes.push(reader.store);
        const target = home.synced + home.groups.size;
        await reader.connect();
        await vi.waitFor(() => expect(home.synced).toBe(target));
        await new Promise((applied) => setTimeout(applied));
        openPage(`#/groups/${website}`);
      },
    );
  });

  Scenario(
    'Confirming a pending brief sends act confirm and folds the confirmed brief',
    ({ Given, Then, When, And }) => {
      Given('the secretary has posted a pending brief', () => {
        home.write(website, example('row-msg-brief-pending'));
        flushSync();
      });
      Then(
        'the brief card stands folded, marked "Needs you", with its goal, criteria, scope and split inside',
        () => {
          const card = one('.msg-body .card.need');
          expect(texts('.msg-body .card .card-head .badge')).toEqual(['Needs you']);
          expect(card.querySelector('h3')!.textContent).toBe('Show connection paths');
          const fold = card.querySelector<HTMLDetailsElement>('details.fold')!;
          expect(fold.open).toBe(false);
          expect(fold.querySelector('summary b')!.textContent).toBe(
            'Goal, acceptance, scope, split',
          );
          expect(texts('.msg-body .card .num li')).toEqual(['Show a path change within 1 s.']);
          expect(texts('.msg-body .card .pill-do')).toEqual(['In']);
          expect(texts('.msg-body .card .pill-dont')).toEqual(['Out']);
          const split = texts('.msg-body .card .split li');
          expect(split).toHaveLength(2);
          expect(split[0]).toContain('Report path changes');
          expect(split[0]).toContain('Codex');
          expect(split[1]).toContain('Show the path');
          expect(split[1]).toContain('(after #1)');
          expect(split[1]).toContain('Claude Code');
        },
      );
      When('the owner presses "Confirm & start" on the brief card', async () => {
        buttonNamed(one('.msg-body .card'), 'Confirm & start').click();
        flushSync();
        await settled(1);
      });
      Then('the home receives a signed "confirm" act on the brief with no extra fields', () => {
        expect(acts()).toEqual([
          {
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: 'KaiCW9JC8UOG7lKNduDo8Q',
            action: 'confirm',
          },
        ]);
      });
      And('the brief card shows "Alex confirmed" and folds its details', () => {
        expect(all('.msg-body .card.need')).toEqual([]);
        expect(one('.msg-body .card .card-head .badge').textContent).toContain('Alex confirmed ·');
        const fold = one<HTMLDetailsElement>('.msg-body .card details.fold');
        expect(fold.open).toBe(false);
        expect(fold.querySelector('summary b')!.textContent).toBe('Goal, acceptance, scope, split');
      });
    },
  );

  Scenario(
    'Sending a brief back with changes checks the 1 KB note limit and shows superseded state',
    ({ Given, When, Then, And }) => {
      Given('the secretary has posted a pending brief', () => {
        home.write(website, example('row-msg-brief-pending'));
        flushSync();
      });
      When('the owner presses "Change it" on the brief card', () => {
        buttonNamed(one('.msg-body .card'), 'Change it').click();
        flushSync();
      });
      And('the owner types a note of 1023 letters on the brief card', () => {
        const area = one<HTMLTextAreaElement>('.msg-body .card textarea');
        fill(area, 'a'.repeat(1023));
        flushSync();
      });
      Then(
        'the brief card warns that the note is too long and keeps "Send changes" disabled',
        () => {
          const card = one('.msg-body .card');
          expect(texts('.msg-body .card [role=status]')).toEqual([
            'Too long: shorten the note to fit 1 KB.',
          ]);
          expect(buttonNamed(card, 'Send changes').disabled).toBe(true);
          // Exact 1024-byte JSON boundary (1022 ASCII letters + 2 quotes = 1024 bytes) is accepted.
          fill(one<HTMLTextAreaElement>('.msg-body .card textarea'), 'a'.repeat(1022));
          flushSync();
          expect(buttonNamed(card, 'Send changes').disabled).toBe(false);
          // Cancel closes the revise form cleanly before reopening it.
          buttonNamed(card, 'Cancel').click();
          flushSync();
          expect(card.querySelector('textarea')).toBeNull();
          buttonNamed(card, 'Change it').click();
          flushSync();
        },
      );
      When('the owner types "Include the relay path." and sends the changes', async () => {
        fill(one<HTMLTextAreaElement>('.msg-body .card textarea'), '  Include the relay path.  ');
        flushSync();
        one('.msg-body .card form').dispatchEvent(
          new Event('submit', { bubbles: true, cancelable: true }),
        );
        flushSync();
        await settled(1);
      });
      Then(
        'the home receives a signed "revise" act on the brief with text "Include the relay path."',
        () => {
          expect(acts()[0]).toEqual({
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: 'KaiCW9JC8UOG7lKNduDo8Q',
            action: 'revise',
            text: 'Include the relay path.',
          });
        },
      );
      And(
        'the brief card shows "Alex asked for changes" with the note "Include the relay path."',
        () => {
          const badge = one('.msg-body .card .card-head .badge');
          expect(badge.textContent).toContain('Alex asked for changes ·');
          expect(badge.getAttribute('data-tone')).toBeNull();
          expect(texts('.msg-body .card .revise-note')).toEqual(['Include the relay path.']);
          expect(one<HTMLDetailsElement>('.msg-body .card details.fold').open).toBe(false);
        },
      );
      When('the home marks the brief superseded', () => {
        home.write(website, example('row-msg-brief-superseded'));
        flushSync();
      });
      Then('the brief card shows "Superseded" and keeps the note "Include the relay path."', () => {
        expect(texts('.msg-body .card .card-head .badge')).toEqual(['Superseded']);
        expect(texts('.msg-body .card .revise-note')).toEqual(['Include the relay path.']);
      });
    },
  );

  const fourOptions = [
    { id: 'A', label: 'Top banner', effect: 'Always visible.' },
    { id: 'B', label: 'Connection indicator', effect: 'Quiet; click for details.' },
    { id: 'C', label: 'Toast once', effect: 'Fades after 5 seconds.' },
    { id: 'D', label: 'Settings page only', effect: 'Never interrupts.' },
  ];

  Scenario(
    'Picking an option on a decision card sends act choose, alone or with a note',
    ({ Given, Then, When, And }) => {
      Given('an AI has posted a pending decision with four options recommending "B"', () => {
        home.write(
          website,
          example('row-msg-decision-pending', {
            body: {
              task: taskId,
              question: 'Where should the path appear?',
              context: 'Four places fit the layout.',
              options: fourOptions,
              recommended: 'B',
              to: [user],
            },
          }),
        );
        flushSync();
      });
      Then(
        'the decision card shows all four options, marks "B" as "Recommended", and offers a free-text field',
        () => {
          const card = one('.msg-body .card.need');
          expect(card.getAttribute('aria-label')).toBe('Your call');
          expect(texts('.msg-body .card .card-head .mono')).toEqual(['T-12']);
          expect(texts('.msg-body .card .opts .opt b')).toEqual([
            'A · Top banner',
            'B · Connection indicator',
            'C · Toast once',
            'D · Settings page only',
          ]);
          expect(texts('.msg-body .card .opts .opt .badge')).toEqual(['Recommended']);
          const input = card.querySelector<HTMLInputElement>('input[type=text]')!;
          expect(input.placeholder).toBe('Your own answer, or a note');
          expect(buttonNamed(card, 'Send answer').disabled).toBe(true);
        },
      );
      When('the owner picks option "A" without typing a note', async () => {
        buttonNamed(one('.msg-body .card'), 'A · Top banner').click();
        flushSync();
        await settled(1);
      });
      Then('the home receives a signed "choose" act with arg "A" and no text', () => {
        expect(acts()[0]).toEqual({
          t: 'act',
          n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
          ts: expect.any(Number),
          g: website,
          msg: 'hq411Ypqo7V0LflO-dcWIg',
          action: 'choose',
          arg: 'A',
        });
        expect('text' in acts()[0]).toBe(false);
      });
      And('the decision card shows "Alex decided" and marks option "A" as "Chosen"', () => {
        expect(one('.msg-body .card .card-head .badge').textContent).toContain('Alex decided ·');
        expect(texts('.msg-body .card .opt.chosen b')).toEqual(['A · Top banner']);
        expect(texts('.msg-body .card .opt.chosen .badge')).toEqual(['Chosen']);
      });
      Given('an AI has posted a second pending decision with options "A" and "B"', () => {
        home.write(
          website,
          example('row-msg-decision-pending', {
            id: 'secondDecisionCard000A',
            body: {
              task: taskId,
              question: 'Keep old logs?',
              options: fourOptions.slice(0, 2),
              recommended: 'B',
              to: [user],
            },
          }),
        );
        flushSync();
      });
      When(
        'the owner types "Quiet indicator." in the decision field and picks option "B"',
        async () => {
          const second = all('.msg-body .card')[1];
          fill(second.querySelector<HTMLInputElement>('input')!, '  Quiet indicator.  ');
          flushSync();
          buttonNamed(second, 'B · Connection indicator').click();
          flushSync();
          await settled(2);
        },
      );
      Then(
        'the home receives a signed "choose" act with arg "B" and text "Quiet indicator."',
        () => {
          expect(acts()[1]).toEqual({
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: 'secondDecisionCard000A',
            action: 'choose',
            arg: 'B',
            text: 'Quiet indicator.',
          });
        },
      );
      And(
        'the second decision card marks option "B" as "Chosen" and shows "Quiet indicator."',
        () => {
          const second = all('.msg-body .card')[1];
          expect(second.querySelector('.opt.chosen b')!.textContent).toBe(
            'B · Connection indicator',
          );
          expect(second.querySelector('.answer')!.textContent).toBe('Quiet indicator.');
        },
      );
    },
  );

  Scenario(
    'Answering a decision card in free text works both with options and without options',
    ({ Given, When, Then, And }) => {
      Given('an AI has posted a pending decision with four options recommending "B"', () => {
        home.write(
          website,
          example('row-msg-decision-pending', {
            body: {
              task: taskId,
              question: 'Where should the path appear?',
              options: fourOptions,
              recommended: 'B',
              to: [user],
            },
          }),
        );
        flushSync();
      });
      When('the owner types a free-text answer of 1023 letters on the decision card', () => {
        fill(one<HTMLInputElement>('.msg-body .card input'), 'x'.repeat(1023));
        flushSync();
      });
      Then(
        'the decision card warns that the answer is too long and disables its options and send button',
        () => {
          const card = one('.msg-body .card');
          expect(texts('.msg-body .card [role=status]')).toEqual([
            'Too long: shorten your answer to fit 1 KB.',
          ]);
          expect(buttonNamed(card, 'A · Top banner').disabled).toBe(true);
          expect(buttonNamed(card, 'Send answer').disabled).toBe(true);
          // Exact 1024-byte JSON boundary (1022 ASCII letters + 2 quotes = 1024 bytes) is enabled.
          fill(one<HTMLInputElement>('.msg-body .card input'), 'x'.repeat(1022));
          flushSync();
          expect(buttonNamed(card, 'Send answer').disabled).toBe(false);
        },
      );
      When(
        'the owner types "Put a subtle dot in the footer instead." and submits the free-text answer',
        async () => {
          const input = one<HTMLInputElement>('.msg-body .card input');
          fill(input, '  Put a subtle dot in the footer instead.  ');
          flushSync();
          // IME composition Enter does not submit.
          const composing = new KeyboardEvent('keydown', {
            key: 'Enter',
            bubbles: true,
            cancelable: true,
            isComposing: true,
          });
          input.dispatchEvent(composing);
          expect(composing.defaultPrevented).toBe(true);
          one('.msg-body .card form').dispatchEvent(
            new Event('submit', { bubbles: true, cancelable: true }),
          );
          flushSync();
          await settled(1);
        },
      );
      Then(
        'the home receives a signed "choose" act with text "Put a subtle dot in the footer instead." and no arg',
        () => {
          expect(acts()[0]).toEqual({
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: 'hq411Ypqo7V0LflO-dcWIg',
            action: 'choose',
            text: 'Put a subtle dot in the footer instead.',
          });
          expect('arg' in acts()[0]).toBe(false);
        },
      );
      And(
        'the decision card shows "Alex decided" and "Put a subtle dot in the footer instead." with no option marked "Chosen"',
        () => {
          expect(one('.msg-body .card .card-head .badge').textContent).toContain('Alex decided ·');
          expect(all('.msg-body .card .opt.chosen')).toEqual([]);
          expect(texts('.msg-body .card .answer')).toEqual([
            'Put a subtle dot in the footer instead.',
          ]);
        },
      );
      Given('an AI has posted a pending free-text decision with no options', () => {
        home.write(
          website,
          example('row-msg-decision-pending', {
            id: 'freeTextOnlyDecision0A',
            thread: null,
            main: false,
            body: {
              question: 'How many days should local logs be retained?',
              options: [],
              to: [user],
            },
          }),
        );
        flushSync();
      });
      When(
        'the owner types "Keep logs for 30 days." and submits the free-text answer',
        async () => {
          const second = all('.msg-body .card')[1];
          expect(second.querySelector('.btn-dawn')!.textContent!.trim()).toBe('Send answer');
          fill(second.querySelector<HTMLInputElement>('input')!, 'Keep logs for 30 days.');
          flushSync();
          second
            .querySelector('form')!
            .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
          flushSync();
          await settled(2);
        },
      );
      Then(
        'the home receives a signed "choose" act with text "Keep logs for 30 days." and no arg',
        () => {
          expect(acts()[1]).toEqual({
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: 'freeTextOnlyDecision0A',
            action: 'choose',
            text: 'Keep logs for 30 days.',
          });
          expect('arg' in acts()[1]).toBe(false);
        },
      );
    },
  );

  Scenario(
    'Cards waiting on another person, expired decisions, offline state and refused actions stay clear',
    ({ Given, And, Then, When }) => {
      Given('"Mina" is a non-admin member of "Website"', minaJoins);
      And(
        'an AI has posted a pending decision addressed only to "Mina", and an expired decision',
        () => {
          home.write(
            website,
            example('row-msg-decision-pending', {
              id: 'minaDecisionCard00000A',
              body: {
                question: 'Which branch name?',
                options: [{ id: 'A', label: 'feat/x', effect: 'Short.' }],
                to: ['mina-user-id'],
              },
            }),
          );
          home.write(
            website,
            example('row-msg-decision-expired', { id: 'expiredDecisionCard00A' }),
          );
          flushSync();
        },
      );
      And(
        'the home also holds the golden confirmed brief, revise brief and decided decision',
        () => {
          home.write(website, example('row-msg-brief-confirmed', { id: 'goldenBriefConfirmed0A' }));
          home.write(website, example('row-msg-brief-revise', { id: 'goldenBriefRevise0000A' }));
          home.write(
            website,
            example('row-msg-decision-decided', { id: 'goldenDecisionDecidedA' }),
          );
          home.write(
            website,
            example('row-msg-brief-pending', {
              id: 'minaBriefPending00000A',
              body: {
                ...(example('row-msg-brief-pending').body as Record<string, unknown>),
                requester: 'mina-member-id',
              },
            }),
          );
          flushSync();
        },
      );
      Then(
        'the decision for "Mina" says "Waiting on Mina" and does not count as waiting on the owner',
        () => {
          const [minaCard] = all('.msg-body .card');
          expect(minaCard.classList.contains('need')).toBe(false);
          expect(minaCard.querySelector('.card-head .badge')!.textContent!.trim()).toBe(
            'Waiting on Mina',
          );
          expect(document.querySelector('nav.needbar')).toBeNull();
        },
      );
      And('the expired decision shows "Expired"', () => {
        const expired = all('.msg-body .card')[1];
        expect(expired.querySelector('.card-head .badge')!.textContent).toContain('Expired ·');
        expect(expired.querySelectorAll('.opt.static')).toHaveLength(1);
      });
      And(
        'the golden confirmed brief, revise brief and decided decision show their acted states',
        () => {
          const [, , confirmedBrief, reviseBrief, decidedDecision, minaBrief] =
            all('.msg-body .card');
          expect(confirmedBrief.querySelector('.card-head .badge')!.textContent).toContain(
            'Alex confirmed ·',
          );
          const reviseBadge = reviseBrief.querySelector('.card-head .badge')!;
          expect(reviseBadge.textContent).toContain('Alex asked for changes ·');
          expect(reviseBadge.getAttribute('data-tone')).toBeNull();
          expect(reviseBrief.querySelector('.revise-note')!.textContent).toBe(
            'Include the relay path.',
          );
          expect(decidedDecision.querySelector('.opt.chosen b')!.textContent).toBe('A · Header');
          expect(decidedDecision.querySelector('.answer')!.textContent).toBe('Header works.');
          expect(minaBrief.classList.contains('need')).toBe(true);
          const minaBriefBadge = minaBrief.querySelector('.card-head .badge')!;
          expect(minaBriefBadge.textContent!.trim()).toBe('Waiting on Mina');
          expect(minaBriefBadge.getAttribute('data-tone')).toBeNull();
        },
      );
      Given(
        'the secretary has posted a pending brief for the owner, and the home refuses acts with "conflict"',
        () => {
          home.refuse = 'conflict';
          home.write(website, example('row-msg-brief-pending'));
          flushSync();
        },
      );
      When('the owner presses "Confirm & start" on the brief card', async () => {
        const brief = all('.msg-body .card')[6];
        buttonNamed(brief, 'Confirm & start').click();
        flushSync();
        await settled(1);
      });
      Then('the brief card reports the refusal "conflict"', () => {
        const brief = all('.msg-body .card')[6];
        expect(brief.querySelector('[role=alert]')!.textContent).toContain('conflict');
      });
      When('the connection to the home is lost', () => {
        home.stop();
        reader.drop();
        flushSync();
      });
      Then('the pending brief disables its action buttons while offline', () => {
        const brief = all('.msg-body .card')[6];
        expect(buttonNamed(brief, 'Confirm & start').disabled).toBe(true);
        expect(buttonNamed(brief, 'Change it').disabled).toBe(true);
      });
    },
  );

  Scenario(
    'An admin may answer a decision that waits on another person, a plain member may not',
    ({ Given, And, When, Then }) => {
      const readerIs = (role: 'admin' | 'member') => () => {
        home.write(website, example('row-member-human', { name: 'Alex', role }));
        flushSync();
      };
      Given('"Mina" is a non-admin member of "Website"', minaJoins);
      And(
        'an AI has posted a pending decision addressed only to "Mina", with the options "feat/x" and "fix/x"',
        () => {
          home.write(
            website,
            example('row-msg-decision-pending', {
              id: 'minaDecisionCard00000A',
              body: {
                question: 'Which branch name?',
                options: [
                  { id: 'A', label: 'feat/x', effect: 'Short.' },
                  { id: 'B', label: 'fix/x', effect: 'Shorter.' },
                ],
                to: ['mina-user-id'],
              },
            }),
          );
        },
      );
      When('the reader is a plain member of "Website"', readerIs('member'));
      Then('the decision for "Mina" disables its options and hides the answer form', () => {
        const opts = all<HTMLButtonElement>('.msg-body .card button.opt');
        expect(opts.map((opt) => opt.disabled)).toEqual([true, true]);
        expect(document.querySelector('.msg-body .card form')).toBeNull();
      });
      When('the reader is an admin of "Website"', readerIs('admin'));
      Then(
        'the decision for "Mina" says "This is up to Mina. As an admin, you can decide too."',
        () => {
          expect(texts('.msg-body .card .hint')).toEqual([
            'This is up to Mina. As an admin, you can decide too.',
          ]);
          expect(texts('.msg-body .card .card-head .badge')).toEqual(['Waiting on Mina']);
        },
      );
      When('the reader picks option "A" on the decision for "Mina"', async () => {
        buttonNamed(one('.msg-body .card'), 'A · feat/x').click();
        flushSync();
        await settled(1);
      });
      Then(
        'the home receives a signed "choose" act with arg "A" on the decision for "Mina"',
        () => {
          expect(acts()).toEqual([
            expect.objectContaining({ msg: 'minaDecisionCard00000A', action: 'choose', arg: 'A' }),
          ]);
        },
      );
    },
  );

  Scenario(
    'A decision the secretary has first reminds no one, and the person may still answer it (rc.16)',
    ({ Given, Then, And, When }) => {
      const askedCard = (id: string) =>
        example('row-msg-decision-asked', {
          id,
          body: {
            task: taskId,
            question: 'Which browsers count?',
            options: [
              { id: 'A', label: 'Modern only', effect: 'Faster.' },
              { id: 'B', label: 'Old Safari too', effect: 'Ten more minutes.' },
            ],
            recommended: 'B',
            to: [user],
          },
        });
      Given('an AI has posted a decision for the owner that the secretary has first', () => {
        home.write(website, askedCard('askedDecisionCard0000A'));
        flushSync();
      });
      Then(
        'the decision card says "With the secretary" in a neutral pill and that the owner is not reminded yet',
        () => {
          expect(texts('.msg-body .card .card-head .badge')).toEqual(['With the secretary']);
          expect(one('.msg-body .card .card-head .badge').dataset.tone).toBeUndefined();
          expect(read(one('.msg-body .card .first'))).toContain(
            'You are reminded only then, or after 5 minutes; you can also decide now.',
          );
          expect(
            all<HTMLButtonElement>('.msg-body .card button.opt').map((b) => b.disabled),
          ).toEqual([false, false]);
        },
      );
      And('the chat shows no waiting strip and the card is not marked as waiting', () => {
        expect(document.querySelector('nav.needbar')).toBeNull();
        expect(document.querySelector('.msg-body .card.need')).toBeNull();
      });
      When('the owner picks option "B" on the card the secretary has first', async () => {
        buttonNamed(one('.msg-body .card'), 'B · Old Safari too').click();
        flushSync();
        await settled(1);
      });
      Then('the home receives a signed "choose" act with arg "B" on that card', () => {
        expect(acts()[0]).toMatchObject({
          t: 'act',
          msg: 'askedDecisionCard0000A',
          action: 'choose',
          arg: 'B',
        });
      });
      And('that decision card shows "Alex decided" and marks option "B" as "Chosen"', () => {
        expect(one('.msg-body .card .card-head .badge').textContent).toContain('Alex decided ·');
        expect(texts('.msg-body .card .opt.chosen b')).toEqual(['B · Old Safari too']);
        expect(document.querySelector('.msg-body .card .first')).toBeNull();
      });
      Given('an AI has posted a second decision for the owner that the secretary has first', () => {
        home.write(website, askedCard('askedDecisionCard0000B'));
        flushSync();
        expect(document.querySelector('nav.needbar')).toBeNull();
      });
      When(
        'the secretary refers it to the owner with the opinion "You know the users."',
        async () => {
          const held = home.groups.get(website)!.rows.get('msg askedDecisionCard0000B')!;
          home.write(website, {
            ...held,
            body: { ...(held.body as object), opinion: 'You know the users.' },
            state: { status: 'pending' },
          } as p.Row & Record<string, unknown>);
          await new Promise((applied) => setTimeout(applied, 5));
          flushSync();
        },
      );
      Then(
        `the waiting strip reads "Waiting on you · 1" and the card says "Needs you" under the secretary's opinion`,
        () => {
          expect(texts('nav.needbar b')).toEqual(['Waiting on you · 1']);
          const card = one('.msg-body .card.need');
          expect(texts('.msg-body .card.need .card-head .badge')).toEqual(['Needs you']);
          expect(read(card.querySelector('.opinion p')!)).toBe(
            "The secretary's opinion You know the users.",
          );
          expect(card.querySelector('.first')).toBeNull();
        },
      );
    },
  );

  Scenario('Summary cards show the done task and formatted duration', ({ Given, And, Then }) => {
    Given(
      'the secretary has posted the golden summary for "T-12" with text "All criteria passed."',
      () => {
        home.write(website, example('row-msg-summary', { text: 'All criteria passed.' }));
      },
    );
    And(
      'the secretary has posted summaries of 45 minutes and of 2 hours for a task the browser does not hold',
      () => {
        home.write(
          website,
          example('row-msg-summary', {
            id: 'localSummaryCard00000A',
            body: { task: 'missing-task', minutes: 45 },
          }),
        );
        home.write(
          website,
          example('row-msg-summary', {
            id: 'exactHourSummaryCard0A',
            body: { task: 'missing-task', minutes: 120 },
          }),
        );
        flushSync();
      },
    );
    Then('the first summary card shows "Done", "T-12", "Show connection path" and "1h 12m"', () => {
      expect(texts('.msg-body .text')).toContain('All criteria passed.');
      const first = all('.msg-body .card')[0];
      expect(first.querySelector('.kind')!.textContent).toBe('Done');
      expect(first.querySelector('.card-head .mono')!.textContent).toBe('T-12');
      expect(first.querySelector('.card-head .badge')!.getAttribute('data-tone')).toBe('ok');
      expect(first.querySelector('h3')!.textContent).toBe('Show connection path');
      expect(
        [...first.querySelectorAll('.stats li')].map((li) =>
          li.textContent!.replace(/\s+/g, ' ').trim(),
        ),
      ).toEqual(['1h 12mTime spent']);
    });
    And('the second summary card shows "45m" without a title, and the third "2h"', () => {
      const second = all('.msg-body .card')[1];
      expect(second.querySelector('h3')).toBeNull();
      expect(
        [...second.querySelectorAll('.stats li')].map((li) =>
          li.textContent!.replace(/\s+/g, ' ').trim(),
        ),
      ).toEqual(['45mTime spent']);
      const third = all('.msg-body .card')[2];
      expect(third.querySelectorAll('.stats li b')[0].textContent).toBe('2h');
    });
  });

  Scenario(
    'The requester ticks attendees and starts the meeting; another member only reads the card (A12.66)',
    ({ Given, And, Then, When }) => {
      const card = () => one(`#m-${meetingCardId} .card`);
      const meetingBody = () => ({
        req: req3Id,
        title: 'Show the connection path',
        topic: 'Where the path is read',
        attendees: [atlasId, birchId],
        requester: '4xq2Q8RPeg7IJLWdEZTWDQ',
      });

      Given(
        'a group "Website" open in a browser of Alex in English, with the secretary and working AIs "Atlas", "Birch" and "Cedar"',
        async () => {
          await closePage();
          const rawHome = new TestHome();
          rawHome.reply = (payload) =>
            payload.t === 'act'
              ? { ok: true }
              : { err: { code: 'bad_request', msg: 'unexpected' } };
          home = rawHome as unknown as ActHome;
          home.add(website, 'Website', { secretary });
          home.write(
            website,
            example('row-member-human', {
              id: bobMemberId,
              user: bobUserId,
              name: 'Bob',
              role: 'member',
            }),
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
            example('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
          );
          home.write(
            website,
            example('row-member-ai', { id: birchId, name: 'Birch', cli: 'claude' }),
          );
          home.write(
            website,
            example('row-member-ai', { id: cedarId, name: 'Cedar', cli: 'codex' }),
          );
          reader = browser(home);
          homes.push(reader.store);
          const target = home.synced + home.groups.size;
          await reader.connect();
          await vi.waitFor(() => expect(home.synced).toBe(target));
          await new Promise((applied) => setTimeout(applied));
          openPage(`#/groups/${website}`);
        },
      );
      And(
        'a pending meeting card for REQ-3 "Show the connection path" with topic "Where the path is read" that proposes "Atlas" and "Birch"',
        () => {
          home.write(
            website,
            example('row-req', {
              id: req3Id,
              num: 3,
              title: 'Show the connection path',
              stage: 'offered',
              cards: [meetingCardId],
              meeting: null,
            }),
          );
          home.write(
            website,
            example('row-msg-meeting-pending', {
              id: meetingCardId,
              by: secretary,
              body: meetingBody(),
            }),
          );
          flushSync();
        },
      );
      Then(
        'the card reads "Design meeting", "REQ-3", "Waiting for you", the topic and "at most 3"',
        () => {
          const el = card();
          expect(el.classList.contains('need')).toBe(true);
          expect(el.querySelector('.card-head .kind')!.textContent).toBe('Design meeting');
          expect(el.querySelector('.card-head .mono')!.textContent).toBe('REQ-3');
          expect(el.querySelector('.card-head .badge')!.textContent!.trim()).toBe(
            'Waiting for you',
          );
          expect(el.querySelector('h3')!.textContent).toBe('Show the connection path');
          expect(el.textContent).toContain('Where the path is read');
          expect(el.textContent).toContain('at most 3');
        },
      );
      And(
        'the attendees are "Secretary" marked "host" and not a button, "Atlas" and "Birch" pressed, "Cedar" not pressed',
        () => {
          const el = card();
          const host = el.querySelector('.attendee.host')!;
          expect(host.tagName).not.toBe('BUTTON');
          expect(read(host)).toContain('Secretary');
          expect(read(host)).toContain('host');
          const pick = (name: string) =>
            [...el.querySelectorAll<HTMLButtonElement>('button.attendee.pick')].find((b) =>
              read(b).includes(name),
            )!;
          expect(pick('Atlas').getAttribute('aria-pressed')).toBe('true');
          expect(pick('Birch').getAttribute('aria-pressed')).toBe('true');
          expect(pick('Cedar').getAttribute('aria-pressed')).toBe('false');
        },
      );
      When('Alex presses "Cedar" and "Birch"', () => {
        buttonNamed(card(), 'Cedar').click();
        flushSync();
        buttonNamed(card(), 'Birch').click();
        flushSync();
      });
      And('Alex presses "Start the meeting"', async () => {
        buttonNamed(card(), 'Start the meeting').click();
        flushSync();
        await settled(1);
      });
      Then(
        'the home receives a signed "act" "start" on the card with arg naming "Atlas" and "Cedar"',
        () => {
          expect(acts()[0]).toEqual({
            t: 'act',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            msg: meetingCardId,
            action: 'start',
            arg: `${atlasId},${cedarId}`,
          });
        },
      );
      When(
        'the home writes the card started with those attendees and REQ-3 in round 2 with "Cedar" speaking',
        () => {
          home.write(
            website,
            example('row-req-meeting', {
              id: req3Id,
              num: 3,
              title: 'Show the connection path',
              stage: 'meeting',
              cards: [meetingCardId],
              meeting: {
                card: meetingCardId,
                attendees: [atlasId, cedarId],
                round: 2,
                at: cedarId,
                ready: [],
                since: 1763700300000,
              },
            }),
          );
          home.write(
            website,
            example('row-msg-meeting-started', {
              id: meetingCardId,
              by: secretary,
              body: meetingBody(),
              state: {
                ...(example('row-msg-meeting-started').state as Record<string, unknown>),
                attendees: [atlasId, cedarId],
              },
            }),
          );
          flushSync();
        },
      );
      Then(
        'the card reads "Round 2 of 3" and "Speaking: Cedar" and offers "End the meeting" and the link "Open board"',
        () => {
          const el = card();
          expect(el.querySelector('.card-head .badge')!.textContent!.trim()).toBe('Round 2 of 3');
          expect(read(el.querySelector('.st[data-st="working"]')!)).toBe('Speaking: Cedar');
          expect(buttonNamed(el, 'End the meeting')).toBeDefined();
          const link = el.querySelector<HTMLAnchorElement>('a')!;
          expect(read(link)).toBe('Open board');
          expect(link.getAttribute('href')).toBe(`#/groups/${website}/board/3`);
        },
      );
      When(
        'the same card is open in a browser of Bob, who is neither requester nor admin',
        async () => {
          await closePage();
          reader = browser(home, bobUserId);
          homes.push(reader.store);
          const target = home.synced + home.groups.size;
          await reader.connect();
          await vi.waitFor(() => expect(home.synced).toBe(target));
          await new Promise((applied) => setTimeout(applied));
          openPage(`#/groups/${website}`);
          const startedBob = card();
          expect(read(startedBob.querySelector<HTMLAnchorElement>('a')!)).toBe('Open board');
          expect(buttonNamed(startedBob, 'End the meeting')).toBeUndefined();
          expect(startedBob.querySelectorAll('button')).toHaveLength(0);

          home.write(
            website,
            example('row-req', {
              id: req3Id,
              num: 3,
              title: 'Show the connection path',
              stage: 'offered',
              cards: [meetingCardId],
              meeting: null,
            }),
          );
          home.write(
            website,
            example('row-msg-meeting-pending', {
              id: meetingCardId,
              by: secretary,
              body: meetingBody(),
            }),
          );
          flushSync();
        },
      );
      Then('it reads "Waiting for Alex" and has no button', () => {
        const el = card();
        expect(el.querySelector('.card-head .badge')!.textContent!.trim()).toBe('Waiting for Alex');
        expect(el.querySelectorAll('button')).toHaveLength(0);
      });
      When('the home writes the card ended with end "ready" and rounds 2', () => {
        home.write(
          website,
          example('row-req', {
            id: req3Id,
            num: 3,
            title: 'Show the connection path',
            stage: 'planning',
            cards: [meetingCardId],
            meeting: null,
          }),
        );
        home.write(
          website,
          example('row-msg-meeting-ended', {
            id: meetingCardId,
            by: secretary,
            body: meetingBody(),
            state: {
              ...(example('row-msg-meeting-ended').state as Record<string, unknown>),
              attendees: [atlasId, cedarId],
              end: 'ready',
              rounds: 2,
            },
          }),
        );
        flushSync();
      });
      Then('the card reads "2 rounds · the plan follows" and has no button', () => {
        const el = card();
        expect(el.querySelector('.card-head .badge')!.textContent!.trim()).toBe(
          '2 rounds · the plan follows',
        );
        expect(el.querySelectorAll('button')).toHaveLength(0);
      });
      And('a skipped card reads "Not held"', () => {
        home.write(
          website,
          example('row-msg-meeting-skipped', {
            id: 'skippedMeetingCard000A',
            by: secretary,
            body: meetingBody(),
          }),
        );
        flushSync();
        const skipped = one('#m-skippedMeetingCard000A .card');
        expect(skipped.querySelector('.card-head .badge')!.textContent!.trim()).toBe('Not held');
        expect(skipped.querySelectorAll('button')).toHaveLength(0);
      });
    },
  );

  Scenario(
    'A brief of a requirement shows its agreements and its order (A12.67)',
    ({ Given, Then, And }) => {
      Given(
        'a pending brief for REQ-3 with the agreement "Path events use fields path, rtt_ms." that binds "Atlas" and a task after T-12',
        () => {
          home.write(
            website,
            example('row-member-ai', { id: atlasId, name: 'Atlas', cli: 'codex' }),
          );
          home.write(website, example('row-req', { id: req3Id, num: 3 }));
          home.write(website, example('row-msg-brief-req', { id: 'reqBriefCard000000000A' }));
          home.write(website, example('row-msg-brief-pending', { id: 'plainBriefCard0000000A' }));
          flushSync();
        },
      );
      Then('the brief card\'s head reads "REQ-3"', () => {
        expect(one('#m-reqBriefCard000000000A .card .card-head .mono').textContent).toBe('REQ-3');
      });
      And('its part "Agreements" lists that text with the picture of "Atlas"', () => {
        const el = one('#m-reqBriefCard000000000A .card');
        expect(texts('#m-reqBriefCard000000000A .card dt')).toContain('Agreements');
        const agreements = el.querySelector('.agreements')!;
        expect(read(agreements)).toContain('Path events use fields path, rtt_ms, since, limited.');
        expect(agreements.querySelector('.av')).not.toBeNull();
        expect(agreements.textContent).toContain('Atlas');
      });
      And('the task after T-12 reads "after T-12"', () => {
        const items = texts('#m-reqBriefCard000000000A .card .split li');
        expect(items[0]).toContain('after T-12');
      });
      And('a brief without a requirement shows neither', () => {
        const plain = one('#m-plainBriefCard0000000A .card');
        expect(plain.querySelectorAll('.card-head .mono')).toHaveLength(0);
        expect(plain.querySelectorAll('.agreements')).toHaveLength(0);
        expect(plain.querySelector('.split')?.textContent).not.toContain('after T-');
      });
    },
  );

  Scenario(
    'The summary of a requirement, the cost reminder and the shared repository (A12.68)',
    ({ Given, Then, When, And }) => {
      const groupSets = () =>
        home.asked
          .filter((req) => req.t === 'cmd')
          .map((req) => JSON.parse((req.env as p.Envelope).p) as Record<string, unknown>)
          .filter((payload) => payload.t === 'group' && payload.op === 'set');

      Given('a summary message of REQ-3 with tasks 4, wakes 57 and minutes 212', () => {
        home.write(
          website,
          example('row-msg-summary-req', {
            id: 'reqSummaryCard0000000A',
            body: {
              req: req3Id,
              num: 3,
              title: 'Show the connection path; warn when relayed',
              tasks: 4,
              wakes: 57,
              minutes: 212,
            },
          }),
        );
        flushSync();
      });
      Then('its card reads "REQ-3 done" with the figures "4", "57" and "3 h 32 min"', () => {
        const el = one('#m-reqSummaryCard0000000A .card');
        expect(read(el.querySelector('.card-head .badge')!)).toBe('REQ-3 done');
        expect(texts('#m-reqSummaryCard0000000A .card .stats li b')).toEqual([
          '4',
          '57',
          '3 h 32 min',
        ]);
      });
      Given('a system row "req_over" for REQ-3 with n 200 and cap 200 that mentions Alex', () => {
        home.write(website, example('row-req', { id: req3Id, num: 3 }));
        home.write(website, example('row-msg-system-req_over', { id: 'reqOverSysRow0000000A' }));
        flushSync();
      });
      Then(
        'it shows "@Alex" and reads "REQ-3 has used 200 of 200 wake-ups" with a link to the board section of REQ-3',
        () => {
          const rowEl = one('#m-reqOverSysRow0000000A .sys-row');
          expect(texts('#m-reqOverSysRow0000000A .sys-row .at')).toEqual(['@Alex']);
          expect(read(rowEl)).toContain('REQ-3 has used 200 of 200 wake-ups');
          expect(rowEl.querySelector('a')!.getAttribute('href')).toBe(
            `#/groups/${website}/board/3`,
          );
        },
      );
      When("Alex, an admin, opens the group's details", () => {
        home.reply = (payload) => {
          if (payload.t === 'group' && payload.op === 'set') {
            const info = home.groups.get(website)!.rows.get(`group ${website}`) as p.GroupRow;
            home.write(website, { ...info, repo: payload.repo as string });
            return { ok: true };
          }
          return { err: { code: 'bad_request', msg: 'unexpected' } };
        };
      });
      Then('"Shared repository" reads "Not set" with "Change"', () => {
        const dts = texts('.group-details dl dt');
        const idx = dts.indexOf('Shared repository');
        expect(idx).toBeGreaterThanOrEqual(0);
        const dd = all('.group-details dl dd')[idx];
        expect(read(dd)).toBe('Not set Change');
      });
      When('Alex saves "git@example.com:team/site.git"', async () => {
        one<HTMLButtonElement>('button[aria-label="Change shared repository"]').click();
        flushSync();
        fill(
          one<HTMLInputElement>('input[aria-label="Shared repository"]'),
          'git@example.com:team/site.git',
        );
        flushSync();
        one<HTMLFormElement>('.group-details .edit-field').requestSubmit();
        await vi.waitFor(() => expect(groupSets()).toHaveLength(1));
        flushSync();
      });
      Then(
        'the home receives a signed "group set" with repo "git@example.com:team/site.git"',
        () => {
          expect(groupSets()[0]).toEqual({
            t: 'group',
            n: expect.stringMatching(/^[A-Za-z0-9_-]{22}$/),
            ts: expect.any(Number),
            g: website,
            op: 'set',
            repo: 'git@example.com:team/site.git',
          });
        },
      );
      And('a member who is no admin sees the line without "Change"', () => {
        home.write(
          website,
          example('row-member-human', {
            id: '4xq2Q8RPeg7IJLWdEZTWDQ',
            g: website,
            user,
            name: 'Alex',
            role: 'member',
          }),
        );
        flushSync();
        const dts = texts('.group-details dl dt');
        const dd = all('.group-details dl dd')[dts.indexOf('Shared repository')];
        expect(read(dd)).toBe('git@example.com:team/site.git');
        expect(document.querySelector('button[aria-label="Change shared repository"]')).toBeNull();
      });
      And('the notification settings list "Design meeting" among the kinds', () => {
        go('#/settings');
        expect(texts('[aria-labelledby="s-noti"] .check')).toContain('Design meeting');
      });
    },
  );

  Scenario(
    'Brief summary line, split toggle buttons, and direct-started meeting card',
    ({ Given, Then, When }) => {
      const multiId = 'briefMulti00000000000A';
      const singleId = 'briefSingle0000000000A';

      Given(
        'the secretary has posted a pending brief with 3 tasks for "Codex" and "Claude Code"',
        () => {
          const base = example('row-msg-brief-pending');
          home.write(
            website,
            example('row-msg-brief-pending', {
              id: multiId,
              body: {
                ...(base.body as Record<string, unknown>),
                reason: 'Split across backend events and web view.',
                tasks: [
                  { title: 'Report path changes', assignee: codex, depends: [] },
                  { title: 'Add relay notice', assignee: codex, depends: [0] },
                  { title: 'Show the path', assignee: claude, depends: [0] },
                ],
              },
            }),
          );
          flushSync();
        },
      );
      Then(
        'the brief card shows "Split into 3 tasks, 2 AIs work on it", its reason, and keeps details folded',
        () => {
          const card = one(`#m-${multiId} .card`);
          expect(texts(`#m-${multiId} .card > p`)).toEqual([
            'Split into 3 tasks, 2 AIs work on it',
            'Split across backend events and web view.',
          ]);
          expect(card.querySelector<HTMLDetailsElement>('details.fold')!.open).toBe(false);
        },
      );
      When('the owner presses "Don\'t split" on the brief card', async () => {
        buttonNamed(one(`#m-${multiId} .card`), "Don't split").click();
        flushSync();
        await settled(1);
      });
      Then(
        'the home receives a signed "revise" act with text "Don\'t split; make it one task."',
        () => {
          expect(acts()[0]).toMatchObject({
            t: 'act',
            msg: multiId,
            action: 'revise',
            text: "Don't split; make it one task.",
          });
        },
      );
      When('the secretary replaces it with a single-task pending brief for "Codex"', () => {
        const base = example('row-msg-brief-pending');
        home.write(
          website,
          example('row-msg-brief-superseded', {
            id: multiId,
            body: {
              ...(base.body as Record<string, unknown>),
              reason: 'Split across backend events and web view.',
              tasks: [
                { title: 'Report path changes', assignee: codex, depends: [] },
                { title: 'Add relay notice', assignee: codex, depends: [0] },
                { title: 'Show the path', assignee: claude, depends: [0] },
              ],
            },
          }),
        );
        home.write(
          website,
          example('row-msg-brief-pending', {
            id: singleId,
            body: {
              ...(base.body as Record<string, unknown>),
              reason: 'Small enough for one AI.',
              replaces: multiId,
              tasks: [{ title: 'Emit path event', assignee: codex, depends: [] }],
            },
          }),
        );
        flushSync();
      });
      Then(
        'the first brief card is "Superseded" with no action buttons and the replacement shows "Not split: goes straight to Codex"',
        () => {
          const first = one(`#m-${multiId} .card`);
          expect(texts(`#m-${multiId} .card .card-head .badge`)).toEqual(['Superseded']);
          expect(first.querySelectorAll('footer.card-foot button')).toHaveLength(0);
          expect(texts(`#m-${singleId} .card > p`)[0]).toBe('Not split: goes straight to Codex');
        },
      );
      When('the owner presses "Split it" on the replacement brief card', async () => {
        buttonNamed(one(`#m-${singleId} .card`), 'Split it').click();
        flushSync();
        await settled(2);
      });
      Then(
        'the home receives a signed "revise" act with text "Split this into separate tasks."',
        () => {
          expect(acts()[1]).toMatchObject({
            t: 'act',
            msg: singleId,
            action: 'revise',
            text: 'Split this into separate tasks.',
          });
        },
      );
      Given('a direct-started meeting card for REQ-3 "Show the connection path"', () => {
        home.write(
          website,
          example('row-req-meeting', {
            id: req3Id,
            num: 3,
            title: 'Show the connection path',
            stage: 'meeting',
            cards: ['directMeet00000000000A'],
            meeting: {
              card: 'directMeet00000000000A',
              attendees: [atlasId, birchId],
              round: 1,
              at: atlasId,
              ready: [],
              since: 1763700300000,
            },
          }),
        );
        home.write(
          website,
          example('row-msg-meeting-started-self', {
            id: 'directMeet00000000000A',
            by: secretary,
            body: {
              req: req3Id,
              title: 'Show the connection path',
              topic: 'Where the path is read',
              attendees: [atlasId, birchId],
              requester: '4xq2Q8RPeg7IJLWdEZTWDQ',
              start: true,
            },
          }),
        );
        flushSync();
      });
      Then('the meeting card shows "Started directly by Secretary" and "End the meeting"', () => {
        const el = one('#m-directMeet00000000000A .card');
        expect(read(el.querySelector('.card-foot .hint')!)).toBe('Started directly by Secretary');
        expect(buttonNamed(el, 'End the meeting')).toBeDefined();
      });
    },
  );
});
