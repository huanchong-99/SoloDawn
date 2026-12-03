// The list of the fix guide: every fix of the rc.16 preview once, in four groups and in the order
// the owner reads them, each with both languages and the number of the finding it answers; what
// has to change before an item shows; stepping around the ends; and each item finding its fix by
// the client's own classes, roles and words, or the step still missing.
import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  grouped,
  groups,
  items,
  numberOf,
  stepFrom,
  unmet,
  type Ctx,
  type Item,
} from './guide-items';

const item = (id: string) => items.find((each) => each.id === id)!;

/** A page from `html`, every element laid out at its place in the document unless it carries
 *  `data-none` (a collapsed part, which takes no room). */
function page(html: string) {
  document.body.innerHTML = html;
  [...document.body.querySelectorAll('*')].forEach((each, i) => {
    const [x, y, w, h] = each.hasAttribute('data-none') ? [0, 0, 0, 0] : [0, i * 10, 100, 10];
    each.getBoundingClientRect = () =>
      ({ x, y, width: w, height: h, left: x, top: y, right: x + w, bottom: y + h }) as DOMRect;
  });
  return document.body;
}

const found = (one: Item, root: ParentNode = document.body) =>
  one.target(root).map((each) => each.id || each.className);

afterEach(() => {
  document.body.replaceChildren();
  location.hash = '';
});

