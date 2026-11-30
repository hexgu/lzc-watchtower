import { For, Show, createMemo } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Progress, ProgressIndicator, ProgressLabel, ProgressTrack, ProgressValue } from '@ui-sdk/solid/progress';
import {
  Timeline,
  TimelineConnector,
  TimelineDescription,
  TimelineItem,
  TimelineMarker,
  TimelineTime,
  TimelineTitle,
} from '@ui-sdk/solid/timeline';
import { api, type AppInfo, type AuditRow, type UpdateInfo } from '../api';
import { Icon } from '../components/Icons';
import { Banner, EmptyState, StatCard, createPoller } from '../components/UiPrimitives';
import { fmtIso, fmtTime, pkgShort, stateLabels } from '../format';
import { triggerHaptic } from '../lib/lzc-client';
import { navigate } from '../router';
import { toaster } from '../store/watchtower';

export default function Overview() {
  const p = createPoller(async () => {
    const [apps, updates, audit] = await Promise.all([api.apps(), api.updates(), api.audit()]);
    return { apps: apps.apps, updates: updates.updates, audit: audit.audit };
  }, 6000);

  const refresh = async () => {
    await api.refresh();
    await p.reload();
    triggerHaptic('tick');
    toaster.success('应用清单已刷新');
  };

  const checkAll = async () => {
    const res = await api.checkAll();
    await p.reload();
    triggerHaptic('click');
    toaster.info('全量镜像检查完成', { description: `已检查 ${res.checked} 个已追踪应用` });
  };

  const apps = createMemo<AppInfo[]>(() => p.data()?.apps ?? []);
  const updates = createMemo<UpdateInfo[]>(() => p.data()?.updates ?? []);
  const audit = createMemo<AuditRow[]>(() => p.data()?.audit ?? []);
  const available = createMemo(() => updates().filter((u) => u.state === 'AVAILABLE'));
  const activeTasks = createMemo(() =>
    updates().filter((u) => ['BUILDING', 'INSTALLING', 'VERIFYING'].includes(u.state)),
  );
  const updatable = createMemo(() =>
    [...available()].sort((a, b) => b.updatedAt - a.updatedAt).slice(0, 6),
  );
  const failed = createMemo(() =>
    updates().filter((u) => u.state === 'FAILED' || u.state === 'DEGRADED'),
  );
  const unsupported = createMemo(() => apps().filter((a) => !a.supported));
  const tracked = createMemo(() => apps().filter((a) => a.tracked).length);

  return (
    <div>
      <div class="topbar wt-topbar">
        <div>
          <h1 class="wt-topbar-title">概览</h1>
          <div class="wt-topbar-sub">
            盯住已安装应用的镜像更新，重打包 LPK 并通过平台覆盖安装升级
          </div>
        </div>
        <div class="wt-actions">
          <Button onClick={refresh} pendingAnnouncement="正在刷新应用清单">
            <span data-show="idle" aria-hidden="true" style={{ display: 'inline-flex' }}>
              <Icon name="refresh" size={15} />
            </span>
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            刷新清单
          </Button>
          <Button data-variant="primary" onClick={checkAll} pendingAnnouncement="正在检查镜像更新">
            <span data-show="idle" aria-hidden="true" style={{ display: 'inline-flex' }}>
              <Icon name="check" size={15} />
            </span>
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            立即检查
          </Button>
        </div>
      </div>

      <Show when={p.error()}>
        <div style={{ 'margin-bottom': '1rem' }}>
          <Banner tone="danger">{p.error()}</Banner>
        </div>
      </Show>

      <Show when={activeTasks().length > 0}>
        <div class="wt-card" style={{ 'margin-bottom': '1rem' }}>
          <div class="wt-card-head">
            <div>
              <h2 class="wt-card-title">正在进行的安装任务</h2>
              <div class="wt-card-desc">通过 SSE 实时追踪打包与平台安装进度</div>
            </div>
          </div>
          <div class="wt-stack">
            <For each={activeTasks()}>
              {(u) => (
                <div class="wt-row wt-between wt-wrap">
                  <div style={{ flex: 1, 'min-inline-size': '200px' }}>
                    <Progress value={u.state === 'BUILDING' ? 35 : u.state === 'INSTALLING' ? 70 : 90}>
                      <ProgressLabel>{u.title || pkgShort(u.pkgId)}</ProgressLabel>
                      <ProgressValue>{() => stateLabels[u.state] ?? u.state}</ProgressValue>
                      <ProgressTrack>
                        <ProgressIndicator />
                      </ProgressTrack>
                    </Progress>
                  </div>
                  <Button data-size="sm" onClick={() => navigate(`/updates/${u.id}`)}>
                    查看详情
                  </Button>
                </div>
              )}
            </For>
          </div>
        </div>
      </Show>

      <div class="wt-grid wt-stats" style={{ 'margin-bottom': '1rem' }}>
        <StatCard
          label="已安装应用"
          value={apps().length}
          tone="blue"
          icon="apps"
          foot={`${tracked()} 追踪中 · ${unsupported().length} 不支持`}
        />
        <StatCard
          label="可更新"
          value={available().length}
          tone="green"
          icon="update"
          foot="等待批准或自动应用"
        />
        <StatCard
          label="失败 / 降级"
          value={failed().length}
          tone={failed().length ? 'red' : ''}
          icon="alert"
          foot="需要人工确认"
        />
        <StatCard
          label="已完成"
          value={updates().filter((u) => u.state === 'DONE').length}
          icon="check"
          foot="历史成功安装"
        />
      </div>

      <div class="wt-grid wt-split">
        <section class="wt-card" aria-labelledby="overview-updates-heading">
          <div class="wt-card-head">
            <div>
              <h2 id="overview-updates-heading" class="wt-card-title">
                可更新的应用
              </h2>
              <div class="wt-card-desc">已有可用镜像候选版本的应用</div>
            </div>
            <Button data-variant="ghost" data-size="sm" onClick={() => navigate('/apps')}>
              全部应用
              <Icon name="arrow" size={14} />
            </Button>
          </div>

          <Show
            when={updatable().length > 0}
            fallback={
              <EmptyState text="当前没有可更新的应用，点击「立即检查」扫描新版本。" />
            }
          >
            <div class="wt-table-region" tabindex="0" role="region" aria-label="可更新的应用列表">
              <table class="wt-table">
                <caption>可更新的应用</caption>
                <thead>
                  <tr>
                    <th scope="col">应用</th>
                    <th scope="col">版本变化</th>
                    <th scope="col">时间</th>
                    <th scope="col">操作</th>
                  </tr>
                </thead>
                <tbody>
                  <For each={updatable()}>
                    {(u) => (
                      <tr>
                        <th scope="row">
                          <div class="wt-cell-title">{u.title || pkgShort(u.pkgId)}</div>
                          <div class="wt-cell-sub">{pkgShort(u.pkgId)}</div>
                        </th>
                        <td data-label="版本变化" class="mono">
                          {u.fromVersion} → {u.toVersion}
                        </td>
                        <td data-label="时间" class="mono" style={{ color: 'var(--wt-text-mute)' }}>
                          {fmtTime(u.updatedAt)}
                        </td>
                        <td data-label="操作">
                          <Button
                            data-size="sm"
                            aria-label={`查看更新 ${u.title || pkgShort(u.pkgId)}`}
                            onClick={() => navigate(`/updates/${u.id}`)}
                          >
                            查看候选
                          </Button>
                        </td>
                      </tr>
                    )}
                  </For>
                </tbody>
              </table>
            </div>
          </Show>
        </section>

        <section class="wt-card" aria-labelledby="overview-audit-heading">
          <div class="wt-card-head">
            <div>
              <h2 id="overview-audit-heading" class="wt-card-title">
                最近事件
              </h2>
              <div class="wt-card-desc">操作审计流水</div>
            </div>
            <Button data-variant="ghost" data-size="sm" onClick={() => navigate('/audit')}>
              审计
              <Icon name="arrow" size={14} />
            </Button>
          </div>

          <Show when={audit().length > 0} fallback={<EmptyState text="暂无审计记录。" />}>
            <Timeline aria-label="最近操作事件">
              <For each={audit().slice(0, 7)}>
                {(a) => (
                  <TimelineItem>
                    <TimelineMarker />
                    <TimelineConnector />
                    <TimelineTitle>{a.action}</TimelineTitle>
                    <TimelineTime datetime={fmtIso(a.at)}>
                      {fmtTime(a.at)} · {a.actorUid || '—'}
                    </TimelineTime>
                    <TimelineDescription>{a.target}</TimelineDescription>
                  </TimelineItem>
                )}
              </For>
            </Timeline>
          </Show>
        </section>
      </div>

      <Show when={apps().length === 0 && !p.loading()}>
        <div style={{ 'margin-top': '1rem' }}>
          <Banner tone="info">
            还没有扫描到应用。确认 <code>/lpks</code> 只读挂载存在，然后点击「刷新清单」。
          </Banner>
        </div>
      </Show>

      <Show when={failed().length > 0}>
        <div style={{ 'margin-top': '1rem' }}>
          <Banner tone="warn">
            有 {failed().length} 个更新处于失败或降级状态，请前往
            <Button
              data-variant="ghost"
              data-size="sm"
              style={{ 'margin-inline-start': '0.5rem' }}
              onClick={() => navigate('/history')}
            >
              历史记录
            </Button>
            查看并决定重试或回滚。
          </Banner>
        </div>
      </Show>
    </div>
  );
}
