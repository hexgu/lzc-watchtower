import { For, Match, Show, Switch, createEffect, createMemo } from 'solid-js';
import { api } from './api';
import { Icon, Pill, createPoller } from './components/ui';
import { parseRoute, route, navigate } from './router';
import './styles.css';
import Overview from './pages/Overview';
import Apps from './pages/Apps';
import AppDetail from './pages/AppDetail';
import UpdateDetail from './pages/UpdateDetail';
import History from './pages/History';
import Settings from './pages/Settings';
import Audit from './pages/Audit';
import Setup from './pages/Setup';

const nav = [
  { key: 'overview', label: '概览', path: '/', icon: 'overview' },
  { key: 'apps', label: '应用', path: '/apps', icon: 'apps' },
  { key: 'history', label: '历史', path: '/history', icon: 'history' },
  { key: 'settings', label: '设置', path: '/settings', icon: 'settings' },
  { key: 'audit', label: '审计', path: '/audit', icon: 'audit' },
  { key: 'setup', label: '环境自检', path: '/setup', icon: 'setup' },
];

export default function App() {
  const r = createMemo(() => parseRoute(route()));
  const me = createPoller(() => api.me().catch(() => null), 20000);
  const updates = createPoller(() => api.updates('AVAILABLE').catch(() => ({ updates: [] })), 15000);

  const available = createMemo(() => updates.data()?.updates?.length ?? 0);

  createEffect(
    () => r().segment,
    (seg) => {
      const item = nav.find((n) => n.key === seg);
      document.title = item ? `${item.label} · 懒猫 Watchtower` : '懒猫 Watchtower';
    },
  );

  const isActive = (key: string) => {
    const seg = r().segment;
    if (key === 'apps') return seg === 'apps';
    if (key === 'overview') return seg === 'overview';
    return seg === key;
  };

  return (
    <div class="shell">
      <aside class="sidebar">
        <div class="brand">
          <div class="brand-mark">W</div>
          <div>
            <div class="brand-title">懒猫 Watchtower</div>
            <div class="brand-sub">LPK Auto Updater</div>
          </div>
        </div>

        <div class="nav-label">工作台</div>
        <nav class="nav">
          <For each={nav}>
            {(n) => (
              <a class={isActive(n.key) ? 'nav-item active' : 'nav-item'} href={`#${n.path}`}>
                <Icon name={n.icon} />
                <span>{n.label}</span>
                <Show when={n.key === 'apps' && available() > 0}>
                  <span class="nav-badge">{available()}</span>
                </Show>
              </a>
            )}
          </For>
        </nav>

        <div class="sidebar-foot">
          <div>
            <span class={me.data()?.demo ? 'dot warn' : 'dot'} />
            {me.data()?.demo ? '演示模式（mock 平台）' : '已连接懒猫平台'}
          </div>
          <div style={{ 'margin-top': '4px' }}>uid: {me.data()?.uid ?? '—'}</div>
          <div style={{ 'margin-top': '4px' }}>role: {me.data()?.role ?? '—'}</div>
        </div>
      </aside>

      <main class="main">
        <Switch>
          <Match when={r().segment === 'overview'}>
            <Overview />
          </Match>
          <Match when={r().segment === 'apps' && !r().param}>
            <Apps />
          </Match>
          <Match when={r().segment === 'apps' && r().param}>
            <Show keyed when={r().param}>
              {(id) => <AppDetail id={id} />}
            </Show>
          </Match>
          <Match when={r().segment === 'updates' && r().param}>
            <Show keyed when={r().param}>
              {(id) => <UpdateDetail id={id} />}
            </Show>
          </Match>
          <Match when={r().segment === 'history'}>
            <History />
          </Match>
          <Match when={r().segment === 'settings'}>
            <Settings />
          </Match>
          <Match when={r().segment === 'audit'}>
            <Audit />
          </Match>
          <Match when={r().segment === 'setup'}>
            <Setup />
          </Match>
          <Match when={true}>
            <div class="card">
              <div class="empty">页面不存在。</div>
              <div class="row" style={{ 'justify-content': 'center' }}>
                <button class="btn" onClick={() => navigate('/')}>
                  返回概览
                </button>
              </div>
            </div>
          </Match>
        </Switch>

        <footer class="muted" style={{ 'margin-top': '40px', 'font-size': '11.5px' }}>
          <div class="row" style={{ gap: '8px' }}>
            <Pill tone="muted">LPK V2</Pill>
            <span>·</span>
            <span>安装走平台 InstallLPK，不使用 Docker socket</span>
            <span>·</span>
            <span>数据保留在 /lzcapp/var</span>
          </div>
        </footer>
      </main>
    </div>
  );
}
