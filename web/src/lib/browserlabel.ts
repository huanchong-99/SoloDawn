// The name a browser gives itself when it pairs: which browser on which system, read from its user
// agent (planning/contracts/envelope.md section 2: a device's `name` is a label).

// The first match wins: Edge and most others also say Chrome, iOS says "like Mac OS X", Android
// says Linux.
const browsers: [RegExp, string][] = [
  [/Edg/, 'Edge'],
  [/Firefox|FxiOS/, 'Firefox'],
  [/Chrome|CriOS/, 'Chrome'],
  [/Safari/, 'Safari'],
];
const systems: [RegExp, string][] = [
  [/iPhone|iPad/, 'iOS'],
  [/Android/, 'Android'],
  [/Mac OS X/, 'macOS'],
  [/Windows/, 'Windows'],
  [/Linux/, 'Linux'],
];

const first = (list: [RegExp, string][], ua: string) => list.find(([test]) => test.test(ua))?.[1];

/** The browser of a user agent; "Browser" stands for one it does not name. */
export const browserOf = (ua: string) => first(browsers, ua) ?? 'Browser';

/** The system of a user agent, empty when it names none. */
export const systemOf = (ua: string) => first(systems, ua) ?? '';

/** "Chrome · macOS" from a user agent. */
export const browserLabel = (ua: string) =>
  [browserOf(ua), systemOf(ua)].filter(Boolean).join(' · ');
