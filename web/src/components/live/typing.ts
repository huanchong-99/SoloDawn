// Writes out words that have just arrived, one after the other. They are drawn already and only
// come into view, so nothing that can be read, or is selected, is ever drawn again.

/** A word takes this long, and a pause at the end of a clause or a sentence more. */
const pace = 42;
const pauses = [
  [/[。！？!?]\s*$|\.\s*$/, 130],
  [/[，；：,;:]\s*$/, 60],
] as const;
/** Longer texts write several words at a time, so that they take about this many steps. */
const most = 60;
/** How long a text that was replaced stays, struck through, before the new one is written. */
const struck = 620;
/** How long after one change the next one begins. */
const apart = 380;

const cutter = new Intl.Segmenter(undefined, { granularity: 'word' });
const mark = /^[\p{P}\s]+$/u;

/** The words of a text, each with the marks and spaces after it. */
export function words(text: string) {
  const out: string[] = [];
  for (const { segment } of cutter.segment(text))
    if (out.length && mark.test(segment)) out[out.length - 1] += segment;
    else out.push(segment);
  return out;
}

const pause = (text: string) => pauses.find(([end]) => end.test(text))?.[1] ?? 0;

function split(text: Text) {
  const made = words(text.data).map((each) => {
    const span = document.createElement('span');
    span.textContent = each;
    span.className = 'word';
    return span;
  });
  text.replaceWith(...made);
  return made;
}

/** Splits the texts under an element into words, and takes them out of view with the elements that
 *  hold them. */
function hide(root: HTMLElement) {
  const holders = [...root.querySelectorAll('*')];
  const walk = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
  const texts: Text[] = [];
  while (walk.nextNode()) texts.push(walk.currentNode as Text);
  const parts = texts.filter(({ data }) => data.trim()).flatMap(split);
  for (const each of [...holders, ...parts]) each.classList.add('unwritten');
  return parts;
}

/** Brings a word into view, and the elements it stands in. */
function show(part: HTMLElement, root: HTMLElement) {
  for (let at = part; at !== root; at = at.parentElement!) at.classList.remove('unwritten');
}

/** Something that is being written out: `finish` shows what is left at once, `stop` ends it as it
 *  is, for words that are gone from the page. */
export interface Writing {
  finish(): void;
  stop(): void;
}

/** Writes out the text of an element that has just been drawn, with a pen after its last word, and
 *  calls `done` at its end. */
export function write(root: HTMLElement, done: () => void): Writing {
  const parts = hide(root);
  const each = Math.ceil(parts.length / most);
  const pen = document.createElement('i');
  pen.className = 'pen';
  let next = 0;
  let timer = 0;
  function put(count: number) {
    for (const part of parts.slice(next, next + count)) show(part, root);
    next = Math.min(parts.length, next + count);
    if (next < parts.length) return parts[next - 1].after(pen);
    pen.remove();
    for (const left of root.querySelectorAll('.unwritten')) left.classList.remove('unwritten');
    done();
  }
  function step() {
    put(each);
    if (next < parts.length)
      timer = window.setTimeout(step, pace + pause(parts[next - 1].textContent!));
  }
  step();
  return {
    finish() {
      clearTimeout(timer);
      if (next < parts.length) put(parts.length);
    },
    stop: () => clearTimeout(timer),
  };
}

/** Writes out a change where it stands: what was there (`data-was`) is struck through and goes,
 *  then the new words are written. */
function change(mark: HTMLElement, wait: number) {
  const old = document.createElement('del');
  old.className = 'old';
  old.textContent = mark.dataset.was!;
  mark.before(old);
  mark.classList.add('unwritten');
  let writing: Writing | undefined;
  const timers = [
    window.setTimeout(() => old.classList.add('going'), wait),
    window.setTimeout(
      () => {
        old.remove();
        mark.classList.remove('unwritten');
        writing = write(mark, () => {});
      },
      wait + (old.textContent ? struck : 0),
    ),
  ];
  return () => {
    timers.forEach(clearTimeout);
    writing?.stop();
  };
}

/** Writes out the changes of a page, the first ones one after the other; what they replace stays
 *  until its turn. Any more are there at once. Returns what ends it, for words that are gone from
 *  the page. */
export function rewrite(marks: HTMLElement[]) {
  const stops = marks.slice(0, 8).map((mark, i) => change(mark, i * apart));
  return () => stops.forEach((stop) => stop());
}
