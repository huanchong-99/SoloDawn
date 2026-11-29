import { t, type Key } from './prefs.svelte';

/** Whether another tab of this browser is the active one. This tab then holds no connection and
 *  reads nothing, which says nothing about whether a computer can be reached. */
export const tab = $state({ other: false });

/** The text for what cannot be reached: in an inactive tab, that the tab is not the active one,
 *  in `other`'s words (the group's by default). */
export const awayText = (key: Key, other: Key = 'chat.otherTab') => t(tab.other ? other : key);
