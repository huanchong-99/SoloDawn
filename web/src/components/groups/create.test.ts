import { describe, expect, it, vi } from 'vitest';
import type { Home } from '../../lib/groups.svelte';
import { crossComputer, full, shareRepo } from './create';

const a = { name: 'a' } as Home;
const b = { name: 'b' } as Home;

describe('the create dialog beside its form', () => {
  it("counts a computer's own AIs against its limit, not external ones", () => {
    const chosen = [
      { home: a, external: false },
      { home: a, external: true },
      { home: b, external: false },
    ];
    expect([full(chosen, a, 1), full(chosen, a, 2), full(chosen, b, 1)]).toEqual([
      true,
      false,
      true,
    ]);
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
});
