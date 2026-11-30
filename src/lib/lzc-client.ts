import base from '@lazycatcloud/sdk/dist/extentions/base';
import { AppCommon } from '@lazycatcloud/sdk/dist/extentions';
import { VibrateType } from '@lazycatcloud/sdk/dist/extentions/vibrate_type';
import { hapticsPref } from './preferences';

export type ClientPlatform = 'ios' | 'android' | 'pc' | 'harmony' | 'tvos' | 'browser';

export interface EndDeviceItem {
  uniqueDeivceId: string;
  name?: string;
  os?: string;
  isOnline: boolean;
}

export interface NotifyPayload {
  title: string;
  body: string;
  deeplinkUrl?: string;
}

export interface ClientCapabilityItem {
  key: string;
  label: string;
  supported: boolean;
  detail: string;
}

interface LzcWindowBridge {
  SetStatusBarColor?: (color: string) => void;
  EnableWebviewResize?: (enable: boolean) => void;
}

interface LzcTabBridge {
  SetControlViewVisibility?: (visible: boolean) => void | Promise<void>;
  GetControlViewVisibility?: () => boolean | Promise<boolean>;
}

interface LzcThemeBridge {
  getThemeMode?: () => number;
  GetThemeApplyMode?: () => number;
  setThemeMode?: (mode: number, applyMode: number) => void;
}

interface LzcToastBridge {
  setSnackBarEnabled?: (enabled: boolean) => void;
}

interface LzcSdkLegacyBridge {
  call?: (method: string, ...args: unknown[]) => unknown;
}

interface ExtendedWindow extends Window {
  lzc_window?: LzcWindowBridge;
  lzc_tab?: LzcTabBridge;
  lzc_theme?: LzcThemeBridge;
  lzc_toast?: LzcToastBridge;
  lzcSDK?: LzcSdkLegacyBridge;
  sdk?: LzcSdkLegacyBridge;
}

const isBrowser = () => typeof window !== 'undefined' && typeof navigator !== 'undefined';

export function safeCall<T>(fn: (() => T) | undefined, fallback: T): T {
  try {
    return fn ? fn() : fallback;
  } catch (err) {
    console.warn('[lzc-client] call failed', err);
    return fallback;
  }
}

export async function safeAsync<T>(fn: (() => Promise<T>) | undefined, fallback: T): Promise<T> {
  try {
    return fn ? await fn() : fallback;
  } catch (err) {
    console.warn('[lzc-client] async call failed', err);
    return fallback;
  }
}

const resolveBase = () => {
  let candidate: unknown = base;
  for (let i = 0; i < 2; i += 1) {
    if (candidate && typeof (candidate as { isIosWebShell?: unknown }).isIosWebShell === 'function') {
      return candidate as typeof base;
    }
    candidate = (candidate as { default?: unknown } | undefined)?.default;
  }
  return base;
};

export const isIosWebShell = (): boolean => isBrowser() && safeCall(() => resolveBase().isIosWebShell?.() ?? false, false);
export const isAndroidWebShell = (): boolean =>
  isBrowser() && safeCall(() => resolveBase().isAndroidWebShell?.() ?? false, false);
export const isPCWebShell = (): boolean => isBrowser() && safeCall(() => resolveBase().isPCWebShell?.() ?? false, false);
export const isHarmonyWebShell = (): boolean =>
  isBrowser() && safeCall(() => resolveBase().isHarmonyWebShell?.() ?? false, false);
export const isTvOsWebShell = (): boolean => isBrowser() && safeCall(() => resolveBase().isTvOsWebShell?.() ?? false, false);
export const isClientWebShell = (): boolean =>
  isBrowser() &&
  (isIosWebShell() || isAndroidWebShell() || isPCWebShell() || isHarmonyWebShell() || isTvOsWebShell());

