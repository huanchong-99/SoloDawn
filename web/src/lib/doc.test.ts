import { describe, expect, it } from 'vitest';
import { blocks, compare, type Block, type Inline } from './doc';

const words = (text: string): Inline[] => [{ k: 'text', text }];

/** Blocks without what names them, for what they hold. */
const held = (list: Block[]): object[] =>
  list.map(({ key: _key, mark: _mark, raw: _raw, was: _was, parts, ...own }) =>
    parts.length ? { ...own, parts: held(parts) } : own,
  );
const first = (text: string) => held(blocks(text))[0];
const inline = (text: string) => (blocks(text)[0] as Extract<Block, { k: 'paragraph' }>).words;

describe('the blocks of a document', () => {
  it('are its headings, paragraphs, code and rules, in order', () => {
    expect(
      held(blocks('# Rules\n\nEach pays.\nFor all.\n\n```ts\nlet a = 1;\n```\n\n    b\n\n---\n')),
    ).toEqual([
      { k: 'heading', depth: 1, words: words('Rules') },
      { k: 'paragraph', words: words('Each pays.\nFor all.') },
      { k: 'code', lang: 'ts', text: 'let a = 1;' },
      { k: 'code', lang: undefined, text: 'b' },
      { k: 'rule' },
    ]);
    expect(blocks('')).toEqual([]);
  });

  it('hold the items of a list, each with its first words and what follows them', () => {
    expect(first('- one\n- two\n  - three\n')).toEqual({
      k: 'list',
      start: undefined,
      parts: [
        { k: 'item', checked: undefined, words: words('one') },
        {
          k: 'item',
          checked: undefined,
          words: words('two'),
          parts: [
            {
              k: 'list',
              start: undefined,
              parts: [{ k: 'item', checked: undefined, words: words('three') }],
            },
          ],
        },
      ],
    });
    expect(first('3. one\n\n   more\n')).toMatchObject({
      k: 'list',
      start: 3,
      parts: [{ words: words('one'), parts: [{ k: 'paragraph', words: words('more') }] }],
    });
    expect(first('- # Title\n')).toMatchObject({
      parts: [{ k: 'item', words: [], parts: [{ k: 'heading', words: words('Title') }] }],
    });
    expect(first('-\n')).toMatchObject({ parts: [{ k: 'item', words: [] }] });
  });

  it('say of a task whether it is done, and not twice', () => {
    for (const between of ['\n', '\n\n'])
      expect(first(`- [x] one${between}- [ ] two\n`)).toMatchObject({
        parts: [
          { checked: true, words: words('one') },
          { checked: false, words: words('two') },
        ],
      });
  });

  it('hold the rows of a table and the blocks of a quote', () => {
    const table = blocks('| a | b | c | d |\n| :- | -: | :-: | - |\n| 1 | 2 | 3 | *4* |\n');
    expect(held(table)).toEqual([
      {
        k: 'table',
        parts: [
          {
            k: 'row',
            head: true,
            cells: [
              { align: 'left', words: words('a') },
              { align: 'right', words: words('b') },
              { align: 'center', words: words('c') },
              { align: null, words: words('d') },
            ],
          },
          {
            k: 'row',
            head: false,
            cells: [
              { align: 'left', words: words('1') },
              { align: 'right', words: words('2') },
              { align: 'center', words: words('3') },
              { align: null, words: [{ k: 'em', words: words('4') }] },
            ],
          },
        ],
      },
    ]);
    expect(table[0].parts[1].raw).toBe('1 | 2 | 3 | *4*');
    expect(first('> # Note\n> Pay.\n')).toEqual({
      k: 'quote',
      parts: [
        { k: 'heading', depth: 1, words: words('Note') },
        { k: 'paragraph', words: words('Pay.') },
      ],
    });
  });

  it('keep their Markdown', () => {
    expect(blocks('# *A*\n\nb\n').map(({ raw }) => raw)).toEqual(['# *A*', 'b']);
  });

  it('style their words', () => {
    expect(inline('a **b *c*** ~~d~~ `e&amp;` \\*  \nf')).toEqual([
      { k: 'text', text: 'a ' },
      { k: 'strong', words: [...words('b '), { k: 'em', words: words('c') }] },
      { k: 'text', text: ' ' },
      { k: 'del', words: words('d') },
      { k: 'text', text: ' ' },
      { k: 'code', text: 'e&amp;' },
      { k: 'text', text: ' ' },
      { k: 'text', text: '*' },
      { k: 'br' },
      { k: 'text', text: 'f' },
    ]);
  });

  it('show the characters that references stand for', () => {
    expect(inline('a &amp; b &lt;i&gt; &nosuch; &#65;')).toEqual(words('a & b <i> &nosuch; A'));
  });

  it('show HTML as the text that it is', () => {
    expect(
      held(blocks('<b onclick="x()">hi</b> you\n\n<div>\n<script>x()</script>\n</div>\n')),
    ).toEqual([
      {
        k: 'paragraph',
        words: [
          { k: 'text', text: '<b onclick="x()">' },
          { k: 'text', text: 'hi' },
          { k: 'text', text: '</b>' },
          { k: 'text', text: ' you' },
        ],
      },
      { k: 'paragraph', words: words('<div>\n<script>x()</script>\n</div>') },
    ]);
  });

  it.each([
    'http://a.example/',
    'https://a.example/?a=1&b=2',
    'HTTPS://a.example',
    'mailto:a@b.example',
  ])('link to %s', (href) => {
    expect(inline(`[a *b*](${href})`)).toEqual([
      { k: 'link', href, words: [...words('a '), { k: 'em', words: words('b') }] },
    ]);
  });

  it.each([
    'javascript:alert(1)',
    'java&#115;cript:alert(1)',
    'javascript&colon;alert(1)',
    'data:text/html,x',
    'file:///etc/hosts',
    'docs/rules.md',
    '#rules',
    '//a.example/http:',
    'x:https://a.example',
  ])('do not link to %s, and keep the words', (address) => {
    expect(inline(`[a *b*](${address})`)).toEqual([...words('a '), { k: 'em', words: words('b') }]);
  });

  it('read a reference in an address', () => {
    expect(inline('[a](https://a.example/?b&amp;c)')).toEqual([
      { k: 'link', href: 'https://a.example/?b&c', words: words('a') },
    ]);
  });

  it('name a picture and load none', () => {
    expect(inline('![the plan](https://a.example/p.png)')).toEqual([
      { k: 'link', href: 'https://a.example/p.png', words: words('the plan') },
    ]);
    expect(inline('![](shots/p.png)')).toEqual(words('shots/p.png'));
  });

  it('leave out what draws nothing', () => {
    expect(held(blocks('\n\n[a]: https://a.example\n\n[a]\n'))).toEqual([
      { k: 'paragraph', words: [{ k: 'link', href: 'https://a.example', words: words('a') }] },
    ]);
  });

  it('are named apart, at every depth and in every document', () => {
    const keys = (list: Block[]): number[] =>
      list.flatMap(({ key, parts }) => [key, ...keys(parts)]);
    const all = [...keys(blocks('a\n\n- a\n- a\n')), ...keys(blocks('a\n'))];
    expect(new Set(all).size).toBe(5);
    expect(Math.min(...all)).toBeGreaterThan(0);
  });
});

