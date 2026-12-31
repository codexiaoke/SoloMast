import { isApiClientError, listTopology } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useRefreshModeStore } from '../../../../../shared/hooks/use-refresh-mode';
import { cn } from '../../../../../shared/lib/cn';
import { warn } from '../hosting/fields';
import { type Annotation, AnnotationDialog } from './annotations';
import { Catalog } from './catalog';
import { Inspector } from './inspector';

function problem(error: unknown) {
  if (isApiClientError(error)) {
    if (error.code === 'SECURE_DEVICE_CHANNEL_REQUIRED')
      return '请通过 HTTPS 或本机地址查看资源拓扑。';
    if (error.code === 'DEVICE_OWNER_REQUIRED')
      return '仅拥有当前工作空间的面板超级管理员可以查看资源拓扑。';
  }
  return '无法读取资源拓扑，请检查连接后刷新。';
}

export function TopologyPage({ focus }: { focus?: string }) {
  const navigate = useNavigate();
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const manual = useRefreshModeStore((s) => s.mode === 'manual');
  const [edit, annotate] = useState<Annotation>();
  const query = useQuery({
    queryKey: [workspace.id, 'topology', focus ?? ''],
    queryFn: ({ signal }) =>
      listTopology({ client, signal, path: { workspaceId: workspace.id }, query: { focus } }),
    retry: false,
    gcTime: 0,
    refetchInterval: manual ? false : 30000,
    refetchOnWindowFocus: !manual,
    refetchOnReconnect: !manual,
  });
  const data = query.isError ? undefined : query.data;
  const selected = focus ? data?.nodes.find((n) => n.id === focus) : undefined;
  function select(id?: string) {
    void navigate({ to: '/infrastructure', search: { tab: 'topology', resource: id } });
  }
  return (
    <PageShell
      title="资源拓扑"
      maxWidthClass="max-w-[1520px]"
      actions={
        <>
          <Button
            variant="secondary"
            disabled={query.isFetching}
            onClick={() => void query.refetch()}
          >
            刷新
          </Button>
          {data && (
            <>
              <Button variant="secondary" onClick={() => annotate({ action: 'register' })}>
                登记外部资源
              </Button>
              {!selected && data.nodes.length > 1 && (
                <Button onClick={() => annotate({ action: 'link' })}>添加关联</Button>
              )}
            </>
          )}
        </>
      }
    >
      {query.isPending && <p className="text-sm">正在读取资源关系…</p>}
      {query.isError && (
        <p className="text-sm" role="alert">
          {problem(query.error)}
        </p>
      )}
      {data && (
        <>
          {data.incomplete && (
            <p role="status" className={warn}>
              部分关系待核实或超出显示范围。停用、迁移前请核对其他依赖。
            </p>
          )}
          {focus && !selected && (
            <p role="status" className={warn}>
              该资源已移除或当前不可见。
              <Button variant="ghost" onClick={() => select()}>
                返回全局
              </Button>
            </p>
          )}
          {!data.nodes.length ? (
            <EmptyState
              title="暂无资源"
              description="接入设备、创建项目或发布网站后，资源会自动出现在这里。也可以先登记外部资源。"
            />
          ) : (
            <div
              className={cn(
                'grid min-w-0 items-start gap-4',
                selected && 'xl:grid-cols-[minmax(0,1fr)_360px]',
              )}
            >
              <Catalog key={`catalog-${focus}`} data={data} selected={selected} select={select} />
              {selected && (
                <Inspector
                  key={`inspector-${selected.id}`}
                  node={selected}
                  data={data}
                  select={select}
                  annotate={annotate}
                />
              )}
            </div>
          )}
          {edit && (
            <AnnotationDialog
              edit={edit}
              nodes={data.nodes}
              close={() => annotate(undefined)}
              select={select}
            />
          )}
        </>
      )}
    </PageShell>
  );
}
