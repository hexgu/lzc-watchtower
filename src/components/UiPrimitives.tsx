import { Show, createEffect, createSignal, onSettled } from 'solid-js';
import type { JSX } from '@solidjs/web';
import {
  AlertDialog,
  AlertDialogBackdrop,
  AlertDialogClose,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@ui-sdk/solid/alert-dialog';
import { usePreference } from '@ui-sdk/solid/preferences';
import {
  SegmentedControl,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from '@ui-sdk/solid/segmented-control';
import { colorSchemePref } from '../lib/preferences';
import { eventTick } from '../store/watchtower';
import { Icon } from './Icons';

export function StatusPill(props: { tone: string; children: JSX.Element }) {
  return <span class={['wt-pill', props.tone]}>{props.children}</span>;
}

export function StatCard(props: {
  label: string;
  value: JSX.Element;
  foot?: string;
  tone?: string;
  icon?: string;
}) {
  return (
    <div class={['wt-card', 'wt-stat', props.tone ?? '']}>
      <div class="wt-stat-label">
        <Icon name={props.icon ?? 'box'} size={15} />
        <span>{props.label}</span>
      </div>
      <div class="wt-stat-value">{props.value}</div>
      <Show when={props.foot}>
        <div class="wt-stat-foot">{props.foot}</div>
      </Show>
    </div>
  );
}

export function Banner(props: { tone: 'info' | 'warn' | 'danger' | 'ok'; children: JSX.Element }) {
  return (
    <div class={['wt-banner', props.tone]} role={props.tone === 'danger' ? 'alert' : 'status'}>
      <Icon
        name={props.tone === 'ok' ? 'check' : props.tone === 'info' ? 'bell' : 'alert'}
        size={16}
      />
      <div class="wt-banner-body">{props.children}</div>
    </div>
  );
}

export function EmptyState(props: { text: string; action?: JSX.Element }) {
  return (
    <div class="wt-empty">
      <p style={{ margin: '0 0 0.75rem' }}>{props.text}</p>
      <Show when={props.action}>{props.action}</Show>
    </div>
  );
}

export function AppAvatar(props: { title: string; icon?: string; pkgId: string }) {
  const [broken, setBroken] = createSignal(false);
  const letter = () => (props.title || props.pkgId).slice(0, 1).toUpperCase();

  return (
    <div class="wt-app-icon" aria-hidden="true">
      <Show when={props.icon && !broken()} fallback={<span>{letter()}</span>}>
        <img src={props.icon} alt="" onError={() => setBroken(true)} />
      </Show>
    </div>
  );
}

export function ConfirmActionButton(props: {
  triggerLabel: string;
  confirmTitle: string;
  confirmDescription: string;
  confirmLabel: string;
  agentConfirm: string;
  variant?: 'primary' | 'danger' | 'default';
  disabled?: boolean;
  icon?: string;
  onConfirm: () => Promise<void> | void;
}) {
  return (
    <AlertDialog pendingAnnouncement={props.confirmLabel}>
      <AlertDialogTrigger
        data-variant={props.variant === 'primary' ? 'primary' : props.variant === 'danger' ? 'danger' : undefined}
        disabled={props.disabled}
      >
        <Show when={props.icon}>
          {(name) => <Icon name={name()} size={15} />}
        </Show>
        {props.triggerLabel}
      </AlertDialogTrigger>
      <AlertDialogBackdrop />
      <AlertDialogContent>
        <div class="wt-stack" style={{ gap: '0.375rem' }}>
          <AlertDialogTitle>{props.confirmTitle}</AlertDialogTitle>
          <AlertDialogDescription>{props.confirmDescription}</AlertDialogDescription>
        </div>
        <div class="wt-row" style={{ 'justify-content': 'flex-end' }}>
          <AlertDialogClose>取消</AlertDialogClose>
          <AlertDialogClose
            value="confirm"
            data-variant={props.variant === 'danger' ? 'danger' : 'primary'}
            data-agent-confirm={props.agentConfirm}
            action={() => Promise.resolve(props.onConfirm())}
          >
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            {props.confirmLabel}
          </AlertDialogClose>
        </div>
      </AlertDialogContent>
    </AlertDialog>
  );
}

export function ThemeControl(props: { ariaLabel?: string }) {
  const scheme = usePreference(colorSchemePref);

  return (
    <SegmentedControl
      aria-label={props.ariaLabel ?? '界面外观主题'}
      value={scheme().value}
      onValueChange={(next, details) => {
        if (next === 'light' || next === 'dark' || next === 'system') {
          colorSchemePref.set(next, { reason: details.reason });
        }
      }}
    >
      <SegmentedControlIndicator />
      <SegmentedControlItem value="system">跟随系统</SegmentedControlItem>
      <SegmentedControlItem value="light">浅色</SegmentedControlItem>
      <SegmentedControlItem value="dark">深色</SegmentedControlItem>
    </SegmentedControl>
  );
}

export function createPoller<T>(load: () => Promise<T>, interval = 8000) {
  const [data, setData] = createSignal<T>();
  const [error, setError] = createSignal('');
  const [loading, setLoading] = createSignal(true);

  const run = async () => {
    try {
      const value = await load();
      setData(() => value);
      setError('');
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : String(err);
      setError(msg);
    } finally {
      setLoading(false);
    }
  };

  onSettled(() => {
    void run();
    const timer = interval > 0 ? setInterval(() => void run(), interval) : undefined;
    return () => {
      if (timer) clearInterval(timer);
    };
  });

  createEffect(
    () => eventTick(),
    (tick) => {
      if (tick > 0) void run();
    },
  );

  return { data, error, loading, reload: run };
}
