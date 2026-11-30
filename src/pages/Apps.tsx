import { For, Show, createMemo, createSignal } from 'solid-js';
import { api, type AppInfo } from '../api';
import { Icon, Pill, Switch, createPoller } from '../components/ui';
import { fmtTime, pkgShort, reasonLabels } from '../format';
import { navigate } from '../router';

export default function Apps() {
  const p = createPoller(() => api.apps(), 6000);
  const [q, setQ] = createSignal('');
  const [busy, setBusy] = createSignal('');
  const [err, setErr] = createSignal('');

  const rows = createMemo<AppInfo[]>(() => {
    const list = p.data()?.apps ?? [];
    const query = q().trim().toLowerCase();
    if (!query) return list;
    return list.filter(
      (a) =>
        a.title.toLowerCase().includes(query) ||
        a.pkgId.toLowerCase().includes(query) ||
        a.ownerUid.toLowerCase().includes(query),
    );
  });

  const check = async (pkgId: string) => {
    setBusy(pkgId);
    setErr('');
    try {
      await api.check(pkgId);
      await p.reload();
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy('');
    }
  };

  const toggleTrack = async (a: AppInfo, enabled: boolean) => {
    setBusy(a.pkgId);
    setErr('');
    try {
      await api.tracking(a.pkgId, { enabled });
      await p.reload();
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy('');
    }
  };

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">应用</h1>
          <div class="page-sub">已安装应用、支持性与可追踪镜像</div>
        </div>
        <div class="top-actions">
          <input
            class="input"
            style={{ width: '240px' }}
            placeholder="搜索名称 / 包 ID / owner"
            value={q()}
            onInput={(e) => setQ(e.currentTarget.value)}
          />
          <button class="btn" onClick={() => p.reload()} disabled={p.loading()}>
            <Icon name="refresh" /> 刷新
          </button>
        </div>
      </div>

      <Show when={p.error() || err()}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {p.error() || err()}
        </div>
      </Show>

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>应用</th>
              <th>版本</th>
              <th>Owner</th>
              <th>镜像</th>
              <th>追踪</th>
              <th>支持性</th>
              <th>候选</th>
              <th>最近检查</th>
              <th />
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(a) => (
                <tr style={{ cursor: 'pointer' }} onClick={() => navigate(`/apps/${a.pkgId}`)}>
                  <td>
                    <div class="row">
                      <div
                        style={{
                          width: '30px',
                          height: '30px',
                          'border-radius': '8px',
                          display: 'grid',
                          'place-items': 'center',
                          background: 'linear-gradient(135deg, rgba(91,140,255,.35), rgba(56,214,196,.25))',
                          'font-weight': 700,
                          flex: 'none',
                        }}
                      >
                        {(a.title || a.pkgId).slice(0, 1).toUpperCase()}
                      </div>
                      <div>
                        <div class="cell-title">{a.title || pkgShort(a.pkgId)}</div>
                        <div class="cell-sub">{pkgShort(a.pkgId)}</div>
                      </div>
                    </div>
                  </td>
                  <td class="mono">{a.version || '—'}</td>
                  <td class="muted">{a.ownerUid || '—'}</td>
                  <td class="mono">{a.imageCount}</td>
                  <td onClick={(e) => e.stopPropagation()}>
                    <Show when={a.supported} fallback={<span class="muted">—</span>}>
                      <Switch
                        checked={a.tracked}
                        disabled={busy() === a.pkgId}
                        onChange={(v) => toggleTrack(a, v)}
                      />
                    </Show>
                    <Show when={a.needsSource > 0}>
                      <div class="cell-sub" style={{ color: 'var(--warn)' }}>{a.needsSource} 个待配置源</div>
                    </Show>
                  </td>
                  <td>
                    <Show
                      when={a.supported}
                      fallback={
                        <Pill tone="warn">{reasonLabels[a.unsupportedReason ?? ''] ?? a.unsupportedReason ?? '不支持'}</Pill>
                      }
                    >
                      <Pill tone="ok">支持</Pill>
                    </Show>
                  </td>
                  <td>
                    <Show when={a.candidateId} fallback={<span class="muted">—</span>}>
                      <Pill tone="info">{a.candidateVersion}</Pill>
                    </Show>
                  </td>
                  <td class="muted">{a.lastCheckAt ? fmtTime(a.lastCheckAt) : '从未'}</td>
                  <td>
                    <div class="row" style={{ 'justify-content': 'flex-end' }}>
                      <button
                        class="btn btn-sm"
                        disabled={!a.supported || !a.tracked || busy() === a.pkgId}
                        onClick={(e) => {
                          e.stopPropagation();
                          check(a.pkgId);
                        }}
                      >
                        <Show when={busy() === a.pkgId} fallback={<Icon name="check" size={14} />}>
                          <span class="spin" />
                        </Show>
                        检查
                      </button>
                      <button
                        class="btn btn-ghost btn-sm"
                        onClick={(e) => {
                          e.stopPropagation();
                          navigate(`/apps/${a.pkgId}`);
                        }}
                      >
                        详情 <Icon name="arrow" size={14} />
                      </button>
                    </div>
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <div class="empty">没有匹配的应用。</div>
        </Show>
      </div>

      <div class="row wrap" style={{ 'margin-top': '14px', gap: '8px' }}>
        <Pill tone="ok">支持</Pill>
        <span class="muted" style={{ 'margin-right': '14px' }}>可追踪并可重打包</span>
        <Pill tone="warn">不支持</Pill>
        <span class="muted">
          原因：{Object.values(reasonLabels).join('、')}
        </span>
      </div>
    </div>
  );
}
