import { For, Show, createMemo, createSignal } from 'solid-js';
import { api } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';

interface Check {
  key: string;
  label: string;
  ok: boolean | string;
  detail: string;
}

export default function Setup() {
  const health = createPoller(() => api.health(), 10000);
  const [verify, setVerify] = createSignal<any>(null);
  const [busy, setBusy] = createSignal(false);
  const [err, setErr] = createSignal('');

  const run = async () => {
    setBusy(true);
    setErr('');
    try {
      setVerify(await api.verify());
      await health.reload();
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy(false);
    }
  };

  const checks = createMemo<Check[]>(() => {
    const h = health.data() ?? {};
    const v = verify() ?? {};
    const gw = h.gateway ?? v.gateway ?? 'unknown';
    const db = h.db ?? 'unknown';
    return [
      {
        key: 'gateway',
        label: '平台网关',
        ok: gw === 'ok',
        detail: gw === 'ok' ? `已连接（${h.provider ?? '—'}）` : String(gw),
      },
      { key: 'db', label: 'SQLite 数据库', ok: db === 'ok', detail: db === 'ok' ? 'WAL 模式，可写' : String(db) },
      {
        key: 'lpks',
        label: '/lpks 只读挂载',
        ok: v.lpks ?? null,
        detail: v.lpks == null ? '尚未运行自检' : v.lpks ? '目录可读' : '目录不可用',
      },
      {
        key: 'admin',
        label: '管理员与安装权限',
        ok: v.admin ? Boolean(v.admin.ok) : null,
        detail: v.admin
          ? `uid=${v.admin.uid} role=${v.admin.role ?? '—'} install=${v.admin.hasInstallPermission ?? '—'}`
          : '尚未运行自检',
      },
    ];
  });

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">环境自检</h1>
          <div class="page-sub">确认 socket、证书、/lpks 与管理员权限，再开始追踪</div>
        </div>
        <div class="top-actions">
          <button class="btn btn-primary" onClick={run} disabled={busy()}>
            <Show when={busy()} fallback={<Icon name="shield" />}>
              <span class="spin" />
            </Show>
            运行自检
          </button>
        </div>
      </div>

      <Show when={err()}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {err()}
        </div>
      </Show>

      <div class="grid stats" style={{ 'margin-bottom': '18px' }}>
        <For each={checks()}>
          {(c) => (
            <div class="card stat">
              <div class="stat-label">
                <Icon name={c.ok === true ? 'check' : c.ok === false ? 'alert' : 'clock'} size={15} />
                {c.label}
              </div>
              <div style={{ 'margin-top': '6px' }}>
                <Show
                  when={c.ok === true}
                  fallback={
                    <Show when={c.ok === false} fallback={<Pill tone="muted">未检查</Pill>}>
                      <Pill tone="danger">异常</Pill>
                    </Show>
                  }
                >
                  <Pill tone="ok">正常</Pill>
                </Show>
              </div>
              <div class="stat-foot" style={{ 'word-break': 'break-all' }}>{c.detail}</div>
            </div>
          )}
        </For>
      </div>

      <div class="grid" style={{ 'grid-template-columns': 'minmax(0, 1.3fr) minmax(0, 1fr)' }}>
        <div class="card">
          <h2 class="section-title">接入步骤</h2>
          <div class="hr" />
          <ul class="timeline">
            <li>
              <div>确认应用已声明 `net.internet`、`net.lan` 与 `compose.override` 权限</div>
              <div class="t">/lpks 只读挂载来自 compose override</div>
            </li>
            <li>
              <div>确认 `/lzcapp/run/sys/lzc-apis.socket` 与 `app.crt/app.key/box.crt` 存在</div>
              <div class="t">网关连接失败会直接报错，不会静默重试</div>
            </li>
            <li>
              <div>保存管理员 UID，并用 `QueryUserInfo` 校验 ADMIN 与安装权限</div>
              <div class="t">后台安装调用全部带 WithRealUID</div>
            </li>
            <li>
              <div>刷新清单，确认应用与不支持原因正确</div>
              <div class="t">无本地 LPK、内嵌镜像、模板化、多实例会被标记</div>
            </li>
            <li>
              <div>保持 dry-run，先检查并核对 diff，再逐次批准安装</div>
              <div class="t">默认不自动应用</div>
            </li>
          </ul>
        </div>

        <div class="card">
          <h2 class="section-title">原始结果</h2>
          <div class="hr" />
          <pre class="mono" style={{ 'white-space': 'pre-wrap', 'word-break': 'break-all', margin: 0, color: '#a4b0c6' }}>
            {JSON.stringify({ health: health.data() ?? null, verify: verify() ?? null }, null, 2)}
          </pre>
        </div>
      </div>
    </div>
  );
}
