import { untrack } from 'svelte';

type Card = { id: string; seq: number };

/** Counts the cards that came to wait for the person after the group was read. Until the group is
 *  live its rows are still arriving, so nothing counts; when it first is, what waits then is the
 *  baseline, with the group's cursor. After that a card counts once, when its id is new and its
 *  row is newer than that cursor: a page of older messages brings cards that waited all along. */
export class Arrivals {
  count = $state(0);
  #seen = new Set<string>();
  #floor: number | undefined;

  see(live: boolean, cards: readonly Card[], cursor: number): void {
    if (this.#floor === undefined) {
      if (!live) return;
      this.#floor = cursor;
    } else if (cards.some((card) => this.#fresh(card))) {
      untrack(() => this.count++);
    }
    this.#seen = new Set(cards.map((card) => card.id));
  }

  #fresh(card: Card): boolean {
    return !this.#seen.has(card.id) && card.seq > this.#floor!;
  }
}
