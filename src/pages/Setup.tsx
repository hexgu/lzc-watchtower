import { For, Show, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from '@ui-sdk/solid/collapsible';
import {
  Timeline,
  TimelineConnector,
  TimelineDescription,
  TimelineItem,
  TimelineMarker,
  TimelineTitle,
} from '@ui-sdk/solid/timeline';
import { api, type VerifyInfo } from '../api';
import { Icon } from '../components/Icons';
import { Banner, StatCard, StatusPill, createPoller } from '../components/UiPrimitives';
import { getClientCapabilities, shareTextOrUrl, triggerHaptic } from '../lib/lzc-client';
import { toaster } from '../store/watchtower';

interface CheckRow {
  key: string;
  label: string;
  ok: boolean | null;
  detail: string;
}

export default function Setup() {
  const health = createPoller(() => api.health(), 10000);
  const [verify, setVerify] = createSignal<VerifyInfo | null>(null);
  const [err, setErr] = createSignal('');

  const capabilities = createMemo(() => getClientCapabilities());

  const run = async () => {
    setErr('');
    try {
      setVerify(await api.verify());
      await health.reload();
      triggerHaptic('click');
      toaster.success('环境自检完成');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    }
  };

  const shareDiagnostics = async () => {
    const payload = JSON.stringify(
      {
        health: health.data() ?? null,
        verify: verify() ?? null,
        clientCapabilities: capabilities(),
      },
      null,
      2,
    );
    const mode = await shareTextOrUrl(payload);
    toaster.success(mode === 'clipboard' ? '诊断 JSON 已复制到剪贴板' : '已调起系统分享');
  };

  const checks = createMemo<CheckRow[]>(() => {
    const h = health.data();
    const v = verify();
    const gw = h?.gateway ?? v?.gateway ?? 'unknown';
    const db = h?.db ?? 'unknown';
    return [
      {
        key: 'gateway',
        label: '平台网关',
        ok: gw === 'ok',
        detail: gw === 'ok' ? `已连接（${h?.provider ?? '—'}）` : String(gw),
      },
      {
        key: 'db',
        label: 'SQLite 数据库',
        ok: db === 'ok',
        detail: db === 'ok' ? 'WAL 模式，可写' : String(db),
      },
      {
        key: 'lpks',
        label: '/lpks 只读挂载',
        ok: v ? Boolean(v.lpks) : null,
        detail: v == null ? '尚未运行自检' : v.lpks ? '目录可读' : '目录不可用',
      },
      {
        key: 'admin',
        label: '管理员与安装权限',
        ok: v?.admin ? Boolean(v.admin.ok) : null,
        detail: v?.admin
          ? `uid=${v.admin.uid} role=${v.admin.role ?? '—'} install=${v.admin.hasInstallPermission ?? '—'}`
          : '尚未运行自检',
      },
    ];
  });

  return (
    <div>
      <div class="wt-topbar">
        <div>
          <h1 class="wt-topbar-title">环境自检</h1>
          <div class="wt-topbar-sub">核查平台 socket、/lpks 挂载、管理员权限与懒猫客户端前端能力</div>
        </div>
        <div class="wt-actions">
          <Button onClick={shareDiagnostics}>
            <Icon name="share" size={15} />
            分享诊断报告
          </Button>
          <Button data-variant="primary" onClick={run} pendingAnnouncement="正在运行环境自检">
            <span data-show="idle" aria-hidden="true" style={{ display: 'inline-flex' }}>
              <Icon name="shield" size={15} />
            </span>
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            运行自检
          </Button>
        </div>
      </div>

      <Show when={err()}>
        <div style={{ 'margin-bottom': '1rem' }}>
          <Banner tone="danger">{err()}</Banner>
        </div>
      </Show>

      <div class="wt-grid wt-stats" style={{ 'margin-bottom': '1rem' }}>
        <For each={checks()}>
          {(c) => (
            <StatCard
              label={c.label}
              icon={c.ok === true ? 'check' : c.ok === false ? 'alert' : 'clock'}
              tone={c.ok === true ? 'green' : c.ok === false ? 'red' : ''}
              value={
                <StatusPill tone={c.ok === true ? 'ok' : c.ok === false ? 'danger' : 'muted'}>
                  {c.ok === true ? '正常' : c.ok === false ? '异常' : '未检查'}
                </StatusPill>
              }
              foot={c.detail}
            />
          )}
        </For>
      </div>

      <section class="wt-card" style={{ 'margin-bottom': '1rem' }} aria-labelledby="client-cap-heading">
        <div class="wt-card-head">
          <div>
            <h2 id="client-cap-heading" class="wt-card-title">
              懒猫客户端前端能力检测矩阵
            </h2>
            <div class="wt-card-desc">
              依据当前容器或浏览器注入的 SDK / JSBridge / CSS 安全区变量实时检测
            </div>
          </div>
        </div>

        <div class="wt-table-region" tabindex="0" role="region" aria-label="客户端能力检测表">
          <table class="wt-table">
            <caption>客户端宿主前端能力检测结果</caption>
            <thead>
              <tr>
                <th scope="col">能力项</th>
                <th scope="col">状态</th>
                <th scope="col">探测详情</th>
              </tr>
            </thead>
            <tbody>
              <For each={capabilities()}>
                {(cap) => (
                  <tr>
                    <th scope="row" style={{ 'font-weight': 600 }}>
                      {cap.label}
                    </th>
                    <td data-label="状态">
                      <StatusPill tone={cap.supported ? 'ok' : 'muted'}>
                        {cap.supported ? '可用' : '浏览器兜底'}
                      </StatusPill>
                    </td>
                    <td data-label="探测详情" class="mono" style={{ color: 'var(--wt-text-dim)' }}>
                      {cap.detail}
                    </td>
                  </tr>
                )}
              </For>
            </tbody>
          </table>
        </div>
      </section>

      <div class="wt-grid wt-split">
        <section class="wt-card">
          <h2 class="wt-card-title" style={{ 'margin-bottom': '0.875rem' }}>
            接入与核查清单
          </h2>
          <Timeline aria-label="接入步骤">
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>声明权限与只读挂载</TimelineTitle>
              <TimelineDescription>
                确认应用声明了 <code>net.internet</code>、<code>net.lan</code>、<code>compose.override</code> 与可选 <code>user.notify</code>。
              </TimelineDescription>
            </TimelineItem>
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>平台网关证书与 Socket</TimelineTitle>
              <TimelineDescription>
                确认 <code>/lzcapp/run/sys/lzc-apis.socket</code> 与证书就绪，网关连接失败会直接显式报错。
              </TimelineDescription>
            </TimelineItem>
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>管理员权限校验</TimelineTitle>
              <TimelineDescription>
                保存管理员 UID 后通过 <code>QueryUserInfo</code> 校验 ADMIN 与应用安装权限。
              </TimelineDescription>
            </TimelineItem>
            <TimelineItem>
              <TimelineMarker />
              <TimelineConnector />
              <TimelineTitle>保持 Dry-run 核对差异</TimelineTitle>
              <TimelineDescription>
                默认不自动覆盖安装；确认镜像 Diff 无误后逐次批准并构建安装。
              </TimelineDescription>
            </TimelineItem>
          </Timeline>
        </section>

        <section class="wt-card">
          <Collapsible defaultOpen>
            <CollapsibleTrigger>
              <span>原始检测响应 JSON</span>
              <Icon name="chevronDown" size={15} />
            </CollapsibleTrigger>
            <CollapsiblePanel>
              <pre
                class="mono"
                style={{
                  'white-space': 'pre-wrap',
                  'word-break': 'break-all',
                  margin: 0,
                  padding: '0.75rem',
                  'border-radius': 'var(--wt-radius-sm)',
                  background: 'var(--wt-bg-subtle)',
                  color: 'var(--wt-text-dim)',
                }}
              >
                {JSON.stringify({ health: health.data() ?? null, verify: verify() ?? null }, null, 2)}
              </pre>
            </CollapsiblePanel>
          </Collapsible>
        </section>
      </div>
    </div>
  );
}
