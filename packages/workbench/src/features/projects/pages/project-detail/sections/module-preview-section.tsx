import { Badge } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { SurfaceCard } from '../../../../../shared/components/ui/surface-card';

const info = {
  stepLabel: '步骤 7 原型计划',
  title: '用户反馈中心（Feedback / Intake）',
  summary: '每个项目独立开启匿名公开反馈页，经分诊合并后直转开发任务并自动同步发布进度。',
  bullets: [
    '免登录匿名提交反馈，自动生成专属查询链接，支持公开路线图与投票',
    '借鉴 Plane Intake 分诊箱：合并重复反馈、标记采纳或搁置，不污染主任务列表',
    '反馈一键转为工作项，关联版本上线后自动更新该条反馈的对外状态',
  ],
};

export interface ModulePreviewSectionProps {
  onBackToOverview: () => void;
  onOpenSettings: () => void;
}

/** Structured roadmap preview card for upcoming prototype steps inside a project space. */
export function ModulePreviewSection({
  onBackToOverview,
  onOpenSettings,
}: ModulePreviewSectionProps) {
  return (
    <SurfaceCard className="mx-auto max-w-2xl space-y-4 py-6">
      <div className="space-y-1.5">
        <Badge tone="accent">{info.stepLabel}</Badge>
        <h2 className="text-[16px] font-semibold text-[var(--sm-text)]">{info.title}</h2>
        <p className="text-[13px] leading-[1.6] text-[var(--sm-text-muted)]">{info.summary}</p>
      </div>

      <ul className="space-y-2 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-well)] p-3.5 text-[12.5px] leading-[1.6] text-[var(--sm-text)]">
        {info.bullets.map((line) => (
          <li key={line} className="flex items-start gap-2">
            <span className="mt-2 h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--sm-chart-indigo)]" />
            <span>{line}</span>
          </li>
        ))}
      </ul>

      <div className="flex flex-wrap items-center gap-2 pt-1">
        <Button variant="primary" size="sm" onClick={onBackToOverview}>
          返回项目概览
        </Button>
        <Button variant="secondary" size="sm" onClick={onOpenSettings}>
          在项目设置中管理模块开关
        </Button>
      </div>
    </SurfaceCard>
  );
}
