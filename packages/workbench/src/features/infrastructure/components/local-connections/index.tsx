import type { DaemonStatus, DesktopBridge, LocalNetwork } from '@solomast/desktop-bridge';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import type { ReactNode } from 'react';
import { useWorkspace } from '../../../../core/workspace-context';
import { SurfaceCard } from '../../../../shared/components/ui/surface-card';
import { useToastStore } from '../../../../shared/hooks/use-toast';
import { NetworkList } from './network-list';
import { PreviewPanel } from './preview-panel';

type Action =
  | { kind: 'preview'; port: number; publish: boolean; ttlMinutes: number }
  | { kind: 'connect'; id: string; observe: boolean; tun: boolean; p2p: boolean }
  | { kind: 'stop'; id: string };

const failure = {
  connect: '未能启动连接。请检查本机端口和网络授权。查看路径还需安装 easytier-cli。',
  stop: '没有收到停止确认，请刷新状态后核对。',
  preview: '登记失败，请检查本机后台。',
};

/** Local controls are available only inside the trusted desktop shell. */
export function LocalConnections({
  desktop,
  status,
  busy = false,
  enrollment,
}: {
  desktop: DesktopBridge;
  status: DaemonStatus | null | undefined;
  busy?: boolean;
  enrollment?: (profiles: LocalNetwork[]) => ReactNode;
}) {
  const { workspace } = useWorkspace();
  const client = useQueryClient();
  const show = useToastStore((s) => s.show);
  const enabled = !!status?.connected && status.hostRole !== 'client_only';
  const networks = useQuery({
    queryKey: [workspace.id, 'daemon', 'networks'],
    queryFn: () => desktop.daemon.listNetworks(),
    enabled,
    retry: false,
    gcTime: 0,
    refetchInterval: 5000,
  });
  const action = useMutation({
    mutationFn: async (input: Action) => {
      if (input.kind === 'connect') {
        const connection = await desktop.daemon.connectNetwork({
          instanceId: input.id,
          ...(input.p2p && { p2p: true }),
          ...(input.tun && { tun: true }),
          ...(input.observe && { observe: true }),
        });
        if (input.tun) return `虚拟网卡已启用，本机地址为 ${connection.virtualAddress}。`;
        return `本机端口已监听，请通过 ${connection.localTarget} 验证目标服务。`;
      }
      if (input.kind === 'stop') {
        const result = await desktop.daemon.stopLocalShare({ shareId: input.id });
        if (!result.stopped) throw new Error('Stop was not confirmed');
        return '本机已停止这条连接。';
      }
      const { port, ttlMinutes, publish } = input;
      await desktop.daemon.createLocalPreview({ port, ttlMinutes, publish });
      return publish ? 'HTTPS 入口已通过本机验证。' : '已登记本机端口。';
    },
    onSuccess: (message) => show(message),
    onError: (_, input) =>
      show(
        input.kind === 'preview' && input.publish
          ? '未能确认发布。请检查端口授权和有效期、本机服务、frpc 与 HTTPS 网关。'
          : input.kind === 'connect' && input.tun
            ? '无法启用虚拟网卡。请勾选虚拟网卡并点击「检查网卡环境」。'
            : failure[input.kind],
      ),
    onSettled: () => client.invalidateQueries({ queryKey: [workspace.id, 'daemon'] }),
    retry: false,
  });
  const blocked = busy || action.isPending;
  const stop = (id: string) => action.mutate({ kind: 'stop', id });
  return (
    <>
      {!enabled && (
        <SurfaceCard className="text-xs text-[var(--sm-text-muted)]">
          在客户端设置中启用开发机通道或边缘设备，后台在线后才能发布预览或连接虚拟网络。
        </SurfaceCard>
      )}
      {enabled && enrollment?.(networks.data ?? [])}
      <PreviewPanel
        shares={status?.shares.filter((s) => s.kind !== 'mesh') ?? []}
        busy={blocked}
        canPublish={enabled}
        creating={action.isPending && action.variables.kind === 'preview'}
        create={(input) => action.mutate({ kind: 'preview', ...input })}
        stop={stop}
      />
      {enabled && (
        <NetworkList
          busy={blocked}
          key={workspace.id}
          checkTunnel={(input) => desktop.daemon.checkTunnel(input)}
          profiles={networks.data}
          failed={networks.isError}
          connect={(id, observe, tun, p2p) =>
            action.mutate({ kind: 'connect', id, observe, tun, p2p })
          }
          stop={stop}
        />
      )}
    </>
  );
}
