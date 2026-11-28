import { describe, expect, it } from 'vitest';
import { hiddenEdges, wheelSideways } from './sideways';

/** A row 200 px wide that holds `scrollWidth` px, and a wheel over it. */
function wheel(scrollWidth: number, deltaY: number, deltaX = 0, scrollLeft = 0) {
  const row = { scrollLeft, scrollWidth, clientWidth: 200 };
  const event = new WheelEvent('wheel', { deltaY, deltaX, cancelable: true });
  Object.defineProperty(event, 'currentTarget', { value: row });
  wheelSideways(event);
  return { left: row.scrollLeft, taken: event.defaultPrevented };
}

describe('a row that scrolls sideways', () => {
  it('moves sideways by a wheel that goes up and down, and takes that wheel', () => {
    expect(wheel(900, 120)).toEqual({ left: 120, taken: true });
    expect(wheel(900, -50, 0, 300)).toEqual({ left: 250, taken: true });
    // Mostly up and down counts as up and down.
    expect(wheel(900, 40, -39)).toEqual({ left: 40, taken: true });
    expect(wheel(201, 10)).toEqual({ left: 10, taken: true });
  });

  it('leaves a sideways wheel, and any wheel over a row that shows everything, alone', () => {
    expect(wheel(900, 0, 80)).toEqual({ left: 0, taken: false });
    expect(wheel(900, 40, 40)).toEqual({ left: 0, taken: false });
    expect(wheel(900, 40, -41)).toEqual({ left: 0, taken: false });
    expect(wheel(200, 120)).toEqual({ left: 0, taken: false });
    expect(wheel(150, 120)).toEqual({ left: 0, taken: false });
  });

  it('knows which edges hide more of it', () => {
    const row = (scrollLeft: number, scrollWidth: number) =>
      hiddenEdges({ scrollLeft, scrollWidth, clientWidth: 200 });
    expect(row(0, 200)).toBe('');
    expect(row(0, 900)).toBe('end');
    expect(row(300, 900)).toBe('start end');
    expect(row(700, 900)).toBe('start');
    expect(row(1, 900)).toBe('start end');
    // A rounded width can leave a pixel over: that hides nothing.
    expect(row(0, 201)).toBe('');
    expect(row(0, 202)).toBe('end');
    expect(row(699, 900)).toBe('start');
    expect(row(698, 900)).toBe('start end');
  });
});
