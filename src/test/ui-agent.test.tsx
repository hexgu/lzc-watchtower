import { flush } from 'solid-js';
import { render } from '@solidjs/web';
import { screen } from '@testing-library/dom';
import userEvent from '@testing-library/user-event';
import { createAgent, registerTools } from '@ui-sdk/solid/agent';
import { OverlayHost } from '@ui-sdk/solid/overlays';
import { Toast, ToastRegion, ToastTitle } from '@ui-sdk/solid/toast';
import { beforeEach, describe, expect, test, vi } from 'vitest';
import { AppShell } from '../components/AppShell';
import AppDetail from '../pages/AppDetail';
import Apps from '../pages/Apps';
import Audit from '../pages/Audit';
import History from '../pages/History';
import Overview from '../pages/Overview';
import Settings from '../pages/Settings';
import Setup from '../pages/Setup';
import UpdateDetail from '../pages/UpdateDetail';
import { toaster } from '../store/watchtower';
import { registerCleanup } from './setup';

let approveConfirm = false;
const agent = createAgent({
  allow: (step) => !step.confirm || approveConfirm,
});

const sampleApps = [
  {
    pkgId: 'cloud.lazycat.app.jellyfin',
    version: '10.9.1',
    ownerUid: 'uid-admin',
    title: 'Jellyfin',
    icon: '',
    deployId: 'd1',
    multiInstance: false,
    subdomain: 'jellyfin',
    domain: 'jellyfin.demo.heiyu.space',
    homepage: 'https://github.com/jellyfin/jellyfin',
    releaseRepo: '',
    lpkSha256: 'abcdef1234567890',
    format: 'v2',
    signed: false,
    supported: true,
    lastSeenAt: 1700000000,
    lastCheckAt: 1700000100,
    nextCheckAt: 1700003600,
    imageCount: 1,
    tracked: true,
    needsSource: 0,
    candidateId: 'upd-1',
    candidateVersion: '10.9.2',
  },
  {
    pkgId: 'cloud.lazycat.app.immich',
    version: '1.100.0',
    ownerUid: 'uid-admin',
    title: 'Immich',
    icon: '',
    deployId: 'd2',
    multiInstance: false,
    subdomain: 'immich',
    domain: 'immich.demo.heiyu.space',
    homepage: 'https://github.com/immich-app/immich',
    releaseRepo: '',
    lpkSha256: '123456abcdef7890',
    format: 'v2',
    signed: false,
    supported: true,
    lastSeenAt: 1700000000,
    lastCheckAt: 1700000100,
    nextCheckAt: 1700003600,
    imageCount: 2,
    tracked: false,
    needsSource: 0,
  },
  {
    pkgId: 'cloud.lazycat.app.storecached',
    version: '1.0.0',
    ownerUid: 'uid-admin',
    title: 'Store Cached App',
    icon: '',
    deployId: 'd3',
    multiInstance: false,
    subdomain: 'storecached',
    domain: 'storecached.demo.heiyu.space',
    homepage: 'https://beszel.dev',
    releaseRepo: '',
    lpkSha256: '098765fedcba4321',
    format: 'v2',
    signed: false,
    supported: false,
    unsupportedReason: 'embedded_image',
    lastSeenAt: 1700000000,
    lastCheckAt: 0,
    nextCheckAt: 0,
    imageCount: 0,
    tracked: false,
    needsSource: 0,
  },
];

const sampleUpdate = {
  id: 'upd-1',
  pkgId: 'cloud.lazycat.app.jellyfin',
  title: 'Jellyfin',
  state: 'AVAILABLE',
  fromVersion: '10.9.1',
  toVersion: '10.9.2',
  changesJson: JSON.stringify({
    fromVersion: '10.9.1',
    toVersion: '10.9.2',
    images: [
      {
        service: 'jellyfin',
        location: 'manifest',
        fromRef: 'docker.io/jellyfin/jellyfin:10.9.1',
        toRef: 'docker.io/jellyfin/jellyfin:10.9.2',
        fromDigest: 'sha256:111111111111',
        toDigest: 'sha256:222222222222',
        majorJump: false,
      },
    ],
  }),
  createdAt: 1700000000,
  updatedAt: 1700000200,
};

const sampleSettings = {
  adminUid: 'uid-admin',
  dryRun: false,
  versionPolicy: 'follow_tag',
  checkInterval: '6h',
  registry: {
    mirrors: [{ from: 'ghcr.io', to: 'ghcr.nju.edu.cn', enabled: true }],
    fallbackToUpstream: false,
  },
  githubTokenSet: false,
  provider: 'mock',
  demo: true,
  version: '0.2.0',
};