export function detectPlatform(): ClientPlatform {
  if (isIosWebShell()) return 'ios';
  if (isAndroidWebShell()) return 'android';
  if (isHarmonyWebShell()) return 'harmony';
  if (isPCWebShell()) return 'pc';
  if (isTvOsWebShell()) return 'tvos';
  return 'browser';
}

export function platformLabel(platform = detectPlatform()): string {
  switch (platform) {
    case 'ios':
      return '懒猫 iOS 客户端';
    case 'android':
      return '懒猫 Android 客户端';
    case 'harmony':
      return '懒猫鸿蒙客户端';
    case 'pc':
      return '懒猫桌面客户端';
    case 'tvos':
      return '懒猫 TV 客户端';
    default:
      return '标准 Web 浏览器';
  }
}

function getExtWindow(): ExtendedWindow | undefined {
  if (!isBrowser()) return undefined;
  return window as ExtendedWindow;
}

function setMeta(name: string, content: string) {
  if (typeof document === 'undefined') return;
  let el = document.querySelector<HTMLMetaElement>(`meta[name="${name}"]`);
  if (!el) {
    el = document.createElement('meta');
    el.name = name;
    document.head.appendChild(el);
  }
  el.content = content;
}

export function syncHostTheme(resolved: 'light' | 'dark' | 'unknown', choice: 'light' | 'dark' | 'system') {
  if (!isBrowser()) return;
  const effective = resolved === 'dark' ? 'dark' : 'light';
  const bgColor = effective === 'dark' ? '#0B0E14' : '#F5F5F7';

  setMeta('lzcapp-disable-dark', choice === 'light' ? 'true' : 'false');
  setMeta('lzcapp-state-bar-color', '#F5F5F7');
  setMeta('lzcapp-state-bar-color-dark', '#0B0E14');

  if (isIosWebShell()) {
    void safeAsync(
      () => AppCommon.SetStatusBarStyle(choice === 'system' ? 'auto' : effective === 'dark' ? 'white' : 'black'),
      undefined,
    );
  }

  if (isAndroidWebShell()) {
    const api = getExtWindow()?.lzc_window;
    safeCall(() => api?.SetStatusBarColor?.(bgColor), undefined);
  }
}

export function syncIosNavigationScheme(fullscreen: boolean) {
  if (!isBrowser()) return;
  setMeta('lzcapp-navigation-bar-scheme', fullscreen ? 'sink' : 'statusBarOnly');
  setMeta('lzcapp-state-bar-scheme', fullscreen ? 'sink' : 'default');
}

export function setIosCloseButtonVisible(visible: boolean) {
  const bridge = getExtWindow()?.webkit?.messageHandlers?.SetCloseBtnShowStatus;
  if (!bridge?.postMessage) return;
  safeCall(() => bridge.postMessage({ params: [visible] }), undefined);
}

export function openIosClientThemeMode(): boolean {
  const bridge = getExtWindow()?.webkit?.messageHandlers?.client_OPENThemeMode;
  if (!bridge?.postMessage) return false;
  safeCall(() => bridge.postMessage({}), undefined);
  return true;
}

export function readIosSafeAreaVars() {
  if (!isBrowser()) {
    return { top: '0px', right: '0px', width: '0px', height: '0px' };
  }
  const style = getComputedStyle(document.documentElement);
  return {
    top: style.getPropertyValue('--lzc-client-safearea-view-top').trim() || '0px',
    right: style.getPropertyValue('--lzc-client-safearea-view-right').trim() || '0px',
    width: style.getPropertyValue('--lzc-client-safearea-view-width').trim() || '0px',
    height: style.getPropertyValue('--lzc-client-safearea-view-height').trim() || '0px',
  };
}

export function enableAndroidWebviewResize(enable: boolean) {
  const api = getExtWindow()?.lzc_window;
  if (!api?.EnableWebviewResize) return false;
  safeCall(() => api.EnableWebviewResize?.(enable), undefined);
  return true;
}

