export interface AppInfo {
  pkgId: string;
  version: string;
  ownerUid: string;
  title: string;
  icon: string;
  deployId: string;
  multiInstance: boolean;
  subdomain: string;
  domain: string;
  homepage: string;
  releaseRepo: string;
  lpkSha256: string;
  format: string;
  signed: boolean;
  supported: boolean;
  unsupportedReason?: string;
  lastSeenAt: number;
  lastCheckAt: number;
  nextCheckAt: number;
  imageCount: number;
  tracked: boolean;
  needsSource: number;
  candidateId?: string;
  candidateVersion?: string;
}

export interface ImageInfo {
  id: number;
  pkgId: string;
  service: string;
  location: string;
  originRef: string;
  currentRef: string;
  currentTag: string;
  currentDigest: string;
  checkRepo: string;
  checkTag?: string;
  pullRef: string;
  policy: string;
  policyJson?: string;
  sourceOverride: boolean;
  versionSource: boolean;
  enabled: boolean;
  autoApply: boolean;
  latestRef?: string;
  latestDigest?: string;
  status: string;
  error?: string;
  lastCheckedAt: number;
}

export interface ImageChange {
  service: string;
  location: string;
  fromRef: string;
  toRef: string;
  fromDigest?: string;
  toDigest?: string;
  majorJump: boolean;
}

export interface Changes {
  images: ImageChange[];
  fromVersion: string;
  toVersion: string;
  versionNote?: string;
}

export interface UpdateInfo {
  id: string;
  pkgId: string;
  title?: string;
  state: string;
  fromVersion: string;
  toVersion: string;
  changesJson: string;
  lpkSha256?: string;
  platformTaskId?: string;
  error?: string;
  createdAt: number;
  updatedAt: number;
  approvedAt?: number;
  appliedAt?: number;
  verifiedAt?: number;
  actorUid?: string;
}

export interface TaskInfo {
  id: string;
  updateId: string;
  platformTaskId: string;
  state: string;
  status: string;
  totalSize: number;
  downloadedSize: number;
  detail?: string;
  startedAt: number;
}

export interface AuditRow {
  id: number;
  at: number;
  actorUid: string;
  action: string;
  target: string;
  detailJson?: string;
}

export interface Settings {
  adminUid: string;
  dryRun: boolean;
  versionPolicy: string;
  checkInterval: string;
  registry: {
    mirrors: { from: string; to: string; enabled: boolean }[];
    fallbackToUpstream: boolean;
  };
  githubTokenSet: boolean;
  provider: string;
  demo: boolean;
  version: string;
}

export interface ReleaseInfo {
  tag: string;
  name: string;
  body: string;
  url: string;
  publishedAt: number;
  prerelease: boolean;
}

export interface ReleaseRate {
  limit: number;
  remaining: number;
  resetAt: number;
  authenticated: boolean;
}

export interface ReleaseNotes {
  repo: string;
  source: 'manual' | 'homepage' | 'none';
  homepage: string;
  version: string;
  status: 'ok' | 'no_repo' | 'not_found' | 'rate_limited' | 'auth_failed' | 'error';
  message?: string;
  matched: boolean;
  release?: ReleaseInfo;
  rate: ReleaseRate;
  stale: boolean;
  fetchedAt: number;
  resetAt?: number;
}

export interface AppDetailPayload {
  app: AppInfo;
  images: ImageInfo[];
  updates: UpdateInfo[];
  release: { repo: string; source: 'manual' | 'homepage' | 'none' };
}

export interface MeInfo {
  uid: string;
  role: string;
  hasInstallPermission: boolean;
  initialized: boolean;
  demo: boolean;
}

export interface HealthInfo {
  version: string;
  db: string;
  gateway: string;
  provider: string;
  dryRun: boolean;
  demo: boolean;
  time: number;
}

export interface VerifyInfo {
  gateway: string;
  lpks: boolean;
  provider: string;
  admin: {
    uid: string;
    ok: boolean;
    role?: string;
    hasInstallPermission?: boolean;
    error?: string;
  };
}

export interface WatchtowerEvent {
  type: 'apps' | 'check' | 'update' | 'task';
  data: Record<string, unknown>;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = { 'X-Updater-Request': '1' };
  if (init?.body) headers['Content-Type'] = 'application/json';
  const res = await fetch(path, { ...init, headers: { ...headers, ...(init?.headers as Record<string, string>) } });
  const text = await res.text();
  let data: unknown = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) {
    const errObj = data && typeof data === 'object' && 'error' in data ? (data as { error?: string }).error : undefined;
    throw new Error(errObj || `HTTP ${res.status}`);
  }
  return data as T;
}

