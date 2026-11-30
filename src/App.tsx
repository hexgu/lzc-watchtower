import { Match, Show, Switch, createMemo, onSettled } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { AppShell } from './components/AppShell';
import { initWatchtowerAgent } from './lib/agent';
import AppDetail from './pages/AppDetail';
import Apps from './pages/Apps';
import Audit from './pages/Audit';
import History from './pages/History';
import Overview from './pages/Overview';
import Settings from './pages/Settings';
import Setup from './pages/Setup';
import UpdateDetail from './pages/UpdateDetail';
import { navigate, parseRoute, route } from './router';
import './styles.css';

export default function App() {
  const r = createMemo(() => parseRoute(route()));

  onSettled(() => initWatchtowerAgent());

  return (
    <AppShell>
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
          <div class="wt-card" style={{ 'text-align': 'center', padding: '3rem 1.25rem' }}>
            <p style={{ margin: '0 0 1rem', color: 'var(--wt-text-mute)' }}>页面不存在。</p>
            <Button data-variant="primary" onClick={() => navigate('/')}>
              返回概览
            </Button>
          </div>
        </Match>
      </Switch>
    </AppShell>
  );
}
