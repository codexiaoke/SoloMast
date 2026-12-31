import { Link } from '@tanstack/react-router';
import { useWorkspace } from '../../../../core/workspace-context';
import { Badge } from '../../../../shared/components/ui/badge';
import { useOpenPulls, useRepositories } from '../../api/workspace';
import { Pending, relative } from '../../components/common';

export function ReposPullsPage() {
  const { workspace } = useWorkspace();
  const list = useRepositories(workspace.id);
  const { rows, failed, loading } = useOpenPulls(
    (list.data ?? []).filter((r) => r.state === 'ready'),
  );
  return (
    <div className="repo-page repo-stack">
      <div className="repo-bar">
        <h1 className="text-[22px] font-semibold">合并请求</h1>
        <Badge tone="accent">开放中 · {rows.length}</Badge>
      </div>
      {list.isError || list.isPending ? (
        <Pending error={list.error} />
      ) : (
        <>
          {loading && <p className="repo-sub">正在汇总各仓库…</p>}
          {failed && <p className="repo-sub">部分仓库暂时无法读取。</p>}
          {!rows.length && !loading && !failed && <p className="repo-card">暂无开放的合并请求</p>}
          {rows.map(({ repo, pull }) => (
            <Link
              className="repo-card space-y-1 hover:bg-[var(--sm-bg-hover)]"
              key={`${repo.id}:${pull.number}`}
              to={`/repos/${repo.id}/pulls`}
              search={{ pr: pull.number }}
            >
              <div className="repo-bar">
                <h2>{pull.title}</h2>
                <span className="repo-sub">
                  {repo.name} #{pull.number}
                </span>
                <span className="repo-sub ml-auto">{relative(pull.updatedAt)}</span>
              </div>
              <p className="sm-mono repo-sub">
                {pull.sourceBranch} → {pull.targetBranch}
              </p>
            </Link>
          ))}
        </>
      )}
    </div>
  );
}
