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

/** "Chrome · macOS" from a user agent; "Browser" stands for a browser it does not name. */
export const browserLabel = (ua: string) =>
  [first(browsers, ua) ?? 'Browser', first(systems, ua)].filter(Boolean).join(' · ');
