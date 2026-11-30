import { describe, expect, test, vi } from 'vitest';
import { animateSpring, projectMomentum, rubberband } from '../lib/spring';

describe('spring physics helpers', () => {
  test('projectMomentum projects positive velocity forward', () => {
    const projected = projectMomentum(1000, 0.998);
    expect(projected).toBeCloseTo(499, 1);
  });

  test('rubberband applies progressive diminishing resistance past boundary', () => {
    const small = rubberband(20, 400);
    const large = rubberband(400, 400);
    expect(small).toBeGreaterThan(0);
    expect(small).toBeLessThan(20);
    expect(large).toBeGreaterThan(small);
    expect(large).toBeLessThan(400);
  });

  test('animateSpring settles immediately when prefers-reduced-motion is reduce', () => {
    const matchSpy = vi.spyOn(window, 'matchMedia').mockImplementation(
      (q) =>
        ({
          matches: q.includes('prefers-reduced-motion'),
          media: q,
          onchange: null,
          addListener() {},
          removeListener() {},
          addEventListener() {},
          removeEventListener() {},
          dispatchEvent() {
            return false;
          },
        }) as MediaQueryList,
    );

    const values: number[] = [];
    const stop = animateSpring(0, 120, (v) => values.push(v));
    stop();
    expect(values).toEqual([120]);
    matchSpy.mockRestore();
  });
});
