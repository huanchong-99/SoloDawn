// The words of a text that stands on the page: which ones a person means, and where they are. The
// page is only read, never cut into, so that what is drawn stays the page's own.

/** One character of what a person reads, and its place. */
type Spot = [node: Text, at: number];
export interface Picked {
  text: string;
  spots: Spot[];
}

/** A text of an AI on the page: a paragraph it said or a version of a document, with the number of
 *  its step. */
const text = '[data-n]';
/** What stands in a text and is not of it: words not written yet or on their way out, and what
 *  this client says itself. */
const aside = '.unwritten, .old, .gone, .tick';
/** The parts of a text whose words do not run on into the next one. */
const parts = 'td, th, .said, p, h3, h4, h5, h6, pre';
/** What a person points at as one thing: a row of a table is one, whatever its cells. */
const things = 'tr, .said, p, h3, h4, h5, h6, pre';

const holder = (node: Node) => (node instanceof Element ? node : node.parentElement!);

/** The words in a range, or under an element, as a person reads them: a space between two parts,
 *  as between the cells of a row, and one for any other gap. */
export function wordsIn(where: Range | Element): Picked {
  let range = where as Range;
  if (where instanceof Element) {
    range = document.createRange();
    range.selectNodeContents(where);
  }
  const spots: Spot[] = [];
  let read = '';
  const add = (letter: string, spot: Spot) => {
    if (letter === ' ' && (!read || read.endsWith(' '))) return;
    read += letter;
    spots.push(spot);
  };
  const walk = document.createTreeWalker(range.commonAncestorContainer, NodeFilter.SHOW_ALL);
  let part: Element | null = null;
  for (let node: Node | null = walk.currentNode; node; node = walk.nextNode()) {
    if (node.nodeName === 'BR') part = null;
    if (!(node instanceof Text) || !range.intersectsNode(node)) continue;
    const around = holder(node);
    if (!around.closest(text) || around.closest(aside)) continue;
    const from = node === range.startContainer ? range.startOffset : 0;
    const to = node === range.endContainer ? range.endOffset : node.length;
    if (from === to) continue;
    if (part !== around.closest(parts)) add(' ', [node, from]);
    part = around.closest(parts);
    for (let at = from; at < to; at += 1) add(node.data[at].replace(/\s/, ' '), [node, at]);
  }
  const { length } = read.trimEnd();
  return { text: read.slice(0, length), spots: spots.slice(0, length) };
}

/** Where a quote stands in a page, if it still does: in the text of step `n`, or from it into the
 *  next one. */
export function find(page: Element, n: number, quote: string): Picked | undefined {
  const from = page.querySelector(`[data-n="${n}"]`);
  if (!from) return undefined;
  const range = document.createRange();
  range.selectNodeContents(page);
  range.setStart(from, 0);
  for (const where of [from, range]) {
    const { text, spots } = wordsIn(where);
    const at = text.indexOf(quote);
    if (at >= 0) return { text: quote, spots: spots.slice(at, at + quote.length) };
  }
  return undefined;
}

/** What a person points at: the innermost paragraph, heading, item or row of a text around a
 *  node. */
export function thingAt(node: Node) {
  const thing = holder(node).closest(things);
  return thing?.closest(text) ? thing : undefined;
}

/** The step whose text the words stand in, or begin in. */
export const stepOf = ({ spots }: Picked) =>
  Number(holder(spots[0][0]).closest<HTMLElement>(text)!.dataset.n);

/** The scroller that a text stands in. */
export const scrollerOf = (node: Node) => holder(node).closest<HTMLElement>('.scroll');

/** The words of a selection, as far as they stand in the scroller where it begins, or ends. A
 *  figure of a table that stands in it more than once tells nobody which one is meant: its row is
 *  taken then. */
export function selected(selection: Range): Picked | undefined {
  const range = selection.cloneRange();
  const scroller = scrollerOf(range.startContainer) ?? scrollerOf(range.endContainer);
  if (!scroller) return undefined;
  if (!scroller.contains(range.startContainer)) range.setStart(scroller, 0);
  if (!scroller.contains(range.endContainer)) range.setEnd(scroller, scroller.childNodes.length);
  const picked = wordsIn(range);
  if (!picked.text) return undefined;
  const [first, last] = [picked.spots[0], picked.spots.at(-1)!].map(([node]) => thingAt(node));
  if (first !== last || !first?.matches('tr')) return picked;
  const all = wordsIn(first.closest('table')!).text;
  return all.split(picked.text).length > 2 ? wordsIn(first) : picked;
}

/** The boxes that words fill on the screen, one for each stretch on a line. */
export function boxes({ spots }: Picked) {
  const out: DOMRect[] = [];
  const range = document.createRange();
  for (const [node, on] of Map.groupBy(spots, ([node]) => node)) {
    range.setStart(node, on[0][1]);
    range.setEnd(node, on.at(-1)![1] + 1);
    for (const box of range.getClientRects()) {
      const last = out.at(-1);
      const goesOn = last && Math.abs(last.bottom - box.bottom) < 4 && box.left - last.right < 2;
      if (goesOn && box.left >= last.left)
        out[out.length - 1] = new DOMRect(
          last.left,
          Math.min(last.top, box.top),
          box.right - last.left,
          Math.max(last.bottom, box.bottom) - Math.min(last.top, box.top),
        );
      else if (box.width) out.push(box);
    }
  }
  return out;
}

/** Where something as wide as `width` can stand by a thing without covering its words: after the
 *  last of them, in a row in the empty room between its words and its figures, and else under the
 *  thing, at its right edge. The middle of its height, and its left edge. */
export function roomBy(thing: Element, width: number) {
  const box = thing.getBoundingClientRect();
  const all = boxes(wordsIn(thing));
  const under = { left: box.right - width, middle: box.bottom + (thing.matches('tr') ? 0 : 7) };
  if (thing.matches('tr')) {
    const gaps = all.slice(1).map((next, i) => ({ from: all[i].right, to: next.left }));
    const widest = gaps.sort((a, b) => b.to - b.from - (a.to - a.from)).at(0);
    if (!widest || widest.to - widest.from < width + 20) return under;
    const left = (widest.from + widest.to - width) / 2;
    return { left, middle: (box.top + box.bottom) / 2 };
  }
  const last = all.at(-1);
  if (!last || last.right + 8 + width > box.right + 8) return under;
  return { left: last.right + 8, middle: (last.top + last.bottom) / 2 };
}
