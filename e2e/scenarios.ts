// BDD scenarios for the GitHub release-notes feature, driven through a real
// Chromium against the demo server with a fake api.github.com.
import { goto, clickText, fill, setViewport, shot, waitForText, evalJs, type Page } from './cdp';

export interface Ctx {
  page: Page;
  base: string;
  fixture: { state: { calls: number; auth: Record<string, string> } };
  artifacts: string;
  check: (name: string, ok: boolean, detail?: string) => void;
  scenario: (name: string) => void;
  shotFresh: (
    path: string,
    file: string,
    viewport: { width: number; height: number; mobile?: boolean },
  ) => Promise<void>;
  api: <T>(path: string) => Promise<T>;
  send: (path: string, method: string, body: unknown) => Promise<unknown>;
}

interface UpdateRow {
  id: string;
  pkgId: string;
  state: string;
  toVersion: string;
}

async function updateFor(api: Ctx['api'], pkgId: string): Promise<UpdateRow> {
  const res = await api<{ updates: UpdateRow[] }>('/api/updates?state=AVAILABLE');
  const found = res.updates.find((u) => u.pkgId === pkgId);
  if (!found) throw new Error(`no AVAILABLE update for ${pkgId}`);
  return found;
}

export async function runScenarios(ctx: Ctx) {
  const { page, base, fixture, check, api } = ctx;
  const qb = await updateFor(api, 'cloud.lazycat.app.qbittorrent');
  const gitea = await updateFor(api, 'cloud.lazycat.app.gitea');
  const immich = await updateFor(api, 'cloud.lazycat.app.immich');

  await setViewport(page, 1440, 900);

  ctx.scenario('更新详情展示 GitHub Release 内容');
  await goto(page, `/#/updates/${qb.id}`);
  await waitForText(page, '更新内容');
  await waitForText(page, '修复 WebUI 会话泄漏');
  check('Then 更新详情出现「更新内容」卡片', true);
  check(
    'Then 显示 package.yml homepage 解析出的仓库',
    await evalJs<boolean>(page, `return document.body.innerText.includes('qbittorrent/qBittorrent');`),
  );
  check(
    'Then Release 正文来自 GitHub',
    await evalJs<boolean>(
      page,
      `const el = document.querySelector('.wt-release-notes'); return !!el && el.textContent.includes('新增种子队列排序');`,
    ),
  );
  check(
    'Then 提供「在 GitHub 查看」链接',
    await evalJs<boolean>(
      page,
      `return [...document.querySelectorAll('a')].some((a) => a.textContent.includes('在 GitHub 查看') && a.href.includes('github.com/qbittorrent'));`,
    ),
  );
  check(
    'Then 显示 GitHub 额度状态',
    await evalJs<boolean>(page, `return document.body.innerText.includes('GitHub 额度剩余 42/60');`),
  );
  await shot(page, `${ctx.artifacts}/update-release-notes.png`);

  ctx.scenario('私有/需认证仓库给出可操作提示');
  await goto(page, `/#/updates/${gitea.id}`);
  await waitForText(page, '仓库不可访问');
  check(
    'Then 私有仓库提示可在设置填写 Token',
    await evalJs<boolean>(
      page,
      `return [...document.querySelectorAll('button')].some((b) => b.textContent.includes('前往设置'));`,
    ),
  );

  ctx.scenario('设置 GitHub Token 后仓库可访问');
  await goto(page, '/#/settings');
  await waitForText(page, 'GitHub API Token');
  check(
    'Given 初始未配置 Token',
    await evalJs<boolean>(page, `return document.body.innerText.includes('未配置 Token（匿名额度）');`),
  );
  check(
    'When 填写 Token 并保存',
    await fill(page, 'input[type=password]', 'ghp_e2e_token') && (await clickText(page, '保存 Token')),
  );
  await waitForText(page, '已配置 Token');
  check('Then 设置页显示已配置 Token', true);

  await goto(page, `/#/updates/${gitea.id}`);
  await waitForText(page, 'Gitea 2.0.0 发布说明（Token 已生效）');
  check('Then 带 Token 的请求取到 Release', true);
  check(
    'Then 请求带 Bearer Token',
    fixture.state.auth['go-gitea/gitea'] === 'Bearer ghp_e2e_token',
    `authorization=${fixture.state.auth['go-gitea/gitea']}`,
  );

  ctx.scenario('应用详情可从 homepage 解析，也可手动指定仓库');
  await goto(page, '/#/apps/cloud.lazycat.app.qbittorrent');
  await waitForText(page, '更新内容来源');
  check(
    'Given 应用详情显示 package.yml homepage',
    await evalJs<boolean>(
      page,
      `return [...document.querySelectorAll('a')].some((a) => a.textContent.includes('https://github.com/qbittorrent/qBittorrent'));`,
    ),
  );
  check(
    'When 手动填写发布仓库并保存',
    await fill(page, 'input[placeholder="owner/repo 或 github.com 链接"]', 'hexgu/lzc-watchtower') &&
      (await clickText(page, '保存发布仓库')),
  );
  await waitForText(page, '生效仓库：hexgu/lzc-watchtower（手动指定）');
  const appDetail = await api<{ release: { repo: string; source: string } }>(
    '/api/apps/cloud.lazycat.app.qbittorrent',
  );
  check(
    'Then 后端记录手动发布仓库',
    appDetail.release.repo === 'hexgu/lzc-watchtower' && appDetail.release.source === 'manual',
    JSON.stringify(appDetail.release),
  );
  await shot(page, `${ctx.artifacts}/app-release-source.png`);

  await goto(page, `/#/updates/${qb.id}`);
  await waitForText(page, '手动指定仓库后看到的发布说明。');
  check('Then 更新内容切换为手动仓库的 Release', true);

  ctx.scenario('移动端布局不溢出');
  await setViewport(page, 390, 844, true);
  await goto(page, `/#/updates/${qb.id}`);
  await waitForText(page, '更新内容');
  check(
    'Then 移动端无横向溢出',
    await evalJs<boolean>(page, `return document.documentElement.scrollWidth <= window.innerWidth + 1;`),
  );
  check(
    'Then 移动端 Release 正文可见',
    await evalJs<boolean>(
      page,
      `const el = document.querySelector('.wt-release-notes');
       if (!el) return false;
       const r = el.getBoundingClientRect();
       return r.width > 0 && r.right <= window.innerWidth + 1;`,
    ),
  );
  await shot(page, `${ctx.artifacts}/mobile-release-notes.png`);
  await setViewport(page, 1440, 900);

  // Fresh tabs keep the README screenshots free of toasts. This runs before the
  // rate-limit scenario because that response blocks the whole GitHub client.
  ctx.scenario('导出文档截图');
  await ctx.send('/api/apps/cloud.lazycat.app.qbittorrent/release-source', 'PUT', { repo: '' });
  await ctx.send('/api/settings', 'PUT', { githubToken: '' });
  await ctx.shotFresh(`/#/updates/${qb.id}`, `${ctx.artifacts}/update-detail.png`, { width: 1440, height: 900 });
  await ctx.shotFresh('/#/apps/cloud.lazycat.app.qbittorrent', `${ctx.artifacts}/app-detail.png`, {
    width: 1440,
    height: 900,
  });
  await ctx.shotFresh('/#/settings', `${ctx.artifacts}/settings.png`, { width: 1440, height: 900 });
  await ctx.shotFresh(`/#/updates/${qb.id}`, `${ctx.artifacts}/mobile.png`, { width: 390, height: 844, mobile: true });
  check('Then 导出 4 张文档截图', true);

  ctx.scenario('GitHub 限流时给出恢复时间和升级额度入口');
  await goto(page, `/#/updates/${immich.id}`);
  await waitForText(page, '速率限制');
  check('Then 限流提示出现', true);
  check(
    'Then 提示预计恢复并给出设置入口',
    await evalJs<boolean>(
      page,
      `const text = document.body.innerText;
       return text.includes('后恢复') && text.includes('60 次/小时') &&
         [...document.querySelectorAll('button')].some((b) => b.textContent.includes('前往设置填写 Token'));`,
    ),
  );

  ctx.scenario('整个流程没有脚本异常或失败请求');
  check('Then 无未捕获脚本异常', page.errors.length === 0, page.errors.join(' | ').slice(0, 300));
  check('Then 无失败请求', page.failedRequests.length === 0, page.failedRequests.join(' | ').slice(0, 300));
  check('Then 演示数据来自内置种子', (await api<{ demo: boolean }>('/api/healthz')).demo === true);
  check('Then 测试收敛在演示端口', base.startsWith('http://127.0.0.1:'));
}
