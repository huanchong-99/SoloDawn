// The keys of the area `live`, for the type checker (texts.ts).
import type texts from './live.en.json';

declare module './texts' {
  interface Areas {
    live: typeof texts;
  }
}
