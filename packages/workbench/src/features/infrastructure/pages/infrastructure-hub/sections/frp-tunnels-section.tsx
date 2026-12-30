import type { FrpTunnelRecord } from '../../../../../core/platform-store';
import { GlobeIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const ACCESS_POLICIES: ReadonlyArray<{
  id: FrpTunnelRecord['accessPolicy'];
  label: string;
  description: string;
}> = [
  { id: 'public', label: '公开访问', description: '公网访客通过固定 HTTPS 域名直接访问' },
  { id: 'token', label: '访问令牌', description: '需携带限时访问令牌，默认禁止搜索引擎收录' },
  { id: 'member', label: '仅空间成员', description: '需先通过 SoloMast 控制台会话验证' },
  { id: 'owner', label: '仅限本人', description: '严格限空间所有者本人访问' },
];

export interface FrpTunnelsSectionProps {
  tunnels: readonly FrpTunnelRecord[];
  onUpdateTunnel: (
    tunnelId: string,
    tunnelName: string,
    patch: {
      accessPolicy?: FrpTunnelRecord['accessPolicy'];
      paused?: boolean;
      offlinePageEnabled?: boolean;
    },
  ) => void;
}

/** Long-term and temporary frp relay management with 4-tier policies, offline pages, and pause switch. */
export function FrpTunnelsSection({ tunnels, onUpdateTunnel }: FrpTunnelsSectionProps) {
  return (
    <div className="space-y-3.5">
      {tunnels.map((tunnel) => {
        const statusTone =
          tunnel.paused || tunnel.status === 'paused'
            ? 'error'
            : tunnel.status === 'reconnecting'
              ? 'warn'
              : 'ok';
        const statusLabel = tunnel.paused
          ? '已一键暂停'
          : tunnel.status === 'reconnecting'
            ? `24h 重连 ${tunnel.reconnects24h} 次`
            : '隧道在线';

        return (
          <SurfaceCard key={tunnel.id} className="space-y-3.5">
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <GlobeIcon size={14} className="text-[var(--sm-tint-cyan-fg)]" />
                  <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">{tunnel.name}</h3>
                  <Badge tone={tunnel.mode === 'long_term' ? 'accent' : 'neutral'}>
                    {tunnel.mode === 'long_term' ? '长期固定中转' : '临时预览'}
                  </Badge>
                  <Badge tone={statusTone}>{statusLabel}</Badge>
                </div>
                <p className="sm-mono break-all text-[12px] text-[var(--sm-text-muted)]">
                  https://{tunnel.publicDomain} ← {tunnel.sourceDevice} 经 {tunnel.relayHost}
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-3">
                <label className="inline-flex min-h-[26px] cursor-pointer items-center gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span>离线提示页</span>
                  <input
                    type="checkbox"
                    checked={tunnel.offlinePageEnabled}
                    onChange={(event) =>
                      onUpdateTunnel(tunnel.id, tunnel.name, {
                        offlinePageEnabled: event.target.checked,
                      })
                    }
                    className="sm-switch"
                  />
                </label>

                <label className="inline-flex min-h-[26px] cursor-pointer items-center gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                  <span>一键暂停</span>
                  <input
                    type="checkbox"
                    checked={tunnel.paused}
                    onChange={(event) =>
                      onUpdateTunnel(tunnel.id, tunnel.name, { paused: event.target.checked })
                    }
                    className="sm-switch"
                  />
                </label>
              </div>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
              <div className="flex flex-wrap items-center gap-1.5">
                <PropPill>{tunnel.projectName}</PropPill>
                <PropPill>{tunnel.rateLimit}</PropPill>
                <PropPill mono>{tunnel.id}</PropPill>
              </div>

              <PopoverSelect
                ariaLabel={`设置 ${tunnel.name} 访问权限`}
                prefixLabel="访问权限"
                compact
                align="right"
                value={tunnel.accessPolicy}
                options={ACCESS_POLICIES}
                onChange={(policy) =>
                  onUpdateTunnel(tunnel.id, tunnel.name, { accessPolicy: policy })
                }
              />
            </div>
          </SurfaceCard>
        );
      })}
    </div>
  );
}
