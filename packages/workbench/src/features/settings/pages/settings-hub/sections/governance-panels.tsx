import type {
  LayeredConfigRecord,
  SecretRefRecord,
  ServiceConnectionRecord,
} from '../../../../../core/platform-store';
import { AlertIcon, KeyIcon, SlidersIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SectionHeader, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface ConnectionsSecretsSectionProps {
  connections: readonly ServiceConnectionRecord[];
  secrets: readonly SecretRefRecord[];
  onToggleConnection: (connectionId: string, name: string, impacted: number) => void;
  onRotateSecret: (secretId: string, refKey: string) => void;
}

/** External multi-account Service Connections (with blast radius) and masked Secret Refs panels. */
export function ConnectionsPanel({
  connections,
  onToggleConnection,
}: Pick<ConnectionsSecretsSectionProps, 'connections' | 'onToggleConnection'>) {
  return (
    <div className="space-y-3">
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

/** Encrypted write-only secret reference ledger prohibiting plaintext display in client UI. */
export function SecretsPanel({
  secrets,
  onRotateSecret,
}: Pick<ConnectionsSecretsSectionProps, 'secrets' | 'onRotateSecret'>) {
  return (
    <SurfaceCard className="space-y-3.5">
      <SectionHeader
        title="密钥管理中心（仅展示加密引用，永不明文回显）"
        subtitle="所有项目部署、队列任务与审计日志仅引用 sec_* 标识，严禁落盘明文凭证"
        badge={<Badge tone="ok">AES-GCM 静态加密</Badge>}
      />
      <div className="divide-y divide-[var(--sm-hairline)]">
        {secrets.map((secret) => (
          <div key={secret.id} className="flex flex-wrap items-center justify-between gap-3 py-3">
            <div className="min-w-0 space-y-1">
              <div className="flex flex-wrap items-center gap-2">
                <KeyIcon size={13} className="text-[var(--sm-tint-indigo-fg)]" />
                <span className="sm-mono text-[13px] font-semibold text-[var(--sm-text)]">
                  {secret.refKey}
                </span>
                <span className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                  {secret.maskedPreview}
                </span>
              </div>
              <div className="flex flex-wrap items-center gap-1.5">
                {secret.scopeProjects.map((prj) => (
                  <PropPill key={prj}>{prj}</PropPill>
                ))}
                <span className="text-[11px] text-[var(--sm-text-muted)]">
                  更新：{secret.updatedAt} · 最近使用：{secret.lastUsedAt}
                </span>
              </div>
            </div>
            <Button
              variant="secondary"
              size="sm"
              onClick={() => onRotateSecret(secret.id, secret.refKey)}
            >
              轮换凭证
            </Button>
          </div>
        ))}
      </div>
    </SurfaceCard>
  );
}

/** Layered configuration inheritance viewer (Global -> Device -> Project effective values). */
export function ConfigsPanel({
  configs,
  onPreflightConfig,
}: {
  configs: readonly LayeredConfigRecord[];
  onPreflightConfig: (key: string) => void;
}) {
  return (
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
  );
}
