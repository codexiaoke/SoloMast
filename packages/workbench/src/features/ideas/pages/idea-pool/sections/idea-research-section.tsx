import type { IdeaResearchReport } from '@solomast/api-client';

import { AlertIcon, SparkIcon } from '../../../../../shared/components/icons/glyphs';
import { Badge, type SemanticTone } from '../../../../../shared/components/ui/badge';
import { Button } from '../../../../../shared/components/ui/button';
import { DetailPanelSkeleton } from '../../../../../shared/components/ui/skeleton';
import { EmptyState } from '../../../../../shared/components/ui/surface-card';
import { cn } from '../../../../../shared/lib/cn';
import type { IdeaViewItem } from '../../../api/use-ideas';

const STATUS_TONES: Record<IdeaViewItem['researchStatus'], SemanticTone> = {
  active: 'neutral',
  running: 'accent',
  converted: 'ok',
  archived: 'warn',
};

const STOP_REASON_LABELS: Record<IdeaResearchReport['stopReason'], string> = {
  completed: '已完成',
  step_limit: '步数上限熔断',
  token_budget: '预算上限熔断',
  timeout: '超时熔断',
  canceled: '已取消',
};

export interface IdeaResearchSectionProps {
  idea: IdeaViewItem | undefined;
  reports: readonly IdeaResearchReport[];
  loadingReports: boolean;
  converting: boolean;
  reportIndex: number;
  onReportIndexChange: (index: number) => void;
  onOpenResearchDialog: () => void;
  onEditIdea: () => void;
  onToggleShelve: (idea: IdeaViewItem) => void;
  onConvert: (ideaId: string) => void;
  onOpenProject: (projectId: string) => void;
  /** Hides redundant header title when embedded inside the mobile Drawer shell. */
  hideHeaderTitle?: boolean;
}

