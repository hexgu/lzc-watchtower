export function fmtTime(unix?: number): string {
  if (!unix) return '—';
  const d = new Date(unix * 1000);
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function fmtIso(unix?: number): string {
  if (!unix) return '';
  return new Date(unix * 1000).toISOString();
}

export function fmtBytes(n?: number): string {
  if (!n || n <= 0) return '—';
  const units = ['B', 'KB', 'MB', 'GB'];
  let v = n;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(v >= 10 || i === 0 ? 0 : 1)} ${units[i]}`;
}

export function shortSha(sha?: string): string {
  if (!sha) return '—';
  const s = sha.replace('sha256:', '');
  return s.slice(0, 12);
}

export const stateLabels: Record<string, string> = {
  AVAILABLE: '可更新',
  APPROVED: '已批准',
  BUILDING: '构建中',
  BUILT: '已构建',
  INSTALLING: '安装中',
  VERIFYING: '校验中',
  DONE: '已完成',
  DEGRADED: '降级',
  FAILED: '失败',
  CANCELED: '已取消',
  DISMISSED: '已忽略',
  UP_TO_DATE: '已是最新',
};

export const reasonLabels: Record<string, string> = {
  no_source: '无本地 LPK',
  embedded_image: '内嵌镜像',
  templated: '模板化镜像',
  multi_instance: '多实例',
  self: '更新器自身',
  invalid_lpk: 'LPK 无效',
  invalid_ref: '镜像引用无效',
  read_error: '读取失败',
  no_upstream: '无上游镜像源',
};

export const policyLabels: Record<string, string> = {
  channel: '跟随浮动 Tag',
  digest: '按 digest',
  semver: '语义版本',
  dated: '时间戳发行版',
  regex: '正则',
  pinned: '固定不更新',
};

export const riskLabels: Record<string, string> = {
  low: '低风险',
  medium: '中风险',
  high: '高风险（跨 major）',
};

export function stateTone(state: string): 'ok' | 'info' | 'warn' | 'danger' | 'muted' {
  switch (state) {
    case 'DONE':
      return 'ok';
    case 'AVAILABLE':
    case 'APPROVED':
    case 'BUILT':
      return 'info';
    case 'BUILDING':
    case 'INSTALLING':
    case 'VERIFYING':
      return 'warn';
    case 'FAILED':
    case 'DEGRADED':
      return 'danger';
    case 'CANCELED':
    case 'DISMISSED':
    default:
      return 'muted';
  }
}

export function pkgShort(pkgId: string): string {
  return pkgId.replace('cloud.lazycat.app.', '');
}
