import { For, Show, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import {
  SegmentedControl,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from '@ui-sdk/solid/segmented-control';
import { api } from '../api';
import { Icon } from '../components/Icons';
import { EmptyState, StatusPill, createPoller } from '../components/UiPrimitives';
import { fmtTime, pkgShort, stateLabels, stateTone } from '../format';
import { navigate } from '../router';

const filters = [
  { key: 'ALL', label: '全部' },
  { key: 'DONE', label: '已完成' },
  { key: 'FAILED', label: '失败' },
  { key: 'DEGRADED', label: '降级' },
  { key: 'CANCELED', label: '已取消' },
];

export default function History() {
  const p = createPoller(() => api.history(), 8000);
  const [filter, setFilter] = createSignal('ALL');

  const rows = createMemo(() => {
    const list = p.data()?.updates ?? [];
    const f = filter();
    return f === 'ALL' ? list : list.filter((u) => u.state === f);
  });

  return (
    <div>
      <div class="wt-topbar">
        <div>
          <h1 class="wt-topbar-title">历史</h1>
          <div class="wt-topbar-sub">已结束的更新候选、安装结果与错误追踪</div>
        </div>
        <div class="wt-actions">
          <Button onClick={() => p.reload()} pendingAnnouncement="正在刷新历史记录">
            <span data-show="idle" aria-hidden="true" style={{ display: 'inline-flex' }}>
              <Icon name="refresh" size={15} />
            </span>
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            刷新
          </Button>
        </div>
      </div>

      <div style={{ 'margin-bottom': '1rem' }}>
        <SegmentedControl
          aria-label="按更新状态筛选历史记录"
          value={filter()}
          onValueChange={(v) => {
            if (v) setFilter(v);
          }}
        >
          <SegmentedControlIndicator />
          <For each={filters}>
            {(f) => <SegmentedControlItem value={f.key}>{f.label}</SegmentedControlItem>}
          </For>
        </SegmentedControl>
      </div>

      <div class="wt-table-region" tabindex="0" role="region" aria-label="更新历史记录表">
        <table class="wt-table">
          <caption>已结束的更新与安装历史</caption>
          <thead>
            <tr>
              <th scope="col">应用</th>
              <th scope="col">版本</th>
              <th scope="col">状态</th>
              <th scope="col">操作者</th>
              <th scope="col">时间</th>
              <th scope="col">错误</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(u) => (
                <tr>
                  <th scope="row">
                    <div class="wt-cell-title">{u.title || pkgShort(u.pkgId)}</div>
                    <div class="wt-cell-sub">{pkgShort(u.pkgId)}</div>
                  </th>
                  <td data-label="版本" class="mono">
                    {u.fromVersion} → {u.toVersion}
                  </td>
                  <td data-label="状态">
                    <StatusPill tone={stateTone(u.state)}>{stateLabels[u.state] ?? u.state}</StatusPill>
                  </td>
                  <td data-label="操作者" style={{ color: 'var(--wt-text-dim)' }}>
                    {u.actorUid || '—'}
                  </td>
                  <td data-label="时间" class="mono" style={{ color: 'var(--wt-text-mute)' }}>
                    {fmtTime(u.updatedAt)}
                  </td>
                  <td data-label="错误" style={{ color: 'var(--wt-text-mute)', 'max-inline-size': '260px' }}>
                    {u.error || '—'}
                  </td>
                  <td data-label="操作">
                    <Button
                      data-size="sm"
                      data-variant="ghost"
                      aria-label={`查看历史详情 ${u.title || pkgShort(u.pkgId)} ${u.toVersion}`}
                      onClick={() => navigate(`/updates/${u.id}`)}
                    >
                      <span>详情</span>
                      <Icon name="arrow" size={14} />
                    </Button>
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <EmptyState text="没有符合条件的更新历史记录。" />
        </Show>
      </div>
    </div>
  );
}
