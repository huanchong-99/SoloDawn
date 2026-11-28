// A row that scrolls sideways and hides its scrollbar, such as the chips of the task strip: a
// wheel that goes up and down moves it, and it knows which of its edges hide more of it.

/** Turns a wheel that goes up and down over the row into its sideways scroll, while the row
 *  holds more than it shows. A wheel that goes sideways is left to the browser. */
export function wheelSideways(event: WheelEvent): void {
  const row = event.currentTarget as HTMLElement;
  if (row.scrollWidth <= row.clientWidth) return;
  if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return;
  row.scrollLeft += event.deltaY;
  event.preventDefault();
}

type Row = Pick<HTMLElement, 'scrollLeft' | 'scrollWidth' | 'clientWidth'>;

/** The edges of the row that hide more of it: `start`, `end`, `start end`, or nothing when all
 *  of it shows. A last pixel that a rounded width leaves over hides nothing. */
export function hiddenEdges(row: Row): string {
  const start = row.scrollLeft > 0;
  const end = row.scrollLeft + row.clientWidth < row.scrollWidth - 1;
  return [start && 'start', end && 'end'].filter(Boolean).join(' ');
}
