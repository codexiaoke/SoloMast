import type { ModelProviderRecord } from '../../../../../core/platform-store';
import { SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PopoverSelect } from '../../../../../shared/components/ui/popover-select';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface ModelCenterSectionProps {
  providers: readonly ModelProviderRecord[];
  onSelectDefault: (providerId: string, providerName: string, model?: string) => void;
  onProbe: (providerId: string, providerName: string) => void;
}

/** Manual cloud & local Ollama model registry with latency bars and zero auto-fallback policy. */
export function ModelCenterSection({
  providers,
  onSelectDefault,
  onProbe,
}: ModelCenterSectionProps) {
  const maxTokens = Math.max(1, ...providers.map((p) => p.monthTokensK));

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="模型月度消耗与响应延迟对比"
          subtitle="严格遵循「手动切换模型」原则：任一通道限流或超时时仅告警，绝不私自切换其他付费额度"
          badge={<Badge tone="ok">手动切换策略已锁定</Badge>}
        />
        <div className="space-y-2.5">
          {providers.map((provider) => {
            const pct = Math.max(8, Math.round((provider.monthTokensK / maxTokens) * 100));
            return (
              <div key={provider.id} className="space-y-1">
                <div className="flex items-center justify-between gap-2 text-[11.5px]">
                  <span className="font-medium text-[var(--sm-text)]">
                    {provider.name} ·{' '}
                    <span className="sm-mono text-[var(--sm-text-muted)]">
                      {provider.activeModel}
                    </span>
                  </span>
                  <span className="sm-mono text-[var(--sm-text-muted)]">
                    {provider.monthTokensK}k tokens · {provider.latencyMs} ms
                  </span>
                </div>
                <div className="h-2 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                  <div
                    style={{ width: `${pct}%` }}
                    className={
                      provider.isDefault
                        ? 'h-full rounded-full bg-[var(--sm-chart-indigo)]'
                        : 'h-full rounded-full bg-[var(--sm-chart-cyan)]'
                    }
                  />
                </div>
              </div>
            );
          })}
        </div>
      </SurfaceCard>

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
        {providers.map((provider) => (
          <SurfaceCard key={provider.id} className="space-y-3.5">
            <div className="flex flex-wrap items-start justify-between gap-2">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <SparkIcon size={14} className="text-[var(--sm-tint-cyan-fg)]" />
                  <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">
                    {provider.name}
                  </h3>
                  {provider.isDefault ? <Badge tone="accent">当前默认</Badge> : null}
                  <Badge tone={provider.status === 'connected' ? 'ok' : 'warn'}>
                    {provider.status === 'connected' ? '连通正常' : '延迟波动'}
                  </Badge>
                </div>
                <p className="sm-mono break-all text-[11.5px] text-[var(--sm-text-muted)]">
                  {provider.endpoint}
                </p>
              </div>
              <PropPill>{provider.vendor}</PropPill>
            </div>

            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
              <PopoverSelect
                ariaLabel={`选择 ${provider.name} 默认模型`}
                prefixLabel="模型"
                compact
                value={provider.activeModel}
                options={provider.models.map((m) => ({ id: m, label: m }))}
                onChange={(model) => onSelectDefault(provider.id, provider.name, model)}
              />

              <div className="flex items-center gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => onProbe(provider.id, provider.name)}
                >
                  连通测试
                </Button>
                {!provider.isDefault ? (
                  <Button
                    variant="primary"
                    size="sm"
                    onClick={() => onSelectDefault(provider.id, provider.name)}
                  >
                    设为默认
                  </Button>
                ) : null}
              </div>
            </div>
          </SurfaceCard>
        ))}
      </div>
    </div>
  );
}
