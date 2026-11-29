// What a person has written in a task's card and not sent yet, by task and field, for as long as
// the page is open. The board mounts a task's entry again when the task moves to another group,
// and the card that is mounted then takes its text back from here.

/** The texts by task and field; a test's teardown, which stands for a reload, empties it. */
export const drafts = new Map<string, string>();
const key = (task: string, field: string) => `${task} ${field}`;

/** The unsent text of one field of a task's card, '' when there is none. */
export const draftOf = (task: string, field: string) => drafts.get(key(task, field)) ?? '';

/** Keeps what the field holds now; an empty field, as after a send, holds no draft. */
export function keepDraft(task: string, field: string, text: string) {
  if (text) drafts.set(key(task, field), text);
  else drafts.delete(key(task, field));
}
