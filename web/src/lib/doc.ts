// A Markdown document as blocks that a page draws itself, and what changed from one version of it
// to the next (planning/contracts/live.md section 4). Nothing here is HTML: what a document writes
// as HTML is shown as text, and an address is a link only when it is one for the web or for mail.
import { Lexer, type MarkedToken, type Token, type Tokens } from 'marked';

/** A stretch of the words of a block. */
export type Inline =
  | { k: 'text' | 'code'; text: string }
  | { k: 'strong' | 'em' | 'del'; words: Inline[] }
  | { k: 'link'; href: string; words: Inline[] }
  | { k: 'br' };

export interface Cell {
  align: 'left' | 'center' | 'right' | null;
  words: Inline[];
}

/** What a block is, and what it holds beside its parts. */
type Own =
  | { k: 'heading'; depth: number; words: Inline[] }
  | { k: 'paragraph'; words: Inline[] }
  | { k: 'code'; lang?: string; text: string }
  | { k: 'rule' | 'quote' | 'table' }
  /** `start` is the number of the first item; a list of bullets has none. */
  | { k: 'list'; start?: number }
  /** `checked` is there when the item is a task. */
  | { k: 'item'; checked?: boolean; words: Inline[] }
  | { k: 'row'; head: boolean; cells: Cell[] };

export type Block = Own & {
  /** A number above 0 that names the block among all blocks, and stays with it from one version
   *  to the next. */
  key: number;
  /** What became of it since the version before. That of a block with parts is about what it holds
   *  itself: a table with a changed row is `same`, and so is an item whose nested list changed.
   *  The parts of a `new` or `gone` block are not marked. */
  mark: 'same' | 'new' | 'changed' | 'gone';
  /** What stood in the place of a `changed` block. */
  was?: Block;
  /** Its Markdown. */
  raw: string;
  /** The items of a list, the rows of a table, the blocks of a quote, and what an item holds
   *  after its first words. */
  parts: Block[];
};

const area = document.createElement('textarea');

/** A text with the characters that its named references (`&amp;`) stand for: the lexer leaves
 *  those to a browser that reads HTML. */
const named = (text: string) =>
  text.replace(/&\w+;/g, (reference) => {
    area.innerHTML = reference;
    return area.value;
  });

/** A link, when a person can follow it from here; else its words alone. */
function link(address: string, words: Inline[]): Inline | Inline[] {
  const href = named(address);
  return /^(https?|mailto):/i.test(href) ? { k: 'link', href, words } : words;
}

const plain = ({ text }: { text: string }): Inline => ({ k: 'text', text: named(text) });
const styled = <K extends 'strong' | 'em' | 'del'>(token: {
  type: K;
  tokens: Token[];
}): Inline => ({
  k: token.type,
  words: inline(token.tokens),
});

/** What makes something of each type of token; a type that is not here draws nothing. */
type Makers<T> = {
  [K in MarkedToken['type']]?: (token: Extract<MarkedToken, { type: K }>) => T;
};
const make = <T>(makers: Makers<T>, token: Token) =>
  (makers[token.type as MarkedToken['type']] as ((token: Token) => T) | undefined)?.(token) ?? [];

const inlines: Makers<Inline | Inline[]> = {
  text: plain,
  escape: plain,
  html: plain,
  strong: styled,
  em: styled,
  del: styled,
  codespan: ({ text }) => ({ k: 'code', text }),
  br: () => ({ k: 'br' }),
  link: ({ href, tokens }) => link(href, inline(tokens)),
  // A picture of the project cannot be shown, and one of the web would tell its server who reads.
  image: ({ href, text }) => link(href, [plain({ text: text || href })]),
};

const inline = (tokens: Token[]) => tokens.flatMap((token) => make(inlines, token));

let made = 0;

const block = (raw: string, own: Own, parts: Block[] = []): Block => {
  made += 1;
  return { ...own, key: made, mark: 'same', raw: raw.trim(), parts };
};

const paragraph = ({ raw, tokens }: { raw: string; tokens?: Token[] }) =>
  block(raw, { k: 'paragraph', words: inline(tokens!) });

const row = (cells: Tokens.TableCell[]) =>
  block(cells.map(({ text }) => text).join(' | '), {
    k: 'row',
    head: cells[0].header,
    cells: cells.map(({ align, tokens }) => ({ align, words: inline(tokens) })),
  });

function item({ raw, checked, tokens }: Tokens.ListItem) {
  const [first, ...rest] = tokens.filter(({ type }) => type !== 'checkbox');
  const said = ['text', 'paragraph'].includes(first?.type);
  const words = said ? inline((first as Tokens.Text).tokens!) : [];
  return block(raw, { k: 'item', checked, words }, outline(said ? rest : tokens));
}

