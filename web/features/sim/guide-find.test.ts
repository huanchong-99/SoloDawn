// The fix guide finds a fix by the classes, roles and words the client already has, only where
// it takes room on the page; it frames several parts as one box, places its caption beside the
// frame where the window has room and the guide's own panel is not, draws the arrow from the
// caption to the frame, and keeps its panel in the corner that covers neither the frame nor the
// demo panel's sheet.
import { afterEach, describe, expect, it } from 'vitest';
import {
  all,
  around,
  arrow,
  clip,
  corner,
  first,
  grow,
  last,
  one,
  overlaps,
  place,
  says,
  up,
  withLabel,
  type Rect,
} from './guide-find';

/** Gives an element a box on the page, as a browser lays it out. */
function box(element: Element, x: number, y: number, w: number, h: number) {
  element.getBoundingClientRect = () =>
    ({ x, y, width: w, height: h, left: x, top: y, right: x + w, bottom: y + h }) as DOMRect;
  return element;
}

/** A page from `html`, every element laid out 10 × 10 at its place in the document unless it
 *  carries `data-none` (a collapsed part, which takes no room). */
function page(html: string) {
  document.body.innerHTML = html;
  [...document.body.querySelectorAll('*')].forEach((each, i) =>
    each.hasAttribute('data-none') ? box(each, 0, 0, 0, 0) : box(each, 0, i * 10, 10, 10),
  );
  return document.body;
}

afterEach(() => {
  document.body.replaceChildren();
});

describe('finding the parts of a fix', () => {
  it('finds only what takes room, in the order of the page', () => {
    const root = page(
      '<b class="x" id="a"></b><b class="x" id="b" data-none></b><b class="x" id="c"></b>',
    );
    expect(all('.x')(root).map((each) => each.id)).toEqual(['a', 'c']);
    expect(one('.x')(root).map((each) => each.id)).toEqual(['a']);
    expect(last('.x')(root).map((each) => each.id)).toEqual(['c']);
    expect(one('.y')(root)).toEqual([]);
  });

  it('takes the first way that finds anything', () => {
    const root = page('<i class="later"></i>');
    expect(first(one('.sooner'), one('.later'))(root).map((each) => each.className)).toEqual([
      'later',
    ]);
    expect(first(one('.sooner'))(root)).toEqual([]);
  });

  it('frames a row of a definition list with its label', () => {
    const root = page('<dl><dt id="t">Level</dt><dd id="d"><small class="hint"></small></dd></dl>');
    const row = withLabel(up(one('.hint'), 'dd'))(root);
    expect(row.map((each) => each.id)).toEqual(['t', 'd']);
  });

  it('climbs to the part that holds what it found, once per part', () => {
    const root = page(
      '<li id="p"><small class="tag"></small><small class="tag"></small></li><li id="q"><small class="tag"></small></li>',
    );
    expect(up(all('.tag'), 'li')(root).map((each) => each.id)).toEqual(['p', 'q']);
  });

  it('tells a control by its words in either language', () => {
    const root = page('<button>新建群</button><button>New group</button><button>新建</button>');
    const words = all('button', says(/^(新建群|New group)$/))(root);
    expect(words.map((each) => each.textContent)).toEqual(['新建群', 'New group']);
  });
});

describe('the frame, the caption and the arrow', () => {
  const view = { w: 1440, h: 900 };

  it('draws one box around every part', () => {
    const a = box(document.createElement('i'), 10, 20, 30, 40);
    const b = box(document.createElement('i'), 100, 5, 10, 10);
    expect(around([a, b])).toEqual({ x: 10, y: 5, w: 100, h: 55 });
    expect(around([])).toBeUndefined();
    expect(grow({ x: 10, y: 10, w: 20, h: 20 }, 6)).toEqual({ x: 4, y: 4, w: 32, h: 32 });
    expect(clip({ x: -10, y: 850, w: 100, h: 100 }, view)).toEqual({ x: 0, y: 850, w: 90, h: 50 });
  });

  it('places the caption to the right of the frame, its middle level with the frame', () => {
    const frame = { x: 400, y: 300, w: 200, h: 60 };
    const spot = place(frame, { w: 240, h: 60 }, view);
    expect(spot).toEqual({ x: 656, y: 300, side: 'right' });
  });

  it('goes left of a frame at the right edge, and keeps clear of the panel', () => {
    const frame = { x: 1200, y: 300, w: 200, h: 60 };
    expect(place(frame, { w: 240, h: 60 }, view).side).toBe('left');
    const wide = { x: 100, y: 300, w: 1240, h: 60 };
    expect(place(wide, { w: 240, h: 60 }, view).side).toBe('below');
    const panel: Rect = { x: 500, y: 380, w: 400, h: 200 };
    expect(place(wide, { w: 240, h: 60 }, view, [panel]).side).toBe('above');
  });

  it('stands inside a frame that leaves no room around it', () => {
    const frame = { x: 0, y: -50, w: 1440, h: 1000 };
    expect(place(frame, { w: 240, h: 60 }, view)).toEqual({ x: 12, y: 12, side: 'inside' });
  });

  it('runs the arrow from the caption to the edge of the frame, with its head there', () => {
    const frame = { x: 400, y: 300, w: 200, h: 60 };
    const path = arrow({ x: 656, y: 300, w: 240, h: 60 }, frame, 'right')!;
    expect(path.line).toMatch(/^M 656 330 Q .+ 606 330$/);
    expect(path.head).toContain('L 606 330');
    const below = arrow({ x: 380, y: 420, w: 240, h: 60 }, frame, 'below')!;
    expect(below.line).toMatch(/^M 500 420 Q .+ 500 366$/);
    expect(arrow({ x: 0, y: 0, w: 1, h: 1 }, frame, 'inside')).toBeUndefined();
  });

  it('keeps the guide panel bottom left unless it would cover the frame or the demo sheet', () => {
    const dock = { w: 328, h: 300 };
    expect(corner(dock, view, [])).toBe('left');
    expect(corner(dock, view, [{ x: 200, y: 700, w: 100, h: 50 }])).toBe('right');
    const everywhere = { x: 0, y: 0, w: 1440, h: 900 };
    expect(corner(dock, view, [everywhere])).toBe('left');
    expect(overlaps({ x: 0, y: 0, w: 10, h: 10 }, { x: 10, y: 0, w: 10, h: 10 })).toBe(false);
  });
});
