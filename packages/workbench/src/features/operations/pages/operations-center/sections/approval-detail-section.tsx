import type { ApprovalRecord } from '../../../../../core/workbench-store';
import { ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { DiffViewer } from '../../../../../shared/components/ui/diff-viewer';
import {
  EmptyState,
  PropertyStrip,
  SurfaceCard,
} from '../../../../../shared/components/ui/surface-card';
import { TotpCodeInput } from '../../../../../shared/components/ui/totp-input';

export interface ApprovalDetailSectionProps {
  approval: ApprovalRecord | undefined;
  totpCode: string;
  totpError: string;
  onTotpChange: (next: string) => void;
  onApprove: (approvalId: string, requiresTotp: boolean) => void;
  onReject: (approvalId: string) => void;
  /** Hides redundant heading and footer buttons when mounted inside mobile Drawer with sticky footer. */
  inMobileDrawer?: boolean;
}

/** High-stakes approval inspector displaying preflight Diff, rollback plan, and TOTP verification. */
export function ApprovalDetailSection({
  approval,
  totpCode,
  totpError,
  onTotpChange,
  onApprove,
  onReject,
  inMobileDrawer = false,
}: ApprovalDetailSectionProps) {
  if (!approval) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条审批单"
          description="所有生产发布、公网入口调整与高风险配置变更均须先经预演并在此二次核对放行。"
        />
      </div>
    );
  }

  const isPending = approval.status === 'pending';
  const requiresTotp = approval.risk === 'high';

  return (
    <div className="flex flex-col gap-4 p-5">
      <div className="space-y-2 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center gap-2">
          <Badge
            tone={
              approval.risk === 'high' ? 'error' : approval.risk === 'medium' ? 'warn' : 'neutral'
            }
          >
            <ShieldIcon size={12} />
            {approval.riskLabel}
          </Badge>
          <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">{approval.id}</span>
          <Badge
            tone={
              approval.status === 'approved'
                ? 'ok'
                : approval.status === 'rejected'
                  ? 'error'
                  : 'warn'
            }
          >
            {approval.status === 'approved'
              ? '已批准放行'
              : approval.status === 'rejected'
                ? '已拒绝'
                : '等待确认'}
          </Badge>
        </div>

        {!inMobileDrawer ? (
          <h2 className="text-[16.5px] font-semibold text-[var(--sm-text)]">{approval.title}</h2>
        ) : null}
      </div>

      <PropertyStrip
        items={[
          { label: '目标项目', value: approval.projectName },
          { label: '目标环境', value: approval.env },
          { label: '发起主体', value: approval.agent },
          { label: '发起终端', value: approval.device },
          { label: '预演校验', value: approval.preflightVersion },
        ]}
      />

      <DiffViewer
        title="统一操作预演 Diff"
        meta={`${approval.projectName} · 不可篡改参数快照`}
        lines={approval.diff}
      />

      <div className="grid grid-cols-1 gap-3 md:grid-cols-2">
        <SurfaceCard className="space-y-1.5">
          <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">数据与迁移风险</p>
          <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
            {approval.dataRisk}
          </p>
        </SurfaceCard>
        <SurfaceCard className="space-y-1.5">
          <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">回滚与止损预案</p>
          <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
            {approval.rollbackPlan}
          </p>
        </SurfaceCard>
      </div>

      <SurfaceCard className="space-y-2">
        <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">受影响资源清单</p>
        <ul className="space-y-1">
          {approval.impacted.map((item) => (
            <li key={item} className="text-[12px] text-[var(--sm-text-muted)]">
              • {item}
            </li>
          ))}
        </ul>
      </SurfaceCard>

      {isPending && requiresTotp ? (
        <SurfaceCard className="space-y-2.5 border-[var(--sm-tint-indigo-border)]">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <p className="text-[12.5px] font-semibold text-[var(--sm-text)]">
                高危发布 TOTP 二次核验
              </p>
              <p className="text-[11.5px] text-[var(--sm-text-muted)]">
                输入验证器 6 位动态码以核销一次性审批票据（演示可输入任意 6 位数字，如 482910）
              </p>
            </div>
            <button
              type="button"
              onClick={() => onTotpChange('482910')}
              className="sm-mono inline-flex min-h-[26px] cursor-pointer items-center rounded bg-[var(--sm-bg-pill)] px-2.5 text-[11px] text-[var(--sm-tint-indigo-fg)] hover:bg-[var(--sm-bg-selected)]"
            >
              填入演示码
            </button>
          </div>
          <TotpCodeInput
            value={totpCode}
            onChange={onTotpChange}
            invalid={Boolean(totpError)}
            compact={inMobileDrawer}
          />
          {totpError ? (
            <p className="text-[11.5px] text-[var(--sm-tint-coral-fg)]">{totpError}</p>
          ) : null}
        </SurfaceCard>
      ) : null}

      {isPending && !inMobileDrawer ? (
        <div className="flex items-center justify-between gap-3 border-t border-[var(--sm-hairline)] pt-3">
          <Button variant="danger-outline" size="md" onClick={() => onReject(approval.id)}>
            拒绝该变更
          </Button>
          <Button variant="primary" size="md" onClick={() => onApprove(approval.id, requiresTotp)}>
            {requiresTotp ? '核验 TOTP 并批准执行' : '批准执行'}
          </Button>
        </div>
      ) : null}
    </div>
  );
}
