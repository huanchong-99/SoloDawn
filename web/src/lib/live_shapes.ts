// The wire types of live work (contracts/live.md), mirroring internal/proto/live.go: the steps of
// an AI's work, the frames that carry them, and what a correction adds to a message. They are read
// by the rules of proto.ts, which takes these schemas into its unions; so this file imports nothing
// from it and names the three primitives it needs again.
import * as v from 'valibot';

const str = v.string();
const int = v.pipe(v.number(), v.safeInteger());
const Id = v.pipe(str, v.regex(/^[A-Za-z0-9_-]{21}[AQgw]$/));

/** One step of an AI's work. `k` says what it is and so which of the optional fields it has (the
 *  table of section 2); skip a step whose `k` you do not know. `n` is its time, its order and, with
 *  `ai`, its key. `more` (the output, the diff or the document) is in the answer about one step
 *  alone; elsewhere `has` says that there is one. */
export const LiveStep = v.object({
  n: int,
  ai: Id,
  task: v.optional(Id),
  k: str,
  text: v.optional(str),
  act: v.optional(str),
  ok: v.optional(v.boolean()),
  add: v.optional(int),
  del: v.optional(int),
  msg: v.optional(Id),
  msgs: v.optional(v.array(Id)),
  edits: v.optional(int),
  more: v.optional(str),
  has: v.optional(v.literal(true)),
});
export type LiveStep = v.InferOutput<typeof LiveStep>;

const steps = v.array(LiveStep);

/** What a host sends the home. A browser neither sends nor receives it; the schema is here because
 *  every wire example is read by both test suites. */
export const LivePut = v.object({ t: v.literal('live.put'), id: int, g: Id, steps });
export type LivePut = v.InferOutput<typeof LivePut>;

/** Turns the `live` push of a group on or off for this connection. */
export const LiveWatch = v.object({
  t: v.literal('live.watch'),
  id: int,
  g: Id,
  on: v.boolean(),
});
export type LiveWatch = v.InferOutput<typeof LiveWatch>;

const Success = { re: int, ok: v.literal(true), err: v.optional(v.never()) };

/** The answer to `live.watch`: the user ids of the people watching the group now, each once. */
export const LiveWatching = v.object({ ...Success, who: v.array(str) });
export type LiveWatching = v.InferOutput<typeof LiveWatching>;

/** The push to who watches a group: new steps; or no steps, and `who` when the people watching
 *  have changed. */
export const Live = v.object({
  t: v.literal('live'),
  g: Id,
  steps,
  who: v.optional(v.array(str)),
});
export type Live = v.InferOutput<typeof Live>;

/** Asks for a page of the steps of one AI, newest first: of one `task`, of one kind `k`, older than
 *  `before` unless that is 0. With `n` it asks for that one step whole, with `before` 0 and `limit`
 *  1. */
export const LiveRead = v.object({
  t: v.literal('live.read'),
  id: int,
  g: Id,
  ai: Id,
  task: v.optional(Id),
  k: v.optional(str),
  n: v.optional(int),
  before: int,
  limit: int,
});
export type LiveRead = v.InferOutput<typeof LiveRead>;

/** The answer to `live.read`; `more` says that older steps remain. */
export const LiveSteps = v.object({
  t: v.literal('live.steps'),
  ...Success,
  steps,
  more: v.boolean(),
});
export type LiveSteps = v.InferOutput<typeof LiveSteps>;

/** The place in an AI's work that a message corrects: the step `n`, the path of the document when
 *  that step is a version of one, and the words that are wrong. */
export const TextAt = v.object({ n: int, doc: v.optional(str), quote: str });
export type TextAt = v.InferOutput<typeof TextAt>;

/** How far the AI is with a correction (section 6): `got`, `done` or `stopped`. `n` is the step
 *  that says so, `edits` how many edits the turns made that had it and have ended. */
export const Fix = v.object({ s: str, n: int, edits: v.optional(int) });
export type Fix = v.InferOutput<typeof Fix>;
