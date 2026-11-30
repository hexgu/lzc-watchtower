import { For, Show, createMemo, createSignal } from 'solid-js';
import { api, type ImageInfo, type UpdateInfo } from '../api';
import { Icon, Pill, createPoller } from '../components/ui';
import { fmtTime, pkgShort, policyLabels, reasonLabels, shortSha, stateLabels, stateTone } from '../format';
import { navigate } from '../router';

export default function AppDetail(props: { id: string }) {
  const p = createPoller(() => api.app(props.id), 6000);
  const [busy, setBusy] = createSignal('');
  const [err, setErr] = createSignal('');
  const [drafts, setDrafts] = createSignal<Record<number, string>>({});

  const images = createMemo<ImageInfo[]>(() => p.data()?.images ?? []);
  const updates = createMemo<UpdateInfo[]>(() => p.data()?.updates ?? []);
  const app = createMemo(() => p.data()?.app);
  const enabled = createMemo(() => images().some((i) => i.enabled));
  const candidate = createMemo(() => updates().find((u) => u.state === 'AVAILABLE'));

  const check = async () => {
    setBusy('check');
    try {
      await api.check(props.id);
      await p.reload();
    } finally {
      setBusy('');
    }
  };

  const toggleTracking = async (v: boolean) => {
    setBusy('tracking');
    try {
      await api.tracking(props.id, { enabled: v });
      await p.reload();
    } finally {
      setBusy('');
    }
  };

  const setPolicy = async (im: ImageInfo, policy: string) => {
    setBusy(`policy-${im.id}`);
    try {
      await api.image(props.id, im.id, { policy });
      await p.reload();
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
    } catch (e: any) {
      setErr(e?.message ?? String(e));
    } finally {
      setBusy('');
    }
  };

  const setVersionSource = async (im: ImageInfo) => {
    setBusy(`version-${im.id}`);
    try {
      await api.image(props.id, im.id, { versionSource: true });
      await p.reload();
    } finally {
      setBusy('');
    }
  };

  return (
    <div>
      <div class="row" style={{ 'margin-bottom': '10px' }}>
        <button class="btn btn-ghost btn-sm" onClick={() => navigate('/apps')}>
          <Icon name="back" size={14} /> 应用
        </button>
      </div>

      <div class="topbar">
        <div>
          <h1 class="page-title">{app()?.title || pkgShort(props.id)}</h1>
          <div class="page-sub mono">{props.id}</div>
        </div>
        <div class="top-actions">
          <Show
            when={app()?.supported}
            fallback={<Pill tone="warn">{reasonLabels[app()?.unsupportedReason ?? ''] ?? app()?.unsupportedReason}</Pill>}
          >
            <Pill tone="ok">支持追踪</Pill>
          </Show>
          <button class="btn" onClick={check} disabled={busy() !== '' || !app()?.supported || !enabled()}>
            <Show when={busy() === 'check'} fallback={<Icon name="check" />}>
              <span class="spin" />
            </Show>
            立即检查
          </button>
          <Show when={candidate()}>
            {(u) => (
              <button class="btn btn-primary" onClick={() => navigate(`/updates/${u().id}`)}>
                <Icon name="update" /> 查看候选
              </button>
            )}
          </Show>
        </div>
      </div>

      <Show when={p.error() || err()}>
        <div class="banner danger" style={{ 'margin-bottom': '16px' }}>
          <Icon name="alert" size={15} /> {p.error() || err()}
        </div>
      </Show>

      <Show when={app()}>
        {(a) => (
          <>
            <div class="grid" style={{ 'grid-template-columns': '1fr' }}>
              <div class="card">
                <div class="section-head">
                  <h2 class="section-title">镜像追踪</h2>
                  <div class="row">
                    <span class="section-desc">追踪</span>
                    <label class="switch" title={a().supported ? '启用/关闭该应用的镜像追踪' : '先配置上游镜像'}>
                      <input
                        type="checkbox"
                        checked={enabled()}
                        disabled={busy() === 'tracking' || !a().supported}
                        onChange={(e) => toggleTracking(e.currentTarget.checked)}
                      />
                      <span class="track" />
                    </label>
                  </div>
                </div>
                <Show when={images().length} fallback={<div class="empty">该应用没有可追踪的外部镜像。</div>}>
                  <div class="table-wrap">
                    <table>
                      <thead>
                        <tr>
                          <th>服务</th>
                          <th>当前引用</th>
                          <th>上游镜像 / 检测源</th>
                          <th>策略</th>
                          <th>版本来源</th>
                          <th>状态</th>
                        </tr>
                      </thead>
                      <tbody>
                        <For each={images()}>
                          {(im) => (
                            <tr>
                              <td>
                                <div class="cell-title">{im.service}</div>
                                <div class="cell-sub">{im.location}</div>
                              </td>
                              <td>
                                <div class="mono ref" title={im.currentRef}>{im.currentRef}</div>
                                <Show when={im.originRef && im.originRef !== im.currentRef}>
                                  <div class="cell-sub">原始 {im.originRef}</div>
                                </Show>
                                <div class="cell-sub">digest {shortSha(im.currentDigest)}</div>
                              </td>
                              <td>
                                <div class="row" style={{ gap: '6px' }}>
                                  <input
                                    class="input mono"
                                    style={{ width: '280px', 'font-size': '11.5px' }}
                                    placeholder="docker.io/owner/image"
                                    value={draftFor(im)}
                                    onInput={(e) => setDraft(im.id, e.currentTarget.value)}
                                  />
                                  <button
                                    class="btn btn-sm"
                                    disabled={busy() === `source-${im.id}`}
                                    onClick={() => saveSource(im)}
                                  >
                                    <Show when={busy() === `source-${im.id}`} fallback={<Icon name="download" size={13} />}>
                                      <span class="spin" />
                                    </Show>
                                    保存源
                                  </button>
                                </div>
                                <Show when={im.checkRepo}>
                                  <div class="cell-sub">上游 {im.checkRepo}</div>
                                  <div class="cell-sub">写入 {im.pullRef}</div>
                                </Show>
                                <Show when={!im.checkRepo}>
                                  <div class="cell-sub" style={{ color: 'var(--warn)' }}>需要上游镜像</div>
                                </Show>
                              </td>
                              <td>
                                <select
                                  class="select"
                                  style={{ width: '130px' }}
                                  value={im.policy}
                                  disabled={busy() === `policy-${im.id}`}
                                  onChange={(e) => setPolicy(im, e.currentTarget.value)}
                                >
                                  <For each={Object.entries(policyLabels)}>
                                    {([v, label]) => <option value={v}>{label}</option>}
                                  </For>
                                </select>
                              </td>
                              <td>
                                <label class="row" style={{ gap: '6px' }} title="应用版本取该镜像的 Docker tag">
                                  <input
                                    type="radio"
                                    name={`version-${props.id}`}
                                    checked={im.versionSource}
                                    disabled={!im.checkRepo || busy() === `version-${im.id}`}
                                    onChange={() => setVersionSource(im)}
                                  />
                                  <span class="mono" style={{ 'font-size': '11px' }}>{im.versionSource ? '版本' : ''}</span>
                                </label>
                              </td>
                              <td>
                                <Show
                                  when={im.error}
                                  fallback={
                                    <Pill tone={im.checkRepo ? 'ok' : 'warn'}>
                                      {im.checkRepo ? im.status || 'OK' : 'NEEDS_SOURCE'}
                                    </Pill>
                                  }
                                >
                                  <Pill tone="danger">{im.error}</Pill>
                                </Show>
                                <Show when={im.latestRef}>
                                  <div class="cell-sub" style={{ 'margin-top': '4px' }}>{im.latestRef}</div>
                                </Show>
                              </td>
                            </tr>
                          )}
                        </For>
                      </tbody>
                    </table>
                  </div>
                </Show>
              </div>

              <div class="card">
                <h2 class="section-title">应用信息</h2>
                <div class="hr" />
                <dl class="kv">
                  <dt>包 ID</dt>
                  <dd class="mono">{a().pkgId}</dd>
                  <dt>版本</dt>
                  <dd class="mono">{a().version || '—'}</dd>
                  <dt>Owner</dt>
                  <dd>{a().ownerUid || '—'}</dd>
                  <dt>LPK 格式</dt>
                  <dd><Pill tone="muted">{a().format || '未知'}</Pill></dd>
                  <dt>签名</dt>
                  <dd>{a().signed ? <Pill tone="warn">签名包（将剥离）</Pill> : <Pill tone="muted">未签名</Pill>}</dd>
                  <dt>多实例</dt>
                  <dd>{a().multiInstance ? '是' : '否'}</dd>
                  <dt>LPK SHA256</dt>
                  <dd class="mono">{shortSha(a().lpkSha256)}</dd>
                  <dt>子域名</dt>
                  <dd class="mono">{a().subdomain || '—'}</dd>
                  <dt>最近检查</dt>
                  <dd>{a().lastCheckAt ? fmtTime(a().lastCheckAt) : '从未'}</dd>
                </dl>
                <Show when={!a().supported}>
                  <div class="banner warn" style={{ 'margin-top': '14px' }}>
                    <Icon name="alert" size={15} />
                    <div>
                      <Show
                        when={a().unsupportedReason === 'no_upstream'}
                        fallback={<>不支持原因：{reasonLabels[a().unsupportedReason ?? ''] ?? a().unsupportedReason}。该应用只会被列出，不能检查或重打包。</>}
                      >
                        该应用镜像来自 <code>registry.lazycat.cloud</code> 且没有上游映射。请在「镜像追踪」中为每个镜像填写官方上游（如
                        <code> docker.io/linuxserver/transmission</code>），保存后应用会自动加入追踪。
                      </Show>
                    </div>
                  </div>
                </Show>
                <Show when={a().signed && a().supported}>
                  <div class="banner warn" style={{ 'margin-top': '14px' }}>
                    <Icon name="shield" size={15} />
                    <div>商店签名包在重打包时会剥离签名，请确认平台允许覆盖安装。</div>
                  </div>
                </Show>
              </div>
            </div>

            <div class="card" style={{ 'margin-top': '18px' }}>
              <div class="section-head">
                <div>
                  <h2 class="section-title">更新记录</h2>
                  <div class="section-desc">该应用的所有候选与安装任务</div>
                </div>
              </div>
              <Show when={updates().length} fallback={<div class="empty">暂无更新记录。</div>}>
                <div class="table-wrap">
                  <table>
                    <thead>
                      <tr>
                        <th>版本</th>
                        <th>状态</th>
                        <th>创建</th>
                        <th>完成</th>
                        <th />
                      </tr>
                    </thead>
                    <tbody>
                      <For each={updates()}>
                        {(u) => (
                          <tr style={{ cursor: 'pointer' }} onClick={() => navigate(`/updates/${u.id}`)}>
                            <td class="mono">{u.fromVersion} → {u.toVersion}</td>
                            <td><Pill tone={stateTone(u.state)}>{stateLabels[u.state] ?? u.state}</Pill></td>
                            <td class="muted">{fmtTime(u.createdAt)}</td>
                            <td class="muted">{fmtTime(u.verifiedAt || u.appliedAt)}</td>
                            <td><Icon name="arrow" size={15} /></td>
                          </tr>
                        )}
                      </For>
                    </tbody>
                  </table>
                </div>
              </Show>
            </div>
          </>
        )}
      </Show>
    </div>
  );
}
