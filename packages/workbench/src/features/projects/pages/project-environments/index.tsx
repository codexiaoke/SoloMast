import { Link, useNavigate } from '@tanstack/react-router';
import { useProjectSpaceConfig } from '../../../../core/project-space-store';
import { PageShell } from '../../../../shared/components/layout/page-shell';
import { Button } from '../../../../shared/components/ui/button';
import { ListRowsSkeleton } from '../../../../shared/components/ui/skeleton';
import { EmptyState, SegmentedControl } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { useEnvironments } from '../../api/use-environments';
import { LegacyAddresses } from '../../components/environment-links';
import { DeploymentHistory } from './deployment-history';
import { ServiceDirectory } from './service-directory';

interface Props {
  projectId: string;
  search: { history?: string; offset?: number };
}

export function ProjectEnvironmentsPage({ projectId, search }: Props) {
  const { history } = search;
  const offset = history ? (search.offset ?? 0) : 0;
  const { data, isError, refetch } = useEnvironments(projectId, history, offset);
  const { environments } = useProjectSpaceConfig(projectId);
  const navigate = useNavigate();
  const toast = useToastStore((s) => s.show);
  const open = (filter?: string, start?: number) => {
    void navigate({
      to: '/projects/$projectId/envs',
      params: { projectId },
      search: { history: filter, offset: start || undefined },
    });
  };

  async function copyRequest() {
    try {
      await navigator.clipboard.writeText(
        `请用 SoloMast 的 solomast_read_environments 读取项目 ${projectId} 的环境，再用 solomast_save_environment 逐项登记已有服务、设备、地址和实际运行版本。只记录能确认的信息，不部署、不重启、不上传密钥或带令牌的地址。`,
      );
      toast('已复制，粘贴给有项目写入权限的 Agent 即可');
    } catch {
      toast('无法访问剪贴板，请允许浏览器复制文本');
    }
  }

  return (
    <PageShell
      title="环境与发布"
      actions={
        <>
          <Link
            to="/settings"
            search={{ tab: 'configs', projectId }}
            className="text-xs text-[var(--sm-text-muted)] hover:text-[var(--sm-text)]"
          >
            项目配置
          </Link>
          {history || data?.services.length ? (
            <SegmentedControl
              ariaLabel="环境与发布视图"
              value={history ? 'history' : 'services'}
              options={[
                { id: 'services', label: '环境概览' },
                { id: 'history', label: '发布记录' },
              ]}
              onChange={(tab) => open(tab === 'services' ? undefined : 'all')}
            />
          ) : null}
        </>
      }
    >
      {isError ? (
        <EmptyState
          title="无法读取环境与发布记录"
          description="请检查项目权限和网络连接。"
          action={<Button onClick={() => void refetch()}>重试</Button>}
        />
      ) : !data ? (
        <ListRowsSkeleton rows={5} />
      ) : history ? (
        <DeploymentHistory
          projectId={projectId}
          data={data}
          history={history}
          offset={offset}
          onChange={open}
        />
      ) : data.services.length ? (
        <ServiceDirectory projectId={projectId} services={data.services} />
      ) : (
        <EmptyState
          title="还没有登记服务"
          description="把登记指令发给本机 Agent，它会根据现有配置记录环境、服务地址和运行版本。"
          action={
            <Button variant="secondary" onClick={() => void copyRequest()}>
              复制登记指令
            </Button>
          }
        />
      )}
      {!history && <LegacyAddresses legacy={environments} />}
    </PageShell>
  );
}
