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
  /** Where the scroller stood at the last look. */
  #last = 0;
  #frame = 0;
  /** It has been at its end once: what is there when it opens is not scrolled to. */
  #settled = false;

  /** For the scroller; its one child is what grows. */
  readonly attach = (scroller: HTMLElement) => {
    this.#scroller = scroller;
    const keep = () => this.#keep();
    const sizes = new ResizeObserver(keep);
    sizes.observe(scroller);
    sizes.observe(scroller.firstElementChild!);
    const changes = new MutationObserver(keep);
    changes.observe(scroller, { childList: true, subtree: true });
    const scrolled = () => this.#look();
    scroller.addEventListener('scroll', scrolled, { passive: true });
    return () => {
      cancelAnimationFrame(this.#frame);
      sizes.disconnect();
      changes.disconnect();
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

  // Sees whether the person has moved the scroller. The browser moves it up as well when what is in
  // it gets shorter, as when "Working" goes, but only ever to the new end: up to anywhere else is
  // the person's. What is added next hides where that end was, and several changes can come between
  // two frames, so the look is at each change and not only at each scroll. The end is taken again
  // only when the person comes back down to it.
  #look() {
    const { scrollTop } = this.#scroller!;
    const left = this.#left;
    const by = scrollTop - this.#last;
    this.#last = scrollTop;
    if (by > 0 && left < near) this.on = true;
    else if (by < 0 && left > 1) this.on = false;
    this.away = !this.on && left > far;
  }

  #keep() {
    cancelAnimationFrame(this.#frame);
    this.#look();
    const scroller = this.#scroller!;
    const height = scroller.clientHeight;
    if (!height || !this.on) return;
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
