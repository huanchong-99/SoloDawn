// The keys of the area `account`, for the type checker (texts.ts).
import type texts from './account.en.json';

declare module './texts' {
  interface Areas {
    account: typeof texts;
  }
}
