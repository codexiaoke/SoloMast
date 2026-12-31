import type { LocalNetwork } from '@solomast/desktop-bridge';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';

const labels = {
  disconnected: '未连接',
  expired: '授权已过期',
  starting: '启动中',
  listening: '本机已监听',
};

/** A listening port does not establish whether a peer or destination is online. */
export function NetworkList({
  profiles,
  failed,
  busy,
  connect,
  stop,
}: {
  profiles?: LocalNetwork[];
  failed: boolean;
  busy: boolean;
  connect: (id: string) => void;
  stop: (id: string) => void;
}) {
  return (
    <SurfaceCard className="space-y-3 text-xs">
      <SectionHeader
        title="虚拟组网"
        badge={<Badge>EasyTier</Badge>}
        subtitle="可同时连接多张网，每张网只转发一项 TCP 服务。连接后请用实际应用访问本机地址，核对远端服务。"
      />
      {failed ? (
        <p role="alert">读取网络失败，请检查设备后台版本和本机授权目录。</p>
      ) : !profiles ? (
        <p>正在读取本机授权…</p>
      ) : profiles.length === 0 ? (
        <p className="text-[var(--sm-text-muted)]">
          当前面板在本机没有可用的网络配置。请先为这台设备配置网络授权。
        </p>
      ) : (
        profiles.map((n) => {
          const active = n.state === 'listening' || n.state === 'starting';
          return (
            <div
              key={n.id}
              className="flex flex-wrap items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-3"
            >
              <div className="min-w-0 space-y-1.5">
                <div className="flex flex-wrap items-center gap-2">
                  <strong className="break-all font-medium">{n.label}</strong>
                  <Badge tone={n.state === 'expired' ? 'warn' : active ? 'accent' : 'neutral'}>
                    {labels[n.state]}
                  </Badge>
                </div>
                <div className="sm-mono break-all">
                  本机 {n.localTarget} → 目标 {n.destination}
                </div>
                <p className="text-[var(--sm-text-muted)]">
                  虚拟地址 {n.virtualAddress} · 授权到期 {new Date(n.expiresAt).toLocaleString()}
                </p>
              </div>
              <Button
                variant="secondary"
                size="sm"
                disabled={busy || n.state === 'expired'}
                aria-label={`${active ? '断开' : '连接'} ${n.label}`}
                onClick={() => (active ? stop(n.id) : connect(n.id))}
              >
                {active ? '断开' : '连接'}
              </Button>
            </div>
          );
        })
      )}
    </SurfaceCard>
  );
}