export async function setAndroidControlViewVisible(visible: boolean) {
  const api = getExtWindow()?.lzc_tab;
  if (!api?.SetControlViewVisibility) return false;
  await safeAsync(async () => api.SetControlViewVisibility?.(visible), undefined);
  return true;
}

export async function getAndroidControlViewVisible(): Promise<boolean> {
  const api = getExtWindow()?.lzc_tab;
  if (!api?.GetControlViewVisibility) return true;
  return safeAsync(async () => Boolean(await api.GetControlViewVisibility?.()), true);
}

export function setAndroidHostSnackBarEnabled(enabled: boolean): boolean {
  let handled = false;
  const toastBridge = getExtWindow()?.lzc_toast;
  if (toastBridge && typeof toastBridge.setSnackBarEnabled === 'function') {
    safeCall(() => toastBridge.setSnackBarEnabled?.(enabled), undefined);
    handled = true;
  }
  if (isAndroidWebShell()) {
    void safeAsync(() => AppCommon.SetSnackBarEnabled(enabled), undefined);
    handled = true;
  }
  return handled;
}

export const AndroidThemeMode = {
  DAY_MODE: 0,
  NIGHT_MODE: 1,
  FOLLOW_SYSTEM: 2,
} as const;

export function getAndroidThemeState() {
  const theme = getExtWindow()?.lzc_theme;
  if (!theme) return null;
  return {
    mode: safeCall(() => theme.getThemeMode?.(), undefined),
    applyMode: safeCall(() => theme.GetThemeApplyMode?.(), undefined),
  };
}

export function setAndroidThemeMode(mode: number, applyMode = 0): boolean {
  const theme = getExtWindow()?.lzc_theme;
  if (!theme?.setThemeMode) return false;
  safeCall(() => theme.setThemeMode?.(mode, applyMode), undefined);
  return true;
}

export async function getFullscreenStatus(): Promise<boolean> {
  if (!isBrowser()) return false;
  if (isClientWebShell()) {
    return safeAsync(() => AppCommon.GetFullScreenStatus(), false);
  }
  return Boolean(document.fullscreenElement);
}

export async function setFullscreen(enable: boolean): Promise<boolean> {
  if (!isBrowser()) return false;
  if (isClientWebShell()) {
    await safeAsync(
      () => (enable ? AppCommon.SetFullScreen() : AppCommon.CancelFullScreen()),
      undefined,
    );
    if (isIosWebShell()) syncIosNavigationScheme(enable);
    return enable;
  }
  try {
    if (enable && document.documentElement.requestFullscreen) {
      await document.documentElement.requestFullscreen();
      return true;
    }
    if (!enable && document.fullscreenElement && document.exitFullscreen) {
      await document.exitFullscreen();
      return false;
    }
  } catch (err) {
    console.warn('[lzc-client] browser fullscreen failed', err);
  }
  return Boolean(document.fullscreenElement);
}

export function buildAppUrl(app: { domain?: string; subdomain?: string }): string | null {
  if (!isBrowser()) return null;
  if (app.domain) {
    return app.domain.startsWith('http') ? app.domain : `https://${app.domain}`;
  }
  if (app.subdomain) {
    const parts = window.location.host.split('.');
    if (parts.length > 1) {
      return `https://${app.subdomain}.${parts.slice(1).join('.')}`;
    }
  }
  return null;
}

export async function launchLightApp(url: string, pkgId: string, forcedRefresh = false) {
  if (!isBrowser()) return;
  if (isClientWebShell()) {
    await safeAsync(() => AppCommon.LaunchApp(url, pkgId, { forcedRefresh }), undefined);
    return;
  }
  window.open(url, '_blank', 'noopener,noreferrer');
}

