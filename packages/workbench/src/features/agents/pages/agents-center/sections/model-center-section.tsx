import type { AiModel, AiUsageSummaryResponse, ProbeAiModelResponse } from '@solomast/api-client';

import { PlusIcon, SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const PROVIDER_LABELS: Record<AiModel['provider'], string> = {
  openai_compatible: 'OpenAI 兼容',
  anthropic: 'Anthropic',
  gemini: 'Gemini',
  ollama: '本地 Ollama',
};

const ACCESS_LABELS: Record<AiModel['accessMode'], string> = {
  personal: '个人私有',
  team: '团队共享',
  local: '本地模型',
};

export interface ModelCenterSectionProps {
  models: readonly AiModel[];
  usage: AiUsageSummaryResponse | undefined;
  loading: boolean;
  probingModelId: string | null;
  probeResults: Record<string, ProbeAiModelResponse>;
  onOpenCreateModel: () => void;
  onToggleEnabled: (model: AiModel) => void;
  onProbe: (model: AiModel) => void;
  onDelete: (model: AiModel) => void;
}

/** Real PostgreSQL-backed AI model registry with live connectivity probe and usage accounting. */
export function ModelCenterSection({
  models,
  usage,
  loading,
  probingModelId,
  probeResults,
  onOpenCreateModel,
  onToggleEnabled,
  onProbe,
  onDelete,
}: ModelCenterSectionProps) {
  const usageByModel = new Map((usage?.byModel ?? []).map((row) => [row.modelId, row]));
  const maxTokens = Math.max(1, ...(usage?.byModel ?? []).map((row) => row.totalTokens));

  return (
    <div className="space-y-4">
      <SurfaceCard className="space-y-3">
        <SectionHeader
          title="模型用量统计与手动切换策略"
          subtitle="严格遵循「不静默自动切换模型」原则：任一通道限流或超预算时仅明确报错，由你手动切换"
          badge={<Badge tone="ok">已接真实后端</Badge>}
          action={
            <Button variant="primary" size="sm" onClick={onOpenCreateModel}>
              <PlusIcon size={13} />
              添加模型
            </Button>
          }
        />

        <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2">
            <p className="text-[11px] text-[var(--sm-text-muted)]">累计请求数</p>
            <p className="sm-mono mt-0.5 text-[15px] font-semibold text-[var(--sm-text)]">
              {usage?.totalRequests ?? 0}
            </p>
          </div>
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2">
            <p className="text-[11px] text-[var(--sm-text-muted)]">累计 Token</p>
            <p className="sm-mono mt-0.5 text-[15px] font-semibold text-[var(--sm-text)]">
              {(usage?.totalTokens ?? 0).toLocaleString()}
            </p>
          </div>
          <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] px-3 py-2">
            <p className="text-[11px] text-[var(--sm-text-muted)]">已知估算费用</p>
            <p className="sm-mono mt-0.5 text-[15px] font-semibold text-[var(--sm-text)]">
              {usage?.estimatedCostUsd != null ? `$${usage.estimatedCostUsd.toFixed(4)}` : '未定价'}
            </p>
          </div>
        </div>
      </SurfaceCard>

      {loading ? (
        <SurfaceCard>
          <p className="py-6 text-center text-[12px] text-[var(--sm-text-muted)]">
            正在加载工作区模型配置…
          </p>
        </SurfaceCard>
      ) : models.length === 0 ? (
        <SurfaceCard className="py-8 text-center">
          <p className="text-[13.5px] font-medium text-[var(--sm-text)]">尚未注册任何 AI 模型</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            注册 OpenAI 兼容、Anthropic、Gemini 或本地 Ollama
            模型后，即可在想法池发起后台调研或在云端会话中提问。
          </p>
          <Button variant="primary" size="sm" onClick={onOpenCreateModel} className="mt-3">
            <PlusIcon size={13} />
            添加第一个模型
          </Button>
        </SurfaceCard>
      ) : (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {models.map((model) => {
            const stat = usageByModel.get(model.id);
            const probe = probeResults[model.id];
            const pct = stat ? Math.max(8, Math.round((stat.totalTokens / maxTokens) * 100)) : 0;

            return (
              <SurfaceCard key={model.id} className="space-y-3">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <SparkIcon size={14} className="text-[var(--sm-tint-cyan-fg)]" />
                      <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">
                        {model.name}
                      </h3>
                      <Badge tone={model.enabled ? 'ok' : 'warn'}>
                        {model.enabled ? '已启用' : '已停用'}
                      </Badge>
                      {probe ? (
                        <Badge tone={probe.ok ? 'ok' : 'error'}>
                          {probe.ok ? `连通 ${probe.latencyMs}ms` : `失败 HTTP ${probe.statusCode}`}
                        </Badge>
                      ) : null}
                    </div>
                    <p className="sm-mono break-all text-[11.5px] text-[var(--sm-text-muted)]">
                      {model.modelName} · {model.baseUrl || '官方默认端点'}
                    </p>
                  </div>
                  <div className="flex items-center gap-1.5">
                    <PropPill>{PROVIDER_LABELS[model.provider]}</PropPill>
                    <PropPill>{ACCESS_LABELS[model.accessMode]}</PropPill>
                  </div>
                </div>

                <div className="space-y-1.5">
                  <div className="flex items-center justify-between text-[11px] text-[var(--sm-text-muted)]">
                    <span className="sm-mono">
                      用量：{(stat?.totalTokens ?? 0).toLocaleString()} tokens ·{' '}
                      {stat?.requestCount ?? 0} 次
                    </span>
                    <span className="sm-mono">
                      {model.monthlyBudgetUsd != null
                        ? `月预算 $${model.monthlyBudgetUsd.toFixed(2)}`
                        : '无月预算限制'}
                    </span>
                  </div>
                  <div className="h-1.5 w-full overflow-hidden rounded-full bg-[var(--sm-bg-well)]">
                    <div
                      style={{ width: `${pct}%` }}
                      className="h-full rounded-full bg-[var(--sm-chart-indigo)] transition-all"
                    />
                  </div>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
                  <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                    {model.secretId ? `secret: ${model.secretId}` : '无绑定密钥'}
                  </span>
                  <div className="flex items-center gap-2">
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={probingModelId === model.id}
                      onClick={() => onProbe(model)}
                    >
                      {probingModelId === model.id ? '探测中…' : '连通测试'}
                    </Button>
                    <Button variant="secondary" size="sm" onClick={() => onToggleEnabled(model)}>
                      {model.enabled ? '停用' : '启用'}
                    </Button>
                    <Button variant="danger-outline" size="sm" onClick={() => onDelete(model)}>
                      删除
                    </Button>
                  </div>
                </div>
              </SurfaceCard>
            );
          })}
        </div>
      )}
    </div>
  );
}
