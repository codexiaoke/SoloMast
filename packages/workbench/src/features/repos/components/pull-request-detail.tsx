import {
  type GitPullRequestDetail,
  type GitPullRequestPatch,
  type PublicGitPullRequest,
  refreshGitPullRequest,
  updateGitPullRequest,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { EmptyState, SegmentedControl } from '../../../shared/components/ui/surface-card';
import { useRepoAction } from '../api/management';
import { target } from '../navigation';
import { ActionModal, Failure, Field } from './action';
import { Copy, Pending, relative } from './common';
import { PullRefs, PullRow, PullStatus } from './pull-request-list';
import { MergePanel } from './pull-request-merge';
import { Reviews } from './pull-request-reviews';
import { Discussion, PullDiff } from './pull-request-threads';
import { useMemberRepo, useRepo } from './repository';

export function PublicPulls() {
  const { scope, reader } = useRepo();
  const list = useQuery(reader.pulls());
  if (!list.data || list.error) return <Pending error={list.error} />;
  return (
    <section className="repo-stack">
      <h2 className="repo-heading">合并请求 · {list.data.length}</h2>
      {list.data.length ? (
        <div className="repo-list">
          {list.data.map((p) => (
            <PullRow key={p.number} pull={p} scope={scope} />
          ))}
        </div>
      ) : (
        <EmptyState title="暂无合并请求" description="当前公开仓库没有可浏览的合并请求。" />
      )}
    </section>
  );
}

type PullTab = '概览与讨论' | '文件变更' | '评审与检查';

function PublicPullSummary({
  pull,
  fileCount,
  threadCount,
}: {
  pull: PublicGitPullRequest;
  fileCount?: number;
  threadCount?: number;
}) {
  const { scope } = useRepo();
  return (
    <aside className="repo-aside-panel">
      <section className="repo-aside-section space-y-2.5">
        <h2 className="repo-heading">请求摘要</h2>
        <dl className="space-y-2 text-[12px]">
          <div className="flex items-center justify-between gap-2">
            <dt className="repo-sub">状态</dt>
            <dd>
              <PullStatus state={pull.state} />
            </dd>
          </div>
          <div className="flex items-center justify-between gap-2">
            <dt className="repo-sub">分支方向</dt>
            <dd className="min-w-0 truncate">
              <PullRefs pull={pull} scope={scope} />
            </dd>
          </div>
          <div className="flex items-center justify-between gap-2">
            <dt className="repo-sub">当前提交</dt>
            <dd className="sm-mono text-[var(--sm-text)]">{pull.headOid.slice(0, 8)}</dd>
          </div>
          {fileCount !== undefined && (
            <div className="flex items-center justify-between gap-2">
              <dt className="repo-sub">变更文件</dt>
              <dd className="sm-mono text-[var(--sm-text)]">{fileCount} 个</dd>
            </div>
          )}
          {threadCount !== undefined && (
            <div className="flex items-center justify-between gap-2">
              <dt className="repo-sub">讨论线程</dt>
              <dd className="sm-mono text-[var(--sm-text)]">{threadCount} 条</dd>
            </div>
          )}
          <div className="flex items-center justify-between gap-2">
            <dt className="repo-sub">更新时间</dt>
            <dd className="repo-sub">{relative(pull.updatedAt)}</dd>
          </div>
        </dl>
      </section>
    </aside>
  );
}

export function PullDetail({ number }: { number: number }) {
  const { scope, reader } = useRepo();
  const [tab, set] = useState<PullTab>('概览与讨论');
  const result = useQuery(reader.pull(number));
  const pull = result.data;
  const threads = useQuery({ ...reader.threads(number), enabled: Boolean(pull) });
  const diff = useQuery({
    ...reader.pullDiff(number, pull?.headOid ?? '', pull?.baseOid ?? ''),
    enabled: Boolean(pull),
  });
  if (!pull || result.error) return <Pending error={result.error} />;
  if (scope.mode === 'public' && pull.state === 'draft') {
    return <p className="repo-card">合并请求不存在或未公开</p>;
  }
  const member = scope.mode === 'workspace' && 'currentRevision' in pull ? pull : undefined;
  const threadCount = threads.data?.items.length;
  const fileCount = diff.data?.files.length;

  return (
    <>
      <header className="space-y-2.5 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <Link className="repo-link text-[12.5px]" {...target(scope, 'pulls')}>
            ← 返回合并请求
          </Link>
          {member && <PullActions pull={member} />}
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <PullStatus state={pull.state} />
          <h1 className="text-[18px] font-semibold leading-snug text-[var(--sm-text)]">
            <span className="sm-mono mr-1.5 font-normal text-[var(--sm-text-muted)]">
              #{number}
            </span>
            {pull.title}
          </h1>
        </div>
        <div className="repo-bar text-[12px]">
          <span className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-2 py-0.5">
            <PullRefs pull={pull} scope={scope} />
          </span>
          <span className="repo-sha-group">
            <Link
              className="sm-mono"
              title={pull.headOid}
              {...target(scope, 'commits', { commit: pull.headOid })}
            >
              {pull.headOid.slice(0, 8)}
            </Link>
            <Copy text={pull.headOid} label="复制源提交 SHA" iconOnly />
          </span>
          {pull.sourceMissing && <span className="repo-error">源分支已不存在</span>}
          {pull.mergeCommitOid && (
            <span className="repo-sub sm-mono">合并提交 {pull.mergeCommitOid.slice(0, 8)}</span>
          )}
        </div>
      </header>

      <SegmentedControl<PullTab>
        ariaLabel="切换合并请求视图"
        className="self-start"
        value={tab}
        onChange={set}
        options={[
          { id: '概览与讨论', label: '概览与讨论', count: threadCount },
          { id: '文件变更', label: '文件变更', count: fileCount },
          { id: '评审与检查', label: '评审与检查' },
        ]}
      />

      <div className="repo-split [--repo-aside:296px]">
        <section className="repo-stack" key={pull.headOid}>
          {tab === '概览与讨论' ? (
            <Discussion pull={pull} />
          ) : tab === '文件变更' ? (
            <PullDiff pull={pull} discuss={() => set('概览与讨论')} />
          ) : (
            <Reviews pull={pull} recheck={() => set('文件变更')} />
          )}
        </section>
        {member ? (
          <MergePanel key={pull.headOid + pull.baseOid} pull={member} />
        ) : (
          <PublicPullSummary pull={pull} fileCount={fileCount} threadCount={threadCount} />
        )}
      </div>
    </>
  );
}

function PullActions({ pull }: { pull: GitPullRequestDetail }) {
  const { scope, client, writable } = useMemberRepo();
  const path = { ...scope, number: pull.number };
  const [edit, show] = useState(false);
  const update = useRepoAction(scope, (body: GitPullRequestPatch) =>
    updateGitPullRequest({ client, path, body }),
  );
  const refresh = useRepoAction(scope, () => refreshGitPullRequest({ client, path }));
  if (!writable || pull.state === 'merged') return null;
  const busy = update.isPending || refresh.isPending;
  return (
    <div className="repo-bar">
      <Button size="sm" variant="secondary" onClick={() => show(true)}>
        编辑
      </Button>
      {edit && <EditPull pull={pull} close={() => show(false)} />}
      {pull.state === 'draft' && (
        <Button size="sm" disabled={busy} onClick={() => update.mutate({ state: 'open' })}>
          标为就绪
        </Button>
      )}
      {pull.state !== 'closed' && (
        <Button disabled={busy} size="sm" variant="secondary" onClick={() => refresh.mutate()}>
          刷新分支快照
        </Button>
      )}
      <Button
        size="sm"
        disabled={busy}
        variant="ghost"
        onClick={() => update.mutate({ state: pull.state === 'closed' ? 'open' : 'closed' })}
      >
        {pull.state === 'closed' ? '重新打开' : '关闭请求'}
      </Button>
      <Failure error={update.error || refresh.error} />
    </div>
  );
}

function EditPull({ pull, close }: { pull: PublicGitPullRequest; close: () => void }) {
  const { scope, client } = useMemberRepo();
  const [title, setTitle] = useState(pull.title);
  const [description, set] = useState(pull.description);
  const action = useRepoAction(
    scope,
    () =>
      updateGitPullRequest({
        client,
        path: { ...scope, number: pull.number },
        body: { title: title.trim(), description },
      }),
    close,
  );
  return (
    <ActionModal
      title="编辑合并请求"
      action={action}
      close={close}
      disabled={!title.trim()}
      submit="保存"
    >
      <Field label="标题" value={title} set={setTitle} limit={255} />
      <Field label="说明（Markdown）" multi value={description} set={set} limit={20000} />
    </ActionModal>
  );
}
