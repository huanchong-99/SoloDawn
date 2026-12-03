// A text of the area `account` with its `{name}` parts filled in.
import { t, type Key } from '../../lib/prefs.svelte';

export const say = (key: Key, parts: Record<string, string | number> = {}) =>
  Object.entries(parts).reduce(
    (text, [name, value]) => text.replaceAll(`{${name}}`, String(value)),
    t(key),
  );
