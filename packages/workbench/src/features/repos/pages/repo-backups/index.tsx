import { createGitBackup, exportGitRepository, listGitBackups } from '@solomast/api-client';
import { useMutation, useQuery } from '@tanstack/react-query';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { Failure } from '../../components/action';
import { download, Pending } from '../../components/common';
import { usePaging } from '../../components/paging';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { Schedule } from './schedule';
import { Snapshot } from './snapshot';

export function RepoBackupsPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props} adminOnly>
      <Backups />
    </WorkspaceRepo>
  );
}
function Backups() {
  const { client, scope: path, reader, repo } = useMemberRepo();
  const { query, controls, first } = usePaging();
  const list = useQuery({
    queryKey: [...reader.key, 'backups', query],
    queryFn: ({ signal }) => listGitBackups({ client, path, query, signal }),
    refetchInterval: (q) =>
      q.state.data?.items.some((b) => ['running', 'queued'].includes(b.status)) ? 3000 : 30000,
  });
  const create = useRepoAction(path, () => createGitBackup({ client, path }), first);
  const save = useMutation({
    mutationKey: [...reader.key, 'export'],
    gcTime: 0,
    mutationFn: async () => {
      download(await exportGitRepository({ client, path, parseAs: 'blob' }), `${repo.name}.tar.gz`);
    },
  });
  return (
    <>
      <div className="repo-bar">
        <h1 className="repo-heading mr-auto">备份与迁出</h1>
        <Button disabled={save.isPending} variant="secondary" onClick={() => save.mutate()}>
          {save.isPending ? '下载中…' : '导出标准仓库包 (.tar.gz)'}
        </Button>
        <Button disabled={create.isPending} onClick={() => create.mutate()}>
          {create.isPending ? '正在备份…' : '立即创建备份'}
        </Button>
      </div>
      <Failure error={save.error || create.error} />
      <Schedule />
      <h2 className="repo-heading">备份快照</h2>
      {!list.data || list.error ? (
        <Pending error={list.error} />
      ) : (
        <>
          {list.data.items.map((b) => (
            <Snapshot backup={b} key={b.id} />
          ))}
          {!list.data.items.length && <p className="repo-card">暂无备份快照</p>}
          {controls(list.data.items.length)}
        </>
      )}
    </>
  );
}
