import { For, Show, createMemo } from 'solid-js';
import { api } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';
import { fmtTime } from '../format';

const actionTone: Record<string, string> = {
  apply_ok: 'ok',
  apply: 'info',
  approve: 'info',
  apply_failed: 'danger',
  rollback: 'warn',
  retry: 'warn',
  cancel: 'muted',
  settings: 'info',
  refresh: 'muted',
  check_all: 'muted',
};

export default function Audit() {
  const p = createPoller(() => api.audit(), 8000);
  const rows = createMemo(() => p.data()?.audit ?? []);

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">审计</h1>
          <div class="page-sub">谁在什么时候做了什么</div>
        </div>
        <div class="top-actions">
          <button class="btn" onClick={() => p.reload()}>
            <Icon name="refresh" /> 刷新
          </button>
        </div>
      </div>

      <div class="table-wrap">
        <table>
          <thead>
            <tr>
              <th>时间</th>
              <th>操作者</th>
              <th>动作</th>
              <th>目标</th>
              <th>详情</th>
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(a) => (
                <tr>
                  <td class="muted mono" style={{ 'white-space': 'nowrap' }}>{fmtTime(a.at)}</td>
                  <td>{a.actorUid || '—'}</td>
                  <td>
                    <Pill tone={actionTone[a.action] ?? 'muted'}>{a.action}</Pill>
                  </td>
                  <td class="mono">{a.target}</td>
                  <td class="muted" style={{ 'max-width': '360px', 'word-break': 'break-all' }}>{a.detailJson || '—'}</td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <div class="empty">暂无审计记录。</div>
        </Show>
      </div>
    </div>
  );
}
