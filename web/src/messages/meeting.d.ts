// The keys of the area `meeting`, for the type checker (texts.ts).
import type texts from './meeting.en.json';

declare module './texts' {
  interface Areas {
    meeting: typeof texts;
  }
}
