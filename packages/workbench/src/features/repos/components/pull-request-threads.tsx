import {
  createGitPrThread,
  type PublicGitPullRequest,
  replyGitPrThread,
  resolveGitPrThread,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { useRepoAction } from '../api/management';
import { ActionModal, Failure, Field } from './action';
import { MarkdownView, Pending, relative } from './common';
import { type Anchor, Diff } from './diff';
import { useMemberRepo, useRepo } from './repository';

type Props = { pull: PublicGitPullRequest };
function useDiscussion(pull: PublicGitPullRequest) {
  const { reader, scope, writable } = useRepo();
  return {
    reader,
    member: scope.mode === 'workspace',
    canPost: writable && scope.mode === 'workspace' && ['open', 'draft'].includes(pull.state),
  };
}

export function Discussion({ pull }: Props) {
  const { reader, canPost, member } = useDiscussion(pull);
  const threads = useQuery(reader.threads(pull.number));
  return (
    <>
      <article className="repo-card">
        {pull.description ? (
          <MarkdownView content={pull.description} path="" />
        ) : (
          <p className="repo-sub">暂无说明</p>
        )}
      </article>
      <h2 className="repo-heading">讨论 · {threads.data?.items.length ?? '—'}</h2>
      {threads.error || !threads.data ? (
        <Pending error={threads.error} />
      ) : (
        threads.data.items.map((t) => {
          const id = member && 'id' in t && typeof t.id === 'string' ? t.id : undefined;
          return (
            <article className="repo-card space-y-2" key={id ?? t.createdAt + t.path + t.line}>
              <div className="repo-bar repo-sub">
                {t.path ? (
                  <span className="sm-mono">
                    {t.path}:{t.line} · {t.side === 'left' ? '旧版' : '新版'}
                  </span>
                ) : (
                  '全局讨论'
                )}
                {t.outdated && <span>已过期</span>}
                {t.resolvedAt && <span>已解决</span>}
              </div>
              {t.comments.map((c) => (
                <div key={c.createdAt + c.body} className="repo-row">
                  <span className="repo-sub">
                    {member && 'authorId' in c && typeof c.authorId === 'string' && c.authorId}{' '}
                    {relative(c.createdAt)}
                  </span>
                  <p className="whitespace-pre-wrap">{c.body}</p>
                </div>
              ))}
              {canPost && id && <Reply pull={pull} threadId={id} resolved={!!t.resolvedAt} />}
            </article>
          );
        })
      )}
      {canPost && <NewThread pull={pull} />}
    </>
  );
}

function Reply({ pull, threadId, resolved }: Props & { threadId: string; resolved: boolean }) {
  const { client, scope } = useMemberRepo();
  const path = { ...scope, threadId, number: pull.number };
  const [body, set] = useState('');
  const reply = useRepoAction(
    scope,
    () => replyGitPrThread({ client, path, body: { body } }),
    () => set(''),
  );
  const toggle = useRepoAction(scope, () =>
    resolveGitPrThread({ client, path, body: { resolved: !resolved } }),
  );
  return (
    <div className="repo-bar">
      <input
        className="repo-field flex-1"
        aria-label="回复内容"
        maxLength={20000}
        value={body}
        onChange={(e) => set(e.target.value)}
        placeholder="回复讨论"
      />
      <Button disabled={reply.isPending || !body.trim()} onClick={() => reply.mutate()}>
        回复
      </Button>
      <Button variant="secondary" disabled={toggle.isPending} onClick={() => toggle.mutate()}>
        {resolved ? '重新打开讨论' : '解决讨论'}
      </Button>
      <Failure error={reply.error || toggle.error} />
    </div>
  );
}

function NewThread({
  pull,
  inline,
}: Props & { inline?: { anchor: Anchor; close: () => void; done: () => void } }) {
  const { client, scope } = useMemberRepo();
  const [body, set] = useState('');
  const action = useRepoAction(
    scope,
    () =>
      createGitPrThread({
        client,
        path: { ...scope, number: pull.number },
        body: { body, expectedHeadOid: pull.headOid, ...inline?.anchor },
      }),
    () => {
      set('');
      inline?.done();
    },
  );
  const input = <Field label="讨论内容" multi value={body} set={set} limit={20000} />;
  return inline ? (
    <ActionModal
      title="添加行内评论"
      action={action}
      submit="发表评论"
      disabled={!body.trim()}
      close={inline.close}
    >
      <code className="sm-mono">
        {inline.anchor.path}:{inline.anchor.line}
      </code>
      {input}
    </ActionModal>
  ) : (
    <div className="repo-card space-y-2">
      {input}
      <Button disabled={!body.trim() || action.isPending} onClick={() => action.mutate()}>
        发起讨论
      </Button>
      <Failure error={action.error} />
    </div>
  );
}

export function PullDiff({ pull, discuss }: Props & { discuss: () => void }) {
  const { reader, canPost } = useDiscussion(pull);
  const [anchor, set] = useState<Anchor>();
  const diff = useQuery(reader.pullDiff(pull.number, pull.headOid, pull.baseOid));
  if (!diff.data || diff.error) return <Pending error={diff.error} />;
  if (diff.data.headOid !== pull.headOid || diff.data.baseOid !== pull.baseOid)
    return <p className="repo-error">快照已变化，请刷新后重新核对。</p>;
  return (
    <>
      <Diff data={diff.data} oid={pull.headOid} comment={canPost ? set : undefined} />
      {canPost && anchor && (
        <NewThread pull={pull} inline={{ anchor, close: () => set(undefined), done: discuss }} />
      )}
    </>
  );
}
