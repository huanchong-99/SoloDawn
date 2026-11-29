// The keys of the area `board`, for the type checker (texts.ts).
import type texts from './board.en.json';

declare module './texts' {
  interface Areas {
    board: typeof texts;
  }
}
