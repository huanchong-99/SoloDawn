// The account state is read reactively: a page that reads it follows every change, and stops
// following once it is gone.
import { flushSync } from 'svelte';
import { describe, expect, it, vi } from 'vitest';
import { Accounts, type AccountServer } from './account';

const server = {} as AccountServer;

describe('reading the account state', () => {
  it('follows whether accounts are on, the state and the known accounts', () => {
    const accounts = new Accounts();
    const seen: unknown[] = [];
    const stop = $effect.root(() => {
      $effect(() => {
        seen.push([accounts.on, accounts.known('u1')?.avatar]);
      });
    });
    flushSync();
    accounts.provide(
      server,
      {},
      { u1: { avatar: 'a.svg', login: { provider: 'github', handle: 'k' } } },
    );
    flushSync();
    expect(seen).toStrictEqual([
      [false, undefined],
      [true, 'a.svg'],
    ]);
    stop();
  });

  it('follows each getter on its own', () => {
    const accounts = new Accounts();
    const reads = { on: vi.fn(), known: vi.fn(), state: vi.fn(), providers: vi.fn() };
    const stop = $effect.root(() => {
      $effect(() => reads.on(accounts.on));
      $effect(() => reads.known(accounts.known('u1')));
      $effect(() => reads.state(accounts.state.phase));
      $effect(() => reads.providers(accounts.providers));
    });
    flushSync();
    accounts.provide({ ...server, providers: ['github'] }, { phase: 'in' });
    flushSync();
    expect(reads.providers.mock.calls).toStrictEqual([[['google', 'github']], [['github']]]);
    expect(reads.on.mock.calls).toStrictEqual([[false], [true]]);
    expect(reads.known).toHaveBeenCalledTimes(2);
    expect(reads.state.mock.calls).toStrictEqual([['login'], ['in']]);
    stop();
  });

  it('stops following once no page reads it', () => {
    const accounts = new Accounts();
    const read = vi.fn();
    const stop = $effect.root(() => {
      $effect(() => read(accounts.state.phase));
    });
    flushSync();
    stop();
    accounts.provide(server, { phase: 'in' });
    flushSync();
    expect(read.mock.calls).toStrictEqual([['login']]);
    expect(accounts.state.phase).toBe('in');
  });

  it('reruns an effect calling sync() once bind() enters phase in', async () => {
    const accounts = new Accounts();
    const sync = vi.fn();
    const bind = vi.fn(async () => []);
    const homes = [{ g: 'g1' }];
    accounts.provide({ ...server, bind, sync }, { phase: 'bind' });
    const stop = $effect.root(() => {
      $effect(() => accounts.sync(homes));
    });
    flushSync();
    expect(sync).not.toHaveBeenCalled();
    await accounts.bind(false);
    flushSync();
    expect(sync).toHaveBeenCalledExactlyOnceWith(homes);
    stop();
  });
});
