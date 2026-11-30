import { For, Show, createEffect, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/solid/collapsible';
import { Field, FieldLabel } from '@ui-sdk/solid/field';
import { Input } from '@ui-sdk/solid/input';
import { Radio, RadioGroup, RadioIndicator } from '@ui-sdk/solid/radio';
import {
  Select,
  SelectContent,
  SelectItem,
  SelectItemIndicator,
  SelectLabel,
  SelectTrigger,
  SelectValue,
} from '@ui-sdk/solid/select';
import { Switch, SwitchThumb } from '@ui-sdk/solid/switch';
import { api, type ImageInfo, type UpdateInfo } from '../api';
import { Icon } from '../components/Icons';
import { AppAvatar, Banner, EmptyState, StatusPill, createPoller } from '../components/UiPrimitives';
import { fmtTime, pkgShort, policyLabels, reasonLabels, shortSha, stateLabels, stateTone } from '../format';
import { buildAppUrl, launchLightApp, openAppStoreDetail, triggerHaptic } from '../lib/lzc-client';
import { navigate } from '../router';
import { toaster } from '../store/watchtower';

const policyItems = Object.entries(policyLabels).map(([value, label]) => ({ value, label }));

export default function AppDetail(props: { id: string }) {
  const p = createPoller(() => api.app(props.id), 6000);
  const [busy, setBusy] = createSignal('');
  const [err, setErr] = createSignal('');
  const [drafts, setDrafts] = createSignal<Record<number, string>>({});

  const images = createMemo<ImageInfo[]>(() => p.data()?.images ?? []);
  const release = createMemo(() => p.data()?.release);
  const [releaseDraft, setReleaseDraft] = createSignal('');
  const updates = createMemo<UpdateInfo[]>(() => p.data()?.updates ?? []);
  const app = createMemo(() => p.data()?.app);
  const enabled = createMemo(() => images().some((i) => i.enabled));
  const candidate = createMemo(() => updates().find((u) => u.state === 'AVAILABLE'));
  const versionSourceId = createMemo(() => {
    const found = images().find((i) => i.versionSource);
    return found ? String(found.id) : null;
  });

  createEffect(
    () => p.data()?.app.releaseRepo,
    (repo) => {
      setReleaseDraft(repo ?? '');
    },
  );

  const releaseSourceLabel = (source?: string) =>
    source === 'manual' ? '手动指定' : source === 'homepage' ? '来自 homepage' : '未识别';

  const saveRelease = async () => {
    setBusy('release');
    setErr('');
    try {
      const res = await api.setReleaseSource(props.id, releaseDraft().trim());
      setReleaseDraft(res.repo);
      await p.reload();
      triggerHaptic('tick');
      toaster.success(res.repo ? `已指定发布仓库 ${res.repo}` : '已恢复按 homepage 自动解析');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const check = async () => {
    setBusy('check');
    setErr('');
    try {
      const res = await api.check(props.id);
      await p.reload();
      triggerHaptic('click');
      if (res.updateId) {
        toaster.info('发现可用更新', {
          action: { label: '查看 Diff', onAction: () => navigate(`/updates/${res.updateId}`) },
        });
      } else {
        toaster.success('检查完成，当前已是最新');
      }
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const toggleTracking = async (v: boolean) => {
    setBusy('tracking');
    setErr('');
    try {
      await api.tracking(props.id, { enabled: v });
      await p.reload();
      triggerHaptic('tick');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const setPolicy = async (im: ImageInfo, policy: string) => {
    setBusy(`policy-${im.id}`);
    setErr('');
    try {
      await api.image(props.id, im.id, { policy });
      await p.reload();
      toaster.success(`已更新 ${im.service} 策略`);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const draftFor = (im: ImageInfo) => drafts()[im.id] ?? (im.sourceOverride ? im.checkRepo : '');
  const setDraft = (id: number, v: string) => setDrafts((m) => ({ ...m, [id]: v }));

  const saveSource = async (im: ImageInfo) => {
    const upstreamRef = draftFor(im).trim();
    if (!upstreamRef) {
      setErr('请输入上游镜像，例如 docker.io/linuxserver/transmission');
      return;
    }
    setBusy(`source-${im.id}`);
    setErr('');
    try {
      const res = await api.image(props.id, im.id, { upstreamRef });
      if (res?.supported) {
        await api.tracking(props.id, { enabled: true });
      }
      setDrafts((m) => {
        const next = { ...m };
        delete next[im.id];
        return next;
      });
      await p.reload();
      triggerHaptic('click');
      toaster.success(`已保存 ${im.service} 上游镜像`);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const setVersionSource = async (imageId: number) => {
    setBusy(`version-${imageId}`);
    setErr('');
    try {
      await api.image(props.id, imageId, { versionSource: true });
      await p.reload();
      triggerHaptic('tick');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  return (
    <div>
      <div style={{ 'margin-bottom': '0.625rem' }}>
        <Button data-variant="ghost" data-size="sm" onClick={() => navigate('/apps')}>
          <Icon name="back" size={14} />
          返回应用列表
        </Button>
      </div>

      <div class="wt-topbar">
        <div class="wt-row" style={{ gap: '0.875rem' }}>
          <AppAvatar title={app()?.title || pkgShort(props.id)} icon={app()?.icon} pkgId={props.id} />
          <div>
            <div class="wt-row wt-wrap" style={{ gap: '0.5rem' }}>
              <h1 class="wt-topbar-title">{app()?.title || pkgShort(props.id)}</h1>
              <Show
                when={app()?.supported}
                fallback={
                  <StatusPill tone="warn">
                    {reasonLabels[app()?.unsupportedReason ?? ''] ?? app()?.unsupportedReason ?? '不支持'}
                  </StatusPill>
                }
              >
                <StatusPill tone="ok">支持追踪</StatusPill>
              </Show>
            </div>
            <div class="wt-topbar-sub mono">{props.id}</div>
          </div>
        </div>

        <div class="wt-actions">
          <Show when={app() && buildAppUrl(app()!)}>
            {(url) => (
              <Button onClick={() => launchLightApp(url(), props.id)}>
                <Icon name="external" size={15} />
                打开应用
              </Button>
            )}
          </Show>
          <Button onClick={() => openAppStoreDetail(props.id)}>
            <Icon name="store" size={15} />
            商店详情
          </Button>
          <Button
            onClick={check}
            disabled={busy() !== '' || !app()?.supported || !enabled()}
            focusableWhenDisabled
          >
            <Icon name="check" size={15} />
            立即检查
          </Button>
          <Show when={candidate()}>
            {(u) => (
              <Button data-variant="primary" onClick={() => navigate(`/updates/${u().id}`)}>
                <Icon name="update" size={15} />
                查看候选 ({u().toVersion})
              </Button>
            )}
          </Show>
        </div>
      </div>

      <Show when={p.error() || err()}>
        <div style={{ 'margin-bottom': '1rem' }}>
          <Banner tone="danger">{p.error() || err()}</Banner>
        </div>
      </Show>

      <Show when={app()}>
        {(a) => (
          <div class="wt-stack" style={{ gap: '1rem' }}>
            <Show when={!a().supported}>
              <Banner tone="warn">
                <Show
                  when={a().unsupportedReason === 'no_upstream'}
                  fallback={
                    <>
                      不支持原因：{reasonLabels[a().unsupportedReason ?? ''] ?? a().unsupportedReason}
                      。该应用只会被列出，不能检查或重打包。
                    </>
                  }
                >
                  该应用镜像来自 <code>registry.lazycat.cloud</code> 且没有上游映射。请在下方「镜像追踪」中填写官方上游（如
                  <code> docker.io/linuxserver/transmission</code>），保存后自动加入追踪。
                </Show>
              </Banner>
            </Show>

            <Show when={a().signed && a().supported}>
              <Banner tone="warn">商店签名包在重打包时会剥离签名，请确认平台允许覆盖安装。</Banner>
            </Show>

            <section class="wt-card" aria-labelledby="app-images-heading">
              <div class="wt-card-head">
                <div>
                  <h2 id="app-images-heading" class="wt-card-title">
                    镜像追踪
                  </h2>
                  <div class="wt-card-desc">配置各服务的检测上游、版本策略与主版本来源</div>
                </div>
                <div class="wt-row">
                  <span style={{ 'font-size': '0.84375rem', color: 'var(--wt-text-dim)' }}>启用追踪</span>
                  <Switch
                    aria-label="启用该应用的镜像追踪"
                    checked={enabled()}
                    disabled={busy() === 'tracking' || !a().supported}
                    onCheckedChange={(next) => void toggleTracking(next)}
                  >
                    <SwitchThumb />
                  </Switch>
                </div>
              </div>

              <Show when={images().length > 0} fallback={<EmptyState text="该应用没有可追踪的外部镜像。" />}>
                <RadioGroup
                  aria-label="应用版本来源镜像"
                  value={versionSourceId()}
                  onValueChange={(val) => {
                    if (val) void setVersionSource(Number(val));
                  }}
                >
                  <div class="wt-table-region" tabindex="0" role="region" aria-label="服务镜像配置表">
                    <table class="wt-table">
                      <caption>应用内各服务的镜像追踪配置</caption>
                      <thead>
                        <tr>
                          <th scope="col">服务</th>
                          <th scope="col">当前引用</th>
                          <th scope="col">上游镜像 / 检测源</th>
                          <th scope="col">更新策略</th>
                          <th scope="col">版本来源</th>
                          <th scope="col">状态</th>
                        </tr>
                      </thead>
                      <tbody>
                        <For each={images()}>
                          {(im) => (
                            <tr>
                              <th scope="row">
                                <div class="wt-cell-title">{im.service}</div>
                                <div class="wt-cell-sub">{im.location}</div>
                              </th>
                              <td data-label="当前引用">
                                <div class="mono" title={im.currentRef}>
                                  {im.currentRef}
                                </div>
                                <Show when={im.originRef && im.originRef !== im.currentRef}>
                                  <div class="wt-cell-sub">原始 {im.originRef}</div>
                                </Show>
                                <div class="wt-cell-sub">digest {shortSha(im.currentDigest)}</div>
                              </td>
                              <td data-label="上游镜像">
                                <div class="wt-stack" style={{ gap: '0.35rem', 'min-inline-size': '220px' }}>
                                  <div class="wt-row" style={{ gap: '0.375rem' }}>
                                    <Field style={{ flex: 1 }}>
                                      <FieldLabel style={{ position: 'absolute', width: '1px', height: '1px', overflow: 'hidden', 'clip-path': 'inset(50%)' }}>
                                        上游镜像 {im.service}
                                      </FieldLabel>
                                      <Input
                                        class="mono"
                                        placeholder="docker.io/owner/image"
                                        value={draftFor(im)}
                                        onValueChange={(v) => setDraft(im.id, v)}
                                      />
                                    </Field>
                                    <Button
                                      data-size="sm"
                                      disabled={busy() === `source-${im.id}`}
                                      aria-label={`保存上游 ${im.service}`}
                                      onClick={() => saveSource(im)}
                                    >
                                      <Icon name="download" size={13} />
                                      <span>保存</span>
                                    </Button>
                                  </div>
                                  <Show when={im.checkRepo} fallback={<div class="wt-cell-sub" style={{ color: 'var(--wt-warn)' }}>需要配置上游镜像</div>}>
                                    <div class="wt-cell-sub">
                                      检测 {im.checkRepo}
                                      {im.checkTag ? `:${im.checkTag}` : ''}
                                    </div>
                                    <div class="wt-cell-sub">写入 {im.pullRef}</div>
                                  </Show>
                                </div>
                              </td>
                              <td data-label="更新策略">
                                <Select
                                  items={policyItems}
                                  value={im.policy}
                                  disabled={busy() === `policy-${im.id}`}
                                  onValueChange={(val) => {
                                    if (val && typeof val === 'string' && val !== im.policy) {
                                      void setPolicy(im, val);
                                    }
                                  }}
                                >
                                  <SelectLabel style={{ position: 'absolute', width: '1px', height: '1px', overflow: 'hidden', 'clip-path': 'inset(50%)' }}>
                                    策略 {im.service}
                                  </SelectLabel>
                                  <SelectTrigger>
                                    <SelectValue />
                                  </SelectTrigger>
                                  <SelectContent>
                                    <For each={policyItems}>
                                      {(item) => (
                                        <SelectItem value={item.value}>
                                          {item.label}
                                          <SelectItemIndicator />
                                        </SelectItem>
                                      )}
                                    </For>
                                  </SelectContent>
                                </Select>
                              </td>
                              <td data-label="版本来源">
                                <label class="wt-row" style={{ gap: '0.4rem', cursor: im.checkRepo ? 'pointer' : 'not-allowed' }}>
                                  <Radio
                                    value={String(im.id)}
                                    disabled={!im.checkRepo || busy() === `version-${im.id}`}
                                    aria-label={`将 ${im.service} 设为版本来源`}
                                  >
                                    <RadioIndicator />
                                  </Radio>
                                  <span class="wt-nowrap" style={{ 'font-size': '0.8125rem' }}>
                                    {im.versionSource ? '主版本' : '设为'}
                                  </span>
                                </label>
                              </td>
                              <td data-label="状态">
                                <Show
                                  when={im.error}
                                  fallback={
                                    <StatusPill tone={im.checkRepo ? 'ok' : 'warn'}>
                                      {im.checkRepo ? im.status || 'OK' : '待配置源'}
                                    </StatusPill>
                                  }
                                >
                                  <StatusPill tone="danger">{im.error}</StatusPill>
                                </Show>
                                <Show when={im.latestRef}>
                                  <div class="wt-cell-sub" style={{ 'margin-top': '0.25rem' }}>
                                    {im.latestRef}
                                  </div>
                                </Show>
                              </td>
                            </tr>
                          )}
                        </For>
                      </tbody>
                    </table>
                  </div>
                </RadioGroup>
              </Show>
            </section>

            <div class="wt-grid wt-two-col">
              <section class="wt-card">
                <Collapsible defaultOpen>
                  <CollapsibleTrigger>
                    <span>应用与 LPK 元数据</span>
                    <Icon name="chevronDown" size={15} />
                  </CollapsibleTrigger>
                  <CollapsiblePanel>
                    <dl class="wt-kv">
                      <dt>包 ID</dt>
                      <dd class="mono">{a().pkgId}</dd>
                      <dt>当前版本</dt>
                      <dd class="mono">{a().version || '—'}</dd>
                      <dt>Owner</dt>
                      <dd>{a().ownerUid || '—'}</dd>
                      <dt>LPK 格式</dt>
                      <dd>
                        <StatusPill tone="muted">{a().format || '未知'}</StatusPill>
                      </dd>
                      <dt>签名状态</dt>
                      <dd>
                        {a().signed ? (
                          <StatusPill tone="warn">签名包（重打包将剥离）</StatusPill>
                        ) : (
                          <StatusPill tone="muted">未签名</StatusPill>
                        )}
                      </dd>
                      <dt>多实例</dt>
                      <dd>{a().multiInstance ? '是' : '否'}</dd>
                      <dt>LPK SHA256</dt>
                      <dd class="mono">{shortSha(a().lpkSha256)}</dd>
                      <dt>子域名</dt>
                      <dd class="mono">{a().subdomain || '—'}</dd>
                      <dt>最近检查</dt>
                      <dd class="mono">{a().lastCheckAt ? fmtTime(a().lastCheckAt) : '从未'}</dd>
                    </dl>
                    <hr class="wt-hr" />
                    <div class="wt-stack" style={{ gap: '0.5rem' }}>
                      <div class="wt-cell-title">更新内容来源</div>
                      <div class="wt-cell-sub">
                        package.yml homepage：
                        <Show when={a().homepage} fallback="未设置">
                          <a href={a().homepage} target="_blank" rel="noreferrer">
                            {a().homepage}
                          </a>
                        </Show>
                      </div>
                      <div class="wt-cell-sub">
                        生效仓库：{release()?.repo || '未识别'}（{releaseSourceLabel(release()?.source)}）
                      </div>
                      <div class="wt-row" style={{ gap: '0.375rem' }}>
                        <Field style={{ flex: 1 }}>
                          <FieldLabel>GitHub 发布仓库</FieldLabel>
                          <Input
                            class="mono"
                            placeholder="owner/repo 或 github.com 链接"
                            value={releaseDraft()}
                            onValueChange={(v) => setReleaseDraft(v)}
                          />
                        </Field>
                        <Button
                          data-size="sm"
                          disabled={busy() === 'release'}
                          aria-label="保存发布仓库"
                          onClick={saveRelease}
                        >
                          <Icon name="check" size={13} />
                          <span>保存</span>
                        </Button>
                      </div>
                      <div class="wt-cell-sub">留空保存则回到 package.yml homepage 自动解析。</div>
                    </div>
                  </CollapsiblePanel>
                </Collapsible>
              </section>

              <section class="wt-card" aria-labelledby="app-updates-heading">
                <div class="wt-card-head">
                  <div>
                    <h2 id="app-updates-heading" class="wt-card-title">
                      更新记录
                    </h2>
                    <div class="wt-card-desc">该应用的所有候选与安装任务</div>
                  </div>
                </div>
                <Show when={updates().length > 0} fallback={<EmptyState text="暂无更新记录。" />}>
                  <div class="wt-table-region" tabindex="0" role="region" aria-label="应用更新记录">
                    <table class="wt-table">
                      <caption>应用历史更新任务</caption>
                      <thead>
                        <tr>
                          <th scope="col">版本</th>
                          <th scope="col">状态</th>
                          <th scope="col">时间</th>
                          <th scope="col">操作</th>
                        </tr>
                      </thead>
                      <tbody>
                        <For each={updates()}>
                          {(u) => (
                            <tr>
                              <th scope="row" class="mono">
                                {u.fromVersion} → {u.toVersion}
                              </th>
                              <td data-label="状态">
                                <StatusPill tone={stateTone(u.state)}>
                                  {stateLabels[u.state] ?? u.state}
                                </StatusPill>
                              </td>
                              <td data-label="时间" class="mono" style={{ color: 'var(--wt-text-mute)' }}>
                                {fmtTime(u.verifiedAt || u.appliedAt || u.createdAt)}
                              </td>
                              <td data-label="操作">
                                <Button
                                  data-size="sm"
                                  data-variant="ghost"
                                  aria-label={`查看更新记录 ${u.id}`}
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
                  </div>
                </Show>
              </section>
            </div>
          </div>
        )}
      </Show>
    </div>
  );
}