export async function openAppStoreDetail(pkgId: string) {
  if (!isBrowser()) return;
  const hostParts = window.location.host.split('.');
  const boxDomain = hostParts.length > 1 ? hostParts.slice(1).join('.') : window.location.host;
  const targetUrl = `https://appstore.${boxDomain}/?#/shop/detail/${encodeURIComponent(pkgId)}`;

  if (isIosWebShell()) {
    await safeAsync(() => AppCommon.OpenAppTemporaryWindow(targetUrl), undefined);
    return;
  }
  if (isClientWebShell()) {
    await safeAsync(() => AppCommon.LaunchApp(targetUrl, 'cloud.lazycat.app.store'), undefined);
    return;
  }
  window.open(targetUrl, '_blank', 'noopener,noreferrer');
}

async function getGateway() {
  const mod = await import('@lazycatcloud/sdk');
  return new mod.lzcAPIGateway(window.location.origin, false);
}

export async function notifyCurrentDevice(
  payload: NotifyPayload,
): Promise<{ sent: boolean; channel: 'lzc' | 'web' | 'none'; error?: string }> {
  if (!isBrowser()) return { sent: false, channel: 'none' };
  if (isClientWebShell()) {
    try {
      const gw = await getGateway();
      const device = await gw.currentDevice;
      await device.notification.Notify({
        title: payload.title,
        body: payload.body,
        deeplinkUrl: payload.deeplinkUrl,
      });
      return { sent: true, channel: 'lzc' };
    } catch (err: any) {
      return { sent: false, channel: 'lzc', error: err?.message ?? String(err) };
    }
  }

  if (typeof Notification !== 'undefined' && Notification.permission === 'granted') {
    safeCall(() => new Notification(payload.title, { body: payload.body }), undefined);
    return { sent: true, channel: 'web' };
  }
  return { sent: false, channel: 'none' };
}

export async function listOnlineEndDevices(): Promise<EndDeviceItem[]> {
  if (!isBrowser()) return [];
  const gw = await getGateway();
  const session = await gw.session;
  const reply = await gw.devices.ListEndDevices({ uid: session.uid });
  return (reply.devices ?? []).map((d: any) => ({
    uniqueDeivceId: String(d.uniqueDeivceId ?? ''),
    name: d.name ? String(d.name) : undefined,
    os: d.os ? String(d.os) : undefined,
    isOnline: Boolean(d.isOnline),
  }));
}

export async function notifyEndDevice(uniqueDeviceId: string, payload: NotifyPayload): Promise<void> {
  const gw = await getGateway();
  const device = await gw.getDeviceProxy(uniqueDeviceId);
  await device.notification.Notify({
    title: payload.title,
    body: payload.body,
    deeplinkUrl: payload.deeplinkUrl,
  });
}

export async function shareTextOrUrl(text: string): Promise<'ios-bridge' | 'web-share' | 'clipboard'> {
  if (!isBrowser()) return 'clipboard';
  const ext = getExtWindow();
  const sdk = ext?.lzcSDK || ext?.sdk;
  if (isIosWebShell() && sdk && typeof sdk.call === 'function') {
    safeCall(() => sdk.call?.('SystemShare', text), undefined);
    return 'ios-bridge';
  }
  if (typeof navigator.share === 'function') {
    try {
      await navigator.share({ text });
      return 'web-share';
    } catch {
      // User dismissed or unsupported payload; fall back to clipboard copy.
    }
  }
  if (navigator.clipboard?.writeText) {
    await navigator.clipboard.writeText(text);
  }
  return 'clipboard';
}

export async function shareImageBytes(
  data: Uint8Array,
  filename: string,
): Promise<'android-bridge' | 'web-share' | 'download'> {
  if (!isBrowser()) return 'download';
  if (isAndroidWebShell()) {
    await safeAsync(() => AppCommon.ShareImage(data), undefined);
    return 'android-bridge';
  }
  const copy = new Uint8Array(data);
  const blob = new Blob([copy], { type: 'image/png' });
  const file = new File([blob], filename, { type: 'image/png' });
  if (typeof navigator.canShare === 'function' && navigator.canShare({ files: [file] })) {
    try {
      await navigator.share({ files: [file], title: filename });
      return 'web-share';
    } catch {
      // Fall back to direct file download when share sheet is canceled or blocked.
    }
  }
  const url = URL.createObjectURL(blob);
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  a.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
  return 'download';
}

