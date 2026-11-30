import { Show, Switch, Match, createSignal, onSettled } from 'solid-js';
import { Button } from '@ui-sdk/solid/button';
import { api, type ReleaseNotes } from '../api';
import { Banner, EmptyState, StatusPill } from './UiPrimitives';
import { Icon } from './Icons';
import { fmtTime } from '../format';
import { navigate } from '../router';

const sourceLabels: Record<ReleaseNotes['source'], string> = {
  manual: '手动指定',
  homepage: '来自 package.yml homepage',
  none: '未识别',
};

// ReleaseNotesPanel shows what changed in the candidate version, read from the
// app's GitHub releases.
export function ReleaseNotesPanel(props: { pkgId: string; version: string }) {
  const [notes, setNotes] = createSignal<ReleaseNotes>();
  const [error, setError] = createSignal('');
  const [loading, setLoading] = createSignal(true);

  const load = async () => {
    setLoading(true);
    setError('');
    try {
      setNotes(await api.releaseNotes(props.pkgId, props.version));
    } catch (e: unknown) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  };

  onSettled(() => {
    void load();
  });

  const quota = () => {
    const n = notes();
    if (!n || (!n.repo && !n.rate?.limit)) return '';
    const parts: string[] = [];
    if (n.rate?.limit) {
      parts.push(`GitHub 额度剩余 ${n.rate.remaining}/${n.rate.limit}${n.rate.authenticated ? '（已认证）' : '（匿名）'}`);
    }
    if (n.stale) parts.push('内容来自缓存');
    return parts.join(' · ');
  };

  return (
    <section class="wt-card" aria-labelledby="release-notes-heading" style={{ 'margin-bottom': '1rem' }}>
      <div class="wt-card-head">
        <div>
          <h2 id="release-notes-heading" class="wt-card-title">
            更新内容
          </h2>
          <div class="wt-card-desc">
            <Show
              when={notes()?.repo}
              fallback="从应用 package.yml 的 homepage 解析 GitHub 发布仓库"
            >
              {notes()?.repo} · {sourceLabels[notes()?.source ?? 'none']} · 版本 {notes()?.version}
            </Show>
          </div>
        </div>
        <div class="wt-row">
          <Show when={notes()?.release?.url}>
            {(url) => (
              <Button
                data-size="sm"
                data-variant="ghost"
                render={(buttonProps) => (
                  <a {...buttonProps} href={url()} target="_blank" rel="noreferrer">
                    <Icon name="external" size={14} />
                    在 GitHub 查看
                  </a>
                )}
              />
            )}
          </Show>
        </div>
      </div>

      <Show when={error()}>
        <Banner tone="danger">{error()}</Banner>
      </Show>

      <Show
        when={!loading() || notes()}
        fallback={<div class="wt-empty" style={{ padding: '1rem 0' }}>正在从 GitHub 获取发布说明…</div>}
      >
        <Show
          when={notes()}
          fallback={<EmptyState text="未获取到发布说明。" />}
        >
          {(n) => (
            <div class="wt-stack" style={{ gap: '0.75rem' }}>
              <Show when={n().release} fallback={<NotesUnavailable notes={n()} pkgId={props.pkgId} />}>
                {(release) => (
                  <>
                    <Show when={!n().matched}>
                      <Banner tone="info">
                        没有找到版本 {n().version} 对应的 Release，以下展示最新的 {release().tag}。
                      </Banner>
                    </Show>
                    <Show when={n().stale}>
                      <Banner tone="warn">
                        GitHub 暂时不可用，以下为 {fmtTime(n().fetchedAt)} 获取的缓存内容。
                      </Banner>
                    </Show>
                    <div class="wt-row wt-between wt-wrap">
                      <div>
                        <div class="wt-cell-title">{release().name || release().tag}</div>
                        <div class="wt-cell-sub mono">
                          {release().tag}
                          <Show when={release().publishedAt}> · {fmtTime(release().publishedAt)}</Show>
                        </div>
                      </div>
                      <Show when={release().prerelease}>
                        <StatusPill tone="warn">预发布</StatusPill>
                      </Show>
                    </div>
                    <Show
                      when={release().body?.trim()}
                      fallback={<EmptyState text="该 Release 没有填写说明。" />}
                    >
                      <pre class="wt-release-notes" aria-label="GitHub Release 说明">
                        {release().body}
                      </pre>
                    </Show>
                  </>
                )}
              </Show>
              <Show when={quota()}>
                <div class="wt-cell-sub">{quota()}</div>
              </Show>
            </div>
          )}
        </Show>
      </Show>
    </section>
  );
}

function NotesUnavailable(props: { notes: ReleaseNotes; pkgId: string }) {
  return (
    <Switch>
      <Match when={props.notes.status === 'rate_limited'}>
        <div class="wt-stack" style={{ gap: '0.75rem' }}>
          <Banner tone="warn">
            GitHub API 已触发速率限制
            <Show when={props.notes.resetAt}>，预计 {fmtTime(props.notes.resetAt)} 后恢复</Show>
            。可在「设置」填写 GitHub Token，把额度从 60 次/小时提升到 5000 次/小时。
          </Banner>
          <div class="wt-row">
            <Button data-size="sm" onClick={() => navigate('/settings')}>
              前往设置填写 Token
            </Button>
            <Button data-size="sm" data-variant="ghost" onClick={() => navigate(`/apps/${encodeURIComponent(props.pkgId)}`)}>
              检查发布仓库
            </Button>
          </div>
        </div>
      </Match>
      <Match when={props.notes.status === 'auth_failed'}>
        <div class="wt-stack" style={{ gap: '0.75rem' }}>
          <Banner tone="danger">
            仓库不可访问：可能是私有仓库，或 GitHub Token 无效/已过期。请在「设置」里检查 Token。
          </Banner>
          <Button data-size="sm" onClick={() => navigate('/settings')}>
            前往设置
          </Button>
        </div>
      </Match>
      <Match when={props.notes.status === 'no_repo'}>
        <EmptyState
          text="未能从 package.yml 的 homepage 识别 GitHub 仓库，也没有手动指定。可以在应用详情填写 owner/repo。"
          action={
            <Button data-size="sm" onClick={() => navigate('/apps')}>
              前往应用列表
            </Button>
          }
        />
      </Match>
      <Match when={props.notes.status === 'not_found'}>
        <EmptyState text={props.notes.message || '该 GitHub 仓库没有公开的 Release。'} />
      </Match>
      <Match when={true}>
        <Banner tone="danger">{props.notes.message || '获取 GitHub Release 失败，请稍后重试。'}</Banner>
      </Match>
    </Switch>
  );
}
