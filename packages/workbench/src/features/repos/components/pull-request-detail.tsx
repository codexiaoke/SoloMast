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
import { useRepoAction } from '../api/management';
import { target } from '../navigation';
import { ActionModal, Failure, Field } from './action';
import { Pending } from './common';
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
    <>
      <h2 className="repo-heading">合并请求 · {list.data.length}</h2>
      {list.data.map((p) => (
        <PullRow key={p.number} pull={p} scope={scope} />
      ))}
      {!list.data.length && <p className="repo-card">暂无合并请求</p>}
    </>
  );
}

const tabs = ['概览与讨论', '文件变更', '评审与检查'] as const;
export function PullDetail({ number }: { number: number }) {
  const { scope, reader } = useRepo();
  const [tab, set] = useState<(typeof tabs)[number]>(tabs[0]);
  const result = useQuery(reader.pull(number));
  const pull = result.data;
  if (!pull || result.error) return <Pending error={result.error} />;
  if (scope.mode === 'public' && pull.state === 'draft')
    return <p className="repo-card">合并请求不存在或未公开</p>;
  const member = scope.mode === 'workspace' && 'currentRevision' in pull ? pull : undefined;
  return (
    <>
      <header className="repo-card space-y-3">
        <Link className="repo-link" {...target(scope, 'pulls')}>
          ← 合并请求
        </Link>
        <div className="repo-bar">
          <PullStatus state={pull.state} />
          <h1 className="text-lg font-semibold">
            <span className="sm-mono repo-sub">#{number}</span> {pull.title}
          </h1>
        </div>
        <div className="repo-bar">
          <PullRefs pull={pull} scope={scope} />
          <code className="sm-mono" title={pull.headOid}>
            {pull.headOid.slice(0, 8)}
          </code>
          {pull.sourceMissing && <span className="repo-error">源分支已不存在</span>}
          {pull.mergeCommitOid && (
            <span className="sm-mono">合并提交 {pull.mergeCommitOid.slice(0, 8)}</span>
          )}
        </div>
        {member && <PullActions pull={member} />}
      </header>
      <div className="repo-bar">
        {tabs.map((t) => (
          <Button
            key={t}
            aria-pressed={t === tab}
            variant={t === tab ? 'secondary' : 'ghost'}
            onClick={() => set(t)}
          >
            {t}
          </Button>
        ))}
      </div>
      <div className={member ? 'repo-split' : 'repo-stack'}>
        <section className="repo-stack" key={pull.headOid}>
          {tab === tabs[0] ? (
            <Discussion pull={pull} />
          ) : tab === tabs[1] ? (
            <PullDiff pull={pull} discuss={() => set(tabs[0])} />
          ) : (
            <Reviews pull={pull} recheck={() => set(tabs[1])} />
          )}
        </section>
        {member && <MergePanel key={pull.headOid + pull.baseOid} pull={member} />}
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
        <Button disabled={busy} onClick={() => update.mutate({ state: 'open' })}>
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
