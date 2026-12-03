// Prints what the processes of a failed test logged, so that a CI run shows where a node waited.
// A test stops its nets in its own after-hooks, which run before this one.
import { afterEach, beforeEach } from 'vitest';
import { takeLogs } from './nodes';

beforeEach(() => void takeLogs());

afterEach(({ task }) => {
  const logs = takeLogs();
  if (task.result?.state === 'fail') console.error(logs.join('\n'));
});
