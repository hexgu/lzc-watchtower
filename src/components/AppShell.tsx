import { For, Show, createEffect, createMemo, createSignal, onSettled } from 'solid-js';
import type { JSX } from '@solidjs/web';
import { Button } from '@ui-sdk/solid/button';
import {
  Drawer,
  DrawerBackdrop,
  DrawerClose,
  DrawerContent,
  DrawerDescription,
  DrawerTitle,
  DrawerTrigger,
} from '@ui-sdk/solid/drawer';
import { OverlayHost } from '@ui-sdk/solid/overlays';
import { Preferences, usePreference } from '@ui-sdk/solid/preferences';
import {
  Toast,
  ToastAction,
  ToastClose,
  ToastDescription,
  ToastRegion,
  ToastTitle,
} from '@ui-sdk/solid/toast';
import {
  enableAndroidWebviewResize,
  getFullscreenStatus,
  isAndroidWebShell,
  isIosWebShell,
  platformLabel,
  setAndroidHostSnackBarEnabled,
  setFullscreen,
  setIosCloseButtonVisible,
  syncHostTheme,
} from '../lib/lzc-client';
import { appPreferences, colorSchemePref, hostSnackbarPref } from '../lib/preferences';
import { navigate, parseRoute, route } from '../router';
import { availableUpdates, me, sseConnected, startWatchtowerStream, toaster } from '../store/watchtower';
import { Icon } from './Icons';
import { StatusPill, ThemeControl } from './UiPrimitives';

export const navItems = [
  { key: 'overview', label: '概览', path: '/', icon: 'overview' },
  { key: 'apps', label: '应用', path: '/apps', icon: 'apps' },
  { key: 'history', label: '历史', path: '/history', icon: 'history' },
  { key: 'settings', label: '设置', path: '/settings', icon: 'settings' },
  { key: 'audit', label: '审计', path: '/audit', icon: 'audit' },
  { key: 'setup', label: '环境自检', path: '/setup', icon: 'setup' },
];

const dockItems = navItems.slice(0, 4);

