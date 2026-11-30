// Minimal Chrome DevTools Protocol client used by the browser E2E scenarios.
type Handler = (params: any) => void;

export class Cdp {
  id = 0;
  pending = new Map<number, { resolve: (v: any) => void; reject: (e: any) => void }>();
  handlers = new Map<string, Handler[]>();

  private constructor(public ws: WebSocket) {}

  static async connect(wsUrl: string): Promise<Cdp> {
    const ws = new WebSocket(wsUrl);
    await new Promise<void>((resolve, reject) => {
      ws.onopen = () => resolve();
      ws.onerror = (e) => reject(e);
    });
    const cdp = new Cdp(ws);
    ws.onmessage = (ev) => {
      const msg = JSON.parse(String(ev.data));
      if (msg.id) {
        const p = cdp.pending.get(msg.id);
        if (p) {
          cdp.pending.delete(msg.id);
          msg.error ? p.reject(new Error(msg.error.message)) : p.resolve(msg.result);
        }
        return;
      }
      for (const h of cdp.handlers.get(msg.method) ?? []) h(msg.params);
    };
    return cdp;
  }

  send(method: string, params: Record<string, unknown> = {}): Promise<any> {
    const id = ++this.id;
    this.ws.send(JSON.stringify({ id, method, params }));
    return new Promise((resolve, reject) => this.pending.set(id, { resolve, reject }));
  }

  on(method: string, h: Handler) {
    this.handlers.set(method, [...(this.handlers.get(method) ?? []), h]);
  }
}

export interface Page {
  cdp: Cdp;
  base: string;
  errors: string[];
  failedRequests: string[];
}

export async function newPage(debugPort: number, base: string): Promise<Page> {
  const res = await fetch(`http://127.0.0.1:${debugPort}/json/new?${encodeURIComponent('about:blank')}`, {
    method: 'PUT',
  });
  const info = (await res.json()) as { id: string; webSocketDebuggerUrl: string };
  const cdp = await Cdp.connect(info.webSocketDebuggerUrl);
  const page: Page = { cdp, base, errors: [], failedRequests: [] };

  await cdp.send('Page.enable');
  await cdp.send('Runtime.enable');
  await cdp.send('Network.enable');
  cdp.on('Runtime.exceptionThrown', (p: any) => {
    page.errors.push(String(p.exceptionDetails?.exception?.description ?? p.exceptionDetails?.text).slice(0, 400));
  });
  cdp.on('Runtime.consoleAPICalled', (p: any) => {
    if (p.type !== 'error') return;
    page.errors.push(p.args.map((a: any) => a.value ?? a.description).join(' ').slice(0, 400));
  });
  cdp.on('Network.responseReceived', (p: any) => {
    if (p.response.status >= 400 && !/favicon/.test(p.response.url)) {
      page.failedRequests.push(`${p.response.status} ${p.response.url.replace(base, '')}`);
    }
  });
  return page;
}

export async function evalJs<T = any>(page: Page, expr: string): Promise<T> {
  const r = await page.cdp.send('Runtime.evaluate', {
    expression: `(async () => { ${expr} })()`,
    awaitPromise: true,
    returnByValue: true,
    userGesture: true,
  });
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
  return r.result.value as T;
}

export async function waitFor(page: Page, expr: string, timeout = 15000, label = expr): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeout) {
    if (await evalJs<boolean>(page, `return !!(${expr});`)) return;
    await Bun.sleep(120);
  }
  throw new Error(`timeout waiting for ${label}`);
}

export async function waitForText(page: Page, text: string, timeout = 15000): Promise<void> {
  await waitFor(page, `document.body && document.body.innerText.includes(${JSON.stringify(text)})`, timeout, text);
}

export async function goto(page: Page, path: string): Promise<void> {
  await page.cdp.send('Page.navigate', { url: page.base + path });
  await waitFor(page, `document.querySelector('.wt-topbar-title')`, 20000, 'app shell');
  await Bun.sleep(150);
}

export async function clickText(page: Page, label: string): Promise<boolean> {
  return evalJs<boolean>(
    page,
    `const el = [...document.querySelectorAll('button,a,[role=button]')]
       .find((e) => {
         const t = (e.textContent || '').replace(/\\s+/g, ' ').trim();
         const a = e.getAttribute('aria-label') || '';
         return (t === ${JSON.stringify(label)} || a === ${JSON.stringify(label)}) && e.offsetParent !== null;
       });
     if (!el) return false;
     el.click();
     return true;`,
  );
}

export async function fill(page: Page, selector: string, value: string): Promise<boolean> {
  return evalJs<boolean>(
    page,
    `const el = document.querySelector(${JSON.stringify(selector)});
     if (!el) return false;
     el.focus();
     const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
     setter.call(el, ${JSON.stringify(value)});
     el.dispatchEvent(new Event('input', { bubbles: true }));
     return true;`,
  );
}

export async function shot(page: Page, file: string): Promise<void> {
  const r = await page.cdp.send('Page.captureScreenshot', { format: 'png' });
  await Bun.write(file, Buffer.from(r.data, 'base64'));
}

export async function setViewport(page: Page, width: number, height: number, mobile = false): Promise<void> {
  await page.cdp.send('Emulation.setDeviceMetricsOverride', {
    width,
    height,
    deviceScaleFactor: 1,
    mobile,
  });
}