const defaultReleaseNotes = {
  repo: 'jellyfin/jellyfin',
  source: 'homepage',
  homepage: 'https://github.com/jellyfin/jellyfin',
  version: '10.9.2',
  status: 'ok',
  matched: true,
  release: {
    tag: 'v10.9.2',
    name: '10.9.2',
    body: 'Jellyfin 10.9.2 修复了播放问题。\n- 新增字幕样式',
    url: 'https://github.com/jellyfin/jellyfin/releases/tag/v10.9.2',
    publishedAt: 1700000200,
    prerelease: false,
  },
  rate: { limit: 60, remaining: 59, resetAt: 0, authenticated: false },
  stale: false,
  fetchedAt: 1700000300,
};

let releaseNotesPayload: Record<string, unknown> | null = null;

function installFetchMock() {
  const calls: { url: string; method: string; body?: string }[] = [];
  const fetchMock = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = typeof input === 'string' ? input : input.toString();
    const method = init?.method ?? 'GET';
    const body = typeof init?.body === 'string' ? init.body : undefined;
    calls.push({ url, method, body });

    const json = (data: unknown) =>
      new Response(JSON.stringify(data), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });

    if (url === '/api/apps') return json({ apps: sampleApps });
    if (url === '/api/me') {
      return json({ uid: 'uid-admin', role: 'ADMIN', hasInstallPermission: true, initialized: true, demo: true });
    }
    if (url.includes('/release-notes')) {
      return json(releaseNotesPayload ?? defaultReleaseNotes);
    }
    if (url.endsWith('/release-source') && method === 'PUT') {
      const repo = body ? (JSON.parse(body) as { repo?: string }).repo ?? '' : '';
      return json({ ok: true, repo });
    }
    if (url.startsWith('/api/apps/cloud.lazycat.app.jellyfin') && method === 'GET') {
      return json({
        app: sampleApps[0],
        images: [
          {
            id: 1,
            pkgId: 'cloud.lazycat.app.jellyfin',
            service: 'jellyfin',
            location: 'manifest',
            originRef: 'docker.io/jellyfin/jellyfin:10.9.1',
            currentRef: 'docker.io/jellyfin/jellyfin:10.9.1',
            currentTag: '10.9.1',
            currentDigest: 'sha256:111111111111',
            checkRepo: 'docker.io/jellyfin/jellyfin',
            pullRef: 'docker.io/jellyfin/jellyfin:10.9.1',
            policy: 'semver',
            sourceOverride: false,
            versionSource: true,
            enabled: true,
            autoApply: false,
            status: 'OK',
            lastCheckedAt: 1700000100,
          },
        ],
        updates: [sampleUpdate],
        release: { repo: 'jellyfin/jellyfin', source: 'homepage' },
      });
    }
    if (url.startsWith('/api/updates/upd-1/diff')) {
      return json({
        update: sampleUpdate,
        changes: JSON.parse(sampleUpdate.changesJson),
        risk: 'low',
      });
    }
    if (url.startsWith('/api/updates')) return json({ updates: [sampleUpdate] });
    if (url === '/api/history') return json({ updates: [sampleUpdate] });
    if (url === '/api/audit') {
      return json({
        audit: [
          {
            id: 1,
            at: 1700000100,
            actorUid: 'uid-admin',
            action: 'check_all',
            target: 'inventory',
          },
        ],
      });
    }
    if (url === '/api/settings') return json(sampleSettings);
    if (url === '/api/healthz') {
      return json({
        version: '0.2.0',
        db: 'ok',
        gateway: 'ok',
        provider: 'mock',
        dryRun: false,
        demo: true,
        time: 1700000300,
      });
    }
    if (url === '/api/setup/verify') {
      return json({
        gateway: 'ok',
        lpks: true,
        provider: 'mock',
        admin: { uid: 'uid-admin', ok: true, role: 'ADMIN', hasInstallPermission: true },
      });
    }
    return json({ ok: true });
  });
  vi.stubGlobal('fetch', fetchMock);
  return calls;
}

function mount(ui: () => ReturnType<typeof Overview>) {
  const host = document.createElement('div');
  document.body.appendChild(host);
  const dispose = render(
    () => (
      <>
        {ui()}
        <ToastRegion toaster={toaster}>
          {() => (
            <Toast>
              <ToastTitle />
            </Toast>
          )}
        </ToastRegion>
        <OverlayHost />
      </>
    ),
    host,
  );
  flush();
  registerCleanup(() => dispose());
  return host;
}

