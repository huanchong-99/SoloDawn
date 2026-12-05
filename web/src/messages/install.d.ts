// The keys of the area `install`, for the type checker (texts.ts).
import type texts from './install.en.json';

declare module './texts' {
  interface Areas {
    install: typeof texts;
  }
}
