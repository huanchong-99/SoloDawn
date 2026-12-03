import { describe, expect, it, vi } from 'vitest';
import type { Home } from '../../lib/groups.svelte';
import { computersOf, crossComputer, overLimit, shareRepo, split } from './create';

const a = { name: 'a' } as Home;
const b = { name: 'b' } as Home;

describe('the create dialog beside its form', () => {
  it("tells when more of a computer's own AIs are chosen than it runs at once, not counting external ones", () => {
    const chosen = [
      { home: a, external: false },
      { home: a, external: true },
      { home: a, external: false },
      { home: b, external: false },
    ];
    expect([
      overLimit(chosen, a, 1),
      overLimit(chosen, a, 2),
      overLimit(chosen, b, 1),
      overLimit(chosen, b, 0),
      overLimit(chosen, b, undefined),
    ]).toEqual([true, false, false, true, false]);
  });

  it('sees a group across computers from two computers on', () => {
    expect(crossComputer([])).toBe(false);
    expect(crossComputer([{ home: a }, { home: a }])).toBe(false);
    expect(crossComputer([{ home: a }, { home: b }])).toBe(true);
  });

  it('sets the shared repository with group set, and answers its refusal', async () => {
    const command = vi.fn(async () => ({ ok: true }) as { ok?: boolean; err?: { code: string } });
    const home = { command } as unknown as Home;
    expect(await shareRepo(home, 'g1', 'https://github.com/you/project')).toBe('');
    expect(command).toHaveBeenCalledWith({
      t: 'group',
      g: 'g1',
      op: 'set',
      repo: 'https://github.com/you/project',
    });
    command.mockResolvedValueOnce({ err: { code: 'forbidden' } });
    expect(await shareRepo(home, 'g1', 'x')).toBe('forbidden');
  });

  it('names each computer once, by its device, in the order its AIs were chosen', () => {
    const ws = { device: 'd1', hostName: 'MacBook Pro' };
    const twin = { device: 'd2', hostName: 'MacBook Pro' };
    expect(computersOf([ws, undefined, twin, ws])).toEqual([
      { device: 'd1', name: 'MacBook Pro' },
      { device: 'd2', name: 'MacBook Pro' },
    ]);
  });

  it('splits a text around its mark, and keeps a text without it whole', () => {
    expect(split('see {example}.', '{example}')).toEqual(['see ', '.']);
    expect(split('no mark', '{example}')).toEqual(['no mark', '']);
  });
});
