// A text of the area `account` with its `{name}` parts filled in.
import { t, type Key } from '../../lib/prefs.svelte';

/** Fills every `{name}` of `text` in one pass, by a function: a value is put in as it is, so a
 *  value that holds `$&` or another `{name}` (a device names itself, so it may) is never read as
 *  a pattern or filled again. A name without a part stays as written. */
export const fill = (text: string, parts: Record<string, string | number>) =>
  text.replace(/\{(\w+)\}/g, (whole, name: string) =>
    Object.hasOwn(parts, name) ? String(parts[name]) : whole,
  );

export const say = (key: Key, parts: Record<string, string | number> = {}) => fill(t(key), parts);
