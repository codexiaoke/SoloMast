import type { IdeaRecord } from '../../../../../core/workbench-store';
import {
  AlertIcon,
  CheckCircleIcon,
  SparkIcon,
} from '../../../../../shared/components/icons/glyphs';
import { Badge, PropPill } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { EmptyState, SurfaceCard } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';

export interface IdeaResearchSectionProps {
  idea: IdeaRecord | undefined;
  reportIndex: number;
  onReportIndexChange: (index: number) => void;
  onStartResearch: (ideaId: string, modeLabel: string) => void;
  onConvert: (ideaId: string) => void;
  onOpenProject: (projectId: string) => void;
  /** Hides redundant header title when embedded inside the mobile Drawer shell. */
  hideHeaderTitle?: boolean;
}

/** Multi-version research reader and idempotent project conversion inspector for an idea. */
export function IdeaResearchSection({
  idea,
  reportIndex,
  onReportIndexChange,
  onStartResearch,
  onConvert,
  onOpenProject,
  hideHeaderTitle = false,
}: IdeaResearchSectionProps) {
  if (!idea) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条想法查看详情"
          description="可随时记录灵感、按需触发云端对比调研，并在确认可行后幂等转为正式项目。"
        />
      </div>
    );
  }

  const activeReport = idea.reports[reportIndex] ?? idea.reports[0];

  return (
    <div className="flex flex-col gap-5 p-5">
      <div className="space-y-3 border-b border-[var(--sm-hairline)] pb-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">{idea.id}</span>
          <Badge tone={idea.researchStatus === 'reported' ? 'ok' : 'accent'}>
            {idea.researchLabel}
          </Badge>
          <PropPill>{idea.category}</PropPill>
          {idea.tags.map((tag) => (
            <PropPill key={tag}>#{tag}</PropPill>
          ))}
        </div>

        {!hideHeaderTitle ? (
          <h2 className="text-[17px] font-semibold leading-[1.35] text-[var(--sm-text)]">
            {idea.title}
          </h2>
        ) : null}

        <p className="text-[13px] leading-[1.6] text-[var(--sm-text-muted)]">{idea.summary}</p>

        <div className="flex flex-wrap items-center gap-2 pt-1">
          {idea.convertedProjectId ? (
            <Button
              variant="primary"
              size="md"
              onClick={() => onOpenProject(idea.convertedProjectId ?? '')}
            >
              打开已立项项目 ({idea.convertedProjectId})
            </Button>
          ) : (
            <Button variant="primary" size="md" onClick={() => onConvert(idea.id)}>
              转为正式项目
            </Button>
          )}

          <Button
            variant="secondary"
            size="md"
            disabled={idea.researchStatus === 'running'}
            onClick={() =>
              onStartResearch(idea.id, idea.reports.length > 0 ? '对比重查' : '专项调研')
            }
          >
            <SparkIcon size={13} />
            {idea.researchStatus === 'running'
              ? '云端调研运行中…'
              : idea.reports.length > 0
                ? '发起对比重查'
                : '发起专项调研'}
          </Button>
        </div>
      </div>

      {idea.reports.length > 0 && activeReport ? (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div
              className="flex flex-wrap items-center gap-1.5"
              role="tablist"
              aria-label="调研版本切换"
            >
              {idea.reports.map((report, index) => {
                const selected = index === reportIndex;
                return (
                  <button
                    key={report.version}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => onReportIndexChange(index)}
                    className={cn(
                      'min-h-[26px] cursor-pointer rounded-[6px] border px-2.5 text-[12px] font-medium transition-colors',
                      selected
                        ? 'border-[var(--sm-hairline-strong)] bg-[var(--sm-bg-pill)] text-[var(--sm-text)]'
                        : 'border-transparent text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    {report.version}
                  </button>
                );
              })}
            </div>
            <span className="sm-mono text-[11px] text-[var(--sm-text-muted)]">
              {activeReport.agent} · {activeReport.date}
            </span>
          </div>

          <SurfaceCard className="space-y-3.5">
            <div>
              <p className="text-[11px] font-semibold uppercase tracking-[0.05em] text-[var(--sm-text-muted)]">
                本次调研核心问题
              </p>
              <p className="mt-1 text-[13.5px] font-medium text-[var(--sm-text)]">
                {activeReport.question}
              </p>
              <p className="mt-1 text-[11.5px] text-[var(--sm-text-muted)]">
                {activeReport.diffNote}
              </p>
            </div>

            <div className="space-y-2 border-t border-[var(--sm-hairline)] pt-3">
              <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">关键结论</p>
              <ul className="space-y-2">
                {activeReport.conclusions.map((item) => (
                  <li
                    key={item}
                    className="flex items-start gap-2 text-[12.5px] leading-[1.55] text-[var(--sm-text)]"
                  >
                    <CheckCircleIcon
                      size={14}
                      className="mt-0.5 shrink-0 text-[var(--sm-tint-emerald-fg)]"
                    />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
            </div>

            <div className="space-y-1.5 border-t border-[var(--sm-hairline)] pt-3">
              <p className="text-[11.5px] font-semibold text-[var(--sm-text)]">信息来源溯源</p>
              <ul className="space-y-1">
                {activeReport.sources.map((src) => (
                  <li key={src} className="sm-mono text-[11.5px] text-[var(--sm-text-muted)]">
                    • {src}
                  </li>
                ))}
              </ul>
            </div>

            <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3 py-2 text-[12px] text-[var(--sm-tint-amber-fg)]">
              <span className="inline-flex items-center gap-1.5 font-semibold">
                <AlertIcon size={13} />
                待核实边界：
              </span>{' '}
              {activeReport.unverified}
            </div>
          </SurfaceCard>
        </div>
      ) : (
        <EmptyState
          title={idea.researchStatus === 'running' ? '云端调研正在后台执行' : '尚未发起自动调研'}
          description={
            idea.researchStatus === 'running'
              ? '内置 Agent 正在检索开源替代品与一手定价文档，完成后将自动沉淀可溯源版本报告。'
              : '想法池默认保持轻量，不会自动消耗外部 Token；点击上方「发起专项调研」按需启动。'
          }
        />
      )}
    </div>
  );
}
