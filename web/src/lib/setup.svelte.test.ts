import { describe, expect, it } from 'vitest';
import { queueSetup, takeSetup } from './setup.svelte';

describe('queued external AI setup', () => {
  it('round-trips queued names and empties the queue when taken', () => {
    const names = ['Scout', 'Atlas'];
    queueSetup('g-roundtrip', names);
    names.push('Mutated');
    expect(takeSetup('g-roundtrip')).toEqual(['Scout', 'Atlas']);
    expect(takeSetup('g-roundtrip')).toEqual([]);
    expect(takeSetup('g-unknown')).toEqual([]);
  });

  it('stores nothing for an empty list', () => {
    queueSetup('g-empty', []);
    expect(takeSetup('g-empty')).toEqual([]);

    queueSetup('g-keep', ['Scout']);
    queueSetup('g-keep', []);
    expect(takeSetup('g-keep')).toEqual(['Scout']);
    expect(takeSetup('g-keep')).toEqual([]);
  });
});
