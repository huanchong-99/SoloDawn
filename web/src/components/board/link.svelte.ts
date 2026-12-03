import { getContext, setContext } from 'svelte';

const key = Symbol('task-link');

/** The task a board address names (`?task=`), until its entry has opened and taken the focus
 *  once. The address keeps the parameter; a card that moves to another group afterwards mounts
 *  again without opening or taking the focus. */
export class TaskLink {
  target = $state<string>();

  constructor(target: string | undefined) {
    this.target = target;
  }
}

export const provideTaskLink = (link: TaskLink) => setContext(key, link);
export const taskLink = () => getContext<TaskLink | undefined>(key);
