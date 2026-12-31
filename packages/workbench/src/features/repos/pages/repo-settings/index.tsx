import { restoreGitRepository } from '@solomast/api-client';
import { useState } from 'react';
import { useApiClient } from '../../../../core/api-context';
import { useWorkspace } from '../../../../core/workspace-context';
import { Button } from '../../../../shared/components/ui/button';
import { useRepoAction } from '../../api/management';
import { useRepositories } from '../../api/workspace';
import { Failure } from '../../components/action';
import { Pending } from '../../components/common';
import { type RepoPageProps, useMemberRepo, WorkspaceRepo } from '../../components/repository';
import { Basics } from './basics';
import { Credentials } from './credentials';
import { Danger } from './danger';
import { Grants } from './grants';
import { Protection } from './protection';

export function RepoSettingsPage(props: RepoPageProps) {
  return (
    <WorkspaceRepo {...props} missing={<Recovery id={props.repositoryId} />}>
      <Settings />
    </WorkspaceRepo>
  );
}

function Settings() {
  const { repo, isAdmin } = useMemberRepo();
  const [tab, set] = useState('基本资料');
  const sections = [
    '基本资料',
    '访问凭证',
    ...(isAdmin ? ['成员授权', '分支保护', '归档与删除'] : []),
  ];
  const current = sections.includes(tab) ? tab : sections[0];
  return (
    <>
      <h1 className="text-lg font-semibold">仓库设置</h1>
      <div className="repo-bar">
        {sections.map((s) => (
          <Button
            key={s}
            variant={s === current ? 'secondary' : 'ghost'}
            aria-pressed={s === current}
            onClick={() => set(s)}
          >
            {s}
          </Button>
        ))}
      </div>
      {current === '基本资料' && <Basics key={repo.updatedAt} />}
      {current === '访问凭证' && <Credentials />}
      {isAdmin && current === '成员授权' && <Grants />}
      {isAdmin && current === '分支保护' && <Protection />}
      {isAdmin && current === '归档与删除' && <Danger />}
      {/* LFS storage and garbage collection will share the repository administration boundary. */}
    </>
  );
}

// Deleted repositories are visible only through the administrator's trash listing.
function Recovery({ id }: { id: string }) {
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const list = useRepositories(workspace.id, true);
  const repo = list.data?.find((r) => r.id === id && r.deletedAt);
  const path = { workspaceId: workspace.id, repositoryId: id, mode: 'workspace' as const };
  const restore = useRepoAction(path, () => restoreGitRepository({ client, path }));
  return (
    <section className="repo-page repo-stack">
      {!list.data ? (
        <Pending error={list.error} />
      ) : repo ? (
        <>
          <h2>{repo.name} 已删除</h2>
          <p>恢复后需重新签发访问凭证。</p>
          <Button
            className="self-start"
            disabled={restore.isPending}
            onClick={() => restore.mutate()}
          >
            恢复仓库
          </Button>
          <Failure error={restore.error} />
        </>
      ) : (
        <p>仓库不存在或无法访问</p>
      )}
    </section>
  );
}
