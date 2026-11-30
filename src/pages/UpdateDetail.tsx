import { For, Show, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Progress, ProgressIndicator, ProgressLabel, ProgressTrack, ProgressValue } from '@ui-sdk/solid/progress';
import {
  Timeline,
  TimelineConnector,
  TimelineItem,
  TimelineMarker,
  TimelineTime,
  TimelineTitle,
} from '@ui-sdk/solid/timeline';
import { api, type TaskInfo } from '../api';
import { Icon } from '../components/Icons';
import { ReleaseNotesPanel } from '../components/ReleaseNotes';
import {
  Banner,
  ConfirmActionButton,
  EmptyState,
  StatusPill,
  createPoller,
} from '../components/UiPrimitives';
import { fmtBytes, fmtIso, fmtTime, pkgShort, riskLabels, shortSha, stateLabels, stateTone } from '../format';
import { shareImageBytes, shareTextOrUrl, triggerHaptic } from '../lib/lzc-client';
import { renderUpdateSharePng } from '../lib/share-card';
import { navigate } from '../router';
import { toaster } from '../store/watchtower';

export default function UpdateDetail(props: { id: string }) {
  const p = createPoller(async () => {
    const diff = await api.diff(props.id);
    const settings = await api.settings().catch(() => null);
    let task: TaskInfo | null = null;
    if (diff.update.platformTaskId) {
      task = await api.task(diff.update.platformTaskId).catch(() => null);
    }
    return { diff, settings, task };
  }, 2500);

  const [busy, setBusy] = createSignal('');
  const [err, setErr] = createSignal('');

  const update = createMemo(() => p.data()?.diff.update);
  const changes = createMemo(() => p.data()?.diff.changes);
  const risk = createMemo(() => p.data()?.diff.risk ?? 'low');
  const task = createMemo(() => p.data()?.task ?? null);
  const dryRun = createMemo(() => p.data()?.settings?.dryRun ?? true);
  const state = createMemo(() => update()?.state ?? '');
  const installing = createMemo(() => ['BUILDING', 'INSTALLING', 'VERIFYING'].includes(state()));

  const act = async (name: string, fn: (id: string) => Promise<unknown>, successMsg: string) => {
    setErr('');
    setBusy(name);
    try {
      await fn(props.id);
      await p.reload();
      triggerHaptic('click');
      toaster.success(successMsg);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const shareSummary = async () => {
    const u = update();
    if (!u) return;
    const lines = [
      `懒猫 Watchtower 更新摘要：${u.title || pkgShort(u.pkgId)}`,
      `包 ID：${u.pkgId}`,
      `版本：${u.fromVersion} → ${u.toVersion}`,
      `状态：${stateLabels[u.state] ?? u.state}（${riskLabels[risk()] ?? risk()}）`,
      ...(changes()?.images ?? []).map((c) => `- ${c.service}: ${c.fromRef} → ${c.toRef}`),
    ];
    const mode = await shareTextOrUrl(lines.join('\n'));
    toaster.success(mode === 'clipboard' ? '更新摘要已复制到剪贴板' : '已呼出系统分享');
  };

  const shareImage = async () => {
    const u = update();
    if (!u) return;
    try {
      const bytes = await renderUpdateSharePng(u, changes(), risk());
      const mode = await shareImageBytes(bytes, `watchtower-${pkgShort(u.pkgId)}-${u.toVersion}.png`);
      toaster.success(mode === 'download' ? '更新卡片 PNG 已下载' : '已分享更新卡片图片');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  };

  const pct = createMemo(() => {
    const t = task();
    if (!t || !t.totalSize) return 0;
    return Math.min(100, Math.round((t.downloadedSize / t.totalSize) * 100));
  });

  const timeline = createMemo(() => {
    const u = update();
    if (!u) return [];
    const out: { label: string; at: number }[] = [{ label: '创建候选', at: u.createdAt }];
    if (u.approvedAt) out.push({ label: '已批准', at: u.approvedAt });
    if (['BUILT', 'INSTALLING', 'VERIFYING', 'DONE', 'DEGRADED'].includes(u.state)) {
      out.push({ label: 'LPK 构建完成', at: u.updatedAt });
    }
    if (u.appliedAt) out.push({ label: '提交平台安装', at: u.appliedAt });
    if (u.verifiedAt) out.push({ label: '安装校验通过', at: u.verifiedAt });
    if (u.state === 'FAILED' || u.state === 'DEGRADED') {
      out.push({ label: `失败：${u.error || '未知错误'}`, at: u.updatedAt });
    }
    return out;
  });

  return (
    <div>
      <div class="wt-row wt-between wt-wrap" style={{ 'margin-bottom': '0.625rem' }}>
        <Button data-variant="ghost" data-size="sm" onClick={() => navigate('/history')}>
          <Icon name="back" size={14} />
          返回历史记录
        </Button>
        <div class="wt-row">
          <Button data-size="sm" data-variant="ghost" onClick={shareSummary}>
            <Icon name="share" size={14} />
            分享文本
          </Button>
          <Button data-size="sm" data-variant="ghost" onClick={shareImage}>
            <Icon name="download" size={14} />
            导出卡片图
          </Button>
        </div>
      </div>

      <div class="wt-topbar">
        <div>
          <div class="wt-row wt-wrap" style={{ gap: '0.5rem' }}>
            <h1 class="wt-topbar-title">{update()?.title || pkgShort(update()?.pkgId ?? '')}</h1>
            <StatusPill tone={stateTone(state())}>{stateLabels[state()] ?? state()}</StatusPill>
            <Show when={risk() === 'high'}>
              <StatusPill tone="danger">跨 major</StatusPill>
            </Show>
          </div>
          <div class="wt-topbar-sub mono">
            {update()?.id} · {pkgShort(update()?.pkgId ?? '')}
          </div>
        </div>

        <div class="wt-actions">
          <Show when={state() === 'AVAILABLE'}>
            <Button
              disabled={busy() !== ''}
              onClick={() => act('approve', api.approve, '已批准该更新候选')}
            >
              <Icon name="check" size={15} />
              批准
            </Button>
            <Button
              data-variant="ghost"
              disabled={busy() !== ''}
              onClick={() => act('dismiss', api.cancel, '已忽略该候选')}
            >
              忽略
            </Button>
          </Show>

          <Show when={['AVAILABLE', 'APPROVED', 'BUILT', 'FAILED'].includes(state()) && !installing()}>
            <Button
              disabled={busy() !== ''}
              onClick={() => act('build', api.build, 'LPK 预构建完成')}
            >
              <Icon name="box" size={15} />
              预构建
            </Button>
          </Show>

          <Show when={state() === 'APPROVED' || state() === 'AVAILABLE' || state() === 'BUILT'}>
            <ConfirmActionButton
              triggerLabel="构建并安装"
              confirmTitle={`覆盖安装 ${update()?.title || pkgShort(update()?.pkgId ?? '')}？`}
              confirmDescription={`将重打包 LPK 并通过平台 InstallLPK 从 ${update()?.fromVersion ?? '—'} 升级至 ${update()?.toVersion ?? '—'}。${risk() === 'high' ? ' 注意：本次包含跨 major 版本跳变。' : ''}`}
              confirmLabel="确认安装"
              agentConfirm={`重打包并覆盖安装 ${update()?.pkgId ?? ''} 到 ${update()?.toVersion ?? ''}`}
              variant="primary"
              icon="play"
              disabled={busy() !== '' || dryRun()}
              onConfirm={() => act('apply', api.apply, '已提交平台安装任务')}
            />
          </Show>

          <Show when={installing()}>
            <ConfirmActionButton
              triggerLabel="取消任务"
              confirmTitle="取消正在进行的安装任务？"
              confirmDescription="将请求平台中止当前任务，已启动的容器状态请于完成后核查。"
              confirmLabel="确认取消"
              agentConfirm={`取消正在执行的更新任务 ${props.id}`}
              variant="danger"
              icon="x"
              disabled={busy() !== ''}
              onConfirm={() => act('cancel', api.cancel, '已发送取消请求')}
            />
          </Show>

          <Show when={state() === 'FAILED' || state() === 'DEGRADED'}>
            <Button
              disabled={busy() !== ''}
              onClick={() => act('retry', api.retry, '已重新发起构建与安装')}
            >
              <Icon name="refresh" size={15} />
              重试
            </Button>
          </Show>

          <Show when={['DONE', 'DEGRADED', 'FAILED'].includes(state())}>
            <ConfirmActionButton
              triggerLabel="回滚"
              confirmTitle="回滚到上一版本 LPK？"
              confirmDescription="将使用已备份的旧版 LPK 通过平台 InstallLPK 覆盖安装还原。"
              confirmLabel="确认回滚"
              agentConfirm={`将 ${update()?.pkgId ?? ''} 回滚到上一个已安装版本`}
              variant="danger"
              icon="history"
              disabled={busy() !== ''}
              onConfirm={() => act('rollback', api.rollback, '已提交回滚安装')}
            />
          </Show>

          <Show when={update()?.lpkSha256}>
            <Button
              render={(buttonProps) => (
                <a {...buttonProps} href={`/api/updates/${encodeURIComponent(props.id)}/lpk`}>
                  <Icon name="download" size={15} />
                  下载 LPK
                </a>
              )}
            />
          </Show>
        </div>
      </div>

      <div class="wt-stack" style={{ gap: '0.875rem', 'margin-bottom': '1rem' }}>
        <Show when={err()}>
          <Banner tone="danger">{err()}</Banner>
        </Show>
        <Show when={dryRun() && (state() === 'AVAILABLE' || state() === 'APPROVED')}>
          <Banner tone="info">
            当前处于 dry-run 模式：可以批准、预构建并下载 LPK 检查内容，但不会真正调用平台安装。请在「设置」关闭 dry-run 后再执行「构建并安装」。
          </Banner>
        </Show>
        <Show when={update()?.error}>
          <Banner tone="danger">{update()?.error}</Banner>
        </Show>
      </div>

      <Show keyed when={update()?.toVersion}>
        {(version) => <ReleaseNotesPanel pkgId={update()?.pkgId ?? ''} version={version} />}
      </Show>

      <Show when={installing()}>
        <section class="wt-card" style={{ 'margin-bottom': '1rem' }} aria-label="平台安装任务进度">
          <div class="wt-card-head">
            <div>
              <h2 class="wt-card-title">平台安装任务</h2>
              <div class="wt-card-desc">
                {task()?.status || state()} · {task()?.detail || '等待平台返回下载与安装状态'}
              </div>
            </div>
            <StatusPill tone="warn">{task()?.status || '排队中'}</StatusPill>
          </div>
          <Progress value={pct()}>
            <ProgressLabel>镜像下载与部署进度</ProgressLabel>
            <ProgressValue>
              {() => `${fmtBytes(task()?.downloadedSize)} / ${fmtBytes(task()?.totalSize)} (${pct()}%)`}
            </ProgressValue>
            <ProgressTrack>
              <ProgressIndicator />
            </ProgressTrack>
          </Progress>
        </section>
      </Show>

      <div class="wt-grid wt-split">
        <section class="wt-card" aria-labelledby="diff-images-heading">
          <div class="wt-card-head">
            <div>
              <h2 id="diff-images-heading" class="wt-card-title">
                镜像变更清单
              </h2>
              <div class="wt-card-desc">{changes()?.images?.length ?? 0} 个镜像引用将写入重打包 LPK</div>
            </div>
            <StatusPill tone={risk() === 'high' ? 'danger' : risk() === 'medium' ? 'warn' : 'ok'}>
              {riskLabels[risk()] ?? risk()}
            </StatusPill>
          </div>

          <Show when={(changes()?.images?.length ?? 0) > 0} fallback={<EmptyState text="没有镜像变更。" />}>
            <div class="wt-stack" style={{ gap: '1rem' }}>
              <For each={changes()?.images ?? []}>
                {(c) => (
                  <div
                    style={{
                      padding: '0.875rem',
                      'border-radius': 'var(--wt-radius-md)',
                      border: '1px solid var(--wt-border)',
                      background: 'var(--wt-bg-subtle)',
                    }}
                  >
                    <div class="wt-row wt-between wt-wrap" style={{ 'margin-bottom': '0.5rem' }}>
                      <div class="wt-cell-title">{c.service}</div>
                      <div class="wt-row">
                        <span class="wt-cell-sub">{c.location}</span>
                        <Show when={c.majorJump}>
                          <StatusPill tone="danger">major 跳变</StatusPill>
                        </Show>
                      </div>
                    </div>
                    <div class="wt-diff">
                      <div class="wt-diff-old">{c.fromRef}</div>
                      <Icon name="arrow" size={15} />
                      <div class="wt-diff-new">{c.toRef}</div>
                    </div>
                    <div class="wt-row wt-between wt-wrap" style={{ 'margin-top': '0.5rem' }}>
                      <span class="wt-cell-sub">原 digest {shortSha(c.fromDigest)}</span>
                      <span class="wt-cell-sub">新 digest {shortSha(c.toDigest)}</span>
                    </div>
                  </div>
                )}
              </For>
            </div>
          </Show>

          <hr class="wt-hr" />
          <dl class="wt-kv">
            <dt>版本变更</dt>
            <dd class="mono">
              {changes()?.fromVersion ?? '—'} → {changes()?.toVersion ?? '—'}
            </dd>
            <dt>版本说明</dt>
            <dd>{changes()?.versionNote || '—'}</dd>
            <dt>LPK SHA256</dt>
            <dd class="mono">{update()?.lpkSha256 || '尚未构建'}</dd>
            <dt>平台任务 ID</dt>
            <dd class="mono">{update()?.platformTaskId || '—'}</dd>
          </dl>
        </section>

        <section class="wt-card" aria-labelledby="diff-timeline-heading">
          <div class="wt-card-head">
            <h2 id="diff-timeline-heading" class="wt-card-title">
              任务时间线
            </h2>
          </div>
          <Timeline aria-label="任务状态时间线">
            <For each={timeline()}>
              {(t) => (
                <TimelineItem>
                  <TimelineMarker />
                  <TimelineConnector />
                  <TimelineTitle>{t.label}</TimelineTitle>
                  <TimelineTime datetime={fmtIso(t.at)}>{fmtTime(t.at)}</TimelineTime>
                </TimelineItem>
              )}
            </For>
          </Timeline>
        </section>
      </div>
    </div>
  );
}