export async function shareLocalFiles(path?: string, paths?: string[], mediaIds?: string[]): Promise<boolean> {
  if (!isBrowser() || (!isIosWebShell() && !isAndroidWebShell())) return false;
  return safeAsync(() => AppCommon.ShareWithFiles(path, paths, mediaIds), false);
}

export function triggerHaptic(kind: 'tick' | 'click' | 'heavy' | 'double' = 'tick') {
  if (!isBrowser()) return;
  if (hapticsPref.get().value !== 'on') return;
  if (isIosWebShell() || isAndroidWebShell()) {
    const map: Record<typeof kind, VibrateType> = {
      tick: VibrateType.EFFECT_TICK,
      click: VibrateType.EFFECT_CLICK,
      heavy: VibrateType.EFFECT_HEAVY_CLICK,
      double: VibrateType.EFFECT_DOUBLE_CLICK,
    };
    void safeAsync(() => AppCommon.Vibrate(map[kind]), undefined);
    return;
  }
  if (typeof navigator.vibrate === 'function') {
    safeCall(() => navigator.vibrate(kind === 'heavy' ? 18 : 10), undefined);
  }
}

export function getClientCapabilities(): ClientCapabilityItem[] {
  if (!isBrowser()) return [];
  const ext = getExtWindow();
  const safeArea = readIosSafeAreaVars();
  return [
    {
      key: 'platform',
      label: 'WebShell 运行环境',
      supported: isClientWebShell(),
      detail: platformLabel(),
    },
    {
      key: 'notify',
      label: '系统通知网关 (lzcAPIGateway)',
      supported: isClientWebShell() || typeof Notification !== 'undefined',
      detail: isClientWebShell() ? '支持 currentDevice & 定向设备通知' : '支持浏览器 Web Notification 兜底',
    },
    {
      key: 'launch',
      label: '轻应用跳转与商店临时窗',
      supported: isClientWebShell(),
      detail: isIosWebShell()
        ? 'AppCommon.LaunchApp + OpenAppTemporaryWindow'
        : isAndroidWebShell()
          ? 'AppCommon.LaunchApp'
          : '浏览器新窗口兜底',
    },
    {
      key: 'fullscreen',
      label: '宿主全屏与状态栏同步',
      supported: isClientWebShell() || Boolean(document.documentElement.requestFullscreen),
      detail: isIosWebShell()
        ? 'SetFullScreen + SetStatusBarStyle + Meta'
        : isAndroidWebShell()
          ? 'SetFullScreen + lzc_window.SetStatusBarColor'
          : 'DOM Fullscreen API 兜底',
    },
    {
      key: 'ios-safearea',
      label: 'iOS 关闭按钮与安全区变量',
      supported: isIosWebShell(),
      detail: `top=${safeArea.top} right=${safeArea.right} width=${safeArea.width} · bridge=${Boolean(ext?.webkit?.messageHandlers?.SetCloseBtnShowStatus)}`,
    },
    {
      key: 'android-bridge',
      label: 'Android 宿主桥 (键盘 / 控制栏 / Snackbar / 主题)',
      supported: isAndroidWebShell(),
      detail: `window=${Boolean(ext?.lzc_window)} tab=${Boolean(ext?.lzc_tab)} theme=${Boolean(ext?.lzc_theme)} toast=${Boolean(ext?.lzc_toast)}`,
    },
    {
      key: 'share',
      label: '原生文本 / 图片 / 文件分享',
      supported: Boolean(ext?.lzcSDK || ext?.sdk || isAndroidWebShell() || typeof navigator.share === 'function'),
      detail: isIosWebShell()
        ? 'SystemShare + ShareWithFiles'
        : isAndroidWebShell()
          ? 'AppCommon.ShareImage + ShareWithFiles'
          : 'Web Share API / 剪贴板 / PNG 下载兜底',
    },
  ];
}
