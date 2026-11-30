import { For, Show, createMemo, createSignal } from 'solid-js';
import { api, type TaskInfo } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';
import { fmtBytes, fmtTime, pkgShort, shortSha, stateLabels, stateTone } from '../format';
import { navigate } from '../router';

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

  const act = async (name: string, fn: () => Promise<any>) => {
    setErr('');
    setBusy(name);
    try {
      await fn();
      await p.reload();
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy('');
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
    if (['BUILT', 'INSTALLING', 'VERIFYING', 'DONE', 'DEGRADED'].includes(u.state)) out.push({ label: 'LPK 构建完成', at: u.updatedAt });
    if (u.appliedAt) out.push({ label: '提交平台安装', at: u.appliedAt });
    if (u.verifiedAt) out.push({ label: '安装校验通过', at: u.verifiedAt });
    if (u.state === 'FAILED' || u.state === 'DEGRADED') out.push({ label: '失败：' + (u.error || '未知错误'), at: u.updatedAt });
    return out;
  });

  return (
    <div>
      <div class="row" style={{ 'margin-bottom': '10px' }}>
        <button class="btn btn-ghost btn-sm" onClick={() => navigate('/history')}>
          <Icon name="back" size={14} /> 历史
        </button>
      </div>

      <div class="topbar">
        <div>
          <div class="row" style={{ 'margin-bottom': '4px' }}>
            <h1 class="page-title">{update()?.title || pkgShort(update()?.pkgId ?? '')}</h1>
            <Pill tone={stateTone(state())}>{stateLabels[state()] ?? state()}</Pill>
            <Show when={risk() === 'high'}>
              <Pill tone="danger">跨 major</Pill>
            </Show>
          </div>
          <div class="page-sub mono">
            {update()?.id} · {pkgShort(update()?.pkgId ?? '')}
          </div>
        </div>
        <div class="top-actions">
          <Show when={state() === 'AVAILABLE'}>
            <button class="btn" disabled={busy() !== ''} onClick={() => act('approve', () => api.approve(props.id))}>
              <Show when={busy() === 'approve'} fallback={<Icon name="check" />}>
                <span class="spin" />
              </Show>
              批准
            </button>
            <button class="btn btn-ghost" disabled={busy() !== ''} onClick={() => act('dismiss', () => api.cancel(props.id))}>
              忽略
            </button>
          </Show>
          <Show when={['AVAILABLE', 'APPROVED', 'BUILT', 'FAILED'].includes(state()) && !installing()}>
            <button class="btn" disabled={busy() !== ''} title="只构建 LPK，不安装" onClick={() => act('build', () => api.build(props.id))}>
              <Show when={busy() === 'build'} fallback={<Icon name="box" />}>
                <span class="spin" />
              </Show>
              预构建
            </button>
          </Show>
          <Show when={state() === 'APPROVED' || state() === 'AVAILABLE' || state() === 'BUILT'}>
            <button
              class="btn btn-primary"
              disabled={busy() !== '' || dryRun()}
              title={dryRun() ? '先关闭 dry-run' : '构建并安装'}
              onClick={() => act('apply', () => api.apply(props.id))}
            >
              <Show when={busy() === 'apply'} fallback={<Icon name="play" />}>
                <span class="spin" />
              </Show>
              构建并安装
            </button>
          </Show>
          <Show when={installing()}>
            <button class="btn btn-danger" disabled={busy() !== ''} onClick={() => act('cancel', () => api.cancel(props.id))}>
              <Icon name="x" /> 取消
            </button>
          </Show>
          <Show when={state() === 'FAILED' || state() === 'DEGRADED'}>
            <button class="btn" disabled={busy() !== ''} onClick={() => act('retry', () => api.retry(props.id))}>
              <Icon name="refresh" /> 重试
            </button>
          </Show>
          <Show when={['DONE', 'DEGRADED', 'FAILED'].includes(state())}>
            <button class="btn btn-danger" disabled={busy() !== ''} onClick={() => act('rollback', () => api.rollback(props.id))}>
              <Icon name="history" /> 回滚
            </button>
          </Show>
          <Show when={update()?.lpkSha256}>
            <a class="btn" href={`/api/updates/${props.id}/lpk`}>
              <Icon name="download" /> 下载 LPK
            </a>
          </Show>
        </div>
      </div>

      <Show when={err()}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {err()}
        </div>
      </Show>
      <Show when={dryRun() && (state() === 'AVAILABLE' || state() === 'APPROVED')}>
        <div class="banner info" style={{ 'margin-bottom': '16px' }}>
          <Icon name="shield" size={15} />
          <div>当前处于 dry-run：可以批准与预览，但不会真正安装。关闭 dry-run 后才能「构建并安装」。</div>
        </div>
      </Show>
      <Show when={update()?.error}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {update()?.error}
        </div>
      </Show>

      <Show when={installing()}>
        <div class="card" style={{ 'margin-bottom': '18px' }}>
          <div class="section-head">
            <div>
              <h2 class="section-title">平台任务</h2>
              <div class="section-desc">
                {task()?.status || state()} · {task()?.detail || '等待平台状态'}
              </div>
            </div>
            <Pill tone="warn">{task()?.status || '排队中'}</Pill>
          </div>
          <div class="progress">
            <span style={{ width: `${pct()}%` }} />
          </div>
          <div class="row between" style={{ 'margin-top': '8px' }}>
            <span class="muted mono">{fmtBytes(task()?.downloadedSize)} / {fmtBytes(task()?.totalSize)}</span>
            <span class="muted mono">{pct()}%</span>
          </div>
        </div>
      </Show>

      <div class="grid" style={{ 'grid-template-columns': 'minmax(0, 1.6fr) minmax(0, 1fr)' }}>
        <div class="card">
          <div class="section-head">
            <div>
              <h2 class="section-title">镜像变更</h2>
              <div class="section-desc">{changes()?.images?.length ?? 0} 个引用将被写入新的 LPK</div>
            </div>
            <Pill tone={risk() === 'high' ? 'danger' : risk() === 'medium' ? 'warn' : 'ok'}>
              风险：{risk() === 'high' ? '高' : risk() === 'medium' ? '中' : '低'}
            </Pill>
          </div>
          <Show when={changes()?.images?.length} fallback={<div class="empty">没有镜像变更。</div>}>
            <div class="stack">
              <For each={changes()?.images ?? []}>
                {(c) => (
                  <div>
                    <div class="row between" style={{ 'margin-bottom': '6px' }}>
                      <div class="cell-title">{c.service}</div>
                      <div class="row">
                        <span class="cell-sub">{c.location}</span>
                        <Show when={c.majorJump}>
                          <Pill tone="danger">major 跳变</Pill>
                        </Show>
                      </div>
                    </div>
                    <div class="diff">
                      <div class="old">{c.fromRef}</div>
                      <Icon name="arrow" size={15} />
                      <div class="new">{c.toRef}</div>
                    </div>
                    <div class="row between" style={{ 'margin-top': '5px' }}>
                      <span class="cell-sub">digest {shortSha(c.fromDigest)}</span>
                      <span class="cell-sub">digest {shortSha(c.toDigest)}</span>
                    </div>
                  </div>
                )}
              </For>
            </div>
          </Show>
          <div class="hr" />
          <dl class="kv">
            <dt>版本</dt>
            <dd class="mono">{changes()?.fromVersion} → {changes()?.toVersion}</dd>
            <dt>版本说明</dt>
            <dd>{changes()?.versionNote || '—'}</dd>
            <dt>LPK SHA256</dt>
            <dd class="mono">{update()?.lpkSha256 || '尚未构建'}</dd>
            <dt>平台任务</dt>
            <dd class="mono">{update()?.platformTaskId || '—'}</dd>
          </dl>
        </div>

        <div class="card">
          <h2 class="section-title">任务时间线</h2>
          <div class="hr" />
          <ul class="timeline">
            <For each={timeline()}>
              {(t) => (
                <li>
                  <div>{t.label}</div>
                  <div class="t">{fmtTime(t.at)}</div>
                </li>
              )}
            </For>
          </ul>
          <Show when={update()?.error}>
            <div class="banner danger">
              <Icon name="alert" size={15} /> {update()?.error}
            </div>
          </Show>
        </div>
      </div>
    </div>
  );
}
