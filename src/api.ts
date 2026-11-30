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
  provider: string;
  demo: boolean;
  version: string;
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string, string> = { 'X-Updater-Request': '1' };
  if (init?.body) headers['Content-Type'] = 'application/json';
  const res = await fetch(path, { ...init, headers: { ...headers, ...(init?.headers as any) } });
  const text = await res.text();
  let data: any = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = text;
  }
  if (!res.ok) throw new Error((data && data.error) || `HTTP ${res.status}`);
  return data as T;
}

export const api = {
  health: () => req<any>('/api/healthz'),
  me: () => req<any>('/api/me'),
  apps: () => req<{ apps: AppInfo[] }>('/api/apps'),
  app: (pkgId: string) =>
    req<{ app: AppInfo; images: ImageInfo[]; updates: UpdateInfo[] }>(`/api/apps/${encodeURIComponent(pkgId)}`),
  refresh: () => req<any>('/api/apps/refresh', { method: 'POST' }),
  checkAll: () => req<any>('/api/check', { method: 'POST' }),
  check: (pkgId: string) => req<any>(`/api/apps/${encodeURIComponent(pkgId)}/check`, { method: 'POST' }),
  tracking: (pkgId: string, body: { enabled?: boolean; autoApply?: boolean }) =>
    req<any>(`/api/apps/${encodeURIComponent(pkgId)}/tracking`, { method: 'PATCH', body: JSON.stringify(body) }),
  image: (pkgId: string, id: number, body: any) =>
    req<any>(`/api/apps/${encodeURIComponent(pkgId)}/images/${id}`, { method: 'PUT', body: JSON.stringify(body) }),
  updates: (state?: string) => req<{ updates: UpdateInfo[] }>(`/api/updates${state ? `?state=${state}` : ''}`),
  diff: (id: string) =>
    req<{ update: UpdateInfo; changes: Changes; risk: string }>(`/api/updates/${id}/diff`),
  build: (id: string) => req<any>(`/api/updates/${id}/build`, { method: 'POST' }),
  approve: (id: string) => req<any>(`/api/updates/${id}/approve`, { method: 'POST' }),
  apply: (id: string) => req<any>(`/api/updates/${id}/apply`, { method: 'POST' }),
  cancel: (id: string) => req<any>(`/api/updates/${id}/cancel`, { method: 'POST' }),
  retry: (id: string) => req<any>(`/api/updates/${id}/retry`, { method: 'POST' }),
  rollback: (id: string) => req<any>(`/api/updates/${id}/rollback`, { method: 'POST' }),
  history: () => req<{ updates: UpdateInfo[] }>('/api/history'),
  audit: () => req<{ audit: AuditRow[] }>('/api/audit'),
  settings: () => req<Settings>('/api/settings'),
  saveSettings: (body: any) => req<any>('/api/settings', { method: 'PUT', body: JSON.stringify(body) }),
  verify: () => req<any>('/api/setup/verify', { method: 'POST' }),
  task: (id: string) => req<TaskInfo>(`/api/tasks/${id}`),
};