/** Focused Idea detail reader: headline and context lead, metadata recedes, research reads like prose. */
export function IdeaResearchSection({
  idea,
  reports,
  loadingReports,
  converting,
  reportIndex,
  onReportIndexChange,
  onOpenResearchDialog,
  onEditIdea,
  onToggleShelve,
  onConvert,
  onOpenProject,
  hideHeaderTitle = false,
}: IdeaResearchSectionProps) {
  if (!idea) {
    return (
      <div className="p-6">
        <EmptyState
          title="选择一条想法"
          description="点击左侧任意一条想法查看背景说明、调研报告或转为正式项目。"
        />
      </div>
    );
  }

  const activeReport = reports[reportIndex] ?? reports[0];

  return (
    <div className="mx-auto flex w-full max-w-[780px] flex-col gap-6 px-6 py-6">
      <header className="space-y-3 border-b border-[var(--sm-hairline)] pb-5">
        {!hideHeaderTitle ? (
          <h2 className="text-[19px] font-semibold leading-[1.35] tracking-[-0.015em] text-[var(--sm-text)]">
            {idea.title}
          </h2>
        ) : null}

        <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1 text-[12px] text-[var(--sm-text-muted)]">
          <Badge tone={STATUS_TONES[idea.researchStatus]}>{idea.researchLabel}</Badge>
          {idea.category ? <span>{idea.category}</span> : null}
          {idea.tags.length > 0 ? (
            <>
              <span className="opacity-40">·</span>
              <span>{idea.tags.map((t) => `#${t}`).join('  ')}</span>
            </>
          ) : null}
          <span className="opacity-40">·</span>
          <span className="sm-mono">{idea.updatedAt}</span>
        </div>

        {idea.summary ? (
          <p className="text-[13.5px] leading-[1.7] text-[var(--sm-text-muted)]">{idea.summary}</p>
        ) : null}

        <div className="flex flex-wrap items-center gap-2 pt-1.5">
          {idea.convertedProjectId ? (
            <Button
              variant="primary"
              size="md"
              onClick={() => onOpenProject(idea.convertedProjectId ?? '')}
            >
              进入关联项目
            </Button>
          ) : (
            <Button
              variant="primary"
              size="md"
              disabled={converting}
              onClick={() => onConvert(idea.id)}
            >
              {converting ? '正在立项…' : '转为正式项目'}
            </Button>
          )}

          <Button
            variant="secondary"
            size="md"
            disabled={idea.researchStatus === 'running'}
            onClick={onOpenResearchDialog}
          >
            <SparkIcon size={13} />
            {idea.researchStatus === 'running'
              ? '调研运行中…'
              : reports.length > 0
                ? '发起新一轮调研'
                : '发起云端调研'}
          </Button>

          <Button variant="ghost" size="md" onClick={onEditIdea}>
            编辑
          </Button>

          {!idea.convertedProjectId ? (
            <Button variant="ghost" size="md" onClick={() => onToggleShelve(idea)}>
              {idea.status === 'active' ? '搁置' : '恢复'}
            </Button>
          ) : null}
        </div>
      </header>

      <section className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-[13.5px] font-semibold text-[var(--sm-text)]">
            调研报告{reports.length > 0 ? ` (${reports.length})` : ''}
          </h3>

          {reports.length > 0 ? (
            <div
              className="flex flex-wrap items-center gap-1"
              role="tablist"
              aria-label="调研版本切换"
            >
              {reports.map((report, index) => {
                const selected = index === reportIndex;
                return (
                  <button
                    key={report.id}
                    type="button"
                    role="tab"
                    aria-selected={selected}
                    onClick={() => onReportIndexChange(index)}
                    className={cn(
                      'min-h-[26px] cursor-pointer rounded-[6px] px-2.5 text-[12px] font-medium transition-colors',
                      selected
                        ? 'bg-[var(--sm-bg-selected)] text-[var(--sm-text)]'
                        : 'text-[var(--sm-text-muted)] hover:bg-[var(--sm-bg-hover)] hover:text-[var(--sm-text)]',
                    )}
                  >
                    v{reports.length - index} · {report.mode === 'comprehensive' ? '全面' : '专项'}
                  </button>
                );
              })}
            </div>
          ) : null}
        </div>

        {loadingReports ? (
          <DetailPanelSkeleton />
        ) : reports.length > 0 && activeReport ? (
          <article className="space-y-4 rounded-[var(--sm-radius-lg)] border border-[var(--sm-hairline)] bg-[var(--sm-bg-elevated)] p-5">
            <div className="space-y-1.5 border-b border-[var(--sm-hairline)] pb-4">
              <div className="flex flex-wrap items-center justify-between gap-2 text-[11.5px] text-[var(--sm-text-muted)]">
                <span>{STOP_REASON_LABELS[activeReport.stopReason]}</span>
                <span className="sm-mono">
                  {new Date(activeReport.createdAt).toLocaleString('zh-CN', {
                    month: '2-digit',
                    day: '2-digit',
                    hour: '2-digit',
                    minute: '2-digit',
                  })}
                </span>
              </div>
              <p className="text-[14.5px] font-semibold leading-[1.45] text-[var(--sm-text)]">
                {activeReport.question}
              </p>
              {activeReport.summary ? (
                <p className="text-[13px] leading-[1.6] text-[var(--sm-text-muted)]">
                  {activeReport.summary}
                </p>
              ) : null}
            </div>

            <div className="whitespace-pre-wrap break-words text-[13.5px] leading-[1.75] text-[var(--sm-text)]">
              {activeReport.markdownBody}
            </div>

            {activeReport.openQuestions.length > 0 ? (
              <div className="rounded-[var(--sm-radius-md)] border border-[var(--sm-tint-amber-border)] bg-[var(--sm-tint-amber-bg)] px-3.5 py-2.5 text-[12.5px] text-[var(--sm-tint-amber-fg)]">
                <p className="inline-flex items-center gap-1.5 font-semibold">
                  <AlertIcon size={13} />
                  待确认问题
                </p>
                <ul className="mt-1 list-disc space-y-0.5 pl-4">
                  {activeReport.openQuestions.map((q) => (
                    <li key={q}>{q}</li>
                  ))}
                </ul>
              </div>
            ) : null}

            {activeReport.sources.length > 0 ? (
              <div className="space-y-1.5 border-t border-[var(--sm-hairline)] pt-3.5">
                <p className="text-[12px] font-medium text-[var(--sm-text-muted)]">
                  参考来源 ({activeReport.sources.length})
                </p>
                <ul className="space-y-1.5">
                  {activeReport.sources.map((src) => (
                    <li key={src.url} className="text-[12px] text-[var(--sm-text-muted)]">
                      <a
                        href={src.url}
                        target="_blank"
                        rel="noreferrer"
                        className="font-medium text-[var(--sm-tint-indigo-fg)] hover:underline"
                      >
                        {src.title || src.url}
                      </a>
                      {src.snippet ? (
                        <span className="ml-1.5 opacity-80">— {src.snippet}</span>
                      ) : null}
                    </li>
                  ))}
                </ul>
              </div>
            ) : null}
          </article>
        ) : (
          <div className="rounded-[var(--sm-radius-lg)] border border-dashed border-[var(--sm-hairline-strong)] px-4 py-8 text-center">
            <p className="text-[13px] font-medium text-[var(--sm-text)]">
              {idea.researchStatus === 'running' ? '正在后台执行调研…' : '暂无调研报告'}
            </p>
            <p className="mt-1 text-[12px] text-[var(--sm-text-muted)]">
              {idea.researchStatus === 'running'
                ? '关闭页面也不会中断，完成后报告会自动显示在这里。'
                : '需要评估竞品或技术可行性时，点击上方「发起云端调研」即可。'}
            </p>
          </div>
        )}
      </section>
    </div>
  );
}
