import { useNavigate } from '@tanstack/react-router';

import { PageShell } from '../../../../shared/components/layout/page-shell';
import { NotConnectedState } from '../../../../shared/components/ui/not-connected-state';

/** Placeholder for the Git repositories and Pull Requests view until backend support is built. */
export function ReposCenterPage() {
  const navigate = useNavigate();

  return (
    <PageShell title="代码仓库">
      <NotConnectedState
        title="代码仓库暂未接入"
        description="多仓库同步状态、PR 评审与镜像备份尚未接入后端。"
        actionLabel="查看项目列表"
        onAction={() => void navigate({ to: '/projects' })}
      />
    </PageShell>
  );
}
