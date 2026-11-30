import { For, Show, createEffect, createSignal } from 'solid-js';
import { confirm } from '@ui-sdk/solid/alert-dialog';
import { Button } from '@ui-sdk/solid/button';
import { Field, FieldDescription, FieldGroup, FieldLabel, FieldLegend, FieldSet } from '@ui-sdk/solid/field';
import { Input } from '@ui-sdk/solid/input';
import { usePreference } from '@ui-sdk/solid/preferences';
import { Select, SelectContent, SelectItem, SelectItemIndicator, SelectLabel, SelectTrigger, SelectValue } from '@ui-sdk/solid/select';
import { Switch, SwitchThumb } from '@ui-sdk/solid/switch';
import { api } from '../api';
import { Icon } from '../components/Icons';
import { Banner, StatusPill, ThemeControl, createPoller } from '../components/UiPrimitives';
import {
  AndroidThemeMode,
  getAndroidControlViewVisible,
  isAndroidWebShell,
  isIosWebShell,
  listOnlineEndDevices,
  notifyCurrentDevice,
  notifyEndDevice,
  openIosClientThemeMode,
  platformLabel,
  setAndroidControlViewVisible,
  setAndroidHostSnackBarEnabled,
  setAndroidThemeMode,
  triggerHaptic,
  type EndDeviceItem,
} from '../lib/lzc-client';
import { hapticsPref, hostSnackbarPref, notifyOnUpdatePref } from '../lib/preferences';
import { toaster } from '../store/watchtower';

const versionPolicies = [
  { value: 'follow_tag', label: 'follow_tag · 应用版本 = Docker tag（推荐）' },
  { value: 'build_suffix', label: 'build_suffix · 1.2.3+upd.N' },
  { value: 'keep', label: 'keep · 保持原版本' },
];

