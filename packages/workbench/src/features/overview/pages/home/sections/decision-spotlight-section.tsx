import type { ApprovalRecord, BackgroundTaskRecord } from '../../../../../core/workbench-store';
import { AlertIcon, PauseIcon, ShieldIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill, StatusDot } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { CompareWells } from '../../../../../shared/components/ui/diff-viewer';
import { PropertyStrip, SurfaceCard } from '../../../../../shared/components/ui/surface-card';

export interface DecisionSpotlightSectionProps {
  primaryApproval: ApprovalRecord | undefined;
  pendingCount: number;
  pausedTask: BackgroundTaskRecord | undefined;
  onInspectApproval: (approvalId: string) => void;
  onInspectPausedTask: (taskId: string) => void;
}

/** Asymmetric Decision Spotlight presenting the highest-priority pending release and paused task. */
export function DecisionSpotlightSection({
  primaryApproval,
  pendingCount,
  pausedTask,
  onInspectApproval,
  onInspectPausedTask,
}: DecisionSpotlightSectionProps) {
  return (
    <div className="grid grid-cols-1 gap-4 xl:grid-cols-[minmax(0,1.45fr)_minmax(0,0.85fr)]">
      <SurfaceCard className="flex flex-col gap-3.5">
        {primaryApproval ? (
          <>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div className="min-w-0 space-y-1">
                <div className="flex flex-wrap items-center gap-2">
                  <Badge tone="error">
                    <ShieldIcon size={12} />
                    待拍板 · {primaryApproval.riskLabel}
                  </Badge>
                  <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                    {primaryApproval.id} · {primaryApproval.requestedAt}
                  </span>
                </div>
                <h2 className="text-[15.5px] font-semibold text-[var(--sm-text)]">
                  {primaryApproval.title}
                </h2>
              </div>

              <div className="flex shrink-0 items-center gap-2">
                {pendingCount > 1 ? (
                  <PropPill tone="warn">共 {pendingCount} 项待审批</PropPill>
                ) : null}
                <Button
                  variant="primary"
                  size="md"
                  onClick={() => onInspectApproval(primaryApproval.id)}
                >
                  核对并审批
                </Button>
              </div>
            </div>

            <PropertyStrip
              items={[
                { label: '目标项目', value: primaryApproval.projectName },
                { label: '发布环境', value: primaryApproval.env },
                {
                  label: '发起主体',
                  value: `${primaryApproval.agent} · ${primaryApproval.device}`,
                },
                { label: '预演状态', value: primaryApproval.preflightVersion },
                { label: '数据风险', value: '新增死信表 · 自动快照' },
              ]}
            />

            <CompareWells
              before={{
                eyebrow: '变更前 · 当前线上运行态',
                badge: <Badge tone="neutral">v1.4.1</Badge>,
                lines: [
                  'image: registry.xiaoke.dev/mailpulse:v1.4.1',
                  'upstream: 127.0.0.1:8401 (active)',
                  'migration: 000017_init_webhook_events.sql',
                ],
              }}
              after={{
                eyebrow: '变更后 · 预演目标态',
                badge: <Badge tone="ok">零中断切换</Badge>,
                lines: [
                  '+ image: registry.xiaoke.dev/mailpulse:v1.4.2',
                  '~ upstream: 127.0.0.1:8402 (Caddy reload)',
                  '+ migration: 000018_add_webhook_deadletter.sql',
                ],
              }}
            />
          </>
        ) : (
          <div className="flex flex-wrap items-center justify-between gap-3 py-4">
            <div className="flex items-center gap-2.5">
              <StatusDot tone="ok" pulse />
              <div>
                <p className="text-[14px] font-semibold text-[var(--sm-text)]">
                  当前没有等待人工确认的高风险发布
                </p>
                <p className="text-[12px] text-[var(--sm-text-muted)]">
                  所有外部 Agent 操作均处于安全只读或已核销状态。
                </p>
              </div>
            </div>
            <Badge tone="ok">审批队列清空</Badge>
          </div>
        )}
      </SurfaceCard>

      <SurfaceCard className="flex flex-col justify-between gap-3.5">
        {pausedTask ? (
          <>
            <div className="space-y-2">
              <div className="flex items-center justify-between gap-2">
                <Badge tone="warn">
                  <PauseIcon size={12} />
                  断点待续跑
                </Badge>
                <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
                  {pausedTask.id}
                </span>
              </div>
              <h2 className="text-[14.5px] font-semibold text-[var(--sm-text)]">
                {pausedTask.title}
              </h2>
              <p className="text-[12px] leading-[1.55] text-[var(--sm-text-muted)]">
                {pausedTask.recoverySummary}
              </p>
            </div>

            <div className="space-y-2.5">
              <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3 py-2 text-[11.5px] text-[var(--sm-tint-amber-fg)]">
                <span className="inline-flex items-center gap-1.5 font-medium">
                  <AlertIcon size={13} />第 8/10 步暂停：docusnap.xiaoke.dev A 记录待核验
                </span>
              </div>
              <div className="flex items-center justify-between gap-2">
                <span className="text-[11.5px] text-[var(--sm-text-muted)]">
                  已保留前 7 步容器与数据库产物
                </span>
                <Button
                  variant="secondary"
                  size="sm"
                  onClick={() => onInspectPausedTask(pausedTask.id)}
                >
                  打开恢复台
                </Button>
              </div>
            </div>
          </>
        ) : (
          <div className="flex h-full flex-col justify-center gap-1.5 py-4">
            <Badge tone="ok" className="w-fit">
              后台任务运行平稳
            </Badge>
            <p className="text-[13px] font-medium text-[var(--sm-text)]">无暂停或受阻的发布任务</p>
            <p className="text-[12px] text-[var(--sm-text-muted)]">
              单机 2C2G 资源锁队列健康，可随时在「审批与任务」查看历史执行记录。
            </p>
          </div>
        )}
      </SurfaceCard>
    </div>
  );
}
