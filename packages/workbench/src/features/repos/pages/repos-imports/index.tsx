import { listGitImports } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { Badge } from '../../../../shared/components/ui/badge';
import { useRepoInterval } from '../../api/workspace';
import { Pending, relative } from '../../components/common';

const labels = {
  queued: '排队中',
  running: '迁入中',
  partial: '部分成功',
  succeeded: '已完成',
  failed: '失败',
  canceled: '已取消',
};
export function ReposImportsPage() {
  const {
    workspace: { id: workspaceId },
  } = useWorkspace();
  const client = useApiClient();
  const query = useQuery({
    queryKey: [workspaceId, 'repos', 'imports'],
    queryFn: ({ signal }) =>
      listGitImports({ client, path: { workspaceId }, query: { limit: 50 }, signal }),
    refetchInterval: useRepoInterval(),
  });
  return (
    <div className="repo-page repo-stack">
      <h1 className="text-[22px] font-semibold">导入迁入</h1>
      <p className="repo-sub">显示你最近的 50 项迁入任务。新建迁入任务的功能正在建设中。</p>
      {query.data ? (
        query.data.items.length ? (
          query.data.items.map((job) => (
            <article key={job.importId} className="repo-card repo-bar">
              <h2>{job.targetName}</h2>
              <span className="sm-mono repo-sub">{job.defaultBranch}</span>
              <Badge>{labels[job.status]}</Badge>
              <span className="repo-sub ml-auto">{relative(job.updatedAt)}</span>
              {job.repositoryId && job.status === 'succeeded' && (
                <Link className="repo-link" to={`/repos/${job.repositoryId}`}>
                  查看仓库
                </Link>
              )}
            </article>
          ))
        ) : (
          <p className="repo-card">暂无迁入记录</p>
        )
      ) : (
        <Pending error={query.error} />
      )}
    </div>
  );
}