export default function Settings() {
  const p = createPoller(() => api.settings(), 15000);
  const notifyPref = usePreference(notifyOnUpdatePref);
  const hapticState = usePreference(hapticsPref);
  const snackbarState = usePreference(hostSnackbarPref);

  const [dryRun, setDryRun] = createSignal(true);
  const [policy, setPolicy] = createSignal('follow_tag');
  const [admin, setAdmin] = createSignal('');
  const [githubToken, setGithubToken] = createSignal('');
  const [githubTokenSet, setGithubTokenSet] = createSignal(false);
  const [mirrors, setMirrors] = createSignal<{ from: string; to: string; enabled: boolean }[]>([]);
  const [fallback, setFallback] = createSignal(false);
  const [busy, setBusy] = createSignal('');
  const [err, setErr] = createSignal('');

  const [devices, setDevices] = createSignal<EndDeviceItem[]>([]);
  const [selectedDevice, setSelectedDevice] = createSignal<string | null>(null);
  const [androidControlVisible, setAndroidControlVisible] = createSignal(true);

  createEffect(
    () => p.data(),
    (d) => {
      if (!d) return;
      setDryRun(d.dryRun ?? true);
      setPolicy(d.versionPolicy ?? 'follow_tag');
      setAdmin(d.adminUid ?? '');
      setGithubTokenSet(Boolean(d.githubTokenSet));
      setMirrors((d.registry?.mirrors ?? []).map((m) => ({ ...m })));
      setFallback(Boolean(d.registry?.fallbackToUpstream));
    },
  );

  const save = async (patch: Record<string, unknown>, label: string, successText = '设置已保存') => {
    setErr('');
    setBusy(label);
    try {
      await api.saveSettings(patch);
      await p.reload();
      triggerHaptic('tick');
      toaster.success(successText);
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy('');
    }
  };

  const saveGitHubToken = async (clear = false) => {
    const token = clear ? '' : githubToken().trim();
    if (!clear && !token) {
      setErr('请先填写 GitHub Token');
      return;
    }
    await save({ githubToken: token }, 'github-token', clear ? '已清除 GitHub Token' : 'GitHub Token 已加密保存');
    setGithubToken('');
  };

  const toggleDryRun = async (next: boolean) => {
    if (!next) {
      const ok = await confirm({
        title: '关闭 Dry-run 模式？',
        description: '关闭后，已批准的更新将可通过平台 InstallLPK 真实覆盖安装应用。',
        confirmLabel: '确认关闭',
        cancelLabel: '保持开启',
      });
      if (!ok) return;
    }
    setDryRun(next);
    await save({ dryRun: next }, 'dry', next ? '已开启 Dry-run（只检测不安装）' : '已关闭 Dry-run');
  };

  const setMirror = (i: number, key: 'from' | 'to', v: string) => {
    setMirrors((list) => list.map((m, idx) => (idx === i ? { ...m, [key]: v } : m)));
  };

  const testCurrentNotification = async () => {
    const res = await notifyCurrentDevice({
      title: '懒猫 Watchtower 测试通知',
      body: '当前设备已成功接入系统通知能力。',
      deeplinkUrl: 'lzc://client/app/open?appId=cloud.lazycat.app.watchtower&path=/#/settings',
    });
    if (res.sent) {
      toaster.success(`已通过 ${res.channel === 'lzc' ? '懒猫客户端网关' : '浏览器通知'} 发送`);
    } else {
      toaster.warning('当前环境未启用系统通知', {
        description: res.error || '请在懒猫客户端 WebShell 内或授权浏览器通知权限后重试',
      });
    }
  };

  const loadDevices = async () => {
    try {
      const list = await listOnlineEndDevices();
      const online = list.filter((d) => d.isOnline);
      setDevices(online);
      if (online.length > 0 && !selectedDevice()) {
        setSelectedDevice(online[0].uniqueDeivceId);
      }
      toaster.info(`发现 ${online.length} 台在线客户端设备`);
    } catch (e: unknown) {
      toaster.error('读取在线设备失败', {
        description: e instanceof Error ? e.message : String(e),
      });
    }
  };

  const pushToSelectedDevice = async () => {
    const udid = selectedDevice();
    if (!udid) return;
    try {
      await notifyEndDevice(udid, {
        title: '懒猫 Watchtower 定向推送',
        body: '来自 Watchtower 设置页的跨设备系统通知测试。',
        deeplinkUrl: 'lzc://client/app/open?appId=cloud.lazycat.app.watchtower&path=/',
      });
      toaster.success('定向系统通知已发送');
    } catch (e: unknown) {
      toaster.error('发送失败', { description: e instanceof Error ? e.message : String(e) });
    }
  };

  const toggleAndroidControlBar = async () => {
    const current = await getAndroidControlViewVisible();
    await setAndroidControlViewVisible(!current);
    setAndroidControlVisible(!current);
    toaster.info(!current ? '已显示 Android 宿主控制栏' : '已隐藏 Android 宿主控制栏');
  };

  return (
    <div>
      <div class="wt-topbar">
        <div>
          <h1 class="wt-topbar-title">设置</h1>
          <div class="wt-topbar-sub">安全开关、版本策略、镜像源映射与懒猫客户端能力集成</div>
        </div>
        <div class="wt-actions">
          <StatusPill tone={p.data()?.demo ? 'warn' : 'ok'}>
            {p.data()?.provider === 'mock' ? '演示模式' : '真实平台'}
          </StatusPill>
          <Button onClick={() => p.reload()}>
            <Icon name="refresh" size={15} />
            重新读取
          </Button>
        </div>
      </div>

      <Show when={err()}>
        <div style={{ 'margin-bottom': '1rem' }}>
          <Banner tone="danger">{err()}</Banner>
        </div>
      </Show>

      <div class="wt-grid wt-two-col">
        <section class="wt-card">
          <FieldSet>
            <FieldLegend>安全与调度</FieldLegend>
            <FieldGroup>
              <Field data-layout="row">
                <div class="wt-stack" style={{ gap: '0.1875rem' }}>
                  <FieldLabel>Dry-run（只检测不安装）</FieldLabel>
                  <FieldDescription>默认开启；关闭后管理员仍需逐次批准并点击安装。</FieldDescription>
                </div>
                <Switch
                  checked={dryRun()}
                  disabled={busy() !== ''}
                  onCheckedChange={(next, details) => {
                    if (details.reason === 'imperative') return;
                    void toggleDryRun(next);
                  }}
                >
                  <SwitchThumb />
                </Switch>
              </Field>

              <Field>
                <FieldLabel>版本策略</FieldLabel>
                <Select
                  items={versionPolicies}
                  value={policy()}
                  disabled={busy() !== ''}
                  onValueChange={(next) => {
                    if (next && typeof next === 'string') {
                      setPolicy(next);
                      void save({ versionPolicy: next }, 'policy', '版本策略已更新');
                    }
                  }}
                >
                  <SelectTrigger>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    <For each={versionPolicies}>
                      {(item) => (
                        <SelectItem value={item.value}>
                          {item.label}
                          <SelectItemIndicator />
                        </SelectItem>
                      )}
                    </For>
                  </SelectContent>
                </Select>
                <FieldDescription>
                  版本取「版本来源」镜像的 Docker tag（如 1.5.2）；tag 非版本号时保留当前版本。
                </FieldDescription>
              </Field>

              <Field>
                <FieldLabel>管理员 UID（后台安装身份）</FieldLabel>
                <div class="wt-row">
                  <Input
                    class="mono"
                    value={admin()}
                    onValueChange={(v) => setAdmin(v)}
                    style={{ flex: 1 }}
                  />
                  <Button
                    disabled={busy() !== ''}
                    onClick={() => save({ adminUid: admin() }, 'admin', '管理员 UID 已保存')}
                  >
                    保存管理员 UID
                  </Button>
                </div>
                <FieldDescription>后台定时任务使用该 UID 调用平台 API；首次访问自动记录。</FieldDescription>
              </Field>

              <Field>
                <FieldLabel>GitHub API Token（可选，提高 Release 限额）</FieldLabel>
                <div class="wt-row wt-wrap">
                  <Input
                    type="password"
                    class="mono"
                    placeholder={githubTokenSet() ? '已配置；输入新 Token 可覆盖' : 'ghp_… 或 github_pat_…'}
                    value={githubToken()}
                    onValueChange={(v) => setGithubToken(v)}
                    style={{ flex: 1, 'min-inline-size': '220px' }}
                  />
                  <Button disabled={busy() !== ''} onClick={() => void saveGitHubToken()}>
                    保存 Token
                  </Button>
                  <Show when={githubTokenSet()}>
                    <Button data-variant="ghost" disabled={busy() !== ''} onClick={() => void saveGitHubToken(true)}>
                      清除
                    </Button>
                  </Show>
                </div>
                <FieldDescription>
                  未配置时使用 GitHub 匿名额度（60 次/小时，按出口 IP 计算）；配置后 5000 次/小时。Token
                  加密保存在本机数据库，只发给 api.github.com。
                </FieldDescription>
                <StatusPill tone={githubTokenSet() ? 'ok' : 'muted'}>
                  {githubTokenSet() ? '已配置 Token' : '未配置 Token（匿名额度）'}
                </StatusPill>
              </Field>
            </FieldGroup>

            <hr class="wt-hr" />
            <dl class="wt-kv">
              <dt>调度间隔</dt>
              <dd class="mono">{p.data()?.checkInterval ?? '—'}</dd>
              <dt>更新器版本</dt>
              <dd class="mono">{p.data()?.version ?? '—'}</dd>
              <dt>平台类型</dt>
              <dd>{p.data()?.provider ?? '—'}</dd>
            </dl>
          </FieldSet>
        </section>

        <section class="wt-card">
          <div class="wt-card-head">
            <div>
              <h2 class="wt-card-title">镜像源映射</h2>
              <div class="wt-card-desc">检测走镜像站，写回 LPK 时保留原仓库路径</div>
            </div>
            <Button
              data-size="sm"
              onClick={() => setMirrors((m) => [...m, { from: '', to: '', enabled: true }])}
            >
              <Icon name="plus" size={14} />
              添加映射
            </Button>
          </div>

          <Show
            when={mirrors().length > 0}
            fallback={<div class="wt-empty" style={{ padding: '1.25rem 0' }}>尚未配置镜像源映射。</div>}
          >
            <div class="wt-stack">
              <For each={mirrors()}>
                {(m, i) => (
                  <div class="wt-row wt-wrap" style={{ gap: '0.5rem' }}>
                    <Switch
                      aria-label={`启用镜像映射 ${i() + 1}`}
                      checked={m.enabled}
                      onCheckedChange={(v) => {
                        setMirrors((list) => list.map((x, idx) => (idx === i() ? { ...x, enabled: v } : x)));
                      }}
                    >
                      <SwitchThumb />
                    </Switch>
                    <Input
                      aria-label={`上游 registry ${i() + 1}`}
                      class="mono"
                      style={{ flex: 1, 'min-inline-size': '130px' }}
                      placeholder="上游，如 ghcr.io"
                      value={m.from}
                      onValueChange={(v) => setMirror(i(), 'from', v)}
                    />
                    <span style={{ color: 'var(--wt-text-mute)' }}>→</span>
                    <Input
                      aria-label={`镜像站 ${i() + 1}`}
                      class="mono"
                      style={{ flex: 1, 'min-inline-size': '130px' }}
                      placeholder="镜像站，如 ghcr.nju.edu.cn"
                      value={m.to}
                      onValueChange={(v) => setMirror(i(), 'to', v)}
                    />
                    <Button
                      data-variant="ghost"
                      data-size="sm"
                      data-icon-only
                      aria-label={`删除镜像映射 ${i() + 1}`}
                      onClick={() => setMirrors((list) => list.filter((_, idx) => idx !== i()))}
                    >
                      <Icon name="x" size={14} />
                    </Button>
                  </div>
                )}
              </For>
            </div>
          </Show>

          <hr class="wt-hr" />
          <Field data-layout="row" style={{ 'margin-bottom': '1rem' }}>
            <div class="wt-stack" style={{ gap: '0.1875rem' }}>
              <FieldLabel>镜像不可用时回退上游</FieldLabel>
              <FieldDescription>默认关闭；开启后会直接连接上游 registry。</FieldDescription>
            </div>
            <Switch checked={fallback()} onCheckedChange={(v) => setFallback(v)}>
              <SwitchThumb />
            </Switch>
          </Field>

          <Button
            data-variant="primary"
            disabled={busy() !== ''}
            onClick={() =>
              save(
                { registry: { mirrors: mirrors(), fallbackToUpstream: fallback() } },
                'registry',
                '镜像源配置已保存',
              )
            }
          >
            <Icon name="check" size={15} />
            保存镜像源
          </Button>
        </section>
      </div>

      <div class="wt-grid wt-two-col" style={{ 'margin-top': '1rem' }}>
        <section class="wt-card">
          <div class="wt-card-head">
            <div>
              <h2 class="wt-card-title">外观与懒猫客户端集成</h2>
              <div class="wt-card-desc">当前环境：{platformLabel()}</div>
            </div>
          </div>

          <div class="wt-stack" style={{ gap: '1rem' }}>
            <div class="wt-stack" style={{ gap: '0.375rem' }}>
              <div style={{ 'font-size': '0.8125rem', 'font-weight': 600 }}>界面色彩模式</div>
              <ThemeControl />
              <div style={{ 'font-size': '0.78125rem', color: 'var(--wt-text-mute)' }}>
                切换浅色时自动同步 <code>lzcapp-disable-dark</code>、iOS 状态栏样式与 Android 状态栏底色。
              </div>
            </div>

            <Field data-layout="row">
              <div class="wt-stack" style={{ gap: '0.1875rem' }}>
                <FieldLabel>更新与安装系统通知</FieldLabel>
                <FieldDescription>通过懒猫客户端网关推送候选发现、完成与失败提醒。</FieldDescription>
              </div>
              <Switch
                checked={notifyPref().value === 'on'}
                onCheckedChange={(v) => notifyOnUpdatePref.set(v ? 'on' : 'off')}
              >
                <SwitchThumb />
              </Switch>
            </Field>

            <Field data-layout="row">
              <div class="wt-stack" style={{ gap: '0.1875rem' }}>
                <FieldLabel>移动端触感反馈 (Haptics)</FieldLabel>
                <FieldDescription>在关键确认与操作完成时触发轻微原生震动反馈。</FieldDescription>
              </div>
              <Switch
                checked={hapticState().value === 'on'}
                onCheckedChange={(v) => hapticsPref.set(v ? 'on' : 'off')}
              >
                <SwitchThumb />
              </Switch>
            </Field>

            <div class="wt-row wt-wrap">
              <Button data-size="sm" onClick={testCurrentNotification}>
                <Icon name="bell" size={14} />
                测试当前设备通知
              </Button>
              <Button data-size="sm" onClick={loadDevices}>
                <Icon name="refresh" size={14} />
                读取在线设备
              </Button>
            </div>

            <Show when={devices().length > 0}>
              <div class="wt-row wt-wrap">
                <Select
                  items={devices().map((d) => ({
                    value: d.uniqueDeivceId,
                    label: `${d.name || d.uniqueDeivceId} (${d.os || '未知'})`,
                  }))}
                  value={selectedDevice()}
                  onValueChange={(v) => {
                    if (typeof v === 'string') setSelectedDevice(v);
                  }}
                >
                  <SelectLabel style={{ position: 'absolute', width: '1px', height: '1px', overflow: 'hidden', 'clip-path': 'inset(50%)' }}>
                    选择目标在线设备
                  </SelectLabel>
                  <SelectTrigger style={{ flex: 1 }}>
                    <SelectValue placeholder="选择设备" />
                  </SelectTrigger>
                  <SelectContent>
                    <For each={devices()}>
                      {(d) => (
                        <SelectItem value={d.uniqueDeivceId}>
                          {d.name || d.uniqueDeivceId} ({d.os || '未知'})
                          <SelectItemIndicator />
                        </SelectItem>
                      )}
                    </For>
                  </SelectContent>
                </Select>
                <Button data-size="sm" data-variant="primary" onClick={pushToSelectedDevice}>
                  定向推送
                </Button>
              </div>
            </Show>

            <Show when={isAndroidWebShell()}>
              <hr class="wt-hr" />
              <Field data-layout="row">
                <div class="wt-stack" style={{ gap: '0.1875rem' }}>
                  <FieldLabel>禁用 Android 宿主 Snackbar</FieldLabel>
                  <FieldDescription>由页面内 Toast 统一接管提示，避免与宿主下载条重复。</FieldDescription>
                </div>
                <Switch
                  checked={snackbarState().value === 'disabled'}
                  onCheckedChange={(disabled) => {
                    hostSnackbarPref.set(disabled ? 'disabled' : 'enabled');
                    setAndroidHostSnackBarEnabled(!disabled);
                  }}
                >
                  <SwitchThumb />
                </Switch>
              </Field>
              <div class="wt-row wt-wrap">
                <Button data-size="sm" onClick={toggleAndroidControlBar}>
                  {androidControlVisible() ? '隐藏宿主控制栏' : '显示宿主控制栏'}
                </Button>
                <Button
                  data-size="sm"
                  onClick={() => {
                    setAndroidThemeMode(AndroidThemeMode.FOLLOW_SYSTEM, 0);
                    toaster.info('已通知 Android 宿主跟随系统主题');
                  }}
                >
                  宿主主题跟随系统
                </Button>
              </div>
            </Show>

            <Show when={isIosWebShell()}>
              <hr class="wt-hr" />
              <div class="wt-row wt-wrap">
                <Button
                  data-size="sm"
                  onClick={() => {
                    if (!openIosClientThemeMode()) {
                      toaster.warning('当前 iOS 客户端未注入主题设置桥接');
                    }
                  }}
                >
                  打开 iOS 客户端主题页
                </Button>
              </div>
            </Show>
          </div>
        </section>

        <section class="wt-card">
          <h2 class="wt-card-title">安全与架构说明</h2>
          <hr class="wt-hr" />
          <div class="wt-stack" style={{ 'font-size': '0.84375rem', color: 'var(--wt-text-dim)' }}>
            <div>· 凭据仅发往对应 registry host，绝不跨 host 复用，并加密持久化在 SQLite 中。</div>
            <div>· 安装使用一次性 token 与短 TTL 下载地址，平台下载完成后立即失效。</div>
            <div>· 默认策略仅自动允许 patch 级别变化；跨 major 跳变会在 Diff 视图高亮警示。</div>
            <div>· 升级失败不会自动回滚，保留旧版本 LPK 元数据以供「回滚」手动触发。</div>
          </div>
        </section>
      </div>
    </div>
  );
}
