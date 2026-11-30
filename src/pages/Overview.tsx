import { For, Show, createMemo, createSignal } from 'solid-js';
import { api, type AuditRow, type AppInfo, type UpdateInfo } from '../api';
import { Icon, Stat, createPoller } from '../components/ui';
import { fmtTime, pkgShort } from '../format';
import { navigate } from '../router';

export default function Overview() {
  const p = createPoller(async () => {
    const [apps, updates, audit] = await Promise.all([api.apps(), api.updates(), api.audit()]);
    return { apps: apps.apps, updates: updates.updates, audit: audit.audit };
  }, 5000);

  const [busy, setBusy] = createSignal('');

  const refresh = async () => {
    setBusy('refresh');
    try {
      await api.refresh();
      await p.reload();
    } finally {
      setBusy('');
    }
  };

  const checkAll = async () => {
    setBusy('check');
    try {
      await api.checkAll();
      await p.reload();
    } finally {
      setBusy('');
    }
  };

  const apps = createMemo<AppInfo[]>(() => p.data()?.apps ?? []);
  const updates = createMemo<UpdateInfo[]>(() => p.data()?.updates ?? []);
  const audit = createMemo<AuditRow[]>(() => p.data()?.audit ?? []);
  const available = createMemo(() => updates().filter((u) => u.state === 'AVAILABLE'));
  const updatable = createMemo(() =>
    [...available()].sort((a, b) => b.updatedAt - a.updatedAt).slice(0, 6),
  );
  const failed = createMemo(() => updates().filter((u) => u.state === 'FAILED' || u.state === 'DEGRADED'));
  const unsupported = createMemo(() => apps().filter((a) => !a.supported));
  const tracked = createMemo(() => apps().filter((a) => a.tracked).length);

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">概览</h1>
          <div class="page-sub">盯住已安装应用的镜像更新，并通过平台覆盖安装升级</div>
        </div>
        <div class="top-actions">
          <button class="btn" onClick={refresh} disabled={busy() !== ''}>
            <Show when={busy() === 'refresh'} fallback={<Icon name="refresh" />}>
              <span class="spin" />
            </Show>
            刷新清单
          </button>
          <button class="btn btn-primary" onClick={checkAll} disabled={busy() !== ''}>
            <Show when={busy() === 'check'} fallback={<Icon name="check" />}>
              <span class="spin" />
            </Show>
            立即检查
          </button>
        </div>
      </div>

      <Show when={p.error()}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {p.error()}
        </div>
      </Show>

      <div class="grid stats" style={{ 'margin-bottom': '18px' }}>
        <Stat
          label="已安装应用"
          value={apps().length}
          tone="blue"
          icon="apps"
          foot={`${tracked()} 追踪中 · ${unsupported().length} 不支持`}
        />
        <Stat label="可更新" value={available().length} tone="green" icon="update" foot="等待批准或自动应用" />
        <Stat label="失败 / 降级" value={failed().length} tone={failed().length ? 'red' : ''} icon="alert" foot="需要人工确认" />
        <Stat
          label="已完成"
          value={updates().filter((u) => u.state === 'DONE').length}
          icon="check"
          foot="历史成功安装"
        />
      </div>

      <div class="grid" style={{ 'grid-template-columns': 'minmax(0, 1.6fr) minmax(0, 1fr)' }}>
        <div class="card">
          <div class="section-head">
            <div>
              <h2 class="section-title">可更新的应用</h2>
              <div class="section-desc">有可用候选版本的应用</div>
            </div>
            <button class="btn btn-ghost btn-sm" onClick={() => navigate('/apps')}>
              全部应用 <Icon name="arrow" size={14} />
            </button>
          </div>
          <Show when={updatable().length} fallback={<div class="empty">当前没有可更新的应用，点击「立即检查」扫描新版本。</div>}>
            <div class="table-wrap">
              <table>
                <thead>
                  <tr>
                    <th>应用</th>
                    <th>版本</th>
                    <th>时间</th>
                  </tr>
                </thead>
                <tbody>
                  <For each={updatable()}>
                    {(u) => (
                      <tr style={{ cursor: 'pointer' }} onClick={() => navigate(`/updates/${u.id}`)}>
                        <td>
                          <div class="cell-title">{u.title || pkgShort(u.pkgId)}</div>
                          <div class="cell-sub">{pkgShort(u.pkgId)}</div>
                        </td>
                        <td class="mono">{u.fromVersion} → {u.toVersion}</td>
                        <td class="muted">{fmtTime(u.updatedAt)}</td>
                      </tr>
                    )}
                  </For>
                </tbody>
              </table>
            </div>
          </Show>
        </div>

        <div class="card">
          <div class="section-head">
            <div>
              <h2 class="section-title">最近事件</h2>
              <div class="section-desc">操作审计</div>
            </div>
            <button class="btn btn-ghost btn-sm" onClick={() => navigate('/audit')}>
              审计 <Icon name="arrow" size={14} />
            </button>
          </div>
          <Show when={audit().length} fallback={<div class="empty">暂无审计记录。</div>}>
            <ul class="timeline">
              <For each={audit().slice(0, 7)}>
                {(a) => (
                  <li>
                    <div>
                      <span class="cell-title">{a.action}</span> <span class="muted">· {a.target}</span>
                    </div>
                    <div class="t">{fmtTime(a.at)} · {a.actorUid || '—'}</div>
                  </li>
                )}
              </For>
            </ul>
          </Show>
        </div>
      </div>

      <Show when={apps().length === 0 && !p.loading()}>
        <div class="card" style={{ 'margin-top': '18px' }}>
          <div class="empty">
            还没有扫描到应用。确认 <code>/lpks</code> 只读挂载存在，然后点击「刷新清单」。
          </div>
        </div>
      </Show>
    </div>
  );
}
