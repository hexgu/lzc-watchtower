import { For, Show, createMemo, createSignal } from 'solid-js';
import { api } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';
import { fmtTime, pkgShort, stateLabels, stateTone } from '../format';
import { navigate } from '../router';

const filters = [
  { key: '', label: '全部' },
  { key: 'DONE', label: '已完成' },
  { key: 'FAILED', label: '失败' },
  { key: 'DEGRADED', label: '降级' },
  { key: 'CANCELED', label: '已取消' },
];

export default function History() {
  const p = createPoller(() => api.history(), 8000);
  const [filter, setFilter] = createSignal('');

  const rows = createMemo(() => {
    const list = p.data()?.updates ?? [];
    return filter() ? list.filter((u) => u.state === filter()) : list;
  });

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">历史</h1>
          <div class="page-sub">已结束的更新、安装结果与错误</div>
        </div>
        <div class="top-actions">
          <button class="btn" onClick={() => p.reload()}>
            <Icon name="refresh" /> 刷新
          </button>
        </div>
      </div>

      <div class="chips" style={{ 'margin-bottom': '16px' }}>
        <For each={filters}>
          {(f) => (
            <button
              class={filter() === f.key ? 'btn btn-sm btn-primary' : 'btn btn-sm'}
              onClick={() => setFilter(f.key)}
            >
              {f.label}
            </button>
          )}
        </For>
      </div>

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>应用</th>
              <th>版本</th>
              <th>状态</th>
              <th>操作者</th>
              <th>时间</th>
              <th>错误</th>
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(u) => (
                <tr style={{ cursor: 'pointer' }} onClick={() => navigate(`/updates/${u.id}`)}>
                  <td>
                    <div class="cell-title">{u.title || pkgShort(u.pkgId)}</div>
                    <div class="cell-sub">{pkgShort(u.pkgId)}</div>
                  </td>
                  <td class="mono">{u.fromVersion} → {u.toVersion}</td>
                  <td><Pill tone={stateTone(u.state)}>{stateLabels[u.state] ?? u.state}</Pill></td>
                  <td class="muted">{u.actorUid || '—'}</td>
                  <td class="muted">{fmtTime(u.updatedAt)}</td>
                  <td class="muted" style={{ 'max-width': '260px' }}>{u.error || '—'}</td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <div class="empty">没有符合条件的记录。</div>
        </Show>
      </div>
    </div>
  );
}
