import type { Changes, UpdateInfo } from '../api';
import { pkgShort, stateLabels } from '../format';

export async function renderUpdateSharePng(
  update: UpdateInfo,
  changes: Changes | undefined,
  risk: string,
): Promise<Uint8Array> {
  const canvas = document.createElement('canvas');
  canvas.width = 920;
  canvas.height = 520;
  const ctx = canvas.getContext('2d');
  if (!ctx) throw new Error('Canvas 2D unavailable');

  // Background gradient
  const grad = ctx.createLinearGradient(0, 0, canvas.width, canvas.height);
  grad.addColorStop(0, '#0F172A');
  grad.addColorStop(1, '#1E293B');
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, canvas.width, canvas.height);

  // Accent bar
  ctx.fillStyle = '#0A84FF';
  ctx.fillRect(48, 48, 8, 56);

  ctx.fillStyle = '#94A3B8';
  ctx.font = '600 18px system-ui, -apple-system, sans-serif';
  ctx.fillText('懒猫 Watchtower · 更新 Diff 摘要', 72, 70);

  ctx.fillStyle = '#F8FAFC';
  ctx.font = '700 32px system-ui, -apple-system, sans-serif';
  ctx.fillText(update.title || pkgShort(update.pkgId), 72, 106);

  ctx.fillStyle = '#CBD5E1';
  ctx.font = '500 20px ui-monospace, monospace';
  ctx.fillText(`${update.fromVersion}  →  ${update.toVersion}   [${stateLabels[update.state] ?? update.state} · 风险:${risk}]`, 48, 162);

  let y = 216;
  const items = (changes?.images ?? []).slice(0, 4);
  for (const img of items) {
    ctx.fillStyle = 'rgba(255,255,255,0.06)';
    ctx.fillRect(48, y - 24, 824, 62);
    ctx.fillStyle = '#60A5FA';
    ctx.font = '600 17px system-ui, sans-serif';
    ctx.fillText(`${img.service} (${img.location})`, 66, y);
    ctx.fillStyle = '#E2E8F0';
    ctx.font = '400 15px ui-monospace, monospace';
    ctx.fillText(`${img.fromRef} → ${img.toRef}`, 66, y + 24);
    y += 76;
  }

  ctx.fillStyle = '#64748B';
  ctx.font = '400 15px ui-monospace, monospace';
  ctx.fillText(`包 ID: ${update.pkgId} · 任务: ${update.id}`, 48, 482);

  const blob = await new Promise<Blob>((resolve, reject) => {
    canvas.toBlob((b) => (b ? resolve(b) : reject(new Error('PNG export failed'))), 'image/png');
  });
  return new Uint8Array(await blob.arrayBuffer());
}