/** The blocks drawn for one version after another, from the first on. */
const versions = (...texts: string[]) =>
  texts.slice(1).reduce((drawn, text) => compare(drawn, blocks(text)), blocks(texts[0]));
/** What a page would show of blocks: the mark and the Markdown of each. */
const marks = (drawn: Block[]) => drawn.map(({ mark, raw }) => `${mark} ${raw}`);
/** A document of one paragraph for each text. */
const doc = (...paragraphs: string[]) => paragraphs.join('\n\n');

describe('a version after another', () => {
  it('has the blocks that stayed under their keys, and marks the others', () => {
    const before = blocks(doc('# Rules', 'The total is split by people.', '# Old', '---'));
    const after = compare(
      before,
      blocks(doc('# Rules', 'The total is split by dishes.', '---', '```\nnew\n```')),
    );
    expect(marks(after)).toEqual([
      'same # Rules',
      'changed The total is split by dishes.',
      'gone # Old',
      'same ---',
      'new ```\nnew\n```',
    ]);
    expect(after.slice(0, 4).map(({ key }) => key)).toEqual(before.map(({ key }) => key));
    expect(after.map(({ was }) => was)).toEqual([
      undefined,
      before[1],
      undefined,
      undefined,
      undefined,
    ]);
    expect(new Set(after.map(({ key }) => key)).size).toBe(5);
  });

  it('is marked against the one before it alone', () => {
    const drawn = versions(doc('One two.', '# Old'), doc('One three.'), doc('One three.', 'New.'));
    expect(marks(drawn)).toEqual(['same One three.', 'new New.']);
    expect(drawn[0].was).toBeUndefined();
  });

  it('keeps the key of a block that changes each time, and what stood there last', () => {
    const texts = ['One two.', 'One three.', 'One four.'];
    const [drawn] = versions(...texts);
    expect(drawn).toMatchObject({ mark: 'changed', raw: 'One four.' });
    expect(drawn.was).toMatchObject({ mark: 'same', raw: 'One three.', key: drawn.key });
    expect(drawn.was!.was).toBeUndefined();
  });

  it('knows a block by its words before its place', () => {
    expect(marks(versions('red blue', doc('green one', 'red four')))).toEqual([
      'new green one',
      'changed red four',
    ]);
    expect(marks(versions('a b c d', doc('a x y z', 'a b c v')))).toEqual([
      'new a x y z',
      'changed a b c v',
    ]);
    expect(marks(versions('One, two.', doc('Six, ten.', 'One two three.')))).toEqual([
      'new Six, ten.',
      'changed One two three.',
    ]);
    expect(marks(versions('总额按人头平均分。', doc('先付定金。', '总额按菜平均分。')))).toEqual([
      'new 先付定金。',
      'changed 总额按菜平均分。',
    ]);
  });

  it('knows a block written anew by its place', () => {
    expect(marks(versions(doc('# A', 'one', '# B'), doc('# A', 'two', '# B')))).toEqual([
      'same # A',
      'changed two',
      'same # B',
    ]);
  });

  it('does not take a block for one of another kind', () => {
    expect(marks(versions('# Rules', 'Rules'))).toEqual(['gone # Rules', 'new Rules']);
  });

  it('shows what moved where it stood and where it stands', () => {
    expect(marks(versions(doc('# A', '# B'), doc('# B', '# A')))).toEqual([
      'gone # A',
      'same # B',
      'new # A',
    ]);
  });

  it('keeps as many blocks as can stay in order', () => {
    /** All rows of up to four of three headings. */
    const rows = [0, 1, 2, 3].reduce<string[][]>(
      (all) => [[], ...all.flatMap((row) => ['# A', '# B', '# C'].map((one) => [...row, one]))],
      [[]],
    );
    const longest = ([a, ...as]: string[], [b, ...bs]: string[]): number => {
      if (!a || !b) return 0;
      return a === b
        ? 1 + longest(as, bs)
        : Math.max(longest(as, [b, ...bs]), longest([a, ...as], bs));
    };
    const some = rows.filter((_, i) => i % 5 === 0);
    for (const before of some)
      for (const after of some) {
        const drawn = compare(blocks(doc(...before)), blocks(doc(...after)));
        const kept = drawn.filter(({ mark }) => mark === 'same');
        expect(kept.length, `${before} to ${after}`).toBe(longest(before, after));
        expect(drawn.filter(({ mark }) => mark !== 'gone').map(({ raw }) => raw)).toEqual(after);
      }
  });

  it('marks the item and the row that changed, not the list or the table', () => {
    const list = '- one\n- two\n  - deep one\n';
    const [inner] = versions(list, '- one\n- two\n  - deep two\n');
    expect([inner.mark, ...marks(inner.parts[1].parts[0].parts)]).toEqual([
      'same',
      'changed - deep two',
    ]);
    expect(inner.parts.map(({ mark }) => mark)).toEqual(['same', 'same']);

    const [ticked] = versions('- [ ] one\n- [ ] two\n', '- [x] one\n- [ ] two\n- three\n');
    expect([ticked.mark, ...ticked.parts.map(({ mark }) => mark)]).toEqual([
      'same',
      'changed',
      'same',
      'new',
    ]);

    const table = (cell: string) => `| a | b |\n| - | - |\n| 1 | 2 |\n| 3 | ${cell} |\n`;
    const [split] = versions(table('4'), table('5'));
    expect(split.mark).toBe('same');
    expect(marks(split.parts)).toEqual(['same a | b', 'same 1 | 2', 'changed 3 | 5']);
    expect(split.parts[2].was?.raw).toBe('3 | 4');
  });

  it('marks nothing within a block that is gone', () => {
    const drawn = versions('- one\n- two\n', '- one\n- two three\n', 'end');
    expect(marks(drawn)).toEqual(['gone - one\n- two three', 'new end']);
    expect(drawn[0].parts.map(({ mark, was }) => [mark, was])).toEqual([
      ['same', undefined],
      ['same', undefined],
    ]);
  });

  it('marks a link whose address changed elsewhere', () => {
    const [drawn] = versions('[a]\n\n[a]: https://a.example', '[a]\n\n[a]: https://b.example');
    expect(drawn.mark).toBe('changed');
  });

  it('can be empty, and follow an empty one', () => {
    expect(marks(versions('a', ''))).toEqual(['gone a']);
    expect(marks(versions('', 'a'))).toEqual(['new a']);
    expect(versions('', '')).toEqual([]);
  });
});
