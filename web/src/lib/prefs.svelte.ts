// Browser preferences (theme, theme colour, language, and those a unit adds with `preference`) and
// the lookup of interface texts.
import { MediaQuery } from 'svelte/reactivity';
import { langs, messages, type Key, type Lang } from '../messages/texts';
import { shift } from './motion';

export { langs, type Key, type Lang };

export const themes = ['auto', 'light', 'dark'] as const;
export type Theme = (typeof themes)[number];

/** The theme colours, in the order of the settings page: by hue from blue round to gold, then the
 *  neutral one. Each has a block in accents.css. */
export const accents = [
  'daybreak',
  'rain',
  'pool',
  'shallows',
  'shade',
  'hills',
  'glow',
  'afterglow',
  'firstlight',
  'nightfall',
] as const;
export type Accent = (typeof accents)[number];

/** The theme colour shown to a person who has not chosen one (`auto`): first light in the light
 *  theme, daybreak in the dark. accents.css holds the same for <html> before this module runs. */
export const defaultAccent = { light: 'firstlight', dark: 'daybreak' } as const satisfies Record<
  'light' | 'dark',
  Accent
>;

// This browser's storage is a boundary: a browser that blocks site data throws on any access to
// it, and a value may come from another version of the client. Either way the default applies.
function stored<T extends string>(key: string, allowed: readonly T[], fallback: T): T {
  try {
    const value = localStorage.getItem(key);
    return allowed.find((a) => a === value) ?? fallback;
  } catch {
    return fallback;
  }
}

function store(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Not remembered: the choice holds for this visit only.
  }
}

// Until the person changes a setting nothing is stored, so the client follows the browser's
// language and scheme: a default is not a choice.
export const prefs = $state({
  theme: stored('sd-theme', themes, themes[0]),
  accent: stored<Accent | 'auto'>('sd-accent', accents, 'auto'),
  lang: stored('sd-lang', langs, navigator.language.startsWith('zh') ? 'zh-CN' : 'en'),
});

/** A preference that a part of the client keeps for itself. */
export interface Preference<T extends string> {
  /** What the person chose, or the default. Setting it is the person's choice: remembered. */
  value: T;
}

// The preferences made so far, by name, with what each was made with.
const made = new Map<string, { how: string; preference: Preference<string> }>();

/** A preference of this browser that a part of the client keeps for itself, as the theme and the
 *  language are kept: one of `allowed`, `fallback` until the person chooses, stored in this
 *  browser as `sd-<name>` only when they do, and read back on the next visit unless the stored
 *  value is not allowed or the storage is blocked. Made again with the same values, as a module
 *  that the development server reloads does, it is the same preference. Made with other values,
 *  or with the name of the theme or the language, it throws: two parts never share one value. */
export function preference<T extends string>(
  name: string,
  allowed: readonly T[],
  fallback: T,
): Preference<T> {
  const how = JSON.stringify([allowed, fallback]);
  const known = made.get(name);
  if (known?.how === how) return known.preference as Preference<T>;
  if (known || name in prefs) throw new Error(`the preference ${name} exists`);
  const kept = $state({ value: stored(`sd-${name}`, allowed, fallback) });
  const preference = {
    get value() {
      return kept.value;
    },
    set value(value: T) {
      kept.value = value;
      store(`sd-${name}`, value);
    },
  };
  made.set(name, { how, preference });
  return preference;
}

/** Sets a preference as the person chose it, and remembers it in this browser. */
function set<K extends keyof typeof prefs>(key: K, value: (typeof prefs)[K]) {
  prefs[key] = value;
  store(`sd-${key}`, value);
}

const systemDark = new MediaQuery('prefers-color-scheme: dark');

export const isDark = () => (prefs.theme === 'auto' ? systemDark.current : prefs.theme === 'dark');

/** The theme colour on the page: the one the person chose, or the default of the theme shown. */
export const shownAccent = (): Accent =>
  prefs.accent === 'auto' ? defaultAccent[isDark() ? 'dark' : 'light'] : prefs.accent;

// The browser's own bar: index.html gives a colour for each system scheme, which applies before
// the script runs. From then on both tags take the colour of the theme shown, chosen or not.
const bars = () => document.querySelectorAll<HTMLMetaElement>('meta[name=theme-color]');
const barColour = new Map(
  [...bars()].map((meta) => [meta.matches('[media*=dark]'), meta.getAttribute('content')]),
);

// <html> follows the preferences; tokens.css reads data-theme and accents.css data-accent.
$effect.root(() => {
  $effect(() => {
    document.documentElement.dataset.theme = prefs.theme;
    document.documentElement.dataset.accent = shownAccent();
    document.documentElement.lang = prefs.lang;
  });
  $effect(() => {
    const colour = barColour.get(isDark())!;
    for (const meta of bars()) meta.setAttribute('content', colour);
  });
});

/** Changes a preference; the page cross-fades to its new look. */
export function choose<K extends keyof typeof prefs>(key: K, value: (typeof prefs)[K]) {
  shift(() => {
    set(key, value);
    announcement.text = '';
  });
}

// Radios expose their checked state natively. The two action buttons announce their result.
export const announcement = $state({ text: '' });

/** The language the interface does not show, which the language button offers. */
export const otherLang = () => langs.find((lang) => lang !== prefs.lang)!;

export const toggleTheme = () =>
  shift(() => {
    set('theme', isDark() ? 'light' : 'dark');
    announcement.text = `${t('pref.theme')}: ${t(`pref.theme.${prefs.theme}`)}`;
  });

export const toggleLang = () =>
  shift(() => {
    set('lang', otherLang());
    announcement.text = `${t('pref.lang')}: ${t(`pref.lang.${prefs.lang}`)}`;
  });

/** An interface text in a given language, for a text that names both languages. */
export const textIn = (lang: Lang, key: Key) => messages[lang][key];

export const t = (key: Key) => textIn(prefs.lang, key);
