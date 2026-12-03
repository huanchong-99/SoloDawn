// The placeholders of the account texts are filled in one pass, by a function.
import { expect, it } from 'vitest';
import { prefs } from '../../lib/prefs.svelte';
import { fill, say } from './say';

it('fills each part where its name stands', () => {
  expect(fill('{device} · {browser}', { device: 'iPad', browser: 'Safari' })).toBe('iPad · Safari');
  expect(fill('{n} days', { n: 3 })).toBe('3 days');
});

it('puts a value in as it is, even one that holds a pattern or another name', () => {
  const parts = { device: 'x {browser} $& $` y', browser: 'Safari' };
  expect(fill('{device} · {browser}', parts)).toBe('x {browser} $& $` y · Safari');
});

it('leaves a name without a part as written', () => {
  expect(fill('{a} {b}', { a: 1 })).toBe('1 {b}');
  expect(fill('{toString}', {})).toBe('{toString}');
});

it('fills a text of the area in the language', () => {
  prefs.lang = 'en';
  expect(say('account.ask.lead', { device: 'x {browser} y', browser: 'Safari' })).toBe(
    'x {browser} y · Safari is logging in to your account.',
  );
});
