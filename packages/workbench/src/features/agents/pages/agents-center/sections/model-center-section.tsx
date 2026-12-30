import type { AiModel, AiUsageSummaryResponse, ProbeAiModelResponse } from '@solomast/api-client';

import { PlusIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { CardGridSkeleton } from '../../../../../shared/components/ui/skeleton';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const PROVIDER_LABELS: Record<AiModel['provider'], string> = {
  openai_compatible: 'OpenAI 兼容',
  anthropic: 'Anthropic',
  gemini: 'Gemini',
  ollama: '本地 Ollama',
};

const ACCESS_LABELS: Record<AiModel['accessMode'], string> = {
  personal: '个人私有',
  team: '团队共享',
  local: '本地运行',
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

/** Clean AI model registry pairing a compact usage strip with focused model cards. */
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)] px-4 py-3">
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
          <div>
            <p className="text-[11px] text-[var(--sm-text-muted)]">累计请求</p>
            <p className="sm-mono text-[15px] font-semibold text-[var(--sm-text)]">
              {usage?.totalRequests ?? 0}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[var(--sm-text-muted)]">累计 Token</p>
            <p className="sm-mono text-[15px] font-semibold text-[var(--sm-text)]">
              {(usage?.totalTokens ?? 0).toLocaleString()}
            </p>
          </div>
          <div>
            <p className="text-[11px] text-[var(--sm-text-muted)]">估算费用</p>
            <p className="sm-mono text-[15px] font-semibold text-[var(--sm-text)]">
              {usage?.estimatedCostUsd != null ? `$${usage.estimatedCostUsd.toFixed(4)}` : '—'}
            </p>
          </div>
        </div>

        <Button variant="primary" size="sm" onClick={onOpenCreateModel}>
          <PlusIcon size={13} />
          添加模型
        </Button>
      </div>

      {loading ? (
        <CardGridSkeleton count={2} />
      ) : models.length === 0 ? (
        <SurfaceCard className="py-10 text-center">
          <p className="text-[13.5px] font-medium text-[var(--sm-text)]">还没有配置 AI 模型</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            添加一个模型后，即可在想法池发起云端调研或在云端会话中对话。
          </p>
          <Button variant="primary" size="sm" onClick={onOpenCreateModel} className="mt-3">
            <PlusIcon size={13} />
            添加第一个模型
          </Button>
        </SurfaceCard>
      ) : (
        <div className="grid grid-cols-1 gap-3.5 lg:grid-cols-2">
          {models.map((model) => {
            const stat = usageByModel.get(model.id);
            const probe = probeResults[model.id];

            return (
              <SurfaceCard key={model.id} className="flex flex-col justify-between gap-4">
                <div className="space-y-1.5">
                  <div className="flex items-start justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <StatusDot tone={model.enabled ? 'ok' : 'warn'} />
                      <h3 className="truncate text-[14.5px] font-semibold text-[var(--sm-text)]">
                        {model.name}
                      </h3>
                    </div>
                    <div className="flex shrink-0 items-center gap-1.5">
                      {probe ? (
                        <Badge tone={probe.ok ? 'ok' : 'error'}>
                          {probe.ok ? `${probe.latencyMs}ms` : `异常 ${probe.statusCode}`}
                        </Badge>
                      ) : null}
                      {!model.enabled ? <Badge tone="warn">已停用</Badge> : null}
                    </div>
                  </div>

                  <p className="text-[12px] text-[var(--sm-text-muted)]">
                    {PROVIDER_LABELS[model.provider]} · {ACCESS_LABELS[model.accessMode]} ·{' '}
                    <span className="sm-mono">{model.modelName}</span>
                  </p>
                </div>

                <div className="flex flex-wrap items-center justify-between gap-2 border-t border-[var(--sm-hairline)] pt-3">
                  <div className="text-[11.5px] text-[var(--sm-text-muted)]">
                    <span className="sm-mono">
                      {(stat?.totalTokens ?? 0).toLocaleString()} tok · {stat?.requestCount ?? 0} 次
                    </span>
                    {model.monthlyBudgetUsd != null ? (
                      <span className="sm-mono ml-2">
                        · 预算 ${model.monthlyBudgetUsd.toFixed(0)}/月
                      </span>
                    ) : null}
                  </div>

                  <div className="flex items-center gap-1.5">
                    <Button
                      variant="secondary"
                      size="sm"
                      disabled={probingModelId === model.id}
                      onClick={() => onProbe(model)}
                    >
                      {probingModelId === model.id ? '测试中…' : '连通测试'}
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => onToggleEnabled(model)}>
                      {model.enabled ? '停用' : '启用'}
                    </Button>
                    <Button variant="ghost" size="sm" onClick={() => onDelete(model)}>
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
