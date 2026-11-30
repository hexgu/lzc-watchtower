import { createSignal } from 'solid-js';

function normalize(h: string): string {
  if (!h || h === '#') return '/';
  return h.startsWith('#') ? h.slice(1) : h;
}

const initialHash = typeof window !== 'undefined' ? normalize(window.location.hash) : '/';
const [hash, setHash] = createSignal(initialHash);

if (typeof window !== 'undefined') {
  window.addEventListener('hashchange', () => setHash(normalize(window.location.hash)));
}

export function route() {
  return hash();
}

export function navigate(path: string) {
  if (typeof window === 'undefined') return;
  if (normalize(window.location.hash) === path) return;
  const apply = () => {
    window.location.hash = path;
    window.scrollTo({ top: 0, behavior: 'auto' });
  };
  const reduced =
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const doc = document as Document & { startViewTransition?: (cb: () => void) => void };
  if (!reduced && typeof doc.startViewTransition === 'function') {
    doc.startViewTransition(apply);
  } else {
    apply();
  }
}

export interface Parsed {
  segment: string;
  param?: string;
}

export function parseRoute(path: string): Parsed {
  const parts = path.split('/').filter(Boolean);
  if (parts.length === 0) return { segment: 'overview' };
  if (parts[0] === 'apps') return { segment: 'apps', param: parts[1] };
  if (parts[0] === 'updates') return { segment: 'updates', param: parts[1] };
  return { segment: parts[0] };
}
