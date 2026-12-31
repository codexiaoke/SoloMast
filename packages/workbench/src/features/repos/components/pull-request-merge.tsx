import {
  type GitMergeStrategy,
  type GitPullRequestDetail,
  getGitPullRequestMergeability,
  mergeGitPullRequest,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../shared/components/ui/button';
import { PopoverSelect } from '../../../shared/components/ui/popover-select';
import { useToastStore } from '../../../shared/hooks/use-toast';
import { matchesBranch, protectionOptions, useRepoAction } from '../api/management';
import { useRepoInterval } from '../api/workspace';
import { Failure, Field, Toggle } from './action';
import { Pending } from './common';
import { Revert } from './pull-request-revert';
import { useMemberRepo } from './repository';

type Props = { pull: GitPullRequestDetail };
const blockers: Record<string, string> = {
  DRAFT: '请先标为就绪',
  MERGE_CONFLICT: '存在合并冲突',
  UNRESOLVED_THREADS: '请解决所有讨论',
  LINEAR_HISTORY_REQUIRED: '请使用压缩或变基合并',
  CHANGES_REQUESTED: '评审人要求修改',
  SOURCE_MISSING: '请恢复源分支',
  EMPTY_COMMIT: '没有可合并的提交',
  REBASE_MERGE_COMMIT: '变基不支持合并提交',
  REBASE_LIMIT_EXCEEDED: '变基最多支持 200 个提交',
  REPOSITORY_PULL_MIRROR_READONLY: '拉取镜像只读',
};

export function MergePanel({ pull }: Props) {
  const { writable } = useMemberRepo();
  if (pull.state === 'closed') return null;
  if (pull.state === 'merged') return writable ? <Revert pull={pull} /> : null;
  return <Merge pull={pull} />;
}

function Merge({ pull }: Props) {
  const { scope, client, reader, writable, isAdmin } = useMemberRepo();
  const path = { ...scope, number: pull.number };
  const [strategy, select] = useState<GitMergeStrategy>('merge');
  const [title, setTitle] = useState('');
  const [body, set] = useState('');
  const [remove, toggle] = useState(false);
  const gate = useQuery({
    queryKey: [...reader.key, 'mergeability', pull.number, pull.headOid, pull.baseOid, strategy],
    refetchInterval: useRepoInterval(),
    queryFn: ({ signal }) =>
      getGitPullRequestMergeability({ client, path, query: { strategy }, signal }),
  });
  const rules = useQuery({ ...protectionOptions(client, scope), enabled: !!isAdmin });
  const matched =
    rules.data?.items.filter((r) => matchesBranch(r.pattern, pull.targetBranch)) ?? [];
  const checks = new Set(matched.flatMap((r) => r.requiredChecks));
  const result = gate.data;
  const stale = result && (pull.headOid !== result.headOid || pull.baseOid !== result.baseOid);
  const allowed = result?.mergeable && result.policyDecision.allowed && !stale && !gate.error;
  const toast = useToastStore((s) => s.show);
  const merge = useRepoAction(
    scope,
    () =>
      mergeGitPullRequest({
        client,
        path,
        body: {
          strategy,
          expectedHeadOid: pull.headOid,
          expectedBaseOid: pull.baseOid,
          deleteSourceBranch: remove,
          message: [title.trim(), body.trim()].filter(Boolean).join('\n\n') || undefined,
        },
      }),
    (r) => toast(remove && !r.sourceBranchDeleted ? '已合并，源分支保留' : '合并成功'),
  );
  return (
    <aside className="repo-card repo-stack">
      <h2>合并条件</h2>
      <PopoverSelect
        fullWidth
        ariaLabel="合并策略"
        value={strategy}
        onChange={select}
        options={[
          { id: 'merge', label: '合并提交' },
          { id: 'squash', label: '压缩合并' },
          { id: 'rebase', label: '变基合并' },
        ]}
      />
      {!result || gate.error ? (
        <Pending error={gate.error} />
      ) : stale ? (
        <p className="repo-error">分支已变化，请刷新分支快照。</p>
      ) : (
        <>
          <strong
            className={
              allowed ? 'text-[var(--sm-tint-emerald-fg)]' : 'text-[var(--sm-tint-amber-fg)]'
            }
          >
            {allowed ? '可以合并' : '暂不能合并'}
          </strong>
          <div className="repo-well space-y-1">
            <p>{result.conflictFiles.length ? '冲突文件' : '未报告冲突文件'}</p>
            {result.conflictFiles.map((f) => (
              <p className="repo-error sm-mono" key={f}>
                {f}
              </p>
            ))}
            <p>
              当前批准 {pull.reviewSummary.approved}
              {matched.length > 0 &&
                ` · 要求 ${Math.max(...matched.map((r) => r.requiredApprovals))}`}
            </p>
            <p>未解决讨论 {pull.unresolvedThreads}</p>
            {matched.some((r) => r.requireLinearHistory) && (
              <p>线性历史 · {strategy === 'merge' ? '未满足' : '满足'}</p>
            )}
            {[...checks].map((n) => (
              <p key={n}>
                {n} ·{' '}
                {pull.checks.find((c) => c.name === n)?.status === 'passed' ? '通过' : '未通过'}
              </p>
            ))}
          </div>
          {result.policyDecision.violations.map((v) => (
            <p className="repo-error" key={v.ruleId + v.code + v.message}>
              {v.code === 'CHECK_REQUIRED'
                ? `必需检查未通过 · ${v.message.match(/"(.+)"/)?.[1] ?? v.message}`
                : v.code === 'APPROVALS_REQUIRED'
                  ? `批准人数未达要求 · ${v.message.match(/\d+/g)?.join('/') ?? ''}`
                  : (blockers[v.code] ?? v.message)}
            </p>
          ))}
        </>
      )}
      {writable && pull.state === 'open' && (
        <>
          <Field label="提交标题（可选）" value={title} set={setTitle} />
          <Field multi label="提交说明（可选）" value={body} set={set} />
          {(!pull.sourceRepositoryId || pull.sourceRepositoryId === scope.repositoryId) && (
            <Toggle checked={remove} set={toggle}>
              合并后删除源分支
            </Toggle>
          )}
          <Button
            disabled={!allowed || merge.isPending || gate.isFetching}
            onClick={() => merge.mutate()}
          >
            执行合并
          </Button>
          <Failure error={merge.error} />
        </>
      )}
    </aside>
  );
}
