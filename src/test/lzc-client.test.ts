import { afterEach, describe, expect, test, vi } from 'vitest';
import {
  AndroidThemeMode,
  buildAppUrl,
  enableAndroidWebviewResize,
  getAndroidControlViewVisible,
  getAndroidThemeState,
  getClientCapabilities,
  openIosClientThemeMode,
  setAndroidControlViewVisible,
  setAndroidHostSnackBarEnabled,
  setAndroidThemeMode,
  setIosCloseButtonVisible,
  shareTextOrUrl,
  syncHostTheme,
  syncIosNavigationScheme,
} from '../lib/lzc-client';

describe('lzc-client host bridge and fallbacks', () => {
  afterEach(() => {
    const w = window as unknown as Record<string, unknown>;
    delete w.lzc_window;
    delete w.lzc_tab;
    delete w.lzc_theme;
    delete w.lzc_toast;
    delete w.webkit;
    vi.restoreAllMocks();
  });

  test('syncHostTheme updates lzcapp-disable-dark and state bar metas', () => {
    syncHostTheme('light', 'light');
    expect(document.querySelector<HTMLMetaElement>('meta[name="lzcapp-disable-dark"]')?.content).toBe('true');

    syncHostTheme('dark', 'system');
    expect(document.querySelector<HTMLMetaElement>('meta[name="lzcapp-disable-dark"]')?.content).toBe('false');
  });

  test('syncIosNavigationScheme toggles sink vs statusBarOnly metas', () => {
    syncIosNavigationScheme(true);
    expect(document.querySelector<HTMLMetaElement>('meta[name="lzcapp-navigation-bar-scheme"]')?.content).toBe('sink');
    expect(document.querySelector<HTMLMetaElement>('meta[name="lzcapp-state-bar-scheme"]')?.content).toBe('sink');

    syncIosNavigationScheme(false);
    expect(document.querySelector<HTMLMetaElement>('meta[name="lzcapp-navigation-bar-scheme"]')?.content).toBe(
      'statusBarOnly',
    );
  });

  test('iOS messageHandlers bridges are invoked safely when injected', () => {
    const closeSpy = vi.fn();
    const themeSpy = vi.fn();
    Object.assign(window, {
      webkit: {
        messageHandlers: {
          SetCloseBtnShowStatus: { postMessage: closeSpy },
          client_OPENThemeMode: { postMessage: themeSpy },
        },
      },
    });

    setIosCloseButtonVisible(false);
    expect(closeSpy).toHaveBeenCalledWith({ params: [false] });

    expect(openIosClientThemeMode()).toBe(true);
    expect(themeSpy).toHaveBeenCalledTimes(1);
  });

  test('Android window, tab, theme, and toast bridges work safely', async () => {
    const resizeSpy = vi.fn();
    const setControlSpy = vi.fn();
    const getControlSpy = vi.fn(() => false);
    const setThemeSpy = vi.fn();
    const snackbarSpy = vi.fn();

    Object.assign(window, {
      lzc_window: { EnableWebviewResize: resizeSpy },
      lzc_tab: { SetControlViewVisibility: setControlSpy, GetControlViewVisibility: getControlSpy },
      lzc_theme: { getThemeMode: () => 2, GetThemeApplyMode: () => 0, setThemeMode: setThemeSpy },
      lzc_toast: { setSnackBarEnabled: snackbarSpy },
    });

    expect(enableAndroidWebviewResize(true)).toBe(true);
    expect(resizeSpy).toHaveBeenCalledWith(true);

    await setAndroidControlViewVisible(false);
    expect(setControlSpy).toHaveBeenCalledWith(false);
    expect(await getAndroidControlViewVisible()).toBe(false);

    expect(getAndroidThemeState()).toEqual({ mode: 2, applyMode: 0 });
    expect(setAndroidThemeMode(AndroidThemeMode.NIGHT_MODE, 0)).toBe(true);
    expect(setThemeSpy).toHaveBeenCalledWith(1, 0);

    expect(setAndroidHostSnackBarEnabled(false)).toBe(true);
    expect(snackbarSpy).toHaveBeenCalledWith(false);
  });

  test('buildAppUrl resolves domain or subdomain cleanly', () => {
    expect(buildAppUrl({ domain: 'photos.box.heiyu.space', subdomain: 'photos' })).toBe(
      'https://photos.box.heiyu.space',
    );
    expect(buildAppUrl({ domain: '', subdomain: '' })).toBeNull();
  });

  test('shareTextOrUrl falls back to clipboard when outside WebShell', async () => {
    const writeText = vi.fn(async () => {});
    Object.assign(navigator, { clipboard: { writeText } });
    const mode = await shareTextOrUrl('watchtower-report');
    expect(mode).toBe('clipboard');
    expect(writeText).toHaveBeenCalledWith('watchtower-report');
  });

  test('getClientCapabilities returns full diagnostic matrix', () => {
    const caps = getClientCapabilities();
    expect(caps.length).toBeGreaterThanOrEqual(7);
    expect(caps.map((c) => c.key)).toContain('ios-safearea');
    expect(caps.map((c) => c.key)).toContain('android-bridge');
  });
});
