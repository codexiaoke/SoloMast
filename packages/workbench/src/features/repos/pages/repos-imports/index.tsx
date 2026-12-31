import { listGitImports } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { Pending } from '../../components/common';
import { usePaging } from '../../components/paging';
import { active, Job } from './job';
import { Wizard } from './wizard';

export function ReposImportsPage() {
  const {
    workspace: { id: workspaceId },
  } = useWorkspace();
  const client = useApiClient();
  const { query, controls, first } = usePaging();
  const list = useQuery({
    queryKey: [workspaceId, 'repos', 'imports', query],
    queryFn: ({ signal }) => listGitImports({ client, path: { workspaceId }, query, signal }),
    refetchInterval: (q) => (q.state.data?.items.some(active) ? 3000 : 30000),
  });
  return (
    <div className="repo-page repo-stack">
      <h1 className="text-[22px] font-semibold">导入迁入</h1>
      <Wizard key={workspaceId} workspaceId={workspaceId} first={first} />
      <h2 className="repo-heading">我的迁入任务</h2>
      {!list.data || list.error ? (
        <Pending error={list.error} />
      ) : (
        <>
          {list.data.items.map((job) => (
            <Job job={job} key={job.importId} />
          ))}
          {!list.data.items.length && <p className="repo-card">暂无迁入记录</p>}
          {controls(list.data.items.length)}
        </>
      )}
    </div>
  );
}
