// Keeps a scroller at its end while what is in it grows, as long as the person is there, and where
// they read when they are not.
import { prefersReducedMotion } from 'svelte/motion';

/** This close to the end counts as there. */
const near = 16;
/** This far from it, a way back is offered. */
const far = 60;

export class Follow {
  /** The person is at the end: it stays in view. */
  on = $state(true);
  /** The person has read back, so far that the end is out of sight. */
  away = $state(false);
  #scroller?: HTMLElement;
  /** Where the scroller stood, and how tall its content was, at the last look. */
  #last = 0;
  #tall = 0;
  #frame = 0;
  /** It has been at its end once: what is there when it opens is not scrolled to. */
  #settled = false;

  /** For the scroller; its one child is what grows. */
  readonly attach = (scroller: HTMLElement) => {
    this.#scroller = scroller;
    const sizes = new ResizeObserver(() => this.#keep());
    sizes.observe(scroller);
    sizes.observe(scroller.firstElementChild!);
    const scrolled = () => this.#scrolled();
    scroller.addEventListener('scroll', scrolled, { passive: true });
    return () => {
      cancelAnimationFrame(this.#frame);
      sizes.disconnect();
      scroller.removeEventListener('scroll', scrolled);
    };
  };

  get #left() {
    const { scrollHeight, clientHeight, scrollTop } = this.#scroller!;
    return scrollHeight - clientHeight - scrollTop;
  }

  /** Lets the end go, as when the person opens something to read. */
  leave() {
    this.on = false;
  }

  /** Back to the end. */
  toEnd() {
    this.on = true;
    this.away = false;
    this.#keep();
  }

  /** Something is about to be drawn above what is read, which stays in its place. */
  async above(drawn: Promise<void>) {
    const scroller = this.#scroller;
    if (!scroller) return;
    const { scrollHeight } = scroller;
    await drawn;
    scroller.scrollTop += scroller.scrollHeight - scrollHeight;
  }

  #look() {
    const { scrollTop, scrollHeight } = this.#scroller!;
    this.#last = scrollTop;
    this.#tall = scrollHeight;
  }

  // A scroll up is the person's, whatever is under way, unless the content changed its height: the
  // browser moves the scroller up itself when its end gets shorter, as when "Working" gives way to
  // the first line of a paragraph. The end is taken again only when the person comes back to it.
  #scrolled() {
    const { scrollTop, scrollHeight } = this.#scroller!;
    const up = scrollTop < this.#last && scrollHeight === this.#tall;
    const left = this.#left;
    this.#look();
    if (left <= 1 || (!up && left < near)) this.on = true;
    else if (up) this.on = false;
    this.away = !this.on && left > far;
  }

  #keep() {
    cancelAnimationFrame(this.#frame);
    this.#look();
    const scroller = this.#scroller!;
    const height = scroller.clientHeight;
    if (!height) return;
    if (!this.on) {
      this.away = this.#left > far;
      return;
    }
    if (prefersReducedMotion.current || !this.#settled || this.#left > height * 1.5) {
      this.#settled = true;
      scroller.scrollTop = scroller.scrollHeight;
    } else this.#glide();
  }

  #glide() {
    const left = this.#left;
    if (!this.on || left < 1) return;
    this.#scroller!.scrollTop += Math.max(1, left * 0.16);
    this.#frame = requestAnimationFrame(() => this.#glide());
  }
}
