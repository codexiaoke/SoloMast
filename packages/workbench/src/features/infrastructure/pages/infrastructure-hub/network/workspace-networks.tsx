import { isApiClientError, listVirtualNetworks, type NetworkMember } from '@solomast/api-client';
import { useQuery } from '@tanstack/react-query';
import { useState } from 'react';
import { useApiClient } from '../../../../../core/api-context';
import { useWorkspace } from '../../../../../core/workspace-context';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { useRefreshModeStore } from '../../../../../shared/hooks/use-refresh-mode';
import { useToastStore } from '../../../../../shared/hooks/use-toast';
import { muted } from '../apps/store';
import { warn } from '../hosting/fields';
import { type Edit, NetworkDialog } from './network-dialog';
import { RelayList } from './relay-list';

const states: Record<NetworkMember['state'], string> = {
  pending: '等待领取',
  issuing: '签发中',
  issued: '等待安装回执',
  installed: '已安装',
  revoking: '撤销待确认',
  revoked: '已撤销',
  expired: '已过期',
};
function problem(error: unknown) {
  if (isApiClientError(error)) {
    if (error.code === 'DEVICE_OWNER_REQUIRED')
      return '仅工作空间所有者兼面板超级管理员可管理网络。';
    if (error.code === 'SECURE_DEVICE_CHANNEL_REQUIRED') return '请使用 HTTPS 或本机地址管理网络。';
  }
  return '无法读取当前空间的虚拟网络，请检查面板连接。';
}

export function WorkspaceNetworks({
  requestCode,
  approved,
}: {
  requestCode?: string;
  approved: (ticket: string) => void;
}) {
  const client = useApiClient();
  const { workspace } = useWorkspace();
  const toast = useToastStore((s) => s.show);
  const manual = useRefreshModeStore((s) => s.mode === 'manual');
  const [selected, select] = useState('');
  const [edit, setEdit] = useState<Edit>();
  const query = useQuery({
    queryKey: [workspace.id, 'mesh', 'networks'],
    queryFn: ({ signal }) =>
      listVirtualNetworks({ client, signal, path: { workspaceId: workspace.id } }),
    gcTime: 0,
    retry: false,
    refetchInterval: manual
      ? false
      : (q) =>
          q.state.data?.networks.some((n) => n.relays?.some((r) => r.state === 'pending'))
            ? 2000
            : 15000,
    refetchOnWindowFocus: !manual,
  });
  const data = query.isError ? undefined : query.data;
  const network = data?.networks.find((n) => n.id === selected) ?? data?.networks[0];
  const members = data?.members.filter((m) => m.networkId === network?.id) ?? [];
  const active =
    network?.relays?.some((r) => r.enabled || r.state !== 'stopped') ||
    members.some((m) => m.state !== 'expired' && m.state !== 'revoked');
  return (
    <SurfaceCard className="space-y-4">
      <SectionHeader
        title="工作空间网络"
        subtitle="每个网络独立分配地址和授权。设备安装回执只表示配置已保存。"
        action={
          <>
            <Button
              size="sm"
              variant="ghost"
              disabled={query.isFetching}
              onClick={() => void query.refetch()}
            >
              刷新
            </Button>
            {data && (
              <Button size="sm" onClick={() => setEdit({ action: 'create' })}>
                创建网络
              </Button>
            )}
          </>
        }
      />
      {query.isPending && <p className={muted}>正在读取工作空间网络…</p>}
      {query.isError && (
        <p role="alert" className={warn}>
          {problem(query.error)}
        </p>
      )}
      {data && !network && (
        <p className={muted}>还没有虚拟网络。创建后可为每台设备分配独立的访问期限。</p>
      )}
      {data && network && (
        <>
          <div className="flex flex-wrap gap-2">
            {data.networks.map((n) => (
              <Button
                key={n.id}
                aria-pressed={n.id === network.id}
                size="sm"
                className="max-w-full"
                variant={n.id === network.id ? 'primary' : 'secondary'}
                onClick={() => select(n.id)}
              >
                <span className="truncate">{n.name}</span>
              </Button>
            ))}
          </div>
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="space-y-1 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <code>{network.cidr}</code>
                <Badge tone={network.configured ? 'accent' : 'warn'}>
                  {network.configured ? '已配置签发端' : '等待配置签发端'}
                </Badge>
              </div>
              <p className={muted}>
                {network.configured
                  ? `授权目标 ${network.destination} · TCP`
                  : '请为当前工作空间和这个网段配置专属 EasyTier 实例，配置生效后可邀请设备。'}
              </p>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              {network.configured && (
                <Button
                  size="sm"
                  variant="secondary"
                  onClick={() => setEdit({ action: 'invite', network })}
                >
                  邀请设备
                </Button>
              )}
              {!active && (
                <Button
                  size="sm"
                  variant="ghost"
                  onClick={() => setEdit({ action: 'remove', network })}
                >
                  移除网络
                </Button>
              )}
            </div>
          </div>
          <RelayList key={network.id} network={network} networks={data.networks} edit={setEdit} />
          <h3 className="border-t border-[var(--sm-hairline)] pt-3 text-xs font-medium">
            设备授权
          </h3>
          {!members.length && <p className={muted}>此网络还没有设备。</p>}
          {members.map((m) => {
            const ticket = `${workspace.id}.${m.id}`;
            const ended = m.state === 'revoked' || m.state === 'expired';
            const canCopy =
              !ended &&
              m.state !== 'revoking' &&
              m.state !== 'installed' &&
              Date.parse(m.inviteUntil) > Date.now();
            return (
              <div
                key={m.id}
                className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3 text-xs"
              >
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <strong className="break-all">{m.deviceName}</strong>
                    {m.allowTun && <span>已授权虚拟网卡</span>}
                    <Badge tone={m.state === 'revoking' ? 'warn' : 'neutral'}>
                      {states[m.state]}
                    </Badge>
                  </div>
                  <p className={muted}>
                    {m.address} · {canCopy ? '邀请截至' : '授权截至'}{' '}
                    {new Date(canCopy ? m.inviteUntil : m.validUntil).toLocaleString()}
                  </p>
                  {canCopy && <code className="sm-mono block break-all">{ticket}</code>}
                </div>
                <div className="flex flex-wrap gap-1">
                  {canCopy && (
                    <Button
                      size="sm"
                      variant="secondary"
                      onClick={() =>
                        !navigator.clipboard
                          ? toast('请手动复制邀请编号。')
                          : void navigator.clipboard.writeText(ticket).then(
                              () => toast('已复制邀请编号。'),
                              () => toast('请手动复制邀请编号。'),
                            )
                      }
                    >
                      复制邀请编号
                    </Button>
                  )}
                  {!ended && (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setEdit({ action: 'revoke', member: m })}
                    >
                      {m.state === 'revoking' ? '重试撤销' : '撤销授权'}
                    </Button>
                  )}
                </div>
              </div>
            );
          })}
        </>
      )}
      {data && edit && (
        <NetworkDialog
          edit={edit}
          close={() => setEdit(undefined)}
          available={data.availableCidrs}
          requestCode={requestCode}
          select={select}
          approved={approved}
        />
      )}
    </SurfaceCard>
  );
}