export const api = {
  health: () => req<HealthInfo>('/api/healthz'),
  me: () => req<MeInfo>('/api/me'),
  apps: () => req<{ apps: AppInfo[] }>('/api/apps'),
  app: (pkgId: string) => req<AppDetailPayload>(`/api/apps/${encodeURIComponent(pkgId)}`),
  releaseNotes: (pkgId: string, version: string) =>
    req<ReleaseNotes>(`/api/apps/${encodeURIComponent(pkgId)}/release-notes?version=${encodeURIComponent(version)}`),
  setReleaseSource: (pkgId: string, repo: string) =>
    req<{ ok: boolean; repo: string }>(`/api/apps/${encodeURIComponent(pkgId)}/release-source`, {
      method: 'PUT',
      body: JSON.stringify({ repo }),
    }),
  refresh: () => req<{ ok: boolean }>('/api/apps/refresh', { method: 'POST' }),
  checkAll: () => req<{ ok: boolean; checked: number }>('/api/check', { method: 'POST' }),
  check: (pkgId: string) => req<{ ok: boolean; updateId?: string; state: string }>(`/api/apps/${encodeURIComponent(pkgId)}/check`, { method: 'POST' }),
  tracking: (pkgId: string, body: { enabled?: boolean; autoApply?: boolean }) =>
    req<{ ok: boolean }>(`/api/apps/${encodeURIComponent(pkgId)}/tracking`, { method: 'PATCH', body: JSON.stringify(body) }),
  image: (pkgId: string, id: number, body: Record<string, unknown>) =>
    req<{ ok: boolean; supported?: boolean; reason?: string }>(`/api/apps/${encodeURIComponent(pkgId)}/images/${id}`, {
      method: 'PUT',
      body: JSON.stringify(body),
    }),
  updates: (state?: string) => req<{ updates: UpdateInfo[] }>(`/api/updates${state ? `?state=${encodeURIComponent(state)}` : ''}`),
  diff: (id: string) =>
    req<{ update: UpdateInfo; changes: Changes; risk: string }>(`/api/updates/${encodeURIComponent(id)}/diff`),
  build: (id: string) => req<{ ok: boolean; sha256: string; entryCount: number; version: string }>(`/api/updates/${encodeURIComponent(id)}/build`, { method: 'POST' }),
  approve: (id: string) => req<{ ok: boolean }>(`/api/updates/${encodeURIComponent(id)}/approve`, { method: 'POST' }),
  apply: (id: string) => req<{ ok: boolean }>(`/api/updates/${encodeURIComponent(id)}/apply`, { method: 'POST' }),
  cancel: (id: string) => req<{ ok: boolean }>(`/api/updates/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  retry: (id: string) => req<{ ok: boolean }>(`/api/updates/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  rollback: (id: string) => req<{ ok: boolean }>(`/api/updates/${encodeURIComponent(id)}/rollback`, { method: 'POST' }),
  history: () => req<{ updates: UpdateInfo[] }>('/api/history'),
  audit: () => req<{ audit: AuditRow[] }>('/api/audit'),
  settings: () => req<Settings>('/api/settings'),
  saveSettings: (body: Record<string, unknown>) => req<{ ok: boolean }>('/api/settings', { method: 'PUT', body: JSON.stringify(body) }),
  verify: () => req<VerifyInfo>('/api/setup/verify', { method: 'POST' }),
  task: (id: string) => req<TaskInfo>(`/api/tasks/${encodeURIComponent(id)}`),
};

export function subscribeEvents(
  onEvent: (event: WatchtowerEvent) => void,
  onStatus?: (connected: boolean) => void,
): () => void {
  if (typeof window === 'undefined' || typeof EventSource === 'undefined') {
    return () => {};
  }
  const source = new EventSource('/api/events');
  const types: WatchtowerEvent['type'][] = ['apps', 'check', 'update', 'task'];

  source.onopen = () => onStatus?.(true);
  source.onerror = () => onStatus?.(false);

  for (const type of types) {
    source.addEventListener(type, (ev) => {
      try {
        const data = JSON.parse((ev as MessageEvent).data) as Record<string, unknown>;
        onEvent({ type, data });
      } catch {
        // Ignore malformed SSE frames.
      }
    });
  }

  return () => {
    source.close();
    onStatus?.(false);
  };
}
