import type { SecretSummary } from '@solomast/api-client';

import type {
  LayeredConfigRecord,
  ServiceConnectionRecord,
} from '../../../../../core/platform-store';
import {
  AlertIcon,
  KeyIcon,
  PlusIcon,
  SlidersIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { PreviewDataBanner } from '../../../../../shared/components/ui/preview-banner';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface ConnectionsSecretsSectionProps {
  connections: readonly ServiceConnectionRecord[];
  secrets: readonly SecretSummary[];
  loadingSecrets: boolean;
  deletingSecretId: string | null;
  onToggleConnection: (connectionId: string, name: string, impacted: number) => void;
  onOpenCreateSecret: () => void;
  onDeleteSecret: (secretId: string, name: string) => void;
}

const SCOPE_LABELS: Record<SecretSummary['scope'], string> = {
  personal: '个人私有',
  workspace: '工作区共享',
  project: '项目范围',
  environment: '环境范围',
};

const KIND_LABELS: Record<SecretSummary['kind'], string> = {
  llm_api_key: 'LLM API Key',
  generic: '通用机密',
};

/** External multi-account Service Connections preview panel (scheduled for M5). */
export function ConnectionsPanel({
  connections,
  onToggleConnection,
}: Pick<ConnectionsSecretsSectionProps, 'connections' | 'onToggleConnection'>) {
  return (
    <div className="space-y-3">
      <PreviewDataBanner
        milestone="服务连接将在 M5（B15）接入真实后端"
        detail="当前仅用于展示多账户依赖与停用影响评估交互"
      />
      {connections.map((conn) => (
        <SurfaceCard key={conn.id} className="space-y-3">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <h3 className="text-[14px] font-semibold text-[var(--sm-text)]">{conn.name}</h3>
                <Badge
                  tone={
                    conn.status === 'healthy' ? 'ok' : conn.status === 'warn' ? 'warn' : 'error'
                  }
                >
                  {conn.status === 'healthy'
                    ? '连接正常'
                    : conn.status === 'warn'
                      ? '待复检'
                      : '已停用'}
                </Badge>
                <PropPill>{conn.provider}</PropPill>
              </div>
              <p className="text-[12px] text-[var(--sm-text-muted)]">
                账户范围：{conn.accountLabel} · 最近调用：{conn.lastCallAt}
              </p>
            </div>
            <Button
              variant={conn.status === 'disabled' ? 'primary' : 'secondary'}
              size="sm"
              onClick={() => onToggleConnection(conn.id, conn.name, conn.dependentResources.length)}
            >
              {conn.status === 'disabled' ? '重新启用' : '评估停用影响'}
            </Button>
          </div>

          <div className="flex flex-wrap items-center gap-1.5 border-t border-[var(--sm-hairline)] pt-2.5 text-[11.5px] text-[var(--sm-text-muted)]">
            <AlertIcon size={12} className="shrink-0 text-[var(--sm-tint-amber-fg)]" />
            <span>依赖资源（停用将影响）：</span>
            {conn.dependentResources.map((res) => (
              <PropPill key={res} mono>
                {res}
              </PropPill>
            ))}
          </div>
        </SurfaceCard>
      ))}
    </div>
  );
}

/** Real PostgreSQL-backed write-only secret vault prohibiting plaintext display in client UI. */
export function SecretsPanel({
  secrets,
  loadingSecrets,
  deletingSecretId,
  onOpenCreateSecret,
  onDeleteSecret,
}: Pick<
  ConnectionsSecretsSectionProps,
  'secrets' | 'loadingSecrets' | 'deletingSecretId' | 'onOpenCreateSecret' | 'onDeleteSecret'
>) {
  return (
    <SurfaceCard className="space-y-3.5">
      <SectionHeader
        title="密钥管理中心（仅展示加密引用，永不明文回显）"
        subtitle="所有 AI 模型、后台任务与审计日志仅引用 sec_* 标识，严禁落盘或返回明文凭证"
        badge={<Badge tone="ok">AES-256-GCM 已接真实后端</Badge>}
        action={
          <Button variant="primary" size="sm" onClick={onOpenCreateSecret}>
            <PlusIcon size={13} />
            新建密钥
          </Button>
        }
      />

      {loadingSecrets ? (
        <p className="py-6 text-center text-[12px] text-[var(--sm-text-muted)]">
          正在加载工作区密钥列表…
        </p>
      ) : secrets.length === 0 ? (
        <div className="rounded-[var(--sm-radius-md)] border border-dashed border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-well)] px-4 py-8 text-center">
          <p className="text-[13px] font-medium text-[var(--sm-text)]">当前工作区尚无已存储密钥</p>
          <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
            先录入一条 LLM API Key（如 OpenAI / Anthropic / Gemini），即可在「模型管理」中绑定使用。
          </p>
          <Button variant="primary" size="sm" onClick={onOpenCreateSecret} className="mt-3">
            <PlusIcon size={13} />
            录入第一条密钥
          </Button>
        </div>
      ) : (
        <div className="divide-y divide-[var(--sm-hairline)]">
          {secrets.map((secret) => (
            <div key={secret.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <KeyIcon size={13} className="text-[var(--sm-tint-indigo-fg)]" />
                  <span className="text-[13px] font-semibold text-[var(--sm-text)]">
                    {secret.name}
                  </span>
                  <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                    {secret.hint}
                  </span>
                  <PropPill mono>{secret.id}</PropPill>
                </div>
                <div className="flex flex-wrap items-center gap-1.5">
                  <Badge tone={secret.scope === 'personal' ? 'accent' : 'ok'}>
                    {SCOPE_LABELS[secret.scope]}
                  </Badge>
                  <PropPill>{KIND_LABELS[secret.kind]}</PropPill>
                  {secret.description ? (
                    <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                      {secret.description}
                    </span>
                  ) : null}
                </div>
              </div>
              <Button
                variant="danger-outline"
                size="sm"
                disabled={deletingSecretId === secret.id}
                onClick={() => onDeleteSecret(secret.id, secret.name)}
              >
                {deletingSecretId === secret.id ? '删除中…' : '删除'}
              </Button>
            </div>
          ))}
        </div>
      )}
    </SurfaceCard>
  );
}

/** Layered configuration inheritance preview viewer (scheduled for M5). */
export function ConfigsPanel({
  configs,
  onPreflightConfig,
}: {
  configs: readonly LayeredConfigRecord[];
  onPreflightConfig: (key: string) => void;
}) {
  return (
    <div className="space-y-3">
      <PreviewDataBanner
        milestone="分层配置中心将在 M5（B15）接入真实后端"
        detail="当前展示全局默认 → 设备覆盖 → 项目覆盖的继承模型预览"
      />
      <SurfaceCard className="space-y-3.5">
        <SectionHeader
          title="统一配置中心（分层继承与修改预演）"
          subtitle="清晰展示全局默认、设备级与项目级有效值来源；任何变更须先预演受影响服务"
        />
        <div className="divide-y divide-[var(--sm-hairline)]">
          {configs.map((cfg) => (
            <div key={cfg.id} className="space-y-2 py-3">
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div className="min-w-0 space-y-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <SlidersIcon size={13} className="text-[var(--sm-tint-cyan-fg)]" />
                    <span className="sm-mono text-[13px] font-semibold text-[var(--sm-text)]">
                      {cfg.key}
                    </span>
                    <Badge tone="accent">{cfg.scopeLevel}</Badge>
                  </div>
                  <p className="text-[12.5px] font-medium text-[var(--sm-text)]">
                    有效值：{cfg.effectiveValue}
                  </p>
                  <p className="text-[11.5px] text-[var(--sm-text-muted)]">
                    来源：{cfg.inheritedFrom} · {cfg.description}
                  </p>
                </div>
                <Button variant="secondary" size="sm" onClick={() => onPreflightConfig(cfg.key)}>
                  预演修改
                </Button>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                {cfg.impactedServices.map((svc) => (
                  <PropPill key={svc} mono>
                    {svc}
                  </PropPill>
                ))}
              </div>
            </div>
          ))}
        </div>
      </SurfaceCard>
    </div>
  );
}
