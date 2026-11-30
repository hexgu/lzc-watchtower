// Browser-level BDD E2E for the GitHub release-notes feature.
//
//   sh build.sh          # builds content/updater-linux-amd64 with the SPA
//   bun run e2e          # fake GitHub + demo server + headless Chromium
//
// The demo server reads release notes from a local fake api.github.com so the
// scenarios never depend on the real GitHub quota or network.
import { existsSync } from 'node:fs';
import { mkdir, mkdtemp, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { goto, newPage, setViewport, shot } from './cdp';
import { startFixture } from './fixtures';
import { runScenarios } from './scenarios';

const root = join(import.meta.dir, '..');
const binary = join(root, 'content/updater-linux-amd64');
const artifacts = join(import.meta.dir, 'artifacts');

let total = 0;
const failures: string[] = [];

function check(name: string, ok: boolean, detail = '') {
  total += 1;
  if (!ok) failures.push(`${name}${detail ? ` — ${detail}` : ''}`);
  console.log(ok ? '  ✓' : '  ✗', name, ok || !detail ? '' : `— ${detail}`);
}

function scenario(name: string) {
  console.log(`\n  Scenario: ${name}`);
}

function freePort(): number {
  const probe = Bun.serve({ hostname: '127.0.0.1', port: 0, fetch: () => new Response('') });
  const port = probe.port;
  probe.stop(true);
  return port;
}

function chromiumPath(): string {
  const candidates = [
    process.env.CHROME ?? '',
    '/usr/bin/chromium',
    '/usr/bin/chromium-browser',
    '/usr/bin/google-chrome',
  ].filter(Boolean);
  const found = candidates.find((p) => existsSync(p));
  if (!found) throw new Error('chromium not found; set CHROME=/path/to/chromium');
  return found;
}

function drain(stream: ReadableStream<Uint8Array> | number | undefined, onText: (t: string) => void) {
  if (!stream || typeof stream === 'number') return Promise.resolve();
  const decoder = new TextDecoder();
  return (async () => {
    for await (const chunk of stream as ReadableStream<Uint8Array>) {
      onText(decoder.decode(chunk));
    }
  })().catch(() => {});
}

async function launchChromium(profile: string) {
  const proc = Bun.spawn(
    [
      chromiumPath(),
      '--headless=new',
      '--no-sandbox',
      '--disable-gpu',
      '--disable-dev-shm-usage',
      '--no-first-run',
      '--disable-extensions',
      `--user-data-dir=${profile}`,
      '--remote-debugging-port=0',
      'about:blank',
    ],
    { stdout: 'ignore', stderr: 'pipe' },
  );
  let resolvePort: (p: number) => void = () => {};
  const portPromise = new Promise<number>((resolve) => {
    resolvePort = resolve;
  });
  let buffer = '';
  let found = false;
  void drain(proc.stderr, (text) => {
    if (process.env.E2E_VERBOSE) process.stderr.write(text);
    buffer += text;
    if (found) return;
    const m = buffer.match(/DevTools listening on ws:\/\/127\.0\.0\.1:(\d+)\//);
    if (m) {
      found = true;
      resolvePort(Number(m[1]));
    }
  });
  const port = await Promise.race([
    portPromise,
    Bun.sleep(20000).then(() => {
      throw new Error(`chromium did not expose DevTools\n${buffer.slice(-1000)}`);
    }),
  ]);
  return { proc, port };
}

async function waitForHealth(base: string, logs: () => string) {
  for (let i = 0; i < 200; i += 1) {
    try {
      const res = await fetch(`${base}/api/healthz`);
      if (res.ok) return;
    } catch {
      // server still starting
    }
    await Bun.sleep(150);
  }
  throw new Error(`demo server did not become healthy\n${logs().slice(-2000)}`);
}

async function main() {
  if (!existsSync(binary)) {
    throw new Error(`missing ${binary}; run "sh build.sh" first`);
  }
  await mkdir(artifacts, { recursive: true });
  const work = await mkdtemp(join(tmpdir(), 'watchtower-e2e-'));
  const data = join(work, 'data');
  const lpks = join(work, 'lpks');
  await mkdir(data, { recursive: true });
  await mkdir(lpks, { recursive: true });

  const fixture = startFixture();
  const base = `http://127.0.0.1:${freePort()}`;
  const serverLogs: string[] = [];
  const server = Bun.spawn(
    [
      binary,
      '-demo',
      '-data',
      data,
      '-lpks',
      lpks,
      '-addr',
      base.replace('http://', ''),
      '-github-api',
      fixture.url,
    ],
    { stdout: 'pipe', stderr: 'pipe' },
  );
  const logs = () => serverLogs.join('');
  void drain(server.stdout, (t) => serverLogs.push(t));
  void drain(server.stderr, (t) => serverLogs.push(t));

  const chrome = await launchChromium(join(work, 'chromium'));

  console.log('Feature: 从 GitHub Releases 向用户展示更新内容');
  console.log(`  demo server ${base} · fake GitHub ${fixture.url}`);

  try {
    await waitForHealth(base, logs);
    const page = await newPage(chrome.port, base);
    const shotFresh = async (
      path: string,
      file: string,
      viewport: { width: number; height: number; mobile?: boolean },
    ) => {
      const p = await newPage(chrome.port, base);
      await setViewport(p, viewport.width, viewport.height, viewport.mobile ?? false);
      await goto(p, path);
      await Bun.sleep(700);
      await shot(p, file);
      await p.cdp.send('Page.close').catch(() => {});
    };

    try {
    await runScenarios({
      page,
      base,
      fixture,
      artifacts,
      check,
      scenario,
      shotFresh,
      api: async <T>(path: string) => {
        const res = await fetch(base + path);
        if (!res.ok) throw new Error(`GET ${path} -> ${res.status}`);
        return (await res.json()) as T;
      },
      send: async (path: string, method: string, body: unknown) => {
        const res = await fetch(base + path, {
          method,
          headers: { 'Content-Type': 'application/json', 'X-Updater-Request': '1' },
          body: JSON.stringify(body),
        });
        if (!res.ok) throw new Error(`${method} ${path} -> ${res.status}`);
        return res.json();
      },
    });
    } catch (err) {
      console.error('server logs:');
      console.error(logs().slice(-4000));
      const qb = await fetch(`${base}/api/apps/cloud.lazycat.app.qbittorrent/release-notes?version=5.2.5`)
        .then((r) => r.json())
        .catch(() => null);
      console.error('release notes payload:', JSON.stringify(qb));
      console.error('fixture state:', JSON.stringify(fixture.state));
      console.error('page errors:', JSON.stringify(await Promise.resolve([])));
      throw err;
    }
  } finally {
    server.kill();
    chrome.proc.kill();
    await rm(work, { recursive: true, force: true });
    fixture.server.stop(true);
  }

  console.log(`\n  ${total - failures.length}/${total} checks passed`);
  if (failures.length > 0) {
    console.error('\nFailed checks:');
    for (const f of failures) console.error(`  - ${f}`);
    process.exit(1);
  }
  console.log(`  artifacts: ${artifacts}`);
}

main().catch((err) => {
  console.error(err instanceof Error ? err.message : err);
  process.exit(1);
});
