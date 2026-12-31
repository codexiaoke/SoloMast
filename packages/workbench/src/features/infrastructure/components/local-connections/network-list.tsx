import type { DesktopBridge, LocalNetwork } from '@solomast/desktop-bridge';
import { useState } from 'react';
import { Badge } from '../../../../shared/components/ui/badge';
import { Button } from '../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../shared/components/ui/surface-card';

import { TunnelCheck } from './tunnel-check';

const labels = {
  disconnected: '未连接',
  expired: '授权已过期',
  starting: '启动中',
  tun: '网卡已就绪',
  listening: '本机已监听',
};

/** A listening port does not establish whether a peer or destination is online. */
export function NetworkList({
  profiles,
  failed,
  busy,
  checkTunnel,
  connect,
  stop,
}: {
  profiles?: LocalNetwork[];
  failed: boolean;
  busy: boolean;
  checkTunnel: DesktopBridge['daemon']['checkTunnel'];
  connect: (id: string, observe: boolean, tun: boolean, p2p: boolean) => void;
  stop: (id: string) => void;
}) {
  const [p2p, setP2P] = useState('');
  const [tun, setTun] = useState('');
  const [observe, setObserve] = useState('');
  return (
    <SurfaceCard className="space-y-3 text-xs">
      <SectionHeader
        title="虚拟组网"
        badge={<Badge>EasyTier</Badge>}
        subtitle="可同时连接多张网。默认转发指定的 TCP 服务，获准的设备也可选择虚拟网卡。"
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
          const useTun = n.allowTun === true && tun === n.id;
          const active = n.state === 'tun' || n.state === 'listening' || n.state === 'starting';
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
                  {n.state === 'tun'
                    ? `网卡 ${n.localTarget}`
                    : useTun
                      ? '本次连接不转发单个端口'
                      : `本机 ${n.localTarget} → 目标 ${n.destination}`}
                </div>
                <p className="text-[var(--sm-text-muted)]">
                  虚拟地址 {n.virtualAddress} · 授权到期 {new Date(n.expiresAt).toLocaleString()}
                </p>
                {active && n.path && <RouteStatus path={n.path} />}
                {!active && n.state !== 'expired' && n.allowTun && (
                  <label className="flex items-start gap-1.5 pt-1">
                    <input
                      type="checkbox"
                      checked={useTun}
                      disabled={busy}
                      aria-label={`使用 ${n.label} 的虚拟网卡`}
                      onChange={(e) => {
                        setTun(e.target.checked ? n.id : '');
                        setObserve('');
                      }}
                    />
                    使用虚拟网卡，允许同网设备访问本机开放的服务
                  </label>
                )}
                {!active && n.state !== 'expired' && n.stun && (
                  <label className="flex items-start gap-1.5 pt-1">
                    <input
                      type="checkbox"
                      checked={p2p === n.id}
                      disabled={busy}
                      aria-label={`为 ${n.label} 启用 UDP 打洞`}
                      onChange={(e) => setP2P(e.target.checked ? n.id : '')}
                    />
                    <span className="break-all">
                      本次尝试 UDP 直连。以下 STUN 服务会看到本机出口地址和端口
                      <br />
                      {n.stun}
                    </span>
                  </label>
                )}
                {!active && useTun && n.state !== 'expired' && (
                  <TunnelCheck
                    key={`${n.expiresAt}-${n.virtualAddress}-${n.stun}-${p2p === n.id}`}
                    check={checkTunnel}
                    busy={busy}
                    instanceId={n.id}
                    p2p={!!n.stun && p2p === n.id}
                  />
                )}
                {!active && !useTun && n.state !== 'expired' && (
                  <label className="flex items-center gap-1.5 pt-1 text-[var(--sm-text-muted)]">
                    <input
                      type="checkbox"
                      checked={observe === n.id}
                      disabled={busy}
                      aria-label={`查看 ${n.label} 的连接路径`}
                      onChange={(e) => setObserve(e.target.checked ? n.id : '')}
                    />
                    查看本次连接路径
                  </label>
                )}
                {!active && observe === n.id && (
                  <p className="max-w-lg text-[var(--sm-tint-amber-fg)]">
                    仅在受信单用户电脑上使用。本次连接会允许同机进程访问 EasyTier 管理接口，需要
                    easytier-cli。
                  </p>
                )}
              </div>
              <Button
                variant="secondary"
                size="sm"
                disabled={busy || n.state === 'expired'}
                aria-label={`${active ? '断开' : '连接'} ${n.label}`}
                onClick={() => {
                  if (active) stop(n.id);
                  else {
                    connect(n.id, observe === n.id, useTun, !!n.stun && p2p === n.id);
                    setP2P('');
                    setTun('');
                    if (observe === n.id) setObserve('');
                  }
                }}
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

function RouteStatus({ path }: { path: NonNullable<LocalNetwork['path']> }) {
  const label = {
    direct: 'P2P 直连',
    relay: '经中继',
    unreachable: '目标暂无路由，正在重试',
    unknown: '暂时无法读取路径',
  }[path.state];
  return (
    <div className="flex flex-wrap items-center gap-x-3 gap-y-1 pt-1">
      <Badge
        tone={path.state === 'direct' ? 'accent' : path.state === 'relay' ? 'neutral' : 'warn'}
      >
        {label}
        {path.relay && ` · ${path.relay}`}
      </Badge>
      {path.hops && <span>{path.hops} 跳</span>}
      {path.nextHopMs && <span>下一跳 {path.nextHopMs} ms</span>}
      <span className="text-[var(--sm-text-muted)]">
        路径变化 {new Date(path.changedAt).toLocaleString()} · 采样{' '}
        {new Date(path.sampledAt).toLocaleTimeString()}
      </span>
    </div>
  );
}
