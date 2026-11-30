const prefersReducedMotion = (): boolean =>
  typeof window !== 'undefined' &&
  typeof window.matchMedia === 'function' &&
  window.matchMedia('(prefers-reduced-motion: reduce)').matches;

export interface SpringOptions {
  damping?: number;
  response?: number;
  initialVelocity?: number;
}

/**
 * Exponential scroll/gesture projection matching Apple's Designing Fluid Interfaces curve.
 */
export function projectMomentum(velocityPxPerSec: number, decelerationRate = 0.998): number {
  return ((velocityPxPerSec / 1000) * decelerationRate) / (1 - decelerationRate);
}

/**
 * Progressive rubber-band resistance past a boundary so edges feel physical rather than frozen.
 */
export function rubberband(overshoot: number, dimension: number, constant = 0.55): number {
  if (dimension <= 0) return 0;
  return (overshoot * dimension * constant) / (dimension + constant * Math.abs(overshoot));
}

/**
 * Interruptible damped spring animation driving compositor-friendly transforms via rAF.
 */
export function animateSpring(
  from: number,
  to: number,
  onUpdate: (value: number) => void,
  options: SpringOptions = {},
): () => void {
  if (typeof window === 'undefined' || prefersReducedMotion()) {
    onUpdate(to);
    return () => {};
  }

  const dampingRatio = options.damping ?? 1.0;
  const response = Math.max(0.08, options.response ?? 0.35);
  const stiffness = Math.pow((2 * Math.PI) / response, 2);
  const damping = (4 * Math.PI * dampingRatio) / response;

  let x = from;
  let v = options.initialVelocity ?? 0;
  let last = performance.now();
  let rafId = 0;
  let stopped = false;

  const step = (now: number) => {
    if (stopped) return;
    const dt = Math.min(0.032, Math.max(0.001, (now - last) / 1000));
    last = now;

    const displacement = x - to;
    const accel = -stiffness * displacement - damping * v;
    v += accel * dt;
    x += v * dt;

    if (Math.abs(x - to) < 0.05 && Math.abs(v) < 0.5) {
      onUpdate(to);
      return;
    }

    onUpdate(x);
    rafId = requestAnimationFrame(step);
  };

  rafId = requestAnimationFrame(step);

  return () => {
    stopped = true;
    cancelAnimationFrame(rafId);
  };
}