describe('the list of fixes', () => {
  it('has every fix once, grouped in the order the owner reads them', () => {
    expect(new Set(items.map((each) => each.id)).size).toBe(items.length);
    expect(grouped().map((each) => each.key)).toEqual(['chat', 'secretary', 'create', 'account']);
    expect(grouped().flatMap((each) => each.items)).toEqual(items);
    expect(grouped().map((each) => each.items.length)).toEqual([5, 8, 6, 16]);
    expect(numberOf(items[0])).toBe(1);
    expect(numberOf(items.at(-1)!)).toBe(items.length);
  });

  it('keeps the finding numbers of the owner’s test', () => {
    const byGroup = (key: string) =>
      items.filter((each) => each.group === key).map((each) => each.finding ?? '-');
    expect(byGroup('chat')).toEqual(['8', '13', '20', '18', '18']);
    expect(byGroup('secretary')).toEqual(['9', '10', '11', '10 · 11', '12', '12', '12', '10']);
    expect(byGroup('create')).toEqual(['4', '4', '17', '-', '18', '-']);
    expect(byGroup('account').filter((each) => each !== '-')).toEqual(['21', '21', '15', '7']);
    expect(groups.account.fresh).toBe(true);
  });

  it('says every fix in Chinese and in English', () => {
    for (const each of items)
      for (const text of [each.title, each.note, groups[each.group]]) {
        expect(text.zh, each.id).toMatch(/\p{Script=Han}/u);
        expect(text.en, each.id).toMatch(/^[A-Z"]/);
        expect(text.en, each.id).not.toMatch(/\p{Script=Han}/u);
      }
    for (const prep of items.flatMap((each) => each.preps ?? []))
      expect([prep.say.zh, prep.say.en, prep.act?.label.en ?? 'x'].every(Boolean)).toBe(true);
  });

  it('steps around the ends of the list', () => {
    expect(stepFrom(0, 1, 5)).toBe(1);
    expect(stepFrom(4, 1, 5)).toBe(0);
    expect(stepFrom(0, -1, 5)).toBe(4);
    expect(stepFrom(7, 0, 5)).toBe(2);
  });
});

describe('what has to change before an item shows', () => {
  const official = { mode: 'full', accounts: true, identity: 'signedin', in: true };

  it('asks for the whole demo world first', () => {
    expect(unmet({ account: 'in' }, { ...official, mode: 'fresh' })).toBe('full');
  });

  it('lets any browser that may open the pages in', () => {
    expect(unmet({ account: 'in' }, official)).toBeUndefined();
    expect(unmet({ account: 'in' }, { mode: 'full', accounts: false })).toBeUndefined();
    expect(unmet({ account: 'in' }, { ...official, identity: 'new', in: true })).toBeUndefined();
    expect(unmet({ account: 'in' }, { ...official, in: false })).toBe('signedin');
  });

  it('asks for the person’s own account where the item shows it', () => {
    expect(unmet({ account: 'signedin' }, official)).toBeUndefined();
    expect(unmet({ account: 'signedin' }, { ...official, identity: 'new' })).toBe('signedin');
    expect(unmet({ account: 'signedin' }, { mode: 'full', accounts: false })).toBe('accounts');
  });

  it('asks for a browser not yet in for the login screens', () => {
    const out = { ...official, identity: 'signedout', in: false };
    expect(unmet({ account: 'login' }, out)).toBeUndefined();
    expect(unmet({ account: 'login' }, { ...out, in: true })).toBe('signedout');
    expect(unmet({ account: 'login' }, official)).toBe('signedout');
  });

  it('asks for a server without accounts for the self-hosted look', () => {
    expect(unmet({ account: 'none' }, official)).toBe('noaccounts');
    expect(unmet({ account: 'none' }, { mode: 'full', accounts: false })).toBeUndefined();
    expect(unmet(undefined, official)).toBeUndefined();
  });

  it('needs the login screens only for the login items, and no accounts only at the end', () => {
    const needs = items.map((each) => each.need?.account);
    expect(needs.every(Boolean)).toBe(true);
    expect(items.filter((each) => each.need?.account === 'login').map((each) => each.id)).toEqual([
      'login',
      'trust',
      'waiting',
      'timeout',
      'denied',
      'confirmed',
      'recovery',
    ]);
    expect(needs.at(-1)).toBe('none');
    expect(needs.filter((each) => each === 'none')).toHaveLength(1);
  });
});

describe('finding each fix on the page', () => {
  it('finds the back arrow of the board and the step bar of the newest task row', () => {
    page(`<section class="chat"><header class="chat-head"><a class="icon-btn" id="back"></a>
      <a class="icon-btn" id="other"></a></header>
      <div class="task" id="t1"><div class="task-steps"></div></div>
      <div class="task" id="t2"><div class="task-steps"></div></div></section>`);
    expect(found(item('board-back'))).toEqual(['back']);
    expect(found(item('task-steps'))).toEqual(['t2']);
  });

  it('frames a pending meeting card before a settled one', () => {
    page(`<section class="card need" id="open"><button data-recommended></button></section>
      <section class="card settled" id="done"><button data-recommended></button></section>`);
    expect(found(item('meeting'))).toEqual(['open']);
    document.getElementById('open')!.remove();
    expect(found(item('meeting'))).toEqual(['done']);
  });

  it('points at the meeting choice while the brief has not come', () => {
    page(
      `<section class="card need" id="meeting"><button class="rec" id="skip" data-recommended></button></section>`,
    );
    const brief = item('brief-tasks');
    expect(found(brief)).toEqual([]);
    const prep = brief.preps!.find((each) => each.target(document.body).length)!;
    expect(prep.target(document.body).map((each) => each.id)).toEqual(['skip']);
    expect(prep.act?.label.zh).toBe('替我选「不开会」');
  });

  it('frames the first task of the newest brief, its notes row and its two controls', () => {
    page(`<section class="card need" id="brief">
      <div class="choice" id="c1"><div class="act"><button id="change"></button></div></div>
      <div class="choice" id="c2"></div>
      <dl><dt id="notes-label">Notes</dt><dd class="lookup" id="notes"></dd></dl>
      <button class="btn btn-dawn" id="confirm"></button></section>`);
    expect(found(item('brief-tasks'))).toEqual(['c1']);
    expect(found(item('brief-lookup'))).toEqual(['notes-label', 'notes']);
    expect(found(item('brief-confirm'))).toEqual(['change', 'confirm']);
    document.getElementById('brief')!.className = 'card settled';
    expect(found(item('brief-confirm'))).toEqual(['brief']);
  });

  it('tells the decision asked through the secretary from the one it settled', () => {
    page(`<section class="card need" id="asked"><p class="opinion"></p><div class="opts">
        <button class="opt rec" id="b"></button></div><button id="send">发送回答</button></section>
      <section class="card settled" id="settled"><p class="opinion"></p><p class="settled-note"></p></section>
      <section class="card report" id="report"></section>`);
    expect(found(item('decision-opinion'))).toEqual(['asked']);
    expect(found(item('decision-settled'))).toEqual(['settled']);
    expect(found(item('added-task'))).toEqual(['report']);
  });

  it('asks for the steps before the added task in the order they come', () => {
    page(
      `<section class="card need"><div class="opts"><button class="opt rec" id="pick"></button></div></section>`,
    );
    const preps = item('added-task').preps!;
    expect(preps.find((each) => each.target(document.body).length)).toBe(preps[0]);
    expect(preps[0].act?.label.en).toBe('Choose B and send for me');
  });

  it('frames the secretary’s thinking level with its label', () => {
    page(`<aside id="chat-side"><section class="group-details"><dl>
      <dt id="label">Level</dt><dd id="value">high<small class="hint effort-hint"></small></dd>
      </dl></section></aside>`);
    expect(found(item('secretary-effort'))).toEqual(['label', 'value']);
  });

  it('finds the parts of the create-group dialog, and the computer to add for a shared repository', () => {
    page(`<dialog open><button class="add" aria-label="再添加一个 Claude Code（MacBook Pro）" id="add"></button>
      <button class="add" aria-label="再添加一个 Codex（办公室台式机）" id="office"></button>
      <p class="hint turns" id="turns"></p></dialog>`);
    expect(found(item('create-add'))).toEqual(['add']);
    expect(found(item('create-turns'))).toEqual(['turns']);
    expect(found(item('create-repo'))).toEqual([]);
    const repo = item('create-repo').preps![0];
    expect(repo.target(document.body).map((each) => each.id)).toEqual(['office']);
    expect(item('create-add').keeps!(document.querySelector('dialog')!)).toBe(true);
  });

  it('frames "Open terminal" with its relay mark, and the task link, on the relayed AI’s card', () => {
    page(`<aside id="chat-side">
      <section class="card member" id="claude"><button class="status" disabled></button></section>
      <section class="card member" id="codex"><footer><button id="terminal"></button>
        <span class="relay-hint" id="mark"></span><a class="status" id="status"></a></footer></section>
      </aside>`);
    expect(found(item('relay-hint'))).toEqual(['terminal', 'mark']);
    expect(found(item('task-status'))).toEqual(['status']);
  });

  it('opens the card with the relay mark even when the task link shows first', async () => {
    page(`<aside id="chat-side">
      <section class="card member" id="claude"><a class="status"></a>
        <button class="toggle" aria-expanded="false" id="claude-toggle"></button></section>
      <section class="card member" id="codex"><a class="status"></a>
        <button class="toggle" aria-expanded="false" id="codex-toggle"></button></section></aside>`);
    const opened: string[] = [];
    for (const toggle of document.querySelectorAll('button.toggle'))
      toggle.addEventListener('click', () => opened.push(toggle.id));
    // The mark of the relayed AI comes a moment after the cards.
    setTimeout(() => {
      const mark = document.createElement('span');
      mark.className = 'relay-hint';
      mark.getBoundingClientRect = () => ({ width: 10, height: 10 }) as DOMRect;
      document.getElementById('codex')!.append(mark);
    }, 150);
    const ctx = {
      selfHosted: vi.fn(),
      route: async () => {},
      side: async () => {},
      wait: async (target: Item['target'], ms = 5000) => {
        const end = Date.now() + ms;
        for (;;) {
          const hits = target(document.body);
          if (hits.length || Date.now() >= end) return hits;
          await new Promise((resolve) => setTimeout(resolve, 20));
        }
      },
    } as unknown as Ctx;
    await item('relay-hint').go!(ctx);
    expect(ctx.selfHosted).toHaveBeenCalledWith(false);
    expect(opened).toEqual(['codex-toggle']);
  });

  it('finds the account parts by their classes', () => {
    page(`<a class="manage" href="#/settings" id="manage"></a>
      <section class="card set account-card" id="account"></section>
      <section class="card set devices" id="devices"></section>
      <section class="card account-received" id="received"></section>
      <aside id="chat-side"><ul><li id="mina"><small class="account-tag"></small></li><li id="leo"></li></ul></aside>
      <div class="account-login"><div class="providers" id="providers"></div><p class="hint" id="stores"></p></div>
      <p class="note ask-back" id="ask"></p>
      <ul class="trust"><li id="t1"></li><li id="t2"></li></ul>`);
    expect(found(item('manage-devices'))).toEqual(['manage']);
    expect(found(item('settings-account'))).toEqual(['account']);
    expect(found(item('settings-devices'))).toEqual(['devices']);
    expect(found(item('received'))).toEqual(['received']);
    expect(found(item('avatars'))).toEqual(['mina']);
    expect(found(item('login'))).toEqual(['providers']);
    expect(found(item('trust'))).toEqual(['stores']);
    expect(found(item('ask-back'))).toEqual(['ask']);
    expect(found(item('self-hosted'))).toEqual(['t2']);
  });

  it('frames the numbers of the login request, then the request itself once answered', () => {
    page(
      `<dialog open class="dlg ask" id="ask"><fieldset class="account-choices" id="numbers"></fieldset></dialog>`,
    );
    expect(found(item('login-request'))).toEqual(['numbers']);
    document.getElementById('numbers')!.remove();
    expect(found(item('login-request'))).toEqual(['ask']);
  });

  it('follows a new device from its number to the outcome', () => {
    page(
      `<section class="card account-waiting" id="waiting"><div class="code" id="code"></div></section>`,
    );
    expect(found(item('waiting'))).toEqual(['code']);
    for (const id of ['timeout', 'denied', 'confirmed']) {
      expect(found(item(id))).toEqual([]);
      expect(
        item(id)
          .preps![0].target(document.body)
          .map((each) => each.id),
      ).toEqual(['waiting']);
    }
    page(`<section class="card account-denied" id="denied"></section>`);
    expect(found(item('denied'))).toEqual(['denied']);
  });

  it('finds the task card the address asks for, and the line that says a browser is back', () => {
    page(`<div id="b-T2"><button class="row-btn"></button></div>
      <p class="rejoined" id="back"></p><a class="btn" id="go"></a>`);
    location.hash = '#/groups/g/board?task=T2';
    expect(found(item('task-link'))).toEqual(['b-T2']);
    expect(found(item('rejoined'))).toEqual(['back', 'go']);
  });

  it('opens the finished task of the board and frames its card', async () => {
    page(`<div id="b-T1"><button class="row-btn" aria-expanded="false"></button></div>
      <div id="b-T2"><button class="row-btn" aria-expanded="false"></button><div class="tray"></div></div>`);
    const row = document.querySelector<HTMLElement>('#b-T1 .row-btn')!;
    const opened = vi.fn(() => {
      row.setAttribute('aria-expanded', 'true');
      const tray = document.createElement('div');
      tray.className = 'tray';
      row.after(tray);
    });
    row.addEventListener('click', opened);
    const ctx = {
      siteTasks: () => [
        { id: 'T2', state: 'active' },
        { id: 'T1', state: 'done' },
      ],
      route: vi.fn(async () => {}),
      wait: async (target: Item['target']) => target(document.body),
    } as unknown as Ctx;
    const done = item('done-task');
    expect(found(done)).toEqual([]);
    await done.go!(ctx);
    expect(ctx.route).toHaveBeenCalledWith(expect.stringMatching(/^#\/groups\/.+\/board$/));
    expect(opened).toHaveBeenCalledOnce();
    expect(found(done)).toEqual(['b-T1']);
    // Open already: it is not closed again.
    await done.go!(ctx);
    expect(opened).toHaveBeenCalledOnce();
  });

  it('finds the invitation by account in its open dialog only', () => {
    page(`<div class="account-invite" id="closed"></div>
      <dialog open><div class="account-invite" id="invite"></div></dialog>`);
    const invite = item('invite-account');
    expect(found(invite)).toEqual(['invite']);
    expect(invite.keeps!(document.querySelector('dialog')!)).toBe(true);
  });

  it('frames the recovery card, and takes "None of my devices are at hand" on the way', async () => {
    page(`<div class="flow"><section class="card account-timeout">
      <button class="btn btn-ghost away" id="away"></button></section></div>`);
    const recovery = item('recovery');
    expect(found(recovery)).toEqual([]);
    const clicked: string[] = [];
    const ctx = {
      phase: () => 'timeout',
      click: async (target: Item['target']) => {
        clicked.push(...target(document.body).map((each) => each.id));
        return true;
      },
    } as unknown as Ctx;
    await recovery.go!(ctx);
    expect(clicked).toEqual(['away']);
    page(`<section class="card account-recovery" id="recovery"></section>`);
    expect(found(recovery)).toEqual(['recovery']);
  });

  it('skips what takes no room on the page', () => {
    page(`<span class="relay-hint" data-none></span><div class="needbar" data-none></div>`);
    expect(found(item('waiting-strip'))).toEqual([]);
  });
});
