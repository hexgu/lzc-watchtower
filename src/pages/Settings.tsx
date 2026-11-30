import { For, Show, createEffect, createSignal } from 'solid-js';
import { api } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';

export default function Settings() {
  const p = createPoller(() => api.settings(), 15000);
  const [dryRun, setDryRun] = createSignal(true);
  const [policy, setPolicy] = createSignal('follow_tag');
  const [admin, setAdmin] = createSignal('');
  const [mirrors, setMirrors] = createSignal<{ from: string; to: string; enabled: boolean }[]>([]);
  const [fallback, setFallback] = createSignal(false);
  const [busy, setBusy] = createSignal('');
  const [msg, setMsg] = createSignal('');
  const [err, setErr] = createSignal('');

  createEffect(
    () => p.data(),
    (d) => {
      if (!d) return;
      setDryRun(d.dryRun);
      setPolicy(d.versionPolicy);
      setAdmin(d.adminUid);
      setMirrors(d.registry.mirrors.map((m) => ({ ...m })));
      setFallback(d.registry.fallbackToUpstream);
    },
  );

  const save = async (patch: any, label: string) => {
    setErr('');
    setMsg('');
    setBusy(label);
    try {
      await api.saveSettings(patch);
      setMsg('已保存');
      await p.reload();
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy('');
    }
  };

  const setMirror = (i: number, key: 'from' | 'to', v: string) => {
    setMirrors((list) => list.map((m, idx) => (idx === i ? { ...m, [key]: v } : m)));
  };

  return (
    <div>
      <div class="topbar">
        <div>
          <h1 class="page-title">设置</h1>
          <div class="page-sub">调度、版本策略、镜像源与管理员身份</div>
        </div>
        <div class="top-actions">
          <Pill tone={p.data()?.demo ? 'warn' : 'ok'}>{p.data()?.provider === 'mock' ? '演示模式' : '真实平台'}</Pill>
          <button class="btn" onClick={() => p.reload()}>
            <Icon name="refresh" /> 重新读取
          </button>
        </div>
      </div>

      <Show when={msg()}>
        <div class="banner info" style={{ 'margin-bottom': '14px' }}>
          <Icon name="check" size={15} /> {msg()}
        </div>
      </Show>
      <Show when={err()}>
        <div class="banner danger" style={{ 'margin-bottom': '14px' }}>
          <Icon name="alert" size={15} /> {err()}
        </div>
      </Show>

      <div class="grid" style={{ 'grid-template-columns': 'minmax(0, 1fr) minmax(0, 1fr)' }}>
        <div class="card">
          <h2 class="section-title">安全与调度</h2>
          <div class="hr" />
          <div class="field">
            <div class="row between">
              <div>
                <label>Dry-run（只检测不安装）</label>
                <div class="hint">默认开启。关闭后管理员仍需逐次批准与点击安装。</div>
              </div>
              <label class="switch">
                <input
                  type="checkbox"
                  checked={dryRun()}
                  disabled={busy() !== ''}
                  onChange={(e) => {
                    const v = e.currentTarget.checked;
                    setDryRun(v);
                    save({ dryRun: v }, 'dry');
                  }}
                />
                <span class="track" />
              </label>
            </div>
          </div>

          <div class="field">
            <label>版本策略</label>
            <select
              class="select"
              value={policy()}
              disabled={busy() !== ''}
              onChange={(e) => {
                const v = e.currentTarget.value;
                setPolicy(v);
                save({ versionPolicy: v }, 'policy');
              }}
            >
              <option value="follow_tag">follow_tag · 应用版本 = Docker tag（推荐）</option>
              <option value="build_suffix">build_suffix · 1.2.3+upd.N</option>
              <option value="keep">keep · 保持原版本</option>
            </select>
            <div class="hint">版本取「版本来源」镜像的 Docker tag（如 1.5.2）；tag 不是版本号时保留当前版本。</div>
          </div>

          <div class="field">
            <label>管理员 UID（后台安装身份）</label>
            <div class="row">
              <input class="input mono" value={admin()} onInput={(e) => setAdmin(e.currentTarget.value)} />
              <button class="btn" disabled={busy() !== ''} onClick={() => save({ adminUid: admin() }, 'admin')}>
                保存
              </button>
            </div>
            <div class="hint">后台定时任务使用该 UID 调用平台 API；首次访问会自动记录。</div>
          </div>

          <div class="hr" />
          <dl class="kv">
            <dt>调度间隔</dt>
            <dd class="mono">{p.data()?.checkInterval ?? '—'}</dd>
            <dt>更新器版本</dt>
            <dd class="mono">{p.data()?.version ?? '—'}</dd>
            <dt>平台类型</dt>
            <dd>{p.data()?.provider ?? '—'}</dd>
          </dl>
        </div>

        <div class="card">
          <div class="section-head">
            <div>
              <h2 class="section-title">镜像源映射</h2>
              <div class="section-desc">检测走镜像站，写回 LPK 时保留仓库路径</div>
            </div>
            <button
              class="btn btn-sm"
              onClick={() => setMirrors((m) => [...m, { from: '', to: '', enabled: true }])}
            >
              + 添加
            </button>
          </div>
          <Show when={mirrors().length} fallback={<div class="empty">没有配置镜像源。</div>}>
            <div class="stack">
              <For each={mirrors()}>
                {(m, i) => (
                  <div class="row">
                    <label class="switch" title="启用">
                      <input
                        type="checkbox"
                        checked={m.enabled}
                        onChange={(e) => {
                          const v = e.currentTarget.checked;
                          setMirrors((list) => list.map((x, idx) => (idx === i() ? { ...x, enabled: v } : x)));
                        }}
                      />
                      <span class="track" />
                    </label>
                    <input
                      class="input mono"
                      placeholder="上游 registry，如 ghcr.io"
                      value={m.from}
                      onInput={(e) => setMirror(i(), 'from', e.currentTarget.value)}
                    />
                    <span class="muted">→</span>
                    <input
                      class="input mono"
                      placeholder="镜像站，如 ghcr.nju.edu.cn"
                      value={m.to}
                      onInput={(e) => setMirror(i(), 'to', e.currentTarget.value)}
                    />
                    <button
                      class="btn btn-ghost btn-sm"
                      title="删除"
                      onClick={() => setMirrors((list) => list.filter((_, idx) => idx !== i()))}
                    >
                      <Icon name="x" size={14} />
                    </button>
                  </div>
                )}
              </For>
            </div>
          </Show>
          <div class="field" style={{ 'margin-top': '14px' }}>
            <div class="row between">
              <div>
                <label>镜像不可用时回退上游</label>
                <div class="hint">默认关闭；开启会直连上游 registry。</div>
              </div>
              <label class="switch">
                <input type="checkbox" checked={fallback()} onChange={(e) => setFallback(e.currentTarget.checked)} />
                <span class="track" />
              </label>
            </div>
          </div>
          <button
            class="btn btn-primary"
            disabled={busy() !== ''}
            onClick={() =>
              save({ registry: { mirrors: mirrors(), fallbackToUpstream: fallback() } }, 'registry')
            }
          >
            <Show when={busy() === 'registry'} fallback={<Icon name="check" />}>
              <span class="spin" />
            </Show>
            保存镜像源
          </button>
        </div>
      </div>

      <div class="card" style={{ 'margin-top': '18px' }}>
        <h2 class="section-title">说明</h2>
        <div class="hr" />
        <div class="stack dim" style={{ 'font-size': '13px' }}>
          <div>· 凭据只发往对应 host，绝不跨 host 复用；凭据加密存储于 SQLite。</div>
          <div>· 安装使用一次性 token + 短 TTL 的包下载地址，平台下载后立即失效。</div>
          <div>· 默认只允许 patch 级别；跨 major 会在更新详情中高亮提示。</div>
          <div>· 失败不会自动回滚，保留旧包供「回滚」手动触发。</div>
        </div>
      </div>
    </div>
  );
}
