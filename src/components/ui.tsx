import { createSignal, onSettled } from 'solid-js';
import type { JSX } from '@solidjs/web';

export function Pill(props: { tone: string; children: JSX.Element }) {
  return <span class={['pill', props.tone]}>{props.children}</span>;
}

export function Stat(props: { label: string; value: JSX.Element; foot?: string; tone?: string; icon?: string }) {
  return (
    <div class={['card', 'stat', props.tone ?? '']}>
      <div class="stat-label">
        <Icon name={props.icon ?? 'box'} size={15} />
        {props.label}
      </div>
      <div class="stat-value">{props.value}</div>
      {props.foot ? <div class="stat-foot">{props.foot}</div> : null}
    </div>
  );
}

export function Switch(props: {
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  label?: string;
}) {
  return (
    <label class="row" style={{ gap: '8px', cursor: props.disabled ? 'not-allowed' : 'pointer' }}>
      <span class="switch">
        <input
          type="checkbox"
          checked={props.checked}
          disabled={props.disabled}
          onChange={(e) => props.onChange(e.currentTarget.checked)}
        />
        <span class="track" />
      </span>
      {props.label ? <span class="dim">{props.label}</span> : null}
    </label>
  );
}

export function Empty(props: { text: string }) {
  return <div class="empty">{props.text}</div>;
}

export function Loading(props: { text?: string }) {
  return (
    <div class="empty">
      <span class="spin" /> <span style={{ 'margin-left': '8px' }}>{props.text ?? '加载中…'}</span>
    </div>
  );
}

export function createPoller<T>(load: () => Promise<T>, interval = 5000) {
  const [data, setData] = createSignal<T>();
  const [error, setError] = createSignal<string>('');
  const [loading, setLoading] = createSignal(true);
  let timer: ReturnType<typeof setInterval> | undefined;
  const run = async () => {
    try {
      const v = await load();
      setData(() => v);
      setError('');
    } catch (e: any) {
      setError(e?.message ?? String(e));
    } finally {
      setLoading(false);
    }
  };
  onSettled(() => {
    run();
    if (interval > 0) timer = setInterval(run, interval);
    return () => {
      if (timer) clearInterval(timer);
    };
  });
  return { data, error, loading, reload: run };
}

const paths: Record<string, string> = {
  overview: 'M3 12h4l3 8 4-16 3 8h4',
  apps: 'M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z',
  update: 'M21 12a9 9 0 1 1-3-6.7M21 3v6h-6',
  history: 'M12 8v5l3 2M3 12a9 9 0 1 0 9-9 9 9 0 0 0-9 9z',
  settings:
    'M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7zM19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.6 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.6a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z',
  audit: 'M9 11l3 3L22 4M21 12v7a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h11',
  setup: 'M12 2l8 4v6c0 5-3.5 8-8 10-4.5-2-8-5-8-10V6z M9 12l2 2 4-4',
  refresh: 'M21 12a9 9 0 1 1-3-6.7M21 3v6h-6',
  check: 'M20 6L9 17l-5-5',
  download: 'M12 3v12M6 11l6 6 6-6M5 21h14',
  back: 'M15 18l-6-6 6-6',
  play: 'M6 4l14 8-14 8z',
  x: 'M18 6L6 18M6 6l12 12',
  alert: 'M12 9v4m0 4h.01M10.3 3.9L1.8 18a2 2 0 0 0 1.7 3h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0z',
  clock: 'M12 8v5l3 2M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18z',
  box: 'M21 8l-9-5-9 5 9 5 9-5zM3 8v8l9 5 9-5V8',
  arrow: 'M5 12h14M13 6l6 6-6 6',
  shield: 'M12 2l8 4v6c0 5-3.5 8-8 10-4.5-2-8-5-8-10V6z',
};

export function Icon(props: { name: string; size?: number }) {
  return (
    <svg
      class="ico"
      width={props.size ?? 18}
      height={props.size ?? 18}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      stroke-width="1.9"
      stroke-linecap="round"
      stroke-linejoin="round"
      aria-hidden="true"
    >
      <path d={paths[props.name] ?? paths.box} />
    </svg>
  );
}
