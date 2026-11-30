import { For, Show, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Input, InputClear, InputGroup } from '@ui-sdk/solid/input';
import { api } from '../api';
import { Icon } from '../components/Icons';
import { EmptyState, StatusPill, createPoller } from '../components/UiPrimitives';
import { fmtTime } from '../format';

const actionTone: Record<string, 'ok' | 'info' | 'warn' | 'danger' | 'muted'> = {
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
  const [query, setQuery] = createSignal('');

  const rows = createMemo(() => {
    const list = p.data()?.audit ?? [];
    const q = query().trim().toLowerCase();
    if (!q) return list;
    return list.filter(
      (a) =>
        a.action.toLowerCase().includes(q) ||
        a.target.toLowerCase().includes(q) ||
        a.actorUid.toLowerCase().includes(q) ||
        (a.detailJson ?? '').toLowerCase().includes(q),
    );
  });

  return (
    <div>
      <div class="wt-topbar">
        <div>
          <h1 class="wt-topbar-title">审计</h1>
          <div class="wt-topbar-sub">谁在什么时候对哪个应用或配置执行了什么操作</div>
        </div>
        <div class="wt-actions">
          <div style={{ 'min-inline-size': 'min(100%, 240px)' }}>
            <InputGroup>
              <Icon name="search" size={15} />
              <Input
                type="search"
                aria-label="筛选审计日志"
                placeholder="筛选动作 / 目标 / UID"
                value={query()}
                onValueChange={(v) => setQuery(v)}
              />
              <InputClear aria-label="清空审计筛选">
                <Icon name="x" size={13} />
              </InputClear>
            </InputGroup>
          </div>
          <Button onClick={() => p.reload()}>
            <Icon name="refresh" size={15} />
            刷新
          </Button>
        </div>
      </div>

      <div class="wt-table-region" tabindex="0" role="region" aria-label="操作审计表">
        <table class="wt-table">
          <caption>系统操作审计流水</caption>
          <thead>
            <tr>
              <th scope="col">时间</th>
              <th scope="col">操作者</th>
              <th scope="col">动作</th>
              <th scope="col">目标</th>
              <th scope="col">详情</th>
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(a) => (
                <tr>
                  <th scope="row" class="mono" style={{ color: 'var(--wt-text-mute)', 'white-space': 'nowrap' }}>
                    {fmtTime(a.at)}
                  </th>
                  <td data-label="操作者">{a.actorUid || '—'}</td>
                  <td data-label="动作">
                    <StatusPill tone={actionTone[a.action] ?? 'muted'}>{a.action}</StatusPill>
                  </td>
                  <td data-label="目标" class="mono">
                    {a.target}
                  </td>
                  <td data-label="详情" class="mono" style={{ color: 'var(--wt-text-mute)', 'max-inline-size': '340px' }}>
                    {a.detailJson || '—'}
                  </td>
                </tr>
              )}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <EmptyState text="暂无符合条件的审计记录。" />
        </Show>
      </div>
    </div>
  );
}
