import {
  dismissGitPrReview,
  type GitReviewState,
  isApiClientError,
  type PublicGitPullRequest,
  refreshGitPullRequest,
  submitGitPrReview,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Badge } from '../../../shared/components/ui/badge';
import { Button } from '../../../shared/components/ui/button';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { useRepoAction } from '../api/management';
import { Confirm, Failure, Field } from './action';
import { Pending, relative } from './common';
import { Checks } from './pull-request-checks';
import { useMemberRepo, useRepo } from './repository';

const labels = { approved: '批准', changes_requested: '要求修改', commented: '评论' };

type Props = { pull: PublicGitPullRequest };
export function Reviews({ pull, recheck }: Props & { recheck: () => void }) {
  const { reader, scope, isAdmin, writable } = useRepo();
  const list = useQuery(reader.reviews(pull.number));
  const member = scope.mode === 'workspace';
  return (
    <>
      <article className="repo-card space-y-2">
        <h2>评审记录</h2>
        {!list.data || list.error ? (
          <Pending error={list.error} />
        ) : list.data.items.length ? (
          list.data.items.map((r) => (
            <div
              className="repo-row space-y-1"
              key={member && 'id' in r ? String(r.id) : r.createdAt + r.headOid}
            >
              <div className="repo-bar">
                {member && 'reviewerId' in r && typeof r.reviewerId === 'string' && (
                  <span className="sm-mono">{r.reviewerId}</span>
                )}
                <Badge
                  tone={
                    r.state === 'approved'
                      ? 'ok'
                      : r.state === 'changes_requested'
                        ? 'warn'
                        : 'neutral'
                  }
                >
                  {labels[r.state]}
                </Badge>
                <span className="sm-mono repo-sub">
                  {r.headOid.slice(0, 8)} · {relative(r.createdAt)}
                </span>
                {r.outdated && <Badge>已过期</Badge>}
                {r.dismissedAt ? (
                  <Badge>已驳回</Badge>
                ) : (
                  member &&
                  isAdmin &&
                  'id' in r &&
                  typeof r.id === 'string' && <Dismiss number={pull.number} reviewId={r.id} />
                )}
              </div>
              <p className="whitespace-pre-wrap">{r.body}</p>
            </div>
          ))
        ) : (
          <p className="repo-sub">暂无评审</p>
        )}
      </article>
      {member && writable && pull.state === 'open' && <ReviewForm pull={pull} recheck={recheck} />}
      {member && <Checks pull={pull} />}
    </>
  );
}

function Dismiss({ number, reviewId }: { number: number; reviewId: string }) {
  const { client, scope } = useMemberRepo();
  return (
    <Confirm
      label="驳回评审"
      run={() => dismissGitPrReview({ client, path: { ...scope, number, reviewId } })}
    >
      驳回后该评审将不再计入合并条件。
    </Confirm>
  );
}

function ReviewForm({ pull, recheck }: Props & { recheck: () => void }) {
  const { client, scope } = useMemberRepo();
  const path = { ...scope, number: pull.number };
  const [state, select] = useState<GitReviewState>('commented');
  const [body, set] = useState('');
  // Bind the vote to the displayed snapshot. A conflict must never retry against an unseen tip.
  const review = useRepoAction(
    scope,
    () => submitGitPrReview({ client, path, body: { state, body, expectedHeadOid: pull.headOid } }),
    () => {
      set('');
      select('commented');
    },
  );
  const refresh = useRepoAction(scope, () => refreshGitPullRequest({ client, path }), recheck);
  const stale =
    isApiClientError(review.error) &&
    review.error.status === 409 &&
    review.error.code === 'REF_CHANGED';
  return (
    <div className="repo-card space-y-2">
      <div className="repo-bar">
        <h2>提交评审</h2>
        <code className="sm-mono">{pull.headOid.slice(0, 8)}</code>
        <PopoverSelect
          ariaLabel="评审结论"
          value={state}
          onChange={select}
          options={(['commented', 'approved', 'changes_requested'] as const).map((id) => ({
            id,
            label: labels[id],
          }))}
        />
      </div>
      <Field label="评语" value={body} multi set={set} limit={20000} />
      {stale ? (
        <div className="repo-bar">
          <span role="alert" className="repo-error">
            源分支已推进，请重新检查文件变更。
          </span>
          <Button disabled={refresh.isPending} onClick={() => refresh.mutate()}>
            刷新并重审
          </Button>
          <Failure error={refresh.error} />
        </div>
      ) : (
        <>
          <Button
            disabled={!pull.headOid || review.isPending || (state === 'commented' && !body.trim())}
            onClick={() => review.mutate()}
          >
            提交评审
          </Button>
          <Failure error={review.error} />
        </>
      )}
    </div>
  );
}