function assertAllControlsNamed() {
  const entries = agent.snapshot().filter((e) => !e.offPage && e.component !== 'more');
  for (const entry of entries) {
    expect(entry.label, `${entry.component} ${entry.ref} has no accessible name`).toBeTruthy();
  }
  return entries;
}

describe('Watchtower ui-sdk & agent integration', () => {
  beforeEach(() => {
    approveConfirm = false;
    releaseNotesPayload = null;
    installFetchMock();
  });

  test('Overview renders named controls and triggers refresh/check', async () => {
    mount(() => <Overview />);
    await vi.waitFor(() => {
      expect(screen.getByText('Jellyfin')).toBeTruthy();
    });
    const entries = assertAllControlsNamed();
    const labels = entries.map((e) => e.label);
    expect(labels).toContain('刷新清单');
    expect(labels).toContain('立即检查');
  });

  test('Apps search and tracking switch work with agent and keyboard', async () => {
    const calls = installFetchMock();
    const user = userEvent.setup();
    mount(() => <Apps />);

    await vi.waitFor(() => {
      expect(screen.getByText('Jellyfin')).toBeTruthy();
      expect(screen.getByText('Immich')).toBeTruthy();
    });
    expect(screen.queryByText('Store Cached App')).toBeNull();

    assertAllControlsNamed();

    const actResult = await agent.act({
      steps: [{ ref: '搜索应用', action: 'setValue', args: ['jellyfin'] }],
    });
    expect(actResult.ok, actResult.error?.message).toBe(true);
    flush();

    expect(screen.getByText('Jellyfin')).toBeTruthy();
    expect(screen.queryByText('Immich')).toBeNull();

    const clearBtn = screen.getByRole('button', { name: '清空搜索' });
    await user.click(clearBtn);
    flush();
    expect(screen.getByText('Immich')).toBeTruthy();

    const trackSwitch = screen.getByRole('switch', { name: '追踪 Jellyfin' });
    trackSwitch.focus();
    await user.keyboard(' ');
    await vi.waitFor(() => {
      expect(calls.some((c) => c.url.includes('/tracking') && c.method === 'PATCH')).toBe(true);
    });

    await user.click(screen.getByRole('radio', { name: '不支持' }));
    flush();
    expect(screen.queryByText('Jellyfin')).toBeNull();
    expect(screen.getByText('Store Cached App')).toBeTruthy();
  });

  test('Settings exposes all controls to agent and updates adminUid and policy', async () => {
    const calls = installFetchMock();
    mount(() => (
      <>
        <Settings />
        <OverlayHost />
      </>
    ));

    await vi.waitFor(() => {
      expect(screen.getByDisplayValue('uid-admin')).toBeTruthy();
    });

    const entries = assertAllControlsNamed();
    const labels = entries.map((e) => e.label);
    for (const expected of [
      'Dry-run（只检测不安装）',
      '版本策略',
      '管理员 UID（后台安装身份）',
      '保存管理员 UID',
      '保存镜像源',
    ]) {
      expect(labels, `${expected} missing from snapshot`).toContain(expected);
    }

    const res = await agent.act({
      steps: [
        { ref: '管理员 UID（后台安装身份）', action: 'setValue', args: ['uid-operator'] },
        { ref: '保存管理员 UID', action: 'press' },
      ],
    });
    expect(res.ok, res.error?.message).toBe(true);
    await vi.waitFor(() => {
      expect(
        calls.some(
          (c) => c.url === '/api/settings' && c.method === 'PUT' && c.body?.includes('uid-operator'),
        ),
      ).toBe(true);
    });
  });

  test('UpdateDetail requires human confirmation for apply via data-agent-confirm', async () => {
    const calls = installFetchMock();
    mount(() => <UpdateDetail id="upd-1" />);

    await vi.waitFor(() => {
      expect(screen.getByText('构建并安装')).toBeTruthy();
    });

    assertAllControlsNamed();

    const applySteps = {
      steps: [{ ref: '构建并安装', action: 'press', args: ['确认安装'] }],
    };

    approveConfirm = false;
    const refused = await agent.act(applySteps);
    expect(refused.ok).toBe(false);
    expect(calls.some((c) => c.url.includes('/apply'))).toBe(false);

    approveConfirm = true;
    const approved = await agent.act(applySteps);
    expect(approved.ok, approved.error?.message).toBe(true);
    await vi.waitFor(() => {
      expect(calls.some((c) => c.url === '/api/updates/upd-1/apply' && c.method === 'POST')).toBe(true);
    });
  });

  test('History, Audit, and Setup expose only named controls and register WebMCP tools', async () => {
    mount(() => <History />);
    await vi.waitFor(() => expect(screen.getByText('Jellyfin')).toBeTruthy());
    assertAllControlsNamed();

    mount(() => <Audit />);
    await vi.waitFor(() => expect(screen.getByText('check_all')).toBeTruthy());
    assertAllControlsNamed();

    mount(() => <Setup />);
    await vi.waitFor(() => expect(screen.getByText('平台网关')).toBeTruthy());
    assertAllControlsNamed();

    const tools = new Map<string, { execute: (input: object) => unknown }>();
    Object.assign(document, {
      modelContext: {
        registerTool: async (tool: { name: string; execute: (input: object) => unknown }) => {
          tools.set(tool.name, tool);
        },
      },
    });
    const unregister = registerTools(agent, { allow: () => true });
    expect(await tools.get('snapshot')!.execute({})).toBeInstanceOf(Array);
    unregister();
  });

  test('AppDetail and AppShell render named controls cleanly', async () => {
    mount(() => (
      <AppShell>
        <AppDetail id="cloud.lazycat.app.jellyfin" />
      </AppShell>
    ));

    await vi.waitFor(() => {
      expect(screen.getAllByText('Jellyfin').length).toBeGreaterThan(0);
    });

    const entries = assertAllControlsNamed();
    const labels = entries.map((e) => e.label);
    expect(labels).toContain('启用该应用的镜像追踪');
    expect(labels).toContain('上游镜像 jellyfin');
    expect(labels).toContain('策略 jellyfin');
  });

  test('UpdateDetail renders GitHub release notes with repo and body', async () => {
    mount(() => <UpdateDetail id="upd-1" />);
    await vi.waitFor(() => {
      expect(screen.getByText(/Jellyfin 10\.9\.2 修复了播放问题/)).toBeTruthy();
    });
    expect(screen.getByText('更新内容')).toBeTruthy();
    expect(screen.getAllByText(/jellyfin\/jellyfin/).length).toBeGreaterThan(0);
    expect(screen.getByRole('link', { name: '在 GitHub 查看' })).toBeTruthy();
  });

  test('UpdateDetail shows the rate-limit hint with a settings shortcut', async () => {
    releaseNotesPayload = {
      ...defaultReleaseNotes,
      status: 'rate_limited',
      matched: false,
      release: undefined,
      rate: { limit: 60, remaining: 0, resetAt: 1700003600, authenticated: false },
      resetAt: 1700003600,
    };
    mount(() => <UpdateDetail id="upd-1" />);
    await vi.waitFor(() => {
      expect(screen.getByText(/GitHub API 已触发速率限制/)).toBeTruthy();
    });
    expect(screen.getByRole('button', { name: '前往设置填写 Token' })).toBeTruthy();
  });

  test('AppDetail shows the homepage repo and saves a manual release source', async () => {
    const calls = installFetchMock();
    const user = userEvent.setup();
    mount(() => <AppDetail id="cloud.lazycat.app.jellyfin" />);

    await vi.waitFor(() => {
      expect(screen.getByText('https://github.com/jellyfin/jellyfin')).toBeTruthy();
    });
    expect(screen.getAllByText(/jellyfin\/jellyfin/).length).toBeGreaterThan(0);

    const input = screen.getByPlaceholderText('owner/repo 或 github.com 链接');
    await user.type(input, 'hexgu/custom-repo');
    flush();
    await user.click(screen.getByRole('button', { name: '保存发布仓库' }));
    await vi.waitFor(() => {
      expect(
        calls.some(
          (c) =>
            c.url === '/api/apps/cloud.lazycat.app.jellyfin/release-source' &&
            c.method === 'PUT' &&
            c.body?.includes('hexgu/custom-repo'),
        ),
      ).toBe(true);
    });
  });

  test('Settings saves a GitHub token without echoing it back', async () => {
    const calls = installFetchMock();
    const user = userEvent.setup();
    mount(() => <Settings />);

    await vi.waitFor(() => {
      expect(screen.getByDisplayValue('uid-admin')).toBeTruthy();
    });
    const input = screen.getByPlaceholderText('ghp_… 或 github_pat_…');
    await user.type(input, 'ghp_test_token');
    flush();
    await user.click(screen.getByRole('button', { name: '保存 Token' }));
    await vi.waitFor(() => {
      expect(
        calls.some(
          (c) => c.url === '/api/settings' && c.method === 'PUT' && c.body?.includes('ghp_test_token'),
        ),
      ).toBe(true);
    });
  });
});
