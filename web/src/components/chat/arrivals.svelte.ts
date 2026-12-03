/** Counts the cards that came to wait for the person: each id not seen before, not those it had
 *  when the chat opened, nor those that left. One that leaves as another comes still counts. */
export class Arrivals {
  count = $state(0);
  #seen: Set<string>;

  constructor(ids: readonly string[]) {
    this.#seen = new Set(ids);
  }

  see(ids: readonly string[]): void {
    if (ids.some((id) => !this.#seen.has(id))) this.count++;
    this.#seen = new Set(ids);
  }
}
