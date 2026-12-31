import { previewGitForkSync, syncGitFork } from '@solomast/api-client';
import { useMutation, useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { ComboboxInput } from '../../../../shared/components/ui/combobox-input';
import { useRepoAction } from '../../api/management';
import { gitReader, workspaceScope } from '../../api/reader';
import { repoFields } from '../../api/validation';
import { Failure } from '../../components/action';
import { useMemberRepo } from '../../components/repository';

export function Upstream({ parentId }: { parentId: string }) {
  const { client, scope, reader, repo, writable } = useMemberRepo();
  const parent = useQuery(
    gitReader(
      client,
      workspaceScope({
        id: parentId,
        workspaceId: repo.forkParentWorkspaceId ?? scope.workspaceId,
      }),
    ).repository(),
  );
  const branches = useQuery(reader.branches());
  const [branch, set] = useState(repo.defaultBranch);
  const preview = useMutation({
    mutationKey: [...reader.key, 'preview-sync'],
    mutationFn: () => previewGitForkSync({ client, path: scope, body: { branch: branch.trim() } }),
  });
  const result = preview.data;
  const sync = useRepoAction(
    scope,
    (expectedForkOid: string) =>
      syncGitFork({ client, path: scope, body: { branch: branch.trim(), expectedForkOid } }),
    () => preview.reset(),
  );
  const busy = preview.isPending || sync.isPending;
  return (
    <article className="repo-card repo-stack">
      <h2>派生自上游仓库 · {parent.data?.name ?? parentId}</h2>
      {repo.forkPrivateUpstream && (
        <p className="repo-sub">上游为私有仓库，本仓库必须保持私有，访问权限依赖上游授权。</p>
      )}
      <fieldset className="repo-bar" disabled={busy}>
        <ComboboxInput
          ariaLabel="同步分支"
          placeholder="输入上游分支"
          maxLength={127}
          value={branch}
          onChange={(v) => {
            set(v);
            preview.reset();
            sync.reset();
          }}
          suggestions={branches.data?.items.map((b) => b.name) ?? []}
        />
        <Button
          variant="secondary"
          disabled={!repoFields.defaultBranch.safeParse(branch).success}
          onClick={() => {
            sync.reset();
            preview.mutate();
          }}
        >
          检查上游更新
        </Button>
      </fieldset>
      {result && result.branch === branch.trim() && (
        <div className="repo-well space-y-2">
          <p className="sm-mono">
            本地 {result.forkOid.slice(0, 8) || '无'} · 上游{' '}
            {result.upstreamOid.slice(0, 8) || '无'}
          </p>
          <p>
            {!result.upstreamOid
              ? '上游没有此分支'
              : result.status === 'diverged'
                ? '双方均有独立提交，无法快进。请在本地合并并检查冲突。'
                : !result.forkOid
                  ? '将在本仓库创建该分支'
                  : result.status === 'fast_forward'
                    ? '落后于上游，可无冲突快进'
                    : result.forkOid === result.upstreamOid
                      ? '已与上游同步'
                      : '领先于上游，无需同步'}
          </p>
          {writable &&
            result.upstreamOid &&
            (result.status === 'fast_forward' || !result.forkOid) && (
              <Button disabled={busy || sync.isError} onClick={() => sync.mutate(result.forkOid)}>
                执行同步
              </Button>
            )}
        </div>
      )}
      {sync.data && (
        <p role="status">
          同步完成 · <code className="sm-mono">{sync.data.resultOid?.slice(0, 8)}</code>
        </p>
      )}
      <Failure error={preview.error || sync.error} />
    </article>
  );
}
