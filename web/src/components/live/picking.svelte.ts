// Which words of an AI's work a person is about to correct, for the whole live page: one place at
// a time.
import type { LiveStep } from '../../lib/live_shapes';
import type { Picked } from './pick';

export class Picking {
  /** What 「这里不对」 is offered for: words that are selected, or the `thing` that is pointed at. */
  offer = $state.raw<Picked & { thing?: Element }>();
  /** What the person is writing about: the step, and its words. */
  open = $state.raw<{ step: LiveStep; quote: string }>();

  /** The words must stay as they are: they are selected, or being written about. */
  get holds() {
    return this.open !== undefined || (this.offer !== undefined && !this.offer.thing);
  }
}