const outlines: Makers<Block> = {
  heading: ({ raw, depth, tokens }) => block(raw, { k: 'heading', depth, words: inline(tokens) }),
  paragraph,
  text: paragraph,
  html: ({ raw }) => block(raw, { k: 'paragraph', words: [plain({ text: raw.trim() })] }),
  code: ({ raw, lang, text }) => block(raw, { k: 'code', lang, text }),
  hr: ({ raw }) => block(raw, { k: 'rule' }),
  blockquote: ({ raw, tokens }) => block(raw, { k: 'quote' }, outline(tokens)),
  list: ({ raw, start, items }) =>
    block(raw, { k: 'list', start: start === '' ? undefined : start }, items.map(item)),
  table: ({ raw, header, rows }) => block(raw, { k: 'table' }, [header, ...rows].map(row)),
};

const outline = (tokens: Token[]) => tokens.flatMap((token) => make(outlines, token));

/** A document as blocks, nothing of it marked. */
export const blocks = (text: string): Block[] => outline(Lexer.lex(text));

type Pair = [before: number, after: number];

/** How many pairs can be made of what is left of two lists, from each place of both on. */
function counts<T>(before: T[], after: T[], fits: (a: T, b: T) => boolean) {
  const left = Array.from({ length: before.length + 1 }, () =>
    new Array<number>(after.length + 1).fill(0),
  );
  for (let i = before.length - 1; i >= 0; i--)
    for (let j = after.length - 1; j >= 0; j--)
      left[i][j] = fits(before[i], after[j])
        ? left[i + 1][j + 1] + 1
        : Math.max(left[i + 1][j], left[i][j + 1]);
  return left;
}

/** The places of what fits each other in two lists: as many pairs as there can be in one order. */
function pairs<T>(before: T[], after: T[], fits: (a: T, b: T) => boolean) {
  const left = counts(before, after, fits);
  const found: Pair[] = [];
  let i = 0;
  let j = 0;
  while (i < before.length && j < after.length) {
    if (fits(before[i], after[j])) found.push([i++, j++]);
    else if (left[i + 1][j] >= left[i][j + 1]) i++;
    else j++;
  }
  return found;
}

// Finds the words of Chinese and Thai too, which are written without spaces.
const segmenter = new Intl.Segmenter(undefined, { granularity: 'word' });
const terms = (text: string) =>
  new Set([...segmenter.segment(text)].filter((s) => s.isWordLike).map((s) => s.segment));

type Said = { k: Block['k']; terms: Set<string> };
/** Whether two blocks have at least half of their words in common. */
const alike = (a: Said, b: Said) =>
  a.k === b.k && a.terms.intersection(b.terms).size * 4 >= a.terms.size + b.terms.size;

const same = (a: string, b: string) => a === b;
type Match = (before: Block[], after: Block[]) => Pair[];
const by =
  <T>(of: (block: Block) => T, fits: (a: T, b: T) => boolean): Match =>
  (before, after) =>
    pairs(before.map(of), after.map(of), fits);

/** How a block is found again, the surest way first. Each looks only between what the ways before
 *  it have found, so a paragraph written anew is known by its neighbours. */
const matches = [
  by(({ raw }) => raw, same),
  by(({ k, raw }): Said => ({ k, terms: terms(raw) }), alike),
  by(({ k }) => k, same),
];

/** What a block holds itself, to compare. */
const held = (block: Block) =>
  JSON.stringify({ ...block, key: 0, mark: 0, was: 0, raw: 0, parts: 0 });

const kept = (was: Block, now: Block): Block => ({
  ...now,
  key: was.key,
  parts: align(was.parts, now.parts),
  ...(held(was) !== held(now) && { mark: 'changed', was }),
});

function align(before: Block[], after: Block[], [match, ...others] = matches): Block[] {
  if (!match)
    return [
      ...before.map((block): Block => ({ ...block, mark: 'gone' })),
      ...after.map((block): Block => ({ ...block, mark: 'new' })),
    ];
  const drawn: Block[] = [];
  let i = 0;
  let j = 0;
  for (const [b, a] of match(before, after)) {
    drawn.push(...align(before.slice(i, b), after.slice(j, a), others), kept(before[b], after[a]));
    i = b + 1;
    j = a + 1;
  }
  return [...drawn, ...align(before.slice(i), after.slice(j), others)];
}

/** A version as it stood, without what was marked in it. */
const bare = (drawn: Block[]): Block[] =>
  drawn
    .filter(({ mark }) => mark !== 'gone')
    .map((block) => ({ ...block, mark: 'same', was: undefined, parts: bare(block.parts) }));

/** The blocks of a document to draw when `next` follows the version drawn now: each block of
 *  `next`, marked, under the key it had, and the `gone` ones where they stood. Draw what this
 *  gives and hand it in again with the version after it: then a block that is still there keeps
 *  its element, and a selection in it. */
export const compare = (drawn: Block[], next: Block[]): Block[] => align(bare(drawn), next);
