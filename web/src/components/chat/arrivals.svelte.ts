/** Counts the times a list grew: each new item that waits for the person, not those it had when
 *  the chat opened, nor those that left. */
export class Arrivals {
  count = $state(0);
  #seen: number;

  constructor(seen: number) {
    this.#seen = seen;
  }

  see(n: number): void {
    if (n > this.#seen) this.count++;
    this.#seen = n;
  }
}
