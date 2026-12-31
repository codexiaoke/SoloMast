import type { DomainCertRecord } from '../../../../../core/platform-store';
import { GlobeIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface DomainsPanelProps {
  domains: readonly DomainCertRecord[];
}

/** Crisp domain assets and auto-HTTPS certificate table. */
export function DomainsPanel({ domains }: DomainsPanelProps) {
  return (
    <SurfaceCard className="divide-y divide-[var(--sm-hairline)] p-0">
      {domains.map((item) => (
        <div
          key={item.id}
          className="flex flex-wrap items-center justify-between gap-3 px-4 py-3.5"
        >
          <div className="min-w-0 space-y-1">
            <div className="flex flex-wrap items-center gap-2">
              <GlobeIcon size={15} className="text-[var(--sm-tint-emerald-fg)]" />
              <span className="sm-mono text-[14px] font-semibold text-[var(--sm-text)]">
                https://{item.domain}
              </span>
              <Badge tone={item.httpsStatus === 'valid' ? 'ok' : 'warn'}>
                {item.httpsStatus === 'valid' ? `HTTPS · ${item.daysLeft} 天` : '待解析 DNS'}
              </Badge>
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <PropPill>{item.projectName}</PropPill>
              <PropPill>{item.provider}</PropPill>
              <PropPill mono>{item.targetHost}</PropPill>
            </div>
          </div>
          <PropPill mono>{item.artifactVersion}</PropPill>
        </div>
      ))}
    </SurfaceCard>
  );
}
