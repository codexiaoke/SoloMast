import {
  archiveGitRepository,
  deleteGitRepository,
  listGitBackups,
  listGitReleases,
  previewGitRepositoryDeletion,
  unarchiveGitRepository,
} from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { Button } from '../../../../shared/components/ui/button';
import { forkOptions, useRepoAction } from '../../api/management';
import { ActionModal, Confirm, Field } from '../../components/action';
import { bytes, Pending } from '../../components/common';
import { useMemberRepo } from '../../components/repository';

export function Danger() {
  const { client, scope: path, repo } = useMemberRepo();
  const [open, set] = useState(false);
  return (
    <section className="repo-card repo-stack">
      <div className="repo-bar">
        <h2 className="mr-auto">归档管理</h2>
        {repo.archivedAt ? (
          <Confirm
            label="取消归档"
            danger={false}
            run={() => unarchiveGitRepository({ client, path })}
          >
            恢复仓库写入？
          </Confirm>
        ) : (
          <Confirm label="归档仓库" run={() => archiveGitRepository({ client, path })}>
            归档后仓库将只读，管理员可以取消归档。
          </Confirm>
        )}
      </div>
      <div className="repo-row repo-bar">
        <h2 className="mr-auto">危险区域</h2>
        <Button variant="danger-outline" onClick={() => set(true)}>
          删除仓库
        </Button>
      </div>
      {open && <DeleteDialog close={() => set(false)} />}
    </section>
  );
}

async function countPages<T>(
  load: (offset: number) => Promise<{ items: T[] }>,
  weight: (x: T) => number,
) {
  let total = 0;
  for (let offset = 0; ; offset += 100) {
    const page = await load(offset);
    for (const item of page.items) total += weight(item);
    if (page.items.length < 100) return total;
  }
}
function DeleteDialog({ close }: { close: () => void }) {
  const { client, scope: path, reader } = useMemberRepo();
  const navigate = useNavigate();
  const [confirmName, set] = useState('');
  const preview = useQuery({
    queryKey: [...reader.key, 'delete-preview'],
    gcTime: 0,
    staleTime: 0,
    queryFn: ({ signal }) => previewGitRepositoryDeletion({ client, path, signal }),
  });
  const pulls = useQuery(reader.pulls());
  const forks = useQuery(forkOptions(client, path));
  const backups = useQuery({
    queryKey: [...reader.key, 'backup-count'],
    queryFn: ({ signal }) =>
      countPages(
        (offset) => listGitBackups({ client, path, signal, query: { limit: 100, offset } }),
        () => 1,
      ),
  });
  const attachments = useQuery({
    queryKey: [...reader.key, 'attachment-count'],
    queryFn: ({ signal }) =>
      countPages(
        (offset) => listGitReleases({ client, path, signal, query: { limit: 100, offset } }),
        (r) => r.attachments.length,
      ),
  });
  const action = useRepoAction(
    path,
    () => deleteGitRepository({ client, path, body: { confirmName } }),
    () => void navigate({ to: '/repos', search: { filter: 'trash' } }),
  );
  const data = preview.data;
  return (
    <ActionModal
      title="删除仓库"
      action={action}
      close={close}
      submit="确认删除"
      danger
      disabled={!data || !preview.isSuccess || data.name !== confirmName}
    >
      {!data ? (
        <Pending error={preview.error} />
      ) : (
        <>
          <p>
            删除后仓库将移入回收站，{data.activeCredentialCount}{' '}
            个有效凭证会立即撤销。恢复仓库不会恢复凭证。
          </p>
          <div className="repo-well space-y-1">
            <p>
              {data.statsAvailable && data.stats
                ? `${data.stats.branchCount} 个分支 · ${data.stats.tagCount} 个标签 · ${bytes(data.stats.storageBytes)}`
                : 'Git 统计暂不可用'}
            </p>
            <p>
              可见合并请求 {pulls.data?.length ?? '—'} · 下游派生 {forks.data?.length ?? '—'}
            </p>
            <p>
              发布附件 {attachments.data ?? '—'} · 备份 {backups.data ?? '—'}
            </p>
            <p className="repo-sub">“—” 表示未获取到数量。</p>
          </div>
          <Field label={`输入仓库名 ${data.name} 确认`} value={confirmName} set={set} />
        </>
      )}
    </ActionModal>
  );
}
