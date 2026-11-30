// fakeGitHub stands in for api.github.com so the E2E scenarios are stable.
// qbittorrent/qBittorrent answers, go-gitea/gitea needs a token, and
// immich-app/immich reports an exhausted quota.
export interface FixtureState {
  calls: number;
  auth: Record<string, string>;
}

interface ReleaseBody {
  tag_name: string;
  name: string;
  body: string;
  html_url: string;
  published_at: string;
}

const releases: Record<string, ReleaseBody[]> = {
  'qbittorrent/qbittorrent': [
    {
      tag_name: 'v5.2.5',
      name: 'qBittorrent 5.2.5',
      body: '本版本更新内容：\n- 修复 WebUI 会话泄漏\n- 新增种子队列排序',
      html_url: 'https://github.com/qbittorrent/qBittorrent/releases/tag/v5.2.5',
      published_at: '2026-11-20T10:00:00Z',
    },
  ],
  'go-gitea/gitea': [
    {
      tag_name: 'v2.0.0',
      name: 'Gitea 2.0.0',
      body: 'Gitea 2.0.0 发布说明（Token 已生效）',
      html_url: 'https://github.com/go-gitea/gitea/releases/tag/v2.0.0',
      published_at: '2026-11-21T10:00:00Z',
    },
  ],
  'hexgu/lzc-watchtower': [
    {
      tag_name: 'v0.3.4',
      name: 'Watchtower 0.3.4',
      body: '手动指定仓库后看到的发布说明。',
      html_url: 'https://github.com/hexgu/lzc-watchtower/releases/tag/v0.3.4',
      published_at: '2026-11-22T10:00:00Z',
    },
  ],
  'immich-app/immich': [
    {
      tag_name: 'v1.120.0',
      name: 'Immich 1.120.0',
      body: '不会返回，因为该仓库被限流。',
      html_url: 'https://github.com/immich-app/immich/releases/tag/v1.120.0',
      published_at: '2026-11-23T10:00:00Z',
    },
  ],
};

const json = (data: unknown, status = 200, headers: Record<string, string> = {}) =>
  new Response(JSON.stringify(data), {
    status,
    headers: { 'Content-Type': 'application/json', ...headers },
  });

export function startFixture(): { server: Bun.Server; state: FixtureState; url: string } {
  const state: FixtureState = { calls: 0, auth: {} };
  const server = Bun.serve({
    hostname: '127.0.0.1',
    port: 0,
    async fetch(req) {
      const url = new URL(req.url);
      if (url.pathname === '/__fixture') return json(state);
      const m = url.pathname.match(/^\/repos\/([^/]+\/[^/]+)\/releases$/);
      if (!m) return json({ message: 'not found' }, 404);
      const repo = m[1].toLowerCase();
      state.calls += 1;
      state.auth[repo] = req.headers.get('authorization') ?? '';

      if (repo === 'immich-app/immich') {
        return json(
          { message: 'API rate limit exceeded for 203.0.113.1' },
          403,
          {
            'X-RateLimit-Limit': '60',
            'X-RateLimit-Remaining': '0',
            'X-RateLimit-Reset': String(Math.floor(Date.now() / 1000) + 3600),
          },
        );
      }
      if (repo === 'go-gitea/gitea' && !state.auth[repo]) {
        return json({ message: 'Requires authentication' }, 401);
      }
      const list = releases[repo] ?? [];
      return json(list, 200, {
        'X-RateLimit-Limit': state.auth[repo] ? '5000' : '60',
        'X-RateLimit-Remaining': '42',
        'X-RateLimit-Reset': String(Math.floor(Date.now() / 1000) + 3600),
        ETag: `"fixture-${repo}"`,
      });
    },
  });
  return { server, state, url: `http://127.0.0.1:${server.port}` };
}
