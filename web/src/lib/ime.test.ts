import { expect, it } from 'vitest';
import { imeKey } from './ime';

const enter = (init: KeyboardEventInit) =>
  imeKey(new KeyboardEvent('keydown', { key: 'Enter', ...init }));

it('gives a key to the input method while it composes, and on the key that ends it in Safari', () => {
  expect(enter({ isComposing: true })).toBe(true);
  expect(enter({ isComposing: false, keyCode: 229 })).toBe(true);
  expect(enter({ isComposing: false, keyCode: 13 })).toBe(false);
});
