import type { DesktopBridge, TunnelStatus } from '@solomast/desktop-bridge';
import { useMutation } from '@tanstack/react-query';
import { Button } from '../../../../shared/components/ui/button';

const messages = {
  ready: '本机检查通过。还没有创建网卡，也没有测试对端。',
  disabled: '请先启用开发机通道或边缘设备模式。',
  invalidGrant: '当前面板找不到有效的网络授权，请重新加入网络。',
  expired: '网络授权已过期，请重新申请。',
  notApproved: '请为这台设备申请虚拟网卡权限，并确认网络使用私有 /24 网段。',
  noStun: '这份授权没有指定 STUN 服务。请取消 UDP 直连或重新申请授权。',
  busy: '此连接或网段正在使用，请先检查已连接的网络。',
  routeConflict: '网卡或路由与此网段冲突。请核对 VPN 路由，或选择不重叠的网段。',
  routesUnavailable: '无法读取本机网卡或路由表，请检查系统权限。',
  coreMissing: '找不到可执行的 EasyTier 核心，请检查安装目录。',
  tunMissing: '请检查 Linux 的 /dev/net/tun 或 Windows 的 Wintun 组件。',
  permissionDenied: '设备后台需要读写 /dev/net/tun 和管理网络的权限（NET_ADMIN）。',
  helperOffline: '无法连接本机网卡服务，请检查是否已安装并启动。',
  helperRejected: '网卡服务未确认检查请求，请核对服务版本、授权账户和设备程序。',
  localApprovalMissing: '本机授权缺失或不匹配，请让本机管理员核对当前授权副本和有效期。',
  unsupported: '当前系统不支持虚拟网卡。',
} satisfies Record<TunnelStatus, string>;

/** A check is an explicit snapshot. Never create a connection from the result. */
export function TunnelCheck({
  check,
  instanceId,
  p2p,
  busy,
}: {
  check: DesktopBridge['daemon']['checkTunnel'];
  instanceId: string;
  p2p: boolean;
  busy: boolean;
}) {
  const result = useMutation({
    mutationFn: () => check({ instanceId, p2p }),
    retry: false,
    gcTime: 0,
  });
  return (
    <div className="flex max-w-lg flex-wrap items-center gap-2 pt-1">
      <Button
        variant="secondary"
        size="sm"
        disabled={busy || result.isPending}
        onClick={() => result.mutate()}
      >
        {result.isPending ? '检查中…' : '检查网卡环境'}
      </Button>
      <span
        role="status"
        className={
          result.isError || (result.data && result.data !== 'ready')
            ? 'text-[var(--sm-tint-amber-fg)]'
            : 'text-[var(--sm-text-muted)]'
        }
      >
        {result.isError
          ? '检查失败，请确认本机设备后台在线且已更新。'
          : result.data
            ? messages[result.data]
            : '只检查本机，不会连接网络。'}
      </span>
    </div>
  );
}