export function AppShell(props: { children: JSX.Element }) {
  const parsed = createMemo(() => parseRoute(route()));
  const scheme = usePreference(colorSchemePref);
  const snackbarPref = usePreference(hostSnackbarPref);
  const [moreOpen, setMoreOpen] = createSignal(false);
  const [isFullscreen, setIsFullscreen] = createSignal(false);

  const availableCount = createMemo(() => availableUpdates().length);

  onSettled(() => {
    const stopStream = startWatchtowerStream();

    if (isAndroidWebShell()) {
      enableAndroidWebviewResize(true);
      setAndroidHostSnackBarEnabled(snackbarPref().value === 'enabled');
    }

    void getFullscreenStatus().then((full) => setIsFullscreen(full));

    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        navigate('/apps');
      }
    };
    window.addEventListener('keydown', onKeyDown);

    return () => {
      stopStream();
      window.removeEventListener('keydown', onKeyDown);
      if (isIosWebShell()) setIosCloseButtonVisible(true);
    };
  });

  createEffect(
    () => ({ resolved: scheme().resolved, value: scheme().value }),
    (next) => {
      syncHostTheme(next.resolved, next.value);
    },
  );

  createEffect(
    () => parsed().segment,
    (seg) => {
      const item = navItems.find((n) => n.key === seg);
      if (typeof document !== 'undefined') {
        document.title = item ? `${item.label} · 懒猫 Watchtower` : '懒猫 Watchtower';
      }
    },
  );

  createEffect(
    () => moreOpen() || isFullscreen(),
    (hideClose) => {
      if (isIosWebShell()) {
        setIosCloseButtonVisible(!hideClose);
      }
    },
  );

  const isActive = (key: string) => parsed().segment === key;

  const toggleFullscreen = async () => {
    const next = await setFullscreen(!isFullscreen());
    setIsFullscreen(next);
  };

  return (
    <Preferences preferences={appPreferences}>
      <div class="wt-shell">
        <aside class="wt-sidebar" aria-label="主导航">
          <div class="wt-brand">
            <div class="wt-brand-mark" aria-hidden="true">
              W
            </div>
            <div>
              <div class="wt-brand-title">懒猫 Watchtower</div>
              <div class="wt-brand-sub">LPK Auto Updater</div>
            </div>
          </div>

          <div class="wt-nav-label">工作台</div>
          <nav aria-label="工作台导航">
            <ul class="wt-nav-list">
              <For each={navItems}>
                {(n) => (
                  <li>
                    <a
                      class="wt-nav-item"
                      href={`#${n.path}`}
                      aria-current={isActive(n.key) ? 'page' : undefined}
                      onClick={(e) => {
                        e.preventDefault();
                        navigate(n.path);
                      }}
                    >
                      <Icon name={n.icon} size={17} />
                      <span>{n.label}</span>
                      <Show when={n.key === 'apps' && availableCount() > 0}>
                        <span class="wt-nav-badge">{availableCount()}</span>
                      </Show>
                    </a>
                  </li>
                )}
              </For>
            </ul>
          </nav>

          <div class="wt-sidebar-foot">
            <div class="wt-status-line">
              <span class={['wt-dot', me()?.demo ? 'warn' : '']} aria-hidden="true" />
              <span>{me()?.demo ? '演示模式（mock）' : '已连接懒猫平台'}</span>
            </div>
            <div class="wt-row wt-between">
              <span>实时流</span>
              <StatusPill tone={sseConnected() ? 'ok' : 'muted'}>
                {sseConnected() ? 'SSE 在线' : '轮询中'}
              </StatusPill>
            </div>
            <div class="wt-row wt-between">
              <span class="mono">uid: {me()?.uid ?? '—'}</span>
              <span class="mono">{me()?.role ?? '—'}</span>
            </div>
            <div class="wt-row wt-between" style={{ 'margin-top': '0.25rem' }}>
              <Button
                data-size="sm"
                data-variant="ghost"
                aria-label={isFullscreen() ? '退出全屏' : '进入全屏'}
                onClick={toggleFullscreen}
              >
                <Icon name="fullscreen" size={14} />
                {isFullscreen() ? '退出全屏' : '全屏视图'}
              </Button>
            </div>
          </div>
        </aside>

        <div style={{ 'min-inline-size': 0, display: 'flex', 'flex-direction': 'column' }}>
          <header class="wt-mobile-bar">
            <div class="wt-row" style={{ gap: '0.5rem' }}>
              <div
                class="wt-brand-mark"
                style={{ 'inline-size': '30px', 'block-size': '30px', 'border-radius': '8px', 'font-size': '0.85rem' }}
                aria-hidden="true"
              >
                W
              </div>
              <div>
                <div style={{ 'font-weight': 700, 'font-size': '0.9375rem', 'line-height': '1.2' }}>
                  懒猫 Watchtower
                </div>
                <div style={{ 'font-size': '0.6875rem', color: 'var(--wt-text-mute)' }}>
                  {sseConnected() ? '实时同步中' : platformLabel()}
                </div>
              </div>
            </div>

            <div class="wt-row" style={{ gap: '0.375rem' }}>
              <Button
                data-size="sm"
                data-variant="ghost"
                data-icon-only
                aria-label={isFullscreen() ? '退出全屏视图' : '切换全屏视图'}
                onClick={toggleFullscreen}
              >
                <Icon name="fullscreen" size={16} />
              </Button>
            </div>
          </header>

          <main class="wt-main">
            <div class="wt-main-inner">
              {props.children}

              <footer class="wt-footer">
                <StatusPill tone="muted">LPK V2</StatusPill>
                <span>安装走平台 InstallLPK，不使用 Docker socket</span>
                <span>·</span>
                <span>状态持久化于 /lzcapp/var</span>
              </footer>
            </div>
          </main>

          <nav class="wt-mobile-dock" aria-label="移动端主导航">
            <For each={dockItems}>
              {(n) => (
                <a
                  class="wt-dock-item"
                  href={`#${n.path}`}
                  aria-current={isActive(n.key) ? 'page' : undefined}
                  onClick={(e) => {
                    e.preventDefault();
                    navigate(n.path);
                  }}
                >
                  <Icon name={n.icon} size={19} />
                  <span>{n.label}</span>
                  <Show when={n.key === 'apps' && availableCount() > 0}>
                    <span class="wt-dock-badge">{availableCount()}</span>
                  </Show>
                </a>
              )}
            </For>

            <Drawer side="bottom" open={moreOpen()} onOpenChange={setMoreOpen}>
              <DrawerTrigger
                class="wt-dock-item"
                style={{ border: 0, background: 'transparent', padding: '0.25rem 0.125rem' }}
                aria-label="更多页面与客户端控制"
              >
                <Icon name="more" size={19} />
                <span>更多</span>
              </DrawerTrigger>
              <DrawerBackdrop />
              <DrawerContent>
                <div class="wt-sheet-grip" aria-hidden="true" />
                <div class="wt-row wt-between">
                  <div>
                    <DrawerTitle>工作台与客户端控制</DrawerTitle>
                    <DrawerDescription>{platformLabel()}</DrawerDescription>
                  </div>
                  <DrawerClose data-variant="ghost" data-size="sm">
                    关闭
                  </DrawerClose>
                </div>

                <div class="wt-stack">
                  <Button
                    onClick={() => {
                      setMoreOpen(false);
                      navigate('/audit');
                    }}
                  >
                    <Icon name="audit" size={16} />
                    操作审计日志
                  </Button>
                  <Button
                    onClick={() => {
                      setMoreOpen(false);
                      navigate('/setup');
                    }}
                  >
                    <Icon name="setup" size={16} />
                    环境与宿主能力自检
                  </Button>
                  <Button onClick={toggleFullscreen}>
                    <Icon name="fullscreen" size={16} />
                    {isFullscreen() ? '退出宿主全屏' : '切换全屏视图'}
                  </Button>
                </div>

                <div class="wt-stack" style={{ gap: '0.375rem' }}>
                  <div style={{ 'font-size': '0.8125rem', 'font-weight': 600 }}>界面外观</div>
                  <ThemeControl ariaLabel="移动端外观主题" />
                </div>
              </DrawerContent>
            </Drawer>
          </nav>
        </div>
      </div>

      <ToastRegion toaster={toaster} side="bottom" align="end">
        {() => (
          <Toast>
            <div class="wt-stack" style={{ gap: '0.125rem', flex: 1 }}>
              <ToastTitle />
              <ToastDescription />
            </div>
            <ToastAction data-size="sm" />
            <ToastClose aria-label="关闭通知" data-size="sm" data-variant="ghost">
              <Icon name="x" size={14} />
            </ToastClose>
          </Toast>
        )}
      </ToastRegion>

      <OverlayHost />
    </Preferences>
  );
}
