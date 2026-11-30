import { createSignal } from 'solid-js';

const [hash, setHash] = createSignal(normalize(window.location.hash));

function normalize(h: string): string {
  if (!h || h === '#') return '/';
  return h.startsWith('#') ? h.slice(1) : h;
}

window.addEventListener('hashchange', () => setHash(normalize(window.location.hash)));

export function route() {
  return hash();
}

export function navigate(path: string) {
  if (normalize(window.location.hash) === path) return;
  window.location.hash = path;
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
