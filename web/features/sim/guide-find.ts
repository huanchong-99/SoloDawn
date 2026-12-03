// What the fix guide (guide.ts) points at, and where it draws: finding the elements of a fix on the
// page by the classes, roles and labels the client already has, and the geometry of the frame, the
// caption and the arrow between them. No element of the client carries an attribute for the guide.

/** Where on the page a fix is: the elements to frame, none while they are not there. */
export type Target = (root: ParentNode) => Element[];

export interface Rect {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** Whether an element takes room on the page: a collapsed part has no box. */
export const shown = (element: Element) => {
  const box = element.getBoundingClientRect();
  return box.width > 0 && box.height > 0;
};

/** The elements that match `css` and take room, in the order of the page. */
export const all =
  (css: string, test: (element: Element) => boolean = () => true): Target =>
  (root) =>
    [...root.querySelectorAll(css)].filter((each) => test(each) && shown(each));

/** The first element that matches `css` and takes room. */
export const one =
  (css: string, test?: (element: Element) => boolean): Target =>
  (root) =>
    all(css, test)(root).slice(0, 1);

/** The last element that matches `css` and takes room: the newest card of a kind in a chat. */
export const last =
  (css: string, test?: (element: Element) => boolean): Target =>
  (root) =>
    all(css, test)(root).slice(-1);

/** The first of `targets` that finds anything. */
export const first =
  (...targets: Target[]): Target =>
  (root) => {
    for (const target of targets) {
      const found = target(root);
      if (found.length) return found;
    }
    return [];
  };

/** The elements of `target`, each with the one before it in its parent (a `dt` before its
 *  `dd`), so that a row of a definition list is framed with its label. */
export const withLabel =
  (target: Target): Target =>
  (root) =>
    target(root).flatMap((each) => {
      const label = each.previousElementSibling;
      return label && shown(label) ? [label, each] : [each];
    });

/** The closest ancestor of each element `target` finds that matches `css`. */
export const up =
  (target: Target, css: string): Target =>
  (root) => {
    const found = target(root).map((each) => each.closest(css));
    return [...new Set(found.filter((each): each is Element => Boolean(each) && shown(each!)))];
  };

/** Whether an element's text matches: for the controls without a class of their own, by their
 *  words in either language. */
export const says = (words: RegExp) => (element: Element) =>
  words.test(element.textContent?.replace(/\s+/g, ' ').trim() ?? '');

/** The box around every element, in the coordinates of the window. */
export function around(elements: Element[]): Rect | undefined {
  const boxes = elements.map((each) => each.getBoundingClientRect()).filter((box) => box.width);
  if (!boxes.length) return undefined;
  const left = Math.min(...boxes.map((box) => box.left));
  const top = Math.min(...boxes.map((box) => box.top));
  const right = Math.max(...boxes.map((box) => box.right));
  const bottom = Math.max(...boxes.map((box) => box.bottom));
  return { x: left, y: top, w: right - left, h: bottom - top };
}

/** A box grown by `by` on every side. */
export const grow = (box: Rect, by: number): Rect => ({
  x: box.x - by,
  y: box.y - by,
  w: box.w + 2 * by,
  h: box.h + 2 * by,
});

export const overlaps = (a: Rect, b: Rect) =>
  a.x < b.x + b.w && b.x < a.x + a.w && a.y < b.y + b.h && b.y < a.y + a.h;

/** The part of a box inside the window. */
export const clip = (box: Rect, view: { w: number; h: number }): Rect => {
  const x = Math.max(0, box.x);
  const y = Math.max(0, box.y);
  return {
    x,
    y,
    w: Math.max(0, Math.min(view.w, box.x + box.w) - x),
    h: Math.max(0, Math.min(view.h, box.y + box.h) - y),
  };
};

export type Side = 'right' | 'left' | 'below' | 'above' | 'inside';

/** Where the caption of a frame stands: beside the frame where the window has room for it and it
 *  covers none of `avoid` (the guide's own panel), right first, as the eye reads on; else inside
 *  the top corner of the part of the frame in the window. */
export function place(
  frame: Rect,
  caption: { w: number; h: number },
  view: { w: number; h: number },
  avoid: Rect[] = [],
  gap = 56,
  margin = 12,
): { x: number; y: number; side: Side } {
  const seen = clip(frame, view);
  const midY = seen.y + seen.h / 2 - caption.h / 2;
  const midX = seen.x + seen.w / 2 - caption.w / 2;
  const options: { x: number; y: number; side: Side }[] = [
    { x: frame.x + frame.w + gap, y: midY, side: 'right' },
    { x: frame.x - gap - caption.w, y: midY, side: 'left' },
    { x: midX, y: frame.y + frame.h + gap, side: 'below' },
    { x: midX, y: frame.y - gap - caption.h, side: 'above' },
  ];
  const fit = (option: { x: number; y: number }) => ({
    x: Math.min(Math.max(option.x, margin), view.w - caption.w - margin),
    y: Math.min(Math.max(option.y, margin), view.h - caption.h - margin),
  });
  for (const option of options) {
    const { x, y } = fit(option);
    // Beside the frame the caption may slide along it, never away from it.
    const across = option.side === 'right' || option.side === 'left' ? x - option.x : y - option.y;
    if (Math.abs(across) > 1) continue;
    const box = { x, y, w: caption.w, h: caption.h };
    if (overlaps(box, frame) || avoid.some((each) => overlaps(box, each))) continue;
    return { x, y, side: option.side };
  }
  return { ...fit({ x: seen.x + 12, y: seen.y + 12 }), side: 'inside' };
}

/** The curved path of the arrow from the caption to the frame: from the middle of the caption's
 *  edge that faces the frame to the nearest point of the frame's edge, bending once, with its
 *  head. None when the caption stands inside the frame. */
export function arrow(caption: Rect, frame: Rect, side: Side, gap = 6) {
  if (side === 'inside') return undefined;
  const at = (x: number, y: number) => `${Math.round(x)} ${Math.round(y)}`;
  const along = (from: number, start: number, size: number) =>
    Math.min(Math.max(from, start + Math.min(14, size / 2)), start + size - Math.min(14, size / 2));
  let start: [number, number];
  let end: [number, number];
  if (side === 'right' || side === 'left') {
    const y = caption.y + caption.h / 2;
    start = [side === 'right' ? caption.x : caption.x + caption.w, y];
    end = [side === 'right' ? frame.x + frame.w + gap : frame.x - gap, along(y, frame.y, frame.h)];
  } else {
    const x = caption.x + caption.w / 2;
    start = [x, side === 'below' ? caption.y : caption.y + caption.h];
    end = [along(x, frame.x, frame.w), side === 'below' ? frame.y + frame.h + gap : frame.y - gap];
  }
  // One bend: a hand-drawn stroke, not a rule.
  const [sx, sy] = start;
  const [ex, ey] = end;
  const length = Math.hypot(ex - sx, ey - sy) || 1;
  const bend = Math.min(28, length / 3);
  const cx = (sx + ex) / 2 + ((ey - sy) / length) * bend;
  const cy = (sy + ey) / 2 - ((ex - sx) / length) * bend;
  const angle = Math.atan2(ey - cy, ex - cx);
  const wing = (turn: number) =>
    at(ex - 10 * Math.cos(angle + turn), ey - 10 * Math.sin(angle + turn));
  return {
    line: `M ${at(sx, sy)} Q ${at(cx, cy)} ${at(ex, ey)}`,
    head: `M ${wing(0.45)} L ${at(ex, ey)} L ${wing(-0.45)}`,
  };
}

/** The corner of the window for the guide's panel: bottom left, after the client's rail, unless
 *  it would cover one of `avoid` (the frame, the demo panel's open sheet) and bottom right would
 *  not. */
export function corner(
  dock: { w: number; h: number },
  view: { w: number; h: number },
  avoid: Rect[],
  left = 76,
  margin = 16,
): 'left' | 'right' {
  const y = view.h - margin - dock.h;
  const at = (x: number) => ({ x, y, w: dock.w, h: dock.h });
  const free = (box: Rect) => !avoid.some((each) => overlaps(box, grow(each, 8)));
  if (free(at(left))) return 'left';
  return free(at(view.w - margin - dock.w)) ? 'right' : 'left';
}
