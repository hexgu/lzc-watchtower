import { createSignal } from 'solid-js';
import { createToaster } from '@ui-sdk/solid/toast';
import { api, subscribeEvents, type AppInfo, type MeInfo, type UpdateInfo, type WatchtowerEvent } from '../api';
import { stateLabels } from '../format';
import { notifyCurrentDevice, triggerHaptic } from '../lib/lzc-client';
import { notifyOnUpdatePref } from '../lib/preferences';

export const toaster = createToaster();

const [me, setMe] = createSignal<MeInfo | null>(null);
const [apps, setApps] = createSignal<AppInfo[]>([]);
const [availableUpdates, setAvailableUpdates] = createSignal<UpdateInfo[]>([]);
const [sseConnected, setSseConnected] = createSignal(false);
const [eventTick, setEventTick] = createSignal(0);

export { apps, availableUpdates, eventTick, me, sseConnected };

export async function refreshShellSummary() {
  try {
    const [meRes, updatesRes, appsRes] = await Promise.all([
      api.me().catch(() => null),
      api.updates('AVAILABLE').catch(() => ({ updates: [] })),
      api.apps().catch(() => ({ apps: [] })),
    ]);
    if (meRes) setMe(meRes);
    setAvailableUpdates(updatesRes.updates ?? []);
    setApps(appsRes.apps ?? []);
  } catch {
    // Keep last known shell summary when offline.
  }
}

let started = false;

export function startWatchtowerStream(): () => void {
  if (started || typeof window === 'undefined') return () => {};
  started = true;

  void refreshShellSummary();

  const pollTimer = setInterval(() => {
    void refreshShellSummary();
  }, 20000);

  const unsub = subscribeEvents(
    (ev: WatchtowerEvent) => {
      setEventTick((n) => n + 1);
      void refreshShellSummary();

      if (ev.type === 'update') {
        const updateId = String(ev.data.updateId ?? '');
        const state = String(ev.data.state ?? '');
        const label = stateLabels[state] ?? state;
        const errText = ev.data.error ? String(ev.data.error) : '';

        if (state === 'AVAILABLE') {
          toaster.info('发现新的应用更新', { description: `候选任务 ${updateId}` });
          triggerHaptic('click');
        } else if (state === 'DONE') {
          toaster.success('应用更新已完成', { description: `任务 ${updateId} 校验通过` });
          triggerHaptic('double');
        } else if (state === 'FAILED' || state === 'DEGRADED') {
          toaster.error(`更新状态：${label}`, { description: errText || `任务 ${updateId}` });
          triggerHaptic('heavy');
        }

        if (
          notifyOnUpdatePref.get().value === 'on' &&
          ['AVAILABLE', 'DONE', 'FAILED', 'DEGRADED'].includes(state)
        ) {
          void notifyCurrentDevice({
            title: `懒猫 Watchtower · ${label}`,
            body: errText || `更新任务 ${updateId} 状态已变更为 ${label}`,
            deeplinkUrl: updateId
              ? `lzc://client/app/open?appId=cloud.lazycat.app.watchtower&path=${encodeURIComponent(`/#/updates/${updateId}`)}`
              : undefined,
          });
        }
      }
    },
    (connected) => setSseConnected(connected),
  );

  return () => {
    started = false;
    clearInterval(pollTimer);
    unsub();
  };
}
