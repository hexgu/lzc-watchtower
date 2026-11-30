import { For, Show, createMemo, createSignal } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { Input, InputClear, InputGroup } from '@ui-sdk/solid/input';
import { Menu, MenuContent, MenuItem, MenuSeparator, MenuTrigger } from '@ui-sdk/solid/menu';
import {
  SegmentedControl,
  SegmentedControlIndicator,
  SegmentedControlItem,
} from '@ui-sdk/solid/segmented-control';
import { Switch, SwitchThumb } from '@ui-sdk/solid/switch';
import { api, type AppInfo } from '../api';
import { Icon } from '../components/Icons';
import { AppAvatar, Banner, EmptyState, StatusPill, createPoller } from '../components/UiPrimitives';
import { fmtTime, pkgShort, reasonLabels } from '../format';
import { buildAppUrl, launchLightApp, openAppStoreDetail, triggerHaptic } from '../lib/lzc-client';
import { navigate } from '../router';
import { toaster } from '../store/watchtower';

type AppFilter = 'all' | 'updatable' | 'tracked' | 'needs_source' | 'unsupported';

export default function Apps() {
  const p = createPoller(() => api.apps(), 8000);
  const [query, setQuery] = createSignal('');
  const [filter, setFilter] = createSignal<AppFilter>('all');
  const [busyId, setBusyId] = createSignal('');
  const [err, setErr] = createSignal('');

  const rows = createMemo<AppInfo[]>(() => {
    const list = p.data()?.apps ?? [];
    const q = query().trim().toLowerCase();
    const f = filter();

    return list.filter((a) => {
      // Unsupported LPKs are noise in the general list; the 不支持 tab owns them.
      if (f === 'all' && !a.supported) return false;
      if (f === 'updatable' && !a.candidateId) return false;
      if (f === 'tracked' && !a.tracked) return false;
      if (f === 'needs_source' && a.needsSource <= 0) return false;
      if (f === 'unsupported' && a.supported) return false;
      if (!q) return true;
      return (
        a.title.toLowerCase().includes(q) ||
        a.pkgId.toLowerCase().includes(q) ||
        a.ownerUid.toLowerCase().includes(q)
      );
    });
  });

  const checkOne = async (a: AppInfo) => {
    setBusyId(a.pkgId);
    setErr('');
    try {
      const res = await api.check(a.pkgId);
      await p.reload();
      triggerHaptic('tick');
      if (res.updateId) {
        toaster.info(`${a.title || pkgShort(a.pkgId)} 发现更新`, {
          description: '可前往查看差异并批准',
          action: { label: '查看', onAction: () => navigate(`/updates/${res.updateId}`) },
        });
      } else {
        toaster.success(`${a.title || pkgShort(a.pkgId)} 已是最新`);
      }
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusyId('');
    }
  };

  const toggleTrack = async (a: AppInfo, enabled: boolean) => {
    setBusyId(a.pkgId);
    setErr('');
    try {
      await api.tracking(a.pkgId, { enabled });
      await p.reload();
      triggerHaptic('tick');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : String(e));
    } finally {
      setBusyId('');
    }
  };

  return (
    <div>
      <div class="wt-topbar">
        <div>
          <h1 class="wt-topbar-title">应用</h1>
          <div class="wt-topbar-sub">已安装应用、镜像追踪开关、支持性诊断与快捷启动</div>
        </div>
        <div class="wt-actions">
          <div class="wt-search-box">
            <InputGroup>
              <Icon name="search" size={15} />
              <Input
                type="search"
                aria-label="搜索应用"
                placeholder="搜索名称 / 包 ID / owner"
                value={query()}
                onValueChange={(v) => setQuery(v)}
              />
              <InputClear aria-label="清空搜索">
                <Icon name="x" size={13} />
              </InputClear>
            </InputGroup>
          </div>
          <Button onClick={() => p.reload()} pendingAnnouncement="正在刷新应用列表">
            <span data-show="idle" aria-hidden="true" style={{ display: 'inline-flex' }}>
              <Icon name="refresh" size={15} />
            </span>
            <span data-show="pending" class="wt-spin" aria-hidden="true" />
            刷新
          </Button>
        </div>
      </div>

      <div style={{ 'margin-bottom': '1rem' }}>
        <SegmentedControl
          aria-label="筛选应用"
          value={filter()}
          onValueChange={(v) => {
            if (v) setFilter(v as AppFilter);
          }}
        >
          <SegmentedControlIndicator />
          <SegmentedControlItem value="all">全部</SegmentedControlItem>
          <SegmentedControlItem value="updatable">可更新</SegmentedControlItem>
          <SegmentedControlItem value="tracked">追踪中</SegmentedControlItem>
          <SegmentedControlItem value="needs_source">待配置源</SegmentedControlItem>
          <SegmentedControlItem value="unsupported">不支持</SegmentedControlItem>
        </SegmentedControl>
      </div>

      <Show when={p.error() || err()}>
        <div style={{ 'margin-bottom': '1rem' }}>
          <Banner tone="danger">{p.error() || err()}</Banner>
        </div>
      </Show>

      <div class="wt-table-region" tabindex="0" role="region" aria-label="已安装应用列表">
        <table class="wt-table">
          <caption>已安装应用与追踪状态</caption>
          <thead>
            <tr>
              <th scope="col">应用</th>
              <th scope="col">版本</th>
              <th scope="col">Owner</th>
              <th scope="col">镜像数</th>
              <th scope="col">追踪</th>
              <th scope="col">支持性</th>
              <th scope="col">候选版本</th>
              <th scope="col">最近检查</th>
              <th scope="col">操作</th>
            </tr>
          </thead>
          <tbody>
            <For each={rows()}>
              {(a) => {
                const name = () => a.title || pkgShort(a.pkgId);
                const appUrl = () => buildAppUrl(a);
                return (
                  <tr>
                    <th scope="row">
                      <div class="wt-row">
                        <AppAvatar title={name()} icon={a.icon} pkgId={a.pkgId} />
                        <div style={{ 'min-inline-size': 0 }}>
                          <a
                            class="wt-row-link"
                            href={`#/apps/${a.pkgId}`}
                            onClick={(e) => {
                              e.preventDefault();
                              navigate(`/apps/${a.pkgId}`);
                            }}
                          >
                            {name()}
                          </a>
                          <div class="wt-cell-sub">{pkgShort(a.pkgId)}</div>
                        </div>
                      </div>
                    </th>
                    <td data-label="版本" class="mono">
                      {a.version || '—'}
                    </td>
                    <td data-label="Owner" style={{ color: 'var(--wt-text-dim)' }}>
                      {a.ownerUid || '—'}
                    </td>
                    <td data-label="镜像数" class="mono">
                      {a.imageCount}
                    </td>
                    <td data-label="追踪">
                      <Show when={a.supported} fallback={<span style={{ color: 'var(--wt-text-mute)' }}>—</span>}>
                        <Switch
                          aria-label={`追踪 ${name()}`}
                          checked={a.tracked}
                          disabled={busyId() === a.pkgId}
                          onCheckedChange={(next, details) => {
                            if (details.reason === 'imperative') return;
                            void toggleTrack(a, next);
                          }}
                        >
                          <SwitchThumb />
                        </Switch>
                      </Show>
                      <Show when={a.needsSource > 0}>
                        <div class="wt-cell-sub wt-nowrap" style={{ color: 'var(--wt-warn)', 'margin-top': '0.2rem' }}>
                          {a.needsSource} 个待配置源
                        </div>
                      </Show>
                    </td>
                    <td data-label="支持性">
                      <Show
                        when={a.supported}
                        fallback={
                          <StatusPill tone="warn">
                            {reasonLabels[a.unsupportedReason ?? ''] ?? a.unsupportedReason ?? '不支持'}
                          </StatusPill>
                        }
                      >
                        <StatusPill tone="ok">支持</StatusPill>
                      </Show>
                    </td>
                    <td data-label="候选版本">
                      <Show when={a.candidateId} fallback={<span style={{ color: 'var(--wt-text-mute)' }}>—</span>}>
                        <Button
                          data-size="sm"
                          data-variant="ghost"
                          onClick={() => navigate(`/updates/${a.candidateId}`)}
                        >
                          <StatusPill tone="info">{a.candidateVersion}</StatusPill>
                        </Button>
                      </Show>
                    </td>
                    <td data-label="最近检查" class="mono" style={{ color: 'var(--wt-text-mute)' }}>
                      {a.lastCheckAt ? fmtTime(a.lastCheckAt) : '从未'}
                    </td>
                    <td data-label="操作">
                      <div class="wt-row" style={{ 'justify-content': 'flex-end' }}>
                        <Button
                          data-size="sm"
                          disabled={!a.supported || !a.tracked || busyId() === a.pkgId}
                          aria-label={`检查 ${name()}`}
                          onClick={() => checkOne(a)}
                        >
                          <Icon name="check" size={14} />
                          <span>检查</span>
                        </Button>
                        <Menu
                          onAction={(action) => {
                            if (action === 'detail') navigate(`/apps/${a.pkgId}`);
                            else if (action === 'open' && appUrl()) void launchLightApp(appUrl()!, a.pkgId);
                            else if (action === 'store') void openAppStoreDetail(a.pkgId);
                            else if (action === 'candidate' && a.candidateId) navigate(`/updates/${a.candidateId}`);
                          }}
                        >
                          <MenuTrigger data-size="sm" data-icon-only aria-label={`更多操作 ${name()}`}>
                            <Icon name="more" size={15} />
                          </MenuTrigger>
                          <MenuContent align="end">
                            <MenuItem value="detail">配置镜像与详情</MenuItem>
                            <Show when={a.candidateId}>
                              <MenuItem value="candidate">查看更新候选 ({a.candidateVersion})</MenuItem>
                            </Show>
                            <Show when={appUrl()}>
                              <MenuSeparator />
                              <MenuItem value="open">打开轻应用</MenuItem>
                            </Show>
                            <MenuItem value="store">在懒猫商店查看</MenuItem>
                          </MenuContent>
                        </Menu>
                      </div>
                    </td>
                  </tr>
                );
              }}
            </For>
          </tbody>
        </table>
        <Show when={rows().length === 0}>
          <EmptyState text="没有匹配筛选条件的应用。" />
        </Show>
      </div>

      <div class="wt-row wt-wrap" style={{ 'margin-top': '0.875rem', gap: '0.5rem' }}>
        <StatusPill tone="ok">支持</StatusPill>
        <span style={{ color: 'var(--wt-text-mute)', 'font-size': '0.8125rem', 'margin-inline-end': '0.75rem' }}>
          可追踪并重打包
        </span>
        <StatusPill tone="warn">不支持</StatusPill>
        <span style={{ color: 'var(--wt-text-mute)', 'font-size': '0.8125rem' }}>
          原因：{Object.values(reasonLabels).join('、')}
        </span>
      </div>
    </div>
  );
}
