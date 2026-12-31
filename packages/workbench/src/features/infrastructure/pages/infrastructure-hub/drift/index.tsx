import { changeDrift, type DriftChange, listDrift } from '@solomast/api-client';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from '@tanstack/react-router';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { PageShell } from '../../../../../shared/components/layout/page-shell';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { useRefreshModeStore } from '../../../../../shared/hooks/use-refresh-mode';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { warn } from '../hosting/fields';
import { Devices } from './devices';
import { Inventory } from './inventory';
import { problem, type Row } from './model';
import { Review } from './review';

export function DriftPage({ resource }: { resource?: string }) {
  const navigate = useNavigate();
  const { workspace } = useWorkspace();
  const client = useApiClient();
  const cache = useQueryClient();
  const toast = useToastStore((s) => s.show);
  const manual = useRefreshModeStore((s) => s.mode === 'manual');
  const [focus, select] = useState<Row>();
  const queryKey = [workspace.id, 'drift'];
  const path = { workspaceId: workspace.id };
  function close() {
    select(undefined);
    if (resource) void navigate({ to: '/infrastructure', search: { tab: 'drift' }, replace: true });
  }
  const query = useQuery({
    queryKey,
    queryFn: ({ signal }) => listDrift({ client, path, signal }),
    retry: false,
    gcTime: 0,
    refetchInterval: manual || focus || resource ? false : 30000,
    refetchOnWindowFocus: !manual && !focus && !resource,
    refetchOnReconnect: !manual && !focus && !resource,
  });
  const mutation = useMutation({
    mutationFn: (body: DriftChange) => changeDrift({ client, path, body }),
    onMutate: () => cache.cancelQueries({ queryKey }),
    onSuccess: (data, body) => {
      cache.setQueryData(queryKey, data);
      close();
      // An enrollment or observation also changes the device's topology neighbors.
      void cache.invalidateQueries({ queryKey: [workspace.id, 'topology'] });
      toast(
        {
          enable: '已开启自动发现',
          disable: '已暂停自动发现与维护',
          scan: '设备检查完成',
          restore: '已恢复并验证重启策略',
          adopt: '已更新这台设备的配置基准',
          defer: '已暂缓这次变化',
          enroll: '已纳入配置管理',
          policy: '已保存管理策略',
          ignore: '已忽略本次发现',
        }[body.action],
      );
    },
    onError: () => {
      close();
      void cache.invalidateQueries({ queryKey });
    },
  });
  const hosts = query.isError ? undefined : query.data?.hosts;
  const busy = mutation.isPending;
  const target = resource ? hosts?.find((h) => h.items.some((i) => i.id === resource)) : undefined;
  const item = target?.items.find((i) => i.id === resource);
  const selected = focus ?? (target && item ? { host: target, item } : undefined);
  return (
    <PageShell
      title="配置漂移"
      maxWidthClass="max-w-[1420px]"
      actions={
        <Button
          variant="secondary"
          disabled={busy || query.isFetching}
          onClick={() => {
            mutation.reset();
            void query.refetch();
          }}
        >
          刷新列表
        </Button>
      }
    >
      {query.isPending && <p className={muted}>正在读取核对记录…</p>}
      {(query.error || mutation.error) && (
        <p role="alert" className={warn}>
          {problem(query.error ?? mutation.error)}
        </p>
      )}
      {hosts?.length === 0 && (
        <EmptyState
          title="还没有接入设备"
          description="连接设备并允许应用管理后，可在这里检查容器和配置文件。"
        />
      )}
      {hosts && hosts.length > 0 && (
        <>
          <Devices
            hosts={hosts}
            pending={busy ? mutation.variables : undefined}
            submit={mutation.mutate}
          />
          <Inventory hosts={hosts} review={select} busy={busy} />
          {resource && !selected && (
            <p className={warn}>
              记录不存在或设备已移除。
              <Button variant="ghost" onClick={close}>
                返回列表
              </Button>
            </p>
          )}
          {selected && (
            <Review
              key={selected.item.id + selected.item.revision}
              row={selected}
              busy={busy}
              close={close}
              submit={mutation.mutate}
            />
          )}
        </>
      )}
    </PageShell>
  );
}
