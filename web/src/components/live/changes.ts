// Which words of a changed block are the changed ones: a page marks those, not the whole block.
import type { Block, Inline } from '../../lib/doc';
import { t } from '../../lib/prefs.svelte';

/** A stretch of words that changed, and the words that stood in its place, if there were any. */
export interface Span {
  k: 'chg';
  words: Inline[];
  was: string;
}

/** Shows what stood somewhere before: beside what, and the text, if there was one. */
export type Show = (at: HTMLElement, was: string) => void;

/** The words as they read, without how they are drawn. */
export const plain = (words: Inline[]): string =>
  words
    .map((word) => (word.k === 'br' ? '\n' : 'words' in word ? plain(word.words) : word.text))
    .join('');

const cutter = new Intl.Segmenter(undefined, { granularity: 'word' });
const cut = (text: string) => [...cutter.segment(text)].map(({ segment }) => segment);

/** How many of the first words of two lists are the same. */
function alike(a: string[], b: string[]) {
  const end = a.findIndex((word, i) => word !== b[i]);
  return end < 0 ? a.length : end;
}

/** Where a new text differs from the old one, from its first changed word to its last, and what
 *  stood there. */
function differs(old: string, now: string) {
  const [a, b] = [cut(old), cut(now)];
  const head = alike(b, a);
  const tail = alike(b.slice(head).reverse(), a.slice(head).reverse());
  const from = b.slice(0, head).join('').length;
  const to = b.slice(0, b.length - tail).join('').length;
  // Words were only taken away: the whole text stands for the place.
  if (from === to) return { from: 0, to: now.length, was: old };
  return { from, to, was: a.slice(head, a.length - tail).join('') };
}

type Place = ReturnType<typeof differs>;

/** The words with a stretch of them marked. */
function mark(words: Inline[], { from, to, was }: Place): (Inline | Span)[] {
  let at = 0;
  return words.flatMap((word): (Inline | Span)[] => {
    const start = at;
    const text = plain([word]);
    at += text.length;
    const [a, b] = [Math.max(from - start, 0), Math.min(to - start, text.length)];
    if (a >= b) return [word];
    if (word.k !== 'text') return [{ k: 'chg', words: [word], was }];
    const part = (i: number, j: number): Inline[] =>
      i < j ? [{ k: 'text', text: text.slice(i, j) }] : [];
    return [...part(0, a), { k: 'chg', words: part(a, b), was }, ...part(b, text.length)];
  });
}

/** Neighbours that are both marked are one stretch. */
const joined = (words: (Inline | Span)[]) =>
  words.reduce<(Inline | Span)[]>((out, word) => {
    const last = out.at(-1);
    if (word.k === 'chg' && last?.k === 'chg') last.words.push(...word.words);
    else out.push(word);
    return out;
  }, []);

/** The words of a block to draw: with what changed marked, or all of them when it is new. */
export function marked(words: Inline[], how: Block['mark'], before: Inline[] = []) {
  const now = plain(words);
  const old = how === 'changed' ? plain(before) : '';
  if (!now || old === now || how === 'same') return words;
  return joined(mark(words, old ? differs(old, now) : { from: 0, to: now.length, was: '' }));
}

/** What makes an element a button that shows what stood there before. */
export function opens(show: Show | undefined, was: string) {
  // A press that ends a selection is not one on the mark.
  const open = (event: Event) =>
    getSelection()?.isCollapsed === false || show?.(event.currentTarget as HTMLElement, was);
  return {
    role: 'button',
    tabindex: 0,
    title: t('live.change.show'),
    onclick: open,
    onkeydown(event: KeyboardEvent) {
      if (event.key !== 'Enter' && event.key !== ' ') return;
      event.preventDefault();
      open(event);
    },
  };
}
